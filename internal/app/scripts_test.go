package app

import (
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
		{scriptBlock(2, 11500000, "gone"), " script=UNKNOWN script_guid=gone"},
		{scriptBlock(3, 0, ""), " script=MISSING"},
		// A script compiled into a DLL is referenced by a class hash, not 11500000.
		{scriptBlock(4, -765806418, "a"), " script=UNKNOWN script_guid=a"},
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
