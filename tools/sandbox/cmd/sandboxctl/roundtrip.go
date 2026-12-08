package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/cli"
)

// expectation is one value Unity must read back from a file unity-ctx wrote.
// It is the C# RoundTrip.Case: kind int|float|bool|string compares property
// with value; parent compares the Transform's parent fileID (0 = root);
// absent wants no object with file_id.
type expectation struct {
	ID             string `json:"id"`
	File           string `json:"file"`
	FileID         int64  `json:"file_id"`
	PrefabInstance int64  `json:"prefab_instance"`
	Property       string `json:"property"`
	Kind           string `json:"kind"`
	Value          string `json:"value"`
}

// writeCase is one supported unity-ctx write. With patch set, `scene patch`
// runs first and its JSON becomes the --patch of args.
type writeCase struct {
	id     string
	patch  []string
	args   []string
	expect []expectation
}

// refusalCase is one write unity-ctx must refuse without touching the file.
type refusalCase struct {
	id       string
	file     string
	patch    []string
	args     []string
	wantCode string
}

type writeResult struct {
	ID      string `json:"id"`
	Command string `json:"command"`
	Exit    int    `json:"exit"`
	Output  string `json:"output"`
	OK      bool   `json:"ok"`
}

type refusalResult struct {
	ID            string `json:"id"`
	Command       string `json:"command"`
	Exit          int    `json:"exit"`
	Output        string `json:"output"`
	Code          string `json:"code"`
	WantCode      string `json:"want_code"`
	CodeMatches   bool   `json:"code_matches"`
	Unchanged     bool   `json:"unchanged"`
	BackupCreated bool   `json:"backup_created"`
	// Restored: the refusal did not hold and the original bytes were put
	// back, so later cases start from the same file.
	Restored bool `json:"restored"`
	OK       bool `json:"ok"`
}

// roundTrip copies generated files into Assets/_RoundTrip, checks that
// unsupported writes are refused with the file untouched, applies the
// supported writes with unity-ctx, and leaves what Unity must read back in
// GroundTruth/_run/roundtrip-expect.json for the extractor. Results go to
// GroundTruth/_run/roundtrip-writes.json.
func roundTrip(sandbox, runID string, stdout io.Writer) error {
	abs, err := filepath.Abs(sandbox)
	if err != nil {
		return err
	}
	// unity-ctx runs with the sandbox as working directory, so every path it
	// prints is sandbox-relative: the results are committed.
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := os.Chdir(abs); err != nil {
		return err
	}
	defer func() { _ = os.Chdir(cwd) }()

	if err := os.RemoveAll(roundTripDir); err != nil {
		return err
	}
	_ = os.Remove(roundTripDir + ".meta")
	copies := map[string]string{
		configAPath: roundTripDir + "/ConfigA.asset",
		basicPath:   roundTripDir + "/Basic.prefab",
		mainPath:    roundTripDir + "/Main.unity",
	}
	for from, to := range copies {
		if err := copyFile(from, to); err != nil {
			return err
		}
		// A fresh GUID, never the original's: two .meta files with one GUID
		// would make Unity reassign one.
		meta := "fileFormatVersion: 2\nguid: " + fixedGUID("ctx-sandbox/roundtrip/"+to) + "\n"
		if err := os.WriteFile(to+".meta", []byte(meta), 0o644); err != nil {
			return err
		}
	}

	t, err := locateTargets()
	if err != nil {
		return err
	}
	patchDir := runDir + "/patches"
	if err := os.MkdirAll(patchDir, 0o755); err != nil {
		return err
	}

	var refusals []refusalResult
	for _, c := range refusalCases(t) {
		r := runRefusal(c, patchDir)
		refusals = append(refusals, r)
		_, _ = fmt.Fprintf(stdout, "REFUSAL id=%s ok=%t code=%s unchanged=%t\n", r.ID, r.OK, r.Code, r.Unchanged)
	}

	var writes []writeResult
	var expect []expectation
	for _, c := range writeCases(t) {
		r := runWrite(c, patchDir)
		writes = append(writes, r)
		if r.OK {
			expect = append(expect, c.expect...)
		}
		_, _ = fmt.Fprintf(stdout, "WRITE id=%s ok=%t %s\n", r.ID, r.OK, r.Output)
	}

	// Backups hold the original bytes; Unity ignores "~" files, but leave
	// nothing behind that is not a round-trip copy.
	backups, _ := filepath.Glob(roundTripDir + "/*.bak~")
	for _, b := range backups {
		_ = os.Remove(b)
	}

	if err := writeJSON(runDir+"/roundtrip-expect.json", map[string]any{"run_id": runID, "cases": expect}); err != nil {
		return err
	}
	return writeJSON(runDir+"/roundtrip-writes.json", map[string]any{
		"run_id":   runID,
		"writes":   writes,
		"refusals": refusals,
		"not_covered": []string{
			"scene apply place_prefab: needs a spatial manifest patch; outside M0",
		},
	})
}

