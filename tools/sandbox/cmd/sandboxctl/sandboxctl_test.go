package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Kubonsang/unity-ctx/internal/cli"
)

// The fixture testdata/ctx-sandbox-mini is a hand-built miniature of ctx-sandbox
// after a generator run: the object names, scripts and structure the
// generator makes, written by hand (not by Unity). It lets derive, roundtrip
// and verify run end to end without Unity, so a wrong flag or a target that
// is not found shows here and not on the user's machine.

// copySandbox copies the fixture to a temporary directory.
func copySandbox(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	src := filepath.Join("..", "..", "..", "..", "testdata", "ctx-sandbox-mini")
	err := filepath.WalkDir(src, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, file)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		return copyFile(file, filepath.Join(dst, rel))
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func runCtl(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String() + errOut.String()
}

func readJSON(t *testing.T, file string, v any) {
	t.Helper()
	if err := readJSONFile(file, v); err != nil {
		t.Fatal(err)
	}
}

func hashes(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		out[file] = fileHash(file)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

type writesFile struct {
	RunID    string          `json:"run_id"`
	Writes   []writeResult   `json:"writes"`
	Refusals []refusalResult `json:"refusals"`
}

func TestDeriveAndRoundTrip(t *testing.T) {
	sb := copySandbox(t)
	generated := hashes(t, filepath.Join(sb, "Assets", "Generated"))

	if code, out := runCtl(t, "derive", "-sandbox", sb); code != 0 {
		t.Fatalf("derive exit %d:\n%s", code, out)
	}
	var broken []brokenCase
	readJSON(t, filepath.Join(sb, "Broken", "manifest.json"), &broken)
	if len(broken) != 2 {
		t.Fatalf("broken cases = %d, want 2", len(broken))
	}
	gone := fixedGUID("ctx-sandbox/broken/missing-script")
	data, err := os.ReadFile(filepath.Join(sb, "Broken", "missing_script.prefab"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("guid: "+gone)) {
		t.Fatalf("missing_script.prefab does not name %s", gone)
	}

	if code, out := runCtl(t, "roundtrip", "-sandbox", sb); code != 1 || !strings.Contains(out, "-run-id is required") {
		t.Fatalf("roundtrip without run id: exit %d\n%s", code, out)
	}
	code, out := runCtl(t, "roundtrip", "-sandbox", sb, "-run-id", "r1")
	if code != 0 {
		t.Fatalf("roundtrip exit %d:\n%s", code, out)
	}

	var writes writesFile
	readJSON(t, filepath.Join(sb, "GroundTruth", "_run", "roundtrip-writes.json"), &writes)
	if writes.RunID != "r1" {
		t.Fatalf("run_id = %q", writes.RunID)
	}
	if len(writes.Writes) != 15 {
		t.Fatalf("writes = %d, want 15", len(writes.Writes))
	}
	for _, w := range writes.Writes {
		if !w.OK {
			t.Errorf("write %s failed: exit=%d %s", w.ID, w.Exit, w.Output)
		}
	}
	var refused []string
	for _, r := range writes.Refusals {
		refused = append(refused, r.ID)
		if !r.OK || !r.CodeMatches || r.Restored {
			t.Errorf("refusal %s: ok=%t code=%s want=%s restored=%t output=%s", r.ID, r.OK, r.Code, r.WantCode, r.Restored, r.Output)
		}
	}
	// The fixture's Nested.prefab has a stripped GameObject, so the
	// nested-object refusal runs too.
	wantRefused := []string{
		"asset_reference_member", "asset_list_value", "asset_type_mismatch",
		"prefab_string_list_value", "prefab_int_list_value",
		"scene_reference_member", "scene_prefab_instance_block",
		"scene_reparent_cycle", "scene_delete_with_children", "scene_nested_prefab_object",
	}
	if !slices.Equal(refused, wantRefused) {
		t.Fatalf("refusals = %v\nwant %v", refused, wantRefused)
	}

	var expect struct {
		RunID string        `json:"run_id"`
		Cases []expectation `json:"cases"`
	}
	readJSON(t, filepath.Join(sb, "GroundTruth", "_run", "roundtrip-expect.json"), &expect)
	if expect.RunID != "r1" || len(expect.Cases) != 18 {
		t.Fatalf("expect run_id=%q cases=%d, want r1 and 18", expect.RunID, len(expect.Cases))
	}
	byID := map[string]expectation{}
	for _, c := range expect.Cases {
		byID[c.ID] = c
	}
	// fileIDs as the fixture has them: found by name, not hard-coded in
	// sandboxctl.
	for id, want := range map[string]expectation{
		"scene_reparent":          {File: "Assets/_RoundTrip/Main.unity", FileID: 141, Kind: "parent", Value: "113"},
		"scene_prefab_override":   {File: "Assets/_RoundTrip/Main.unity", FileID: 1002, PrefabInstance: 910, Property: "speed", Kind: "float", Value: "8.5"},
		"scene_delete_gameobject": {File: "Assets/_RoundTrip/Main.unity", FileID: 130, Kind: "absent"},
		"scene_reposition_y":      {File: "Assets/_RoundTrip/Main.unity", FileID: 121, Property: "m_LocalPosition.y", Kind: "float", Value: "2"},
		"asset_list_item":         {File: "Assets/_RoundTrip/ConfigA.asset", FileID: 11400000, Property: "names.Array.data[1]", Kind: "string", Value: "BETA"},
	} {
		want.ID = id
		if got := byID[id]; got != want {
			t.Errorf("%s = %+v\nwant %+v", id, got, want)
		}
	}

	// The writes landed: read them back with unity-ctx.
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"asset", "get", filepath.Join(sb, "Assets/_RoundTrip/ConfigA.asset"), "--field", "level"}, "value=42"},
		{[]string{"asset", "get", filepath.Join(sb, "Assets/_RoundTrip/ConfigA.asset"), "--field", "names.1"}, "value=BETA"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cli.Run(c.args, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), c.want) {
			t.Errorf("%v: exit %d\n%s%s", c.args, code, stdout.String(), stderr.String())
		}
	}

	if left, _ := filepath.Glob(filepath.Join(sb, "Assets", "_RoundTrip", "*.bak~")); len(left) > 0 {
		t.Errorf("backups left behind: %v", left)
	}
	for file, sum := range hashes(t, filepath.Join(sb, "Assets", "Generated")) {
		if generated[file] != sum {
			t.Errorf("roundtrip changed a generated file: %s", file)
		}
	}
	if dups, err := duplicateGUIDs(sb); err != nil || len(dups) > 0 {
		t.Fatalf("duplicate GUIDs after roundtrip: %v %v", dups, err)
	}
}

