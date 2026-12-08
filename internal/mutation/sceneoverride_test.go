package mutation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kubonsang/unity-ctx/internal/parser"
)

const (
	overrideInstance = int64(832575519)
	overrideStripped = int64(832575520)
	overrideScript   = int64(3456789012345678901)
	overrideGUID     = "9f8e7d6c5b4a39281706f5e4d3c2b1a0"
)

func loadOverrideFixture(t *testing.T) ([]byte, []parser.Block, []parser.Block) {
	t.Helper()
	root := filepath.Join("..", "..", "testdata", "override", "project", "Assets")
	scene, err := os.ReadFile(filepath.Join(root, "Scenes", "Level.unity"))
	if err != nil {
		t.Fatal(err)
	}
	sceneBlocks, err := parser.Parse(scene)
	if err != nil {
		t.Fatal(err)
	}
	source, err := parser.ParseFile(filepath.Join(root, "Prefabs", "Player.prefab"))
	if err != nil {
		t.Fatal(err)
	}
	return scene, sceneBlocks, source
}

func planOverride(t *testing.T, scene []byte, id, target int64, source []parser.Block, field, value, as string) (ScalarSetResult, error) {
	t.Helper()
	blocks, err := parser.Parse(scene)
	if err != nil {
		t.Fatal(err)
	}
	ot, err := ResolveOverrideTarget(blocks, id, target)
	if err != nil {
		return ScalarSetResult{}, err
	}
	return PlanSceneOverride(scene, ot, source, "Assets/Prefabs/Player.prefab", field, value, as, true)
}

const overrideEntryPrefix = "    - target: {fileID: 3456789012345678901, guid: 9f8e7d6c5b4a39281706f5e4d3c2b1a0, type: 3}\n"

func TestPlanSceneOverrideUpdatesExistingEntryValueOnly(t *testing.T) {
	scene, _, source := loadOverrideFixture(t)
	result, err := planOverride(t, scene, overrideInstance, overrideScript, source, "moveSpeed", "9", "")
	if err != nil {
		t.Fatalf("plan error = %v", err)
	}
	old := overrideEntryPrefix + "      propertyPath: moveSpeed\n      value: 7.5\n"
	want := strings.Replace(string(scene), old, overrideEntryPrefix+"      propertyPath: moveSpeed\n      value: 9\n", 1)
	if !strings.Contains(string(scene), old) || string(result.UpdatedData) != want {
		t.Fatalf("update rewrite mismatch:\n%s", result.UpdatedData)
	}
	if result.OldValue != "7.5" || result.TypeHint != "float" ||
		result.Detail != " target=3456789012345678901 property=moveSpeed override=update source=Assets/Prefabs/Player.prefab" {
		t.Fatalf("plan = %+v", result)
	}
}

func TestPlanSceneOverrideAppendsEntryInUnityLayout(t *testing.T) {
	scene, _, source := loadOverrideFixture(t)
	result, err := planOverride(t, scene, overrideInstance, overrideScript, source, "items.1.price", "20", "")
	if err != nil {
		t.Fatalf("plan error = %v", err)
	}
	anchor := "    m_RemovedComponents: []\n"
	entry := overrideEntryPrefix +
		"      propertyPath: items.Array.data[1].price\n" +
		"      value: 20\n" +
		"      objectReference: {fileID: 0}\n"
	want := strings.Replace(string(scene), anchor, entry+anchor, 1)
	if string(result.UpdatedData) != want {
		t.Fatalf("append mismatch:\n%s", result.UpdatedData)
	}
	if result.OldValue != "15" || !strings.Contains(result.Detail, " override=add ") {
		t.Fatalf("plan = %+v", result)
	}
}

func TestPlanSceneOverrideTurnsEmptyInlineListIntoBlockList(t *testing.T) {
	scene, _, source := loadOverrideFixture(t)
	// Replace the five entries with Unity's empty form, keeping CRLF endings
	// to check that the new lines follow the file's line endings.
	text := string(scene)
	start := strings.Index(text, "    m_Modifications:\n")
	end := strings.Index(text, "    m_RemovedComponents: []\n")
	text = text[:start] + "    m_Modifications: []\n" + text[end:]
	crlf := []byte(strings.ReplaceAll(text, "\n", "\r\n"))

	result, err := planOverride(t, crlf, overrideInstance, overrideScript, source, "maxHealth", "250", "")
	if err != nil {
		t.Fatalf("plan error = %v", err)
	}
	want := strings.Replace(string(crlf), "    m_Modifications: []\r\n",
		"    m_Modifications:\r\n"+strings.ReplaceAll(overrideEntryPrefix, "\n", "\r\n")+
			"      propertyPath: maxHealth\r\n      value: 250\r\n      objectReference: {fileID: 0}\r\n", 1)
	if string(result.UpdatedData) != want {
		t.Fatalf("empty-list append mismatch:\n%q", result.UpdatedData)
	}
}

