package mutation

import (
	"strings"
	"testing"

	"github.com/Kubonsang/unity-ctx/internal/parser"
)

const pathFixture = "%YAML 1.1\n" +
	"--- !u!114 &11400000\n" +
	"MonoBehaviour:\n" +
	"  m_Script: {fileID: 11500000, guid: 7d2e4b6a8c0f4e1d9b3a5c7e9f1b3d5a, type: 3}\n" +
	"  m_Name: LevelLayout\n" +
	"  tags:\n" +
	"  - forest\n" +
	"  - a long tag that Unity wrapped onto\n" +
	"    a second line\n" +
	"  - night\n" +
	"  waypoints:\n" +
	"  - {x: 0, y: 0, z: 0}\n" +
	"  - {x: 4, y: 0, z: 2.5}\n" +
	"  waves:\n" +
	"  - spawn:\n" +
	"      enemy: {fileID: 0}\n" +
	"      count: 3\n" +
	"    delay: 2\n" +
	"  - spawn:\n" +
	"      enemy: {fileID: 0}\n" +
	"      count: 5\n" +
	"    delay: 1.5\n" +
	"  bounds:\n" +
	"    m_Center: {x: 0, y: 1, z: 0}\n" +
	"    m_Extent: {x: 10, y: 2, z: 10}\n" +
	"  nested: {inner: {k: 1}, label: \"a, b\"}\n" +
	"  wrapped: {fileID: 11500000, guid: 7d2e4b6a8c0f4e1d9b3a5c7e9f1b3d5a,\n" +
	"    type: 3}\n" +
	"  after: 7\n"

func planPathSet(t *testing.T, input, field, value, as string) (ScalarSetResult, error) {
	t.Helper()
	blocks, err := parser.Parse([]byte(input))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	return PlanAssetSet([]byte(input), blocks, AssetSetRequest{
		Path:    "level.asset",
		Field:   field,
		Value:   value,
		As:      as,
		Rewrite: true,
	})
}

// TestPlanAssetSetRewritesListAndFlowMemberPaths checks that each path form
// rewrites exactly the one line (and only the token) it names.
func TestPlanAssetSetRewritesListAndFlowMemberPaths(t *testing.T) {
	cases := []struct {
		field, value, as string
		oldLine, newLine string
	}{
		{"tags.0", "desert", "", "  - forest\n", "  - desert\n"},
		{"tags.2", "dusk", "", "  - night\n", "  - dusk\n"},
		{"tags.0", "- dash", "", "  - forest\n", "  - \"- dash\"\n"},
		{"waypoints.1.x", "-3.25", "", "  - {x: 4, y: 0, z: 2.5}\n", "  - {x: -3.25, y: 0, z: 2.5}\n"},
		{"waypoints.0.y", "1.5", "float", "  - {x: 0, y: 0, z: 0}\n", "  - {x: 0, y: 1.5, z: 0}\n"},
		{"waves.0.spawn.count", "7", "", "      count: 3\n", "      count: 7\n"},
		{"waves.1.delay", "0.5", "", "    delay: 1.5\n", "    delay: 0.5\n"},
		{"bounds.m_Extent.y", "4", "", "    m_Extent: {x: 10, y: 2, z: 10}\n", "    m_Extent: {x: 10, y: 4, z: 10}\n"},
		{"nested.inner.k", "2", "", "  nested: {inner: {k: 1}, label: \"a, b\"}\n", "  nested: {inner: {k: 2}, label: \"a, b\"}\n"},
		{"nested.label", "c, d", "", "  nested: {inner: {k: 1}, label: \"a, b\"}\n", "  nested: {inner: {k: 1}, label: \"c, d\"}\n"},
	}
	for _, tc := range cases {
		t.Run(tc.field+"="+tc.value, func(t *testing.T) {
			result, err := planPathSet(t, pathFixture, tc.field, tc.value, tc.as)
			if err != nil {
				t.Fatalf("PlanAssetSet() error = %v", err)
			}
			want := strings.Replace(pathFixture, tc.oldLine, tc.newLine, 1)
			if want == pathFixture {
				t.Fatalf("test case old line %q not in fixture", tc.oldLine)
			}
			if got := string(result.UpdatedData); got != want {
				t.Fatalf("rewrite mismatch:\n got: %q\nwant: %q", got, want)
			}
		})
	}
}

func TestPlanAssetSetReplacesWrappedListItemWhole(t *testing.T) {
	result, err := planPathSet(t, pathFixture, "tags.1", "short", "")
	if err != nil {
		t.Fatalf("PlanAssetSet() error = %v", err)
	}
	want := strings.Replace(pathFixture,
		"  - a long tag that Unity wrapped onto\n    a second line\n", "  - short\n", 1)
	if got := string(result.UpdatedData); got != want {
		t.Fatalf("rewrite mismatch:\n got: %q\nwant: %q", got, want)
	}
	if result.OldValue != "a long tag that Unity wrapped onto a second line" {
		t.Fatalf("old value = %q", result.OldValue)
	}
}

