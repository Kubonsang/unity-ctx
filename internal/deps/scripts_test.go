package deps

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFindProjectRootWalksUpToAssetsAndProjectSettings(t *testing.T) {
	root := t.TempDir()
	scene := filepath.Join(root, "Assets", "Scenes", "Main.unity")
	for _, dir := range []string{filepath.Dir(scene), filepath.Join(root, "ProjectSettings")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(scene, []byte("%YAML 1.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.Abs(root)
	for _, start := range []string{scene, filepath.Dir(scene), root} {
		if got, ok := FindProjectRoot(start); !ok || got != want {
			t.Errorf("FindProjectRoot(%s) = %q, %v; want %q", start, got, ok, want)
		}
	}

	// Assets alone does not make a project: ProjectSettings marks the root.
	loose := t.TempDir()
	if err := os.MkdirAll(filepath.Join(loose, "Assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, ok := FindProjectRoot(filepath.Join(loose, "Assets")); ok {
		t.Errorf("FindProjectRoot without ProjectSettings = %q, want none", got)
	}
}

func TestResolveScriptsNamesUserAndPackageScripts(t *testing.T) {
	root := t.TempDir()
	const (
		player  = "2b4d6f8a0c1e3a5c7e9b1d3f5a7c9e1b"
		image   = "fe87c0e1cc204ed48ad3b37840f39efc"
		local   = "0123456789abcdef0123456789abcdef"
		sample  = "1111111111111111aaaaaaaaaaaaaaaa"
		dll     = "f70555f144d8491a825f0804e09c671c"
		missing = "ffffffffffffffffffffffffffffffff"
	)
	writeMeta(t, root, "Assets/Scripts/PlayerController.cs", player)
	writeMeta(t, root, "Library/PackageCache/com.unity.ugui@7e4f1a2b3c4d/Runtime/UI/Core/Image.cs", image)
	writeMeta(t, root, "Packages/com.studio.tools/Runtime/Spinner.cs", local)
	// Unity ignores folders ending in "~" and hidden folders; so does the lookup.
	writeMeta(t, root, "Packages/com.studio.tools/Samples~/Demo/Demo.cs", sample)
	writeMeta(t, root, "Assets/.hidden/Old.cs", missing)
	// A DLL's .meta is not a .cs script, even with a wanted GUID.
	writeMeta(t, root, "Assets/Plugins/UnityEngine.UI.dll", dll)
	// The project's own copy wins over a cached package declaring the same GUID.
	writeMeta(t, root, "Library/PackageCache/com.dup@1.0.0/Runtime/PlayerController.cs", player)

	got, err := ResolveScripts(root, []string{player, image, local, sample, dll, missing, ""})
	if err != nil {
		t.Fatalf("ResolveScripts: %v", err)
	}
	want := map[string]string{
		player: "Assets/Scripts/PlayerController.cs",
		image:  "Packages/com.unity.ugui/Runtime/UI/Core/Image.cs",
		local:  "Packages/com.studio.tools/Runtime/Spinner.cs",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ResolveScripts = %v\nwant %v", got, want)
	}
}

func TestResolveScriptsWithoutScriptFoldersFindsNothing(t *testing.T) {
	got, err := ResolveScripts(t.TempDir(), []string{"2b4d6f8a0c1e3a5c7e9b1d3f5a7c9e1b"})
	if err != nil || len(got) != 0 {
		t.Fatalf("ResolveScripts on an empty root = %v, %v", got, err)
	}
}

func TestScriptNameAndUnityAssetPath(t *testing.T) {
	if got := ScriptName("Assets/Scripts/PlayerController.cs"); got != "PlayerController" {
		t.Errorf("ScriptName = %q", got)
	}
	for in, want := range map[string]string{
		"Library/PackageCache/com.unity.ugui@1.0.0/Runtime/Image.cs": "Packages/com.unity.ugui/Runtime/Image.cs",
		"Library/PackageCache/com.unity.ugui/Runtime/Image.cs":       "Packages/com.unity.ugui/Runtime/Image.cs",
		"Assets/Scripts/A.cs": "Assets/Scripts/A.cs",
	} {
		if got := unityAssetPath(in); got != want {
			t.Errorf("unityAssetPath(%s) = %s, want %s", in, got, want)
		}
	}
}
