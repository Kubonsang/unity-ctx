package oracle

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Kubonsang/unity-ctx/internal/sandboxgt"
)

// mini is the hand-built sandbox fixture (see testdata/ctx-sandbox-mini).
var mini = filepath.Join("..", "..", "testdata", "ctx-sandbox-mini")

const (
	basicPath = "Assets/Generated/Prefabs/Basic.prefab"
	mainPath  = "Assets/Generated/Scenes/Main.unity"
	moverCS   = "Assets/CtxSandbox/Runtime/Mover.cs"
)

func prop(path, unityType string, value any) sandboxgt.Property {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return sandboxgt.Property{Path: path, Type: unityType, Value: data}
}

func ref(path string, id *sandboxgt.ObjectID) sandboxgt.Property {
	return sandboxgt.Property{Path: path, Type: "ObjectReference", Ref: id}
}

func assetID(asset string, fileID int64) *sandboxgt.ObjectID {
	return &sandboxgt.ObjectID{Asset: asset, FileID: fileID}
}

func object(id int64, unityType string, props ...sandboxgt.Property) sandboxgt.Object {
	return sandboxgt.Object{ID: sandboxgt.ObjectID{Asset: basicPath, FileID: id}, Type: unityType, Properties: props}
}

// basicGroundTruth is what Unity would report for the fixture's Basic.prefab,
// with one wrong value (hp), one field the file does not have, and one object
// of a nested prefab instance.
func basicGroundTruth() *sandboxgt.Asset {
	mover := object(1002, "CtxSandbox.Mover",
		ref("m_GameObject", assetID(basicPath, 1000)),
		ref("m_Script", assetID(moverCS, 11500000)),
		prop("m_Enabled", "Boolean", true),
		prop("speed", "Float", 3.25),
		prop("hp", "Integer", 999),
		prop("canJump", "Boolean", true),
		prop("label", "String", "basic"),
		prop("notes", "String", "line one\nline two"),
		prop("mode", "Enum", 1),
		prop("offset", "Vector3", nil),
		prop("offset.y", "Float", 2),
		prop("waypoints.Array.size", "ArraySize", 3),
		prop("waypoints.Array.data[1]", "Integer", 2),
		prop("labels.Array.data[0]", "String", "x"),
		prop("absent", "Integer", 5),
		ref("target", assetID(basicPath, 3001)),
		prop("target.m_FileID", "Integer", 3001),
		ref("config", assetID("Assets/Generated/Data/ConfigA.asset", 11400000)),
		ref("material", nil),
	)
	mover.Script = moverCS
	tag := object(1003, "PlainTag", prop("note", "String", "plain"))
	tag.Script = "Assets/CtxSandbox/Runtime/PlainTag.cs"
	nested := object(4242, "UnityEngine.Transform", prop("m_LocalPosition.x", "Float", 0))
	nested.Prefab.PartOfInstance = true
	return &sandboxgt.Asset{
		Path: basicPath,
		Objects: []sandboxgt.Object{
			object(1000, "UnityEngine.GameObject",
				prop("m_Name", "String", "Basic"),
				prop("m_IsActive", "Boolean", true),
				prop("m_Layer", "Integer", 0),
				prop("m_TagString", "String", "Untagged"),
				ref("m_Component.Array.data[0].component", assetID(basicPath, 1001))),
			object(1001, "UnityEngine.Transform",
				prop("m_LocalPosition.x", "Float", 0),
				ref("m_Father", nil),
				ref("m_Children.Array.data[0]", assetID(basicPath, 2001))),
			mover,
			tag,
			object(2000, "UnityEngine.GameObject"),
			object(2001, "UnityEngine.Transform", prop("m_LocalPosition.z", "Float", 0)),
			object(3000, "UnityEngine.GameObject"),
			object(3001, "UnityEngine.Transform", prop("m_LocalPosition.y", "Float", 0.5)),
			nested,
		},
	}
}

func fields(checks []Check) []string {
	var out []string
	for _, c := range checks {
		out = append(out, c.Kind+":"+c.Field)
	}
	return out
}

