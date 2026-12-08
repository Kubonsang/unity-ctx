package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// brokenCase is one damaged copy and what unity-ctx must answer for it.
type brokenCase struct {
	File   string `json:"file"`
	FileID int64  `json:"file_id"`
	Defect string `json:"defect"`
	// Expect is the script= annotation for each project coverage:
	// "complete" when every package is unpacked, "partial" otherwise
	// (the reason follows the coverage, see internal/project).
	Expect map[string]string `json:"expect"`
}

// derive writes damaged copies of generated files to Broken/, outside Assets/
// so that Unity never imports them, with Broken/manifest.json stating the
// answer unity-ctx owes for each. Each copy changes one thing.
func derive(sandbox string, stdout io.Writer) error {
	moverGUID, err := metaGUID(filepath.Join(sandbox, moverScript+".meta"))
	if err != nil {
		return err
	}
	basic, err := loadUnityFile(sandbox, basicPath)
	if err != nil {
		return err
	}
	mover, err := basic.scriptBlock(moverGUID)
	if err != nil {
		return err
	}
	original, err := os.ReadFile(filepath.Join(sandbox, filepath.FromSlash(basicPath)))
	if err != nil {
		return err
	}
	scriptRef := []byte("m_Script: {fileID: 11500000, guid: " + moverGUID + ", type: 3}")
	if n := bytes.Count(original, scriptRef); n != 1 {
		return fmt.Errorf("%s: Mover's m_Script occurs %d times, want 1", basicPath, n)
	}

	// A GUID no file declares: derived, not copied from anywhere.
	gone := fixedGUID("ctx-sandbox/broken/missing-script")
	id := strconv.FormatInt(mover.FileID, 10)
	cases := []struct {
		name, defect string
		replace      []byte
		expect       map[string]string
	}{
		{
			name:    "missing_script.prefab",
			defect:  "m_Script names a GUID no .meta declares",
			replace: []byte("m_Script: {fileID: 11500000, guid: " + gone + ", type: 3}"),
			expect: map[string]string{
				"complete": "script=MISSING script_guid=" + gone,
				"partial":  "script=UNKNOWN script_guid=" + gone + " reason=<coverage>",
			},
		},
		{
			name:    "empty_script.prefab",
			defect:  "m_Script is {fileID: 0}",
			replace: []byte("m_Script: {fileID: 0}"),
			expect: map[string]string{
				"complete": "script=MISSING",
				"partial":  "script=MISSING",
			},
		},
	}

	dir := filepath.Join(sandbox, brokenDir)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var manifest []brokenCase
	for _, c := range cases {
		data := bytes.Replace(original, scriptRef, c.replace, 1)
		if err := os.WriteFile(filepath.Join(dir, c.name), data, 0o644); err != nil {
			return err
		}
		manifest = append(manifest, brokenCase{File: brokenDir + "/" + c.name, FileID: mover.FileID, Defect: c.defect, Expect: c.expect})
		_, _ = fmt.Fprintf(stdout, "DERIVED file=%s/%s file_id=%s defect=%q\n", brokenDir, c.name, id, c.defect)
	}
	return writeJSON(filepath.Join(dir, "manifest.json"), manifest)
}

func writeJSON(file string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}