// targets are the fileIDs the cases address, found by name and script in
// the copies (so a regenerated sandbox needs no edits here).
type targets struct {
	configA         int64
	basicMover      int64 // in the Basic.prefab copy (== in Basic.prefab)
	walkerMover     int64
	lamp            int64
	lampTransform   int64
	spawnA          int64 // Transform at x=0
	spawnBObject    int64 // GameObject of the Spawn at x=5
	spawnBTransform int64
	hidden          int64 // Transform
	room            int64 // Transform
	world           int64 // GameObject
	worldTransform  int64
	plainBasic      int64 // PrefabInstance of Basic without overrides
	nested          int64 // PrefabInstance of Nested
	nestedStripped  int64 // a stripped GameObject in Nested.prefab, 0 if none
}

func locateTargets() (targets, error) {
	var t targets
	moverGUID, err := metaGUID(moverScript + ".meta")
	if err != nil {
		return t, err
	}
	basicGUID, err := metaGUID(basicPath + ".meta")
	if err != nil {
		return t, err
	}
	nestedGUID, err := metaGUID(nestedPath + ".meta")
	if err != nil {
		return t, err
	}

	config, err := loadUnityFile(".", roundTripDir+"/ConfigA.asset")
	if err != nil {
		return t, err
	}
	for _, b := range config.blocks {
		if b.ClassID == classMonoBehaviour {
			t.configA = b.FileID
		}
	}
	basic, err := loadUnityFile(".", roundTripDir+"/Basic.prefab")
	if err != nil {
		return t, err
	}
	block, err := basic.scriptBlock(moverGUID)
	if err != nil {
		return t, err
	}
	t.basicMover = block.FileID

	scene, err := loadUnityFile(".", roundTripDir+"/Main.unity")
	if err != nil {
		return t, err
	}
	steps := []func() error{
		func() error {
			walker, err := scene.gameObject("Walker")
			if err != nil {
				return err
			}
			b, err := scene.component(walker.FileID, classMonoBehaviour, moverGUID)
			t.walkerMover = b.FileID
			return err
		},
		func() error {
			lamp, err := scene.gameObject("Lamp")
			if err != nil {
				return err
			}
			t.lamp = lamp.FileID
			b, err := scene.component(lamp.FileID, classTransform, "")
			t.lampTransform = b.FileID
			return err
		},
		func() error {
			spawns := scene.gameObjects("Spawn")
			if len(spawns) != 2 {
				return fmt.Errorf("%s: %d GameObjects named Spawn, want 2", scene.path, len(spawns))
			}
			for _, s := range spawns {
				tr, err := scene.component(s.FileID, classTransform, "")
				if err != nil {
					return err
				}
				position, _ := tr.Fields["m_LocalPosition"].(map[string]any)
				if fmt.Sprint(position["x"]) == "5" {
					t.spawnBObject, t.spawnBTransform = s.FileID, tr.FileID
				} else {
					t.spawnA = tr.FileID
				}
			}
			if t.spawnA == 0 || t.spawnBObject == 0 {
				return fmt.Errorf("%s: cannot tell the two Spawn objects apart by position", scene.path)
			}
			return nil
		},
		func() error {
			b, err := scene.transformOf("Hidden")
			t.hidden = b.FileID
			return err
		},
		func() error {
			b, err := scene.transformOf("Room")
			t.room = b.FileID
			return err
		},
		func() error {
			world, err := scene.gameObject("World")
			if err != nil {
				return err
			}
			t.world = world.FileID
			b, err := scene.component(world.FileID, classTransform, "")
			t.worldTransform = b.FileID
			return err
		},
		func() error {
			for _, pi := range scene.prefabInstances(basicGUID) {
				if !overridesName(pi, "Basic Overridden") {
					t.plainBasic = pi.FileID
				}
			}
			if t.plainBasic == 0 {
				return fmt.Errorf("%s: no Basic instance without overrides", scene.path)
			}
			if nested := scene.prefabInstances(nestedGUID); len(nested) == 1 {
				t.nested = nested[0].FileID
			}
			return nil
		},
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return t, err
		}
	}
	if nested, err := loadUnityFile(".", nestedPath); err == nil {
		t.nestedStripped = nested.firstStripped(classGameObject)
	}
	return t, nil
}

