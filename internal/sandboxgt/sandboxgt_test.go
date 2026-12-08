package sandboxgt

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func put(t *testing.T, root, rel, content string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeJSON(t *testing.T, root, rel string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	put(t, root, rel, string(data))
}

// sandbox builds a tiny sandbox with a ground truth that matches its inputs.
func sandbox(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, "Assets/CtxSandbox/Runtime/Mover.cs", "class Mover {}\n")
	put(t, root, "Assets/Generated/Data/ConfigA.asset", "%YAML 1.1\n")
	put(t, root, "ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.0.32f1\n")
	put(t, root, "Assets/Other/NotAnInput.txt", "ignored\n")
	writeJSON(t, root, "GroundTruth/manifest.json", map[string]any{"schema_version": 1, "run_id": "r1", "files": []string{"Generated/Data/ConfigA.asset"}})
	files, err := HashInputs(root)
	if err != nil {
		t.Fatal(err)
	}
	writeJSON(t, root, "GroundTruth/inputs.json", Inputs{SchemaVersion: 1, RunID: "r1", Files: files})
	return root
}

func TestHashInputsCoversOnlyInputRoots(t *testing.T) {
	files, err := HashInputs(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	want := []string{"Assets/CtxSandbox/Runtime/Mover.cs", "Assets/Generated/Data/ConfigA.asset", "ProjectSettings/ProjectVersion.txt"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
}

func TestLoadAcceptsFreshAndRefusesStale(t *testing.T) {
	root := sandbox(t)
	gt, err := Load(root)
	if err != nil {
		t.Fatalf("fresh ground truth refused: %v", err)
	}
	if gt.Manifest.RunID != "r1" {
		t.Fatalf("manifest = %+v", gt.Manifest)
	}

	// Editing the extractor's code makes the ground truth stale too.
	put(t, root, "Assets/CtxSandbox/Runtime/Mover.cs", "class Mover { int x; }\n")
	put(t, root, "Assets/Generated/Data/New.asset", "%YAML 1.1\n")
	_, err = Load(root)
	if err == nil || !strings.Contains(err.Error(), "stale") ||
		!strings.Contains(err.Error(), "changed Assets/CtxSandbox/Runtime/Mover.cs") ||
		!strings.Contains(err.Error(), "added Assets/Generated/Data/New.asset") {
		t.Fatalf("stale ground truth: err = %v", err)
	}
}

func TestLoadRefusesMismatchedRun(t *testing.T) {
	root := sandbox(t)
	writeJSON(t, root, "GroundTruth/manifest.json", map[string]any{"schema_version": 1, "run_id": "r2"})
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mismatched run: err = %v", err)
	}
}

func TestLoadWithoutGroundTruth(t *testing.T) {
	if _, err := Load(t.TempDir()); !errors.Is(err, ErrNoGroundTruth) {
		t.Fatalf("err = %v, want ErrNoGroundTruth", err)
	}
}

func TestScanPrivate(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "_run/extract.json", strings.Join([]string{
		`{"message": "Assets/Generated/Data/ConfigA.asset imported"}`,
		`{"message": "C:\\Users\\kim\\proj\\Assets"}`,
		`{"message": "D:/work/proj"}`,
		`{"message": "open /Users/kim/proj failed"}`,
		`{"message": "mail someone@example.com"}`,
		`{"message": "machine KIM-DESKTOP"}`,
		`{"global_id": "GlobalObjectId_V1-2-abc-1-0"}`,
		`{"type": "SceneRoots", "path": "World/Level/Room"}`,
		`{"note": "run by root"}`,
	}, "\n"))
	put(t, dir, "_run/logs/Editor.log", `C:\Users\kim\AppData`)
	hits, err := ScanPrivate(dir, []string{"kim-desktop", "ab", "root"}, "_run/logs")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"_run/extract.json:2: windows_path",
		"_run/extract.json:3: windows_path",
		"_run/extract.json:4: home_path",
		"_run/extract.json:5: email",
		"_run/extract.json:6: account_or_host_name",
		"_run/extract.json:9: account_or_host_name",
	}
	if !reflect.DeepEqual(hits, want) {
		t.Fatalf("hits =\n%s\nwant\n%s", strings.Join(hits, "\n"), strings.Join(want, "\n"))
	}
}

func TestDiff(t *testing.T) {
	recorded := []FileHash{{Path: "a", SHA256: "1"}, {Path: "b", SHA256: "2"}}
	current := []FileHash{{Path: "b", SHA256: "3"}, {Path: "c", SHA256: "4"}}
	if got := Diff(recorded, current); !reflect.DeepEqual(got, []string{"added c", "changed b", "removed a"}) {
		t.Fatalf("Diff = %v", got)
	}
	if got := Diff(recorded, recorded); got != nil {
		t.Fatalf("same files: %v", got)
	}
}