func TestCompareAsset(t *testing.T) {
	r, err := CompareAsset(mini, basicGroundTruth())
	if err != nil {
		t.Fatal(err)
	}
	if got := fields(r.Of(Wrong)); !slices.Equal(got, []string{"value:hp"}) {
		t.Errorf("wrong = %v\n%s", got, dump(r))
	}
	if got := fields(r.Of(Unresolved)); !slices.Equal(got, []string{"value:absent"}) {
		t.Errorf("unresolved = %v\n%s", got, dump(r))
	}
	want := map[string]int{ReasonPrefabInstanceObject: 2, ReasonReferenceInternals: 1}
	if got := r.UnsupportedByReason(); !mapsEqual(got, want) {
		t.Errorf("unsupported = %v, want %v", got, want)
	}
	// 8 objects (all but the nested one), 25 fields (all scalar and
	// reference fields but hp, absent and target.m_FileID), 2 scripts.
	if c := r.Count(Correct); c != 8+25+2 {
		t.Errorf("correct = %d, want 35\n%s", c, dump(r))
	}
	if !strings.Contains(r.Summary(), "wrong=1 unresolved=1 unsupported=3") {
		t.Errorf("summary = %s", r.Summary())
	}
}

func dump(r Report) string {
	var b strings.Builder
	for _, c := range r.Checks {
		b.WriteString(c.String())
		b.WriteByte('\n')
	}
	return b.String()
}

func mapsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// An object in the file that Unity does not load is a wrong answer: an
// agent would be told about something that is not there.
func TestCompareAssetReportsObjectsUnityDoesNotLoad(t *testing.T) {
	gt := basicGroundTruth()
	gt.Objects = gt.Objects[:4] // drop Body and Muzzle
	r, err := CompareAsset(mini, gt)
	if err != nil {
		t.Fatal(err)
	}
	var extra []int64
	for _, c := range r.Of(Wrong) {
		if c.Reason == "unity_loads_no_such_object" {
			extra = append(extra, c.FileID)
		}
	}
	if !slices.Equal(extra, []int64{2000, 2001, 3000, 3001}) {
		t.Fatalf("extra objects = %v", extra)
	}
}