func id(v int64) string { return strconv.FormatInt(v, 10) }

func writeCases(t targets) []writeCase {
	cfg := roundTripDir + "/ConfigA.asset"
	basic := roundTripDir + "/Basic.prefab"
	scene := roundTripDir + "/Main.unity"
	value := func(caseID, file string, fileID int64, property, kind, v string) expectation {
		return expectation{ID: caseID, File: file, FileID: fileID, Property: property, Kind: kind, Value: v}
	}
	return []writeCase{
		{id: "asset_int", args: []string{"asset", "set", cfg, "--field", "level", "--value", "42", "--write"},
			expect: []expectation{value("asset_int", cfg, t.configA, "level", "int", "42")}},
		{id: "asset_float", args: []string{"asset", "set", cfg, "--field", "gravity", "--value=-1.25", "--write"},
			expect: []expectation{value("asset_float", cfg, t.configA, "gravity", "float", "-1.25")}},
		{id: "asset_string", args: []string{"asset", "set", cfg, "--field", "title", "--value", "Renamed Config", "--write"},
			expect: []expectation{value("asset_string", cfg, t.configA, "title", "string", "Renamed Config")}},
		{id: "asset_multiline_string", args: []string{"asset", "set", cfg, "--field", "description", "--value", "now one line", "--write"},
			expect: []expectation{value("asset_multiline_string", cfg, t.configA, "description", "string", "now one line")}},
		{id: "asset_list_item", args: []string{"asset", "set", cfg, "--field", "names.1", "--value", "BETA", "--write"},
			expect: []expectation{value("asset_list_item", cfg, t.configA, "names.Array.data[1]", "string", "BETA")}},
		{id: "prefab_int", args: []string{"prefab", "set", basic, "--project", ".", "--id", id(t.basicMover), "--field", "hp", "--value", "150", "--write", "--ack-impact"},
			expect: []expectation{value("prefab_int", basic, t.basicMover, "hp", "int", "150")}},
		{id: "prefab_as_float", args: []string{"prefab", "set", basic, "--project", ".", "--id", id(t.basicMover), "--field", "offset.y", "--value", "2.5", "--as", "float", "--write", "--ack-impact"},
			expect: []expectation{value("prefab_as_float", basic, t.basicMover, "offset.y", "float", "2.5")}},
		{id: "prefab_as_bool", args: []string{"prefab", "set", basic, "--project", ".", "--id", id(t.basicMover), "--field", "canJump", "--value", "false", "--as", "bool", "--write", "--ack-impact"},
			expect: []expectation{value("prefab_as_bool", basic, t.basicMover, "canJump", "bool", "false")}},
		{id: "scene_float", args: []string{"scene", "set", scene, "--id", id(t.walkerMover), "--field", "speed", "--value", "4.75", "--write"},
			expect: []expectation{value("scene_float", scene, t.walkerMover, "speed", "float", "4.75")}},
		{id: "scene_gameobject_bool", args: []string{"scene", "set", scene, "--id", id(t.lamp), "--field", "m_IsActive", "--value", "false", "--as", "bool", "--write"},
			expect: []expectation{value("scene_gameobject_bool", scene, t.lamp, "m_IsActive", "bool", "false")}},
		{id: "scene_transform_member", args: []string{"scene", "set", scene, "--id", id(t.lampTransform), "--field", "m_LocalPosition.x", "--value", "6.5", "--write"},
			expect: []expectation{value("scene_transform_member", scene, t.lampTransform, "m_LocalPosition.x", "float", "6.5")}},
		{id: "scene_prefab_override", args: []string{"scene", "set", scene, "--id", id(t.plainBasic), "--target", id(t.basicMover), "--field", "speed", "--value", "8.5", "--project", ".", "--write"},
			expect: []expectation{{ID: "scene_prefab_override", File: scene, FileID: t.basicMover, PrefabInstance: t.plainBasic, Property: "speed", Kind: "float", Value: "8.5"}}},
		{id: "scene_reposition", args: []string{"scene", "reposition", scene, "--id", id(t.spawnA), "--position", "1,2,3", "--write"},
			expect: []expectation{
				value("scene_reposition_x", scene, t.spawnA, "m_LocalPosition.x", "float", "1"),
				value("scene_reposition_y", scene, t.spawnA, "m_LocalPosition.y", "float", "2"),
				value("scene_reposition_z", scene, t.spawnA, "m_LocalPosition.z", "float", "3"),
			}},
		{id: "scene_reparent",
			patch:  []string{"scene", "patch", scene, "--op", "reparent", "--id", id(t.hidden), "--new-parent", id(t.room), "--json"},
			args:   []string{"scene", "apply", scene, "--write", "--ack-impact", "--project", "."},
			expect: []expectation{{ID: "scene_reparent", File: scene, FileID: t.hidden, Kind: "parent", Value: id(t.room)}}},
		{id: "scene_delete",
			patch: []string{"scene", "patch", scene, "--op", "delete", "--id", id(t.spawnBObject), "--json"},
			args:  []string{"scene", "apply", scene, "--write", "--ack-impact", "--project", "."},
			expect: []expectation{
				{ID: "scene_delete_gameobject", File: scene, FileID: t.spawnBObject, Kind: "absent"},
				{ID: "scene_delete_transform", File: scene, FileID: t.spawnBTransform, Kind: "absent"},
			}},
	}
}