// A refusal that does not hold is reported, and the file is put back so
// that the next case starts from the same bytes.
func TestFailedRefusalRestoresFile(t *testing.T) {
	sb := copySandbox(t)
	cwd, _ := os.Getwd()
	if err := os.Chdir(sb); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(cwd) }()

	file := configAPath
	before := fileHash(file)
	r := runRefusal(refusalCase{
		id: "not_a_refusal", file: file, wantCode: "FIELD_NOT_SCALAR",
		args: []string{"asset", "set", file, "--field", "level", "--value", "9", "--write"},
	}, t.TempDir())
	if r.OK || r.Unchanged || !r.BackupCreated || !r.Restored || r.Exit != 0 {
		t.Fatalf("result = %+v", r)
	}
	if fileHash(file) != before {
		t.Fatal("file not restored")
	}
	if _, err := os.Stat(file + ".bak~"); err == nil {
		t.Fatal("backup left behind")
	}
}

// putRunReports writes what the two Unity steps would leave for run id.
func putRunReports(t *testing.T, sb, runID string, readBack bool) {
	t.Helper()
	for _, step := range []string{"generate", "extract"} {
		if err := writeJSON(filepath.Join(sb, runDir, step+".json"), map[string]any{"step": step, "run_id": runID, "status": "OK"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeJSON(filepath.Join(sb, "GroundTruth", "roundtrip.json"), map[string]any{
		"summary": map[string]int{"cases": 1, "passed": 1},
		"files":   []map[string]any{{"file": "Assets/_RoundTrip/ConfigA.asset", "import_messages": []string{}}},
		"cases":   []map[string]any{{"id": "asset_int", "expected": "42", "actual": "42", "ok": readBack}},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestVerifySealsACleanRun(t *testing.T) {
	clearAccountEnv(t)
	sb := copySandbox(t)
	if code, out := runCtl(t, "derive", "-sandbox", sb); code != 0 {
		t.Fatal(out)
	}
	if code, out := runCtl(t, "roundtrip", "-sandbox", sb, "-run-id", "r1"); code != 0 {
		t.Fatal(out)
	}
	putRunReports(t, sb, "r1", true)
	// A raw log with a local path is not committed, so it is not a problem.
	if err := os.MkdirAll(filepath.Join(sb, runDir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sb, runDir, "logs", "generate.log"), []byte(`C:\Users\kim\ctx-sandbox`), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out := runCtl(t, "verify", "-sandbox", sb, "-run-id", "r1")
	if code != 0 || !strings.Contains(out, "problems=0 findings=0") {
		t.Fatalf("verify exit %d:\n%s", code, out)
	}
	var inputs struct {
		RunID string `json:"run_id"`
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	readJSON(t, filepath.Join(sb, "GroundTruth", "inputs.json"), &inputs)
	var paths []string
	for _, f := range inputs.Files {
		paths = append(paths, f.Path)
	}
	for _, want := range []string{"Assets/Generated/Scenes/Main.unity", "Assets/CtxSandbox/Runtime/Mover.cs.meta", "Broken/manifest.json", "ProjectSettings/ProjectVersion.txt"} {
		if !slices.Contains(paths, want) {
			t.Errorf("inputs.json lacks %s", want)
		}
	}
	if inputs.RunID != "r1" {
		t.Errorf("inputs run_id = %q", inputs.RunID)
	}
	var env struct {
		EditorVersion string `json:"editor_version"`
	}
	readJSON(t, filepath.Join(sb, "GroundTruth", "environment.json"), &env)
	if env.EditorVersion != "6000.0.32f1" {
		t.Errorf("editor_version = %q", env.EditorVersion)
	}
}

func TestVerifyReportsProblems(t *testing.T) {
	clearAccountEnv(t)
	sb := copySandbox(t)
	if code, out := runCtl(t, "roundtrip", "-sandbox", sb, "-run-id", "r2"); code != 0 {
		t.Fatal(out)
	}
	putRunReports(t, sb, "r1", false) // reports from an earlier run
	if err := os.Remove(filepath.Join(sb, runDir, "extract.json")); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(filepath.Join(sb, configAPath+".meta"), filepath.Join(sb, "Assets", "Generated", "Data", "Copy.asset.meta")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(sb, "Packages", "packages-lock.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sb, "GroundTruth", "note.json"), []byte(`{"path": "C:\\Users\\kim\\ctx-sandbox"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out := runCtl(t, "verify", "-sandbox", sb, "-run-id", "r2")
	if code != 1 {
		t.Fatalf("verify exit %d, want 1:\n%s", code, out)
	}
	for _, want := range []string{
		`PROBLEM generate report is from run "r1", not this run "r2"`,
		"PROBLEM extract report: open",
		"is declared by Assets/Generated/Data/ConfigA.asset.meta, Assets/Generated/Data/Copy.asset.meta",
		"PROBLEM private data in GroundTruth/note.json:1: windows_path",
		"PROBLEM environment: open",
		"FINDING unity_readback id=asset_int",
		"problems=5 findings=1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// clearAccountEnv keeps the runner's account and machine names out of the
// privacy scan (only the hostname stays, which the fixture never holds).
func clearAccountEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"USER", "USERNAME", "COMPUTERNAME"} {
		t.Setenv(key, "")
	}
}

func TestPrivacy(t *testing.T) {
	clearAccountEnv(t)
	sb := copySandbox(t)
	if code, out := runCtl(t, "privacy", "-sandbox", sb); code != 0 || !strings.Contains(out, "PRIVACY problems=0") {
		t.Fatalf("clean sandbox: exit %d\n%s", code, out)
	}
	t.Setenv("USERNAME", "kimdev")
	excerpt := filepath.Join(sb, runDir, "generate-log.txt")
	if err := os.MkdirAll(filepath.Dir(excerpt), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(excerpt, []byte("ok line\nLicense for kimdev expired\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runCtl(t, "privacy", "-sandbox", sb)
	if code != 1 || !strings.Contains(out, "PROBLEM private data in GroundTruth/_run/generate-log.txt:2: account_or_host_name") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}