func TestCompareAssetScene(t *testing.T) {
	walker := sandboxgt.Object{
		ID:     sandboxgt.ObjectID{FileID: 152},
		Type:   "CtxSandbox.Mover",
		Script: moverCS,
		Properties: []sandboxgt.Property{
			ref("m_GameObject", &sandboxgt.ObjectID{FileID: 150}),
			prop("speed", "Float", 1.5),
			ref("target", &sandboxgt.ObjectID{FileID: 115}),
			ref("config", assetID("Assets/Generated/Data/ConfigA.asset", 11400000)),
		},
	}
	instanced := sandboxgt.Object{
		ID:         sandboxgt.ObjectID{FileID: 1002, PrefabInstance: 910},
		Type:       "CtxSandbox.Mover",
		Script:     moverCS,
		Properties: []sandboxgt.Property{prop("speed", "Float", 3.25)},
	}
	r, err := CompareAsset(mini, &sandboxgt.Asset{Path: mainPath, Objects: []sandboxgt.Object{walker, instanced}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range r.Checks {
		switch c.FileID {
		case 152:
			if c.Outcome != Correct {
				t.Errorf("Walker: %s", c)
			}
		case 1002:
			if c.Outcome != Unsupported || c.Reason != ReasonPrefabInstanceObject {
				t.Errorf("instance object: %s", c)
			}
		}
	}
	if n := len(filter(r.Checks, func(c Check) bool { return c.FileID == 152 })); n != 6 {
		t.Errorf("Walker checks = %d, want 6 (object, 4 fields, script)", n)
	}
}

func filter(checks []Check, keep func(Check) bool) []Check {
	var out []Check
	for _, c := range checks {
		if keep(c) {
			out = append(out, c)
		}
	}
	return out
}

func TestCompareScalar(t *testing.T) {
	for _, c := range []struct {
		name string
		p    sandboxgt.Property
		got  any
		want Outcome
	}{
		{"string", prop("s", "String", "basic"), "basic", Correct},
		{"numeric string read as a number", prop("s", "String", "007"), int64(7), Wrong},
		{"numeric string kept", prop("s", "String", "007"), "007", Correct},
		{"bool string read as a bool", prop("s", "String", "true"), true, Wrong},
		{"empty string", prop("s", "String", ""), "", Correct},
		{"bool 1", prop("b", "Boolean", true), int64(1), Correct},
		{"bool 0", prop("b", "Boolean", false), int64(0), Correct},
		{"bool wrong", prop("b", "Boolean", true), int64(0), Wrong},
		{"float", prop("f", "Float", 3.25), 3.25, Correct},
		{"float as int", prop("f", "Float", 5.0), int64(5), Correct},
		{"float32 rounding", prop("f", "Float", 0.10000000149011612), 0.1, Correct},
		{"float wrong", prop("f", "Float", 0.5), 0.25, Wrong},
		{"float infinity", prop("f", "Float", "Infinity"), "Infinity", Correct},
		{"float NaN", prop("f", "Float", "NaN"), "NaN", Correct},
		{"float infinity read as finite", prop("f", "Float", "-Infinity"), 1e32, Wrong},
		{"int", prop("i", "Integer", 120), int64(120), Correct},
		{"uint32 max", prop("i", "Integer", uint64(4294967295)), int64(4294967295), Correct},
		{"hex list read as a number", prop("i", "Integer", 1), 1e30, Wrong},
		{"enum", prop("e", "Enum", 5), int64(5), Correct},
	} {
		if _, _, got := compareScalar(c.p, c.got); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestCompareReference(t *testing.T) {
	ctx := &fileContext{sandbox: mini, gt: &sandboxgt.Asset{Path: mainPath}, guids: map[string]string{}}
	yamlRef := func(id int64, guid string) map[string]any {
		m := map[string]any{"fileID": id}
		if guid != "" {
			m["guid"] = guid
			m["type"] = int64(2)
		}
		return m
	}
	for _, c := range []struct {
		name   string
		p      sandboxgt.Property
		got    any
		want   Outcome
		reason string
	}{
		{"none", ref("r", nil), yamlRef(0, ""), Correct, ""},
		{"none but set", ref("r", nil), yamlRef(115, ""), Wrong, ""},
		{"scene object", ref("r", &sandboxgt.ObjectID{FileID: 115}), yamlRef(115, ""), Correct, ""},
		// The object with id 3001 in the source prefab, inside instance 900:
		// the scene's stripped block has id (3001 ^ 900) & mask.
		{"object in a prefab instance", ref("r", &sandboxgt.ObjectID{FileID: 3001, PrefabInstance: 900}), yamlRef(3001^900, ""), Correct, ""},
		{"object in a prefab instance, source id", ref("r", &sandboxgt.ObjectID{FileID: 3001, PrefabInstance: 900}), yamlRef(3001, ""), Wrong, ""},
		{"other asset", ref("r", assetID("Assets/Generated/Data/ConfigA.asset", 11400000)), yamlRef(11400000, guidOfMini(t, "Assets/Generated/Data/ConfigA.asset")), Correct, ""},
		{"other asset, wrong guid", ref("r", assetID("Assets/Generated/Data/ConfigA.asset", 11400000)), yamlRef(11400000, "ffffffffffffffffffffffffffffffff"), Wrong, ""},
		{"built-in mesh", ref("r", assetID("Library/unity default resources", 10202)), yamlRef(10202, "0000000000000000e000000000000000"), Correct, ""},
		{"unknown built-in", ref("r", assetID("Resources/unknown_builtin", 1)), yamlRef(1, "0000000000000000f000000000000000"), Unsupported, ReasonBuiltinResource},
		{"missing target", sandboxgt.Property{Path: "r", Type: "ObjectReference", Missing: true}, yamlRef(5, "abc"), Unsupported, ReasonMissingTarget},
		{"not a reference", ref("r", nil), "x", Wrong, "not_a_reference"},
	} {
		check := Check{}
		ctx.compareReference(&check, c.p, c.got)
		if check.Outcome != c.want || check.Reason != c.reason {
			t.Errorf("%s: %s, want %s %s", c.name, check, c.want, c.reason)
		}
	}
}

func guidOfMini(t *testing.T, asset string) string {
	t.Helper()
	ctx := &fileContext{sandbox: mini, guids: map[string]string{}}
	guid, reason := ctx.guidOf(asset)
	if reason != "" {
		t.Fatal(reason)
	}
	return guid
}

func TestAgentPath(t *testing.T) {
	for in, want := range map[string][2]string{
		"speed":                               {"speed", ""},
		"names.Array.data[1]":                 {"names.1", ""},
		"m_Component.Array.data[0].component": {"m_Component.0.component", ""},
		"m_SavedProperties.m_Floats.Array.data[2].second": {"", ReasonPairArray},
		"target.m_FileID": {"", ReasonReferenceInternals},
	} {
		path, reason := agentPath(in)
		if path != want[0] || reason != want[1] {
			t.Errorf("%s -> %q %q, want %q %q", in, path, reason, want[0], want[1])
		}
	}
}

// copyMini copies the fixture so a test can add files to it.
func copyMini(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(mini, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(mini, file)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestCompareBroken(t *testing.T) {
	sb := copyMini(t)
	const gone = "0123456789abcdef0123456789abcdef"
	data, err := os.ReadFile(filepath.Join(sb, filepath.FromSlash(basicPath)))
	if err != nil {
		t.Fatal(err)
	}
	moverGUID := guidOfMini(t, moverCS)
	broken := strings.Replace(string(data), "guid: "+moverGUID, "guid: "+gone, 1)
	if err := os.MkdirAll(filepath.Join(sb, "Broken"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sb, "Broken", "missing_script.prefab"), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := []BrokenCase{
		{File: "Broken/missing_script.prefab", FileID: 1002, Defect: "missing", Expect: map[string]string{
			"complete": "script=MISSING script_guid=" + gone,
			"partial":  "script=UNKNOWN script_guid=" + gone + " reason=<coverage>",
		}},
		{File: "Broken/missing_script.prefab", FileID: 1002, Defect: "owed the wrong answer", Expect: map[string]string{
			"complete": "script=MISSING",
			"partial":  "script=MISSING",
		}},
	}
	out, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(sb, "Broken", "manifest.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}

	// The fixture's lock names com.unity.ugui, which is not unpacked.
	r, err := CompareBroken(sb)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Checks) != 2 || r.Checks[0].Outcome != Correct || r.Checks[1].Outcome != Wrong {
		t.Fatalf("partial coverage:\n%s", dump(r))
	}
	if r.Checks[0].Want != "script=UNKNOWN script_guid="+gone+" reason=package_not_unpacked" {
		t.Fatalf("want = %s", r.Checks[0].Want)
	}

	// Unpacked: the walk covers everything, so the GUID is missing.
	if err := os.MkdirAll(filepath.Join(sb, "Library", "PackageCache", "com.unity.ugui@2.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err = CompareBroken(sb)
	if err != nil {
		t.Fatal(err)
	}
	if r.Checks[0].Outcome != Correct || r.Checks[0].Want != "script=MISSING script_guid="+gone {
		t.Fatalf("complete coverage:\n%s", dump(r))
	}
}

// minCoreChecks guards against a vacuous pass: a ground truth that yields
// almost nothing to compare is itself a failure.
const minCoreChecks = 100

// TestSandboxOracle compares unity-ctx with the committed ground truth of
// ctx-sandbox. It skips only when there is no GroundTruth folder (the run
// script has not been run); a stale or broken ground truth fails.
func TestSandboxOracle(t *testing.T) {
	sandbox, err := sandboxgt.RepoSandbox(".")
	if err != nil {
		t.Fatal(err)
	}
	gt, err := sandboxgt.Load(sandbox)
	if errors.Is(err, sandboxgt.ErrNoGroundTruth) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(gt.Manifest.Files) == 0 {
		t.Fatal("GroundTruth/manifest.json lists no files")
	}

	var total Report
	for _, rel := range gt.Manifest.Files {
		asset, err := gt.Asset(rel)
		if err != nil {
			t.Fatal(err)
		}
		r, err := CompareAsset(sandbox, asset)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		t.Logf("%s: %s", rel, r.Summary())
		// A file Unity loads objects from must yield right answers; a file
		// with none (an empty scene) must yield no objects either, which
		// CompareAsset reports as wrong if unity-ctx sees any.
		if len(asset.Objects) > 0 && r.Count(Correct) == 0 {
			t.Errorf("%s: no check came out correct", rel)
		}
		total.Merge(r)
	}
	broken, err := CompareBroken(sandbox)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Broken: %s", broken.Summary())
	total.Merge(broken)
	t.Log(total.Summary())

	for _, c := range total.Of(Wrong) {
		t.Errorf("WRONG %s", c)
	}
	for _, c := range total.Of(Unresolved) {
		t.Errorf("UNRESOLVED core data: %s", c)
	}
	if total.Core() < minCoreChecks {
		t.Errorf("only %d core checks (want at least %d): the ground truth holds too little to compare", total.Core(), minCoreChecks)
	}
}