func refusalCases(t targets) []refusalCase {
	cfg := roundTripDir + "/ConfigA.asset"
	basic := roundTripDir + "/Basic.prefab"
	scene := roundTripDir + "/Main.unity"
	cases := []refusalCase{
		{id: "asset_reference_member", file: cfg, wantCode: "REFERENCE_FIELD_NOT_SETTABLE",
			args: []string{"asset", "set", cfg, "--field", "next.fileID", "--value", "0", "--write"}},
		{id: "asset_list_value", file: cfg, wantCode: "FIELD_NOT_SCALAR",
			args: []string{"asset", "set", cfg, "--field", "names", "--value", "x", "--write"}},
		{id: "asset_type_mismatch", file: cfg, wantCode: "TYPE_MISMATCH",
			args: []string{"asset", "set", cfg, "--field", "level", "--value", "abc", "--write"}},
		{id: "prefab_string_list_value", file: basic, wantCode: "FIELD_NOT_SCALAR",
			args: []string{"prefab", "set", basic, "--project", ".", "--id", id(t.basicMover), "--field", "labels", "--value", "x", "--write", "--ack-impact"}},
		// A List<int>: if Unity writes it as one hex string rather than a YAML
		// sequence, unity-ctx sees a scalar and this refusal fails. The run
		// is what tells which form Unity uses.
		{id: "prefab_int_list_value", file: basic, wantCode: "FIELD_NOT_SCALAR",
			args: []string{"prefab", "set", basic, "--project", ".", "--id", id(t.basicMover), "--field", "waypoints", "--value", "1", "--write", "--ack-impact"}},
		{id: "scene_reference_member", file: scene, wantCode: "REFERENCE_FIELD_NOT_SETTABLE",
			args: []string{"scene", "set", scene, "--id", id(t.walkerMover), "--field", "target.fileID", "--value", "0", "--write"}},
		{id: "scene_prefab_instance_block", file: scene, wantCode: "UNSUPPORTED_TARGET_CLASS",
			args: []string{"scene", "set", scene, "--id", id(t.plainBasic), "--field", "m_Name", "--value", "X", "--write"}},
		{id: "scene_reparent_cycle", file: scene, wantCode: "WOULD_CREATE_CYCLE",
			patch: []string{"scene", "patch", scene, "--op", "reparent", "--id", id(t.worldTransform), "--new-parent", id(t.room), "--json"},
			args:  []string{"scene", "apply", scene, "--write", "--ack-impact", "--project", "."}},
		{id: "scene_delete_with_children", file: scene, wantCode: "WOULD_ORPHAN_CHILDREN",
			patch: []string{"scene", "patch", scene, "--op", "delete", "--id", id(t.world), "--json"},
			args:  []string{"scene", "apply", scene, "--write", "--ack-impact", "--project", "."}},
	}
	if t.nested != 0 && t.nestedStripped != 0 {
		cases = append(cases, refusalCase{id: "scene_nested_prefab_object", file: scene, wantCode: "UNSUPPORTED_OVERRIDE_TARGET",
			args: []string{"scene", "set", scene, "--id", id(t.nested), "--target", id(t.nestedStripped), "--field", "m_IsActive", "--value", "0", "--project", ".", "--write"}})
	}
	return cases
}