func TestPlanAssetSetRefusesUnsafePaths(t *testing.T) {
	cases := []struct {
		field, value, want string
	}{
		{"m_Script.guid", "00000000000000000000000000000000", "REFERENCE_FIELD_NOT_SETTABLE field=m_Script.guid reason=object_reference_member"},
		{"waves.0.spawn.enemy.fileID", "5", "REFERENCE_FIELD_NOT_SETTABLE field=waves.0.spawn.enemy.fileID reason=object_reference_member"},
		{"tags", "x", "FIELD_NOT_SCALAR field=tags field_type=list"},
		{"waves.0.spawn", "x", "FIELD_NOT_SCALAR field=waves.0.spawn field_type=map"},
		{"tags.3", "x", "FIELD_NOT_FOUND field=tags.3"},
		{"tags.01", "x", "FIELD_NOT_FOUND field=tags.01"},
		{"waypoints.0.y", "1, 2", `TYPE_MISMATCH type_hint=int value="1, 2"`},
	}
	for _, tc := range cases {
		t.Run(tc.field, func(t *testing.T) {
			_, err := planPathSet(t, pathFixture, tc.field, tc.value, "")
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

// A flow mapping Unity wrapped onto a second line is read (the parser folds
// it) but not rewritten in place: the writer refuses instead of guessing.
func TestPlanAssetSetRefusesMemberOfWrappedFlowMapping(t *testing.T) {
	input := strings.Replace(pathFixture,
		"  wrapped: {fileID: 11500000, guid: 7d2e4b6a8c0f4e1d9b3a5c7e9f1b3d5a,\n    type: 3}\n",
		"  wrapped: {x: 11500000, y: 7, z: 33333333333333333333333333333333333333333333,\n    w: 3}\n", 1)
	_, err := planPathSet(t, input, "wrapped.y", "8", "")
	want := "FIELD_NOT_REWRITABLE field=wrapped.y reason=multiline_flow_mapping"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestImpliedFloatMember(t *testing.T) {
	input := "%YAML 1.1\n" +
		"--- !u!114 &11400000\n" +
		"MonoBehaviour:\n" +
		"  tint: {r: 1, g: 1, b: 1, a: 1}\n" +
		"  rotation: {x: 0, y: 0, z: 0, w: 1}\n" +
		"  cell: {x: 1, y: 2, z: 3}\n" +
		"  mixed: {x: 1, y: 2.5, z: 3}\n" +
		"  size: {x: 1, y: 2}\n" +
		"--- !u!4 &400000\n" +
		"Transform:\n" +
		"  m_LocalScale: {x: 1, y: 1, z: 1}\n" +
		"--- !u!224 &22400000\n" +
		"RectTransform:\n" +
		"  m_SizeDelta: {x: 100, y: 30}\n"
	blocks, err := parser.Parse([]byte(input))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	cases := []struct {
		block int
		field string
		want  bool
	}{
		{0, "tint.g", true},
		{0, "rotation.w", true},
		{0, "mixed.x", true},
		{0, "cell.x", false}, // may be a Vector3Int
		{0, "size.x", false}, // may be a Vector2Int
		{0, "tint", false},
		{1, "m_LocalScale.y", true},
		{2, "m_SizeDelta.x", true},
	}
	for _, tc := range cases {
		if got := impliedFloatMember(blocks[tc.block], tc.field); got != tc.want {
			t.Errorf("impliedFloatMember(%s) = %v, want %v", tc.field, got, tc.want)
		}
	}
}

// verifyScalarRewrite is the guard between the line-level rewriter and the
// file: a candidate that changed anything beyond the planned field must fail.
func TestVerifyScalarRewriteRejectsCollateralChanges(t *testing.T) {
	blocks, err := parser.Parse([]byte(pathFixture))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	target := blocks[0]

	good := strings.Replace(pathFixture, "      count: 3\n", "      count: 7\n", 1)
	if err := verifyScalarRewrite([]byte(good), target, "waves.0.spawn.count", "7"); err != nil {
		t.Fatalf("clean rewrite rejected: %v", err)
	}

	wrongItem := strings.Replace(pathFixture, "      count: 5\n", "      count: 7\n", 1)
	err = verifyScalarRewrite([]byte(wrongItem), target, "waves.0.spawn.count", "7")
	if err == nil || err.Error() != "SET_VERIFY_FAILED field=waves.0.spawn.count reason=value_mismatch" {
		t.Fatalf("wrong-item rewrite: error = %v", err)
	}

	collateral := strings.Replace(good, "  after: 7\n", "  after: 8\n", 1)
	err = verifyScalarRewrite([]byte(collateral), target, "waves.0.spawn.count", "7")
	if err == nil || err.Error() != "SET_VERIFY_FAILED field=waves.0.spawn.count reason=other_fields_changed" {
		t.Fatalf("collateral rewrite: error = %v", err)
	}
}

func TestFindFieldLineReturnsKeyLineForNestedValues(t *testing.T) {
	blocks, err := parser.Parse([]byte(pathFixture))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	lines := splitPreservedLines([]byte(pathFixture))
	for field, want := range map[string]string{
		"m_Script":  "  m_Script: {fileID: 11500000, guid: 7d2e4b6a8c0f4e1d9b3a5c7e9f1b3d5a, type: 3}",
		"tags":      "  tags:",
		"bounds":    "  bounds:",
		"after":     "  after: 7",
		"waves.0":   "",
		"tags.0":    "",
		"missingly": "",
	} {
		index, err := findFieldLine(lines, blocks[0], field)
		if want == "" {
			if err == nil {
				t.Errorf("findFieldLine(%s) = line %d, want error", field, index)
			}
			continue
		}
		if err != nil || lines[index].content != want {
			t.Errorf("findFieldLine(%s) = %d (%v), want line %q", field, index, err, want)
		}
	}
}