func TestPlanSceneOverrideResolvesStrippedBlock(t *testing.T) {
	scene, _, source := loadOverrideFixture(t)
	result, err := planOverride(t, scene, overrideStripped, 0, source, "m_LocalPosition.y", "1.5", "")
	if err != nil {
		t.Fatalf("plan error = %v", err)
	}
	if result.Detail != " target=5678901234567890123 property=m_LocalPosition.y override=update source=Assets/Prefabs/Player.prefab" ||
		result.OldValue != "0" || result.NewValue != "1.5" || result.TypeHint != "float" {
		t.Fatalf("plan = %+v", result)
	}
}

func TestPlanSceneOverrideUnchangedValueWritesNothing(t *testing.T) {
	scene, _, source := loadOverrideFixture(t)
	for _, tc := range []struct{ field, value string }{
		{"displayName", "Hero"},    // no override; equals the source value
		{"moveSpeed", "7.50"},      // existing override, same float
		{"m_LocalPosition.x", "2"}, // existing override written as an integer
	} {
		id, target := overrideInstance, overrideScript
		if strings.HasPrefix(tc.field, "m_Local") {
			id, target = overrideStripped, 0
		}
		result, err := planOverride(t, scene, id, target, source, tc.field, tc.value, "")
		if err != nil {
			t.Fatalf("%s: plan error = %v", tc.field, err)
		}
		if result.Changed || string(result.UpdatedData) != string(scene) || !strings.Contains(result.Detail, "override=none") {
			t.Fatalf("%s: expected no change, got %+v", tc.field, result)
		}
	}
}

func TestPlanSceneOverrideRefusals(t *testing.T) {
	scene, _, source := loadOverrideFixture(t)
	cases := []struct {
		id, target  int64
		field, want string
	}{
		{overrideInstance, 0, "moveSpeed", `OVERRIDE_TARGET_REQUIRED fileID=832575519 hint="pass --target <fileID of the object in the source prefab>"`},
		{overrideStripped, overrideScript, "moveSpeed", `OVERRIDE_TARGET_CONFLICT fileID=832575520 reason=stripped_block_declares_its_source_object hint="omit --target"`},
		{410087040, 1, "m_Intensity", "UNSUPPORTED_TARGET_CLASS fileID=410087040 class=108 reason=not_a_prefab_instance"},
		{overrideInstance, 999, "moveSpeed", "OVERRIDE_TARGET_NOT_FOUND target=999 source=Assets/Prefabs/Player.prefab"},
		{overrideInstance, overrideScript, "nope", "FIELD_NOT_FOUND field=nope target=3456789012345678901 source=Assets/Prefabs/Player.prefab"},
		{overrideInstance, overrideScript, "weapon.fileID", "REFERENCE_FIELD_NOT_SETTABLE field=weapon.fileID reason=object_reference_member"},
		{overrideInstance, overrideScript, "items", "FIELD_NOT_SCALAR field=items field_type=list"},
		{overrideInstance, overrideScript, "maxHealth", `TYPE_MISMATCH type_hint=int value="abc"`},
	}
	for _, tc := range cases {
		value := "1"
		if tc.field == "maxHealth" {
			value = "abc"
		}
		_, err := planOverride(t, scene, tc.id, tc.target, source, tc.field, value, "")
		if err == nil || err.Error() != tc.want {
			t.Errorf("%d/%d %s: error = %v, want %q", tc.id, tc.target, tc.field, err, tc.want)
		}
	}
}

func TestUnityPropertyPathUsesArrayDataForListIndices(t *testing.T) {
	fields := map[string]any{
		"items":  []any{map[string]any{"price": int64(1)}, map[string]any{"price": int64(2)}},
		"byKey":  map[string]any{"0": int64(1)},
		"offset": map[string]any{"y": 1.5},
	}
	for field, want := range map[string]string{
		"items.1.price": "items.Array.data[1].price",
		"byKey.0":       "byKey.0",
		"offset.y":      "offset.y",
	} {
		if got := UnityPropertyPath(fields, field); got != want {
			t.Errorf("UnityPropertyPath(%s) = %s, want %s", field, got, want)
		}
	}
}