// invoke runs unity-ctx in-process and returns its exit code and the first
// line it printed (stdout, else stderr).
func invoke(args []string) (int, string, []byte) {
	var out, errOut bytes.Buffer
	code := cli.Run(args, &out, &errOut)
	line := firstLine(out.String())
	if line == "" {
		line = firstLine(errOut.String())
	}
	return code, line, out.Bytes()
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

// withPatch runs `scene patch` and appends --patch FILE to args.
func withPatch(caseID string, patch, args []string, patchDir string) ([]string, int, string) {
	if len(patch) == 0 {
		return args, 0, ""
	}
	code, line, out := invoke(patch)
	if code != 0 {
		return nil, code, line
	}
	file := patchDir + "/" + caseID + ".patch.json"
	if err := os.WriteFile(file, out, 0o644); err != nil {
		return nil, 1, err.Error()
	}
	return append(append([]string{}, args...), "--patch", file), 0, ""
}

func command(args []string) string { return "unity-ctx " + strings.Join(args, " ") }

func runWrite(c writeCase, patchDir string) writeResult {
	args, code, line := withPatch(c.id, c.patch, c.args, patchDir)
	if args == nil {
		return writeResult{ID: c.id, Command: command(c.patch), Exit: code, Output: line}
	}
	code, line, _ = invoke(args)
	return writeResult{ID: c.id, Command: command(args), Exit: code, Output: line, OK: code == 0 && strings.HasPrefix(line, "WRITE")}
}

func runRefusal(c refusalCase, patchDir string) refusalResult {
	original, _ := os.ReadFile(c.file)
	before := fileHash(c.file)
	backup := c.file + ".bak~"
	_, statErr := os.Stat(backup)
	hadBackup := statErr == nil

	args, code, line := withPatch(c.id, c.patch, c.args, patchDir)
	cmd := command(c.patch)
	if args != nil {
		cmd = command(args)
		code, line, _ = invoke(args)
	}
	_, statErr = os.Stat(backup)
	r := refusalResult{
		ID:            c.id,
		Command:       cmd,
		Exit:          code,
		Output:        line,
		Code:          refusalCode(line),
		WantCode:      c.wantCode,
		Unchanged:     before != "" && before == fileHash(c.file),
		BackupCreated: !hadBackup && statErr == nil,
	}
	r.CodeMatches = r.Code == r.WantCode
	r.OK = code != 0 && r.Unchanged && !r.BackupCreated
	if r.BackupCreated {
		_ = os.Remove(backup)
	}
	if !r.Unchanged && original != nil {
		r.Restored = os.WriteFile(c.file, original, 0o644) == nil
	}
	return r
}

// refusalCode is the code of an ERROR or BLOCKED line: "ERROR CODE ...",
// or the value of code= or reason=.
func refusalCode(line string) string {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	if fields[0] == "ERROR" && len(fields) > 1 && !strings.Contains(fields[1], "=") {
		return fields[1]
	}
	for _, key := range []string{"code=", "reason="} {
		for _, f := range fields[1:] {
			if v, ok := strings.CutPrefix(f, key); ok {
				return v
			}
		}
	}
	return ""
}

func fileHash(file string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum)
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o644)
}
