package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kubonsang/unity-ctx/internal/parser"
)

func scriptBlock(id int64, fileID int64, guid string) parser.Block {
	return parser.Block{ClassID: scriptClassID, TypeName: "MonoBehaviour", FileID: id, Fields: map[string]any{
		"m_Script": map[string]any{"fileID": fileID, "guid": guid, "type": int64(3)},
	}}
}

func TestScriptNamesMatchByNameFileOrPath(t *testing.T) {
	scripts := &scriptNames{root: "project", paths: map[string]string{
		"a": "Assets/Enemies/Mover.cs",
		"b": "Assets/Player/Mover.cs",
		"c": "Assets/Player/Jumper.cs",
	}}
	blocks := []parser.Block{
		scriptBlock(30, 11500000, "c"),
		scriptBlock(10, 11500000, "a"),
		scriptBlock(20, 11500000, "b"),
		{ClassID: 4, TypeName: "Transform", FileID: 5},
	}
	ids := func(name string) []int64 {
		var out []int64
		for _, block := range findByType(blocks, name, scripts) {
			out = append(out, block.FileID)
		}
		return out
	}
	for name, want := range map[string][]int64{
		"Mover":                   {10, 20},
		"Mover.cs":                {10, 20},
		"Assets/Player/Mover.cs":  {20},
		"Jumper":                  {30},
		"MonoBehaviour":           {10, 20, 30},
		"Transform":               {5},
		"Player/Mover.cs":         nil,
		"mover":                   nil,
		"Assets/Player/Jumper.cs": {30},
	} {
		got := ids(name)
		if len(got) != len(want) {
			t.Errorf("%s: matched %v, want %v", name, got, want)
			continue
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: matched %v, want %v", name, got, want)
				break
			}
		}
	}

	if _, err := findUniqueComponent(blocks, "Mover", scripts); err == nil || err.Error() != "ERROR AMBIGUOUS_TYPE component=Mover matches=2" {
		t.Errorf("ambiguous script name: %v", err)
	}
	if block, err := findUniqueComponent(blocks, "Assets/Player/Mover.cs", scripts); err != nil || block.FileID != 20 {
		t.Errorf("path disambiguates: %v %v", block.FileID, err)
	}
}

// TestScriptNamesResolveAgainstCoverage runs the lookup on a real project
// layout: a GUID nobody declares is MISSING only when every package is
// unpacked, a duplicated GUID is ambiguous, and a DLL script names its DLL.
func TestScriptNamesResolveAgainstCoverage(t *testing.T) {
	root := t.TempDir()
	put := func(rel, content string) {
		t.Helper()
		file := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	meta := func(guid string) string { return "fileFormatVersion: 2\nguid: " + guid + "\n" }
	put("ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.0.32f1\n")
	put("Packages/manifest.json", `{"dependencies": {"com.unity.ugui": "2.0.0"}}`)
	put("Packages/packages-lock.json", `{"dependencies": {"com.unity.ugui": {"version": "2.0.0", "depth": 0, "source": "builtin"}}}`)
	put("Library/PackageCache/com.unity.ugui@1a2b3c4d5e6f/Runtime/Button.cs.meta", meta("b0b0"))
	put("Assets/A/Mover.cs.meta", meta("dup0"))
	put("Assets/B/Mover.cs.meta", meta("dup0"))
	put("Assets/Plugins/Tool.dll.meta", meta("d11a"))

	blocks := []parser.Block{
		scriptBlock(1, 11500000, "b0b0"),
		scriptBlock(2, 11500000, "dup0"),
		scriptBlock(3, -765806418, "d11a"),
		scriptBlock(4, 11500000, "9999"),
	}
	lookup := func() []string {
		t.Helper()
		scripts, err := newScriptNames(filepath.Join(root, "Assets", "Main.unity"), "")
		if err != nil {
			t.Fatal(err)
		}
		if err := scripts.resolve(blocks...); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, block := range blocks {
			got = append(got, scripts.annotation(block))
		}
		return got
	}

	want := []string{
		" script=Packages/com.unity.ugui/Runtime/Button.cs",
		// Duplicates are caught because the walk had to go on for 9999.
		" script=UNKNOWN script_guid=dup0 reason=ambiguous",
		" script=UNKNOWN script_guid=d11a reason=compiled_assembly dll=Assets/Plugins/Tool.dll",
		" script=MISSING script_guid=9999",
	}
	if got := lookup(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("complete coverage:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// Without the package cache the same GUID could be in ugui: not MISSING.
	if err := os.RemoveAll(filepath.Join(root, "Library")); err != nil {
		t.Fatal(err)
	}
	if got := lookup()[3]; got != " script=UNKNOWN script_guid=9999 reason=package_not_unpacked" {
		t.Fatalf("partial coverage: %q", got)
	}
}

func TestScriptNamesAnnotations(t *testing.T) {
	scripts := &scriptNames{root: "project", paths: map[string]string{"a": "Assets/A.cs"}}
	stripped := parser.Block{ClassID: scriptClassID, TypeName: "MonoBehaviour", FileID: 9, Fields: map[string]any{
		"m_PrefabInstance": map[string]any{"fileID": int64(1)},
	}}
	cases := []struct {
		block parser.Block
		want  string
	}{
		{scriptBlock(1, 11500000, "a"), " script=Assets/A.cs"},
		// Never looked up: nothing is known about where it could be.
		{scriptBlock(2, 11500000, "gone"), " script=UNKNOWN script_guid=gone reason=coverage_partial"},
		{scriptBlock(3, 0, ""), " script=MISSING"},
		// A script compiled into a DLL is referenced by a class hash, not 11500000.
		{scriptBlock(4, -765806418, "a"), " script=UNKNOWN script_guid=a reason=compiled_assembly"},
		{stripped, ""},
		{parser.Block{ClassID: 4, TypeName: "Transform"}, ""},
	}
	var all []parser.Block
	for _, tc := range cases {
		if got := scripts.annotation(tc.block); got != tc.want {
			t.Errorf("annotation(%d) = %q, want %q", tc.block.FileID, got, tc.want)
		}
		all = append(all, tc.block)
	}
	if got := scripts.listAnnotation(all); got != " scripts=Assets/A.cs,MISSING,UNKNOWN" {
		t.Errorf("listAnnotation = %q", got)
	}

	outside := &scriptNames{}
	if got := outside.annotation(cases[0].block) + outside.listAnnotation(all); got != "" {
		t.Errorf("outside a project annotations = %q, want none", got)
	}
	if got := outside.notFoundHint(all, "Mover"); got == "" {
		t.Error("outside a project a script name lookup should hint at --project")
	}
	if got := outside.notFoundHint(all, "Transform"); got != "" {
		t.Errorf("a Unity type present in the file needs no hint, got %q", got)
	}
	if got := outside.notFoundHint(all, "GameObject"); got != "" {
		t.Errorf("a built-in Unity type absent from the file is not a script, got hint %q", got)
	}
}
