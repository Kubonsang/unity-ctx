package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/project"
	"github.com/Kubonsang/unity-ctx/internal/sandboxgt"
)

// stepReport is the part of GroundTruth/_run/<step>.json verify reads.
type stepReport struct {
	Step   string `json:"step"`
	RunID  string `json:"run_id"`
	Status string `json:"status"`
	Items  []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Detail string `json:"detail"`
	} `json:"items"`
	Errors []struct {
		Name    string `json:"name"`
		Message string `json:"message"`
	} `json:"errors"`
}

// verify checks a finished run and seals it:
//   - generate and extract reports exist, carry this run id, and succeeded
//     (Unity's exit code alone is never trusted);
//   - no two .meta files under Assets/ or Packages/ declare one GUID (a full
//     walk, so uniqueness is checked, not assumed);
//   - nothing under GroundTruth/ or Broken/ holds an absolute path, an
//     e-mail address, or this machine's account or host name;
//
// then writes GroundTruth/environment.json and GroundTruth/inputs.json (the
// hashes go-test checks the ground truth against). Round-trip and refusal
// failures are findings, printed but not fatal: they are what the run is for.
func verify(sandbox, runID string, stdout io.Writer) error {
	var problems []string
	for _, step := range []string{"generate", "extract"} {
		var r stepReport
		if err := readJSONFile(filepath.Join(sandbox, runDir, step+".json"), &r); err != nil {
			problems = append(problems, fmt.Sprintf("%s report: %v", step, err))
			continue
		}
		if r.RunID != runID {
			problems = append(problems, fmt.Sprintf("%s report is from run %q, not this run %q: the Unity step did not run", step, r.RunID, runID))
			continue
		}
		for _, item := range r.Items {
			if item.Status == "SKIPPED" || item.Status == "FAILED" {
				_, _ = fmt.Fprintf(stdout, "%s step=%s item=%s detail=%q\n", item.Status, step, item.Name, item.Detail)
			}
		}
		if r.Status != "OK" {
			for _, e := range r.Errors {
				problems = append(problems, fmt.Sprintf("%s: %s: %s", step, e.Name, e.Message))
			}
		}
	}

	duplicates, err := duplicateGUIDs(sandbox)
	if err != nil {
		return err
	}
	for guid, files := range duplicates {
		problems = append(problems, fmt.Sprintf("GUID %s is declared by %s", guid, strings.Join(files, ", ")))
	}

	findings := roundTripFindings(sandbox, runID, stdout)

	// Seal: what the inputs looked like when this run's ground truth was made.
	env, err := environment(sandbox, runID)
	if err != nil {
		// Unity writes both after a run; without them the run did not finish.
		problems = append(problems, "environment: "+err.Error())
	}
	if err := writeJSON(filepath.Join(sandbox, sandboxgt.Dir, "environment.json"), env); err != nil {
		return err
	}
	files, err := sandboxgt.HashInputs(sandbox)
	if err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(sandbox, sandboxgt.Dir, "inputs.json"), sandboxgt.Inputs{SchemaVersion: 1, RunID: runID, Files: files}); err != nil {
		return err
	}

	private, err := privacyProblems(sandbox)
	if err != nil {
		return err
	}
	problems = append(problems, private...)

	sort.Strings(problems)
	for _, p := range problems {
		_, _ = fmt.Fprintf(stdout, "PROBLEM %s\n", p)
	}
	_, _ = fmt.Fprintf(stdout, "VERIFY run_id=%s inputs=%d problems=%d findings=%d\n", runID, len(files), len(problems), findings)
	if len(problems) > 0 {
		return fmt.Errorf("%d problem(s); see PROBLEM lines", len(problems))
	}
	return nil
}

// privacyProblems scans what a run commits (GroundTruth/ and Broken/) for
// absolute paths, e-mail addresses and this machine's account or host name.
func privacyProblems(sandbox string) ([]string, error) {
	var words []string
	for _, key := range []string{"USERNAME", "USER", "COMPUTERNAME"} {
		if v := os.Getenv(key); v != "" {
			words = append(words, v)
		}
	}
	if host, err := os.Hostname(); err == nil {
		words = append(words, host)
	}
	var problems []string
	for _, dir := range []string{sandboxgt.Dir, brokenDir} {
		full := filepath.Join(sandbox, dir)
		if _, err := os.Stat(full); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		// Raw Editor logs stay out of git (ctx-sandbox/.gitignore); only the
		// sanitized excerpts next to them are committed and scanned.
		hits, err := sandboxgt.ScanPrivate(full, words, "_run/logs")
		if err != nil {
			return nil, err
		}
		for _, hit := range hits {
			problems = append(problems, "private data in "+dir+"/"+hit+" (remove it before committing)")
		}
	}
	return problems, nil
}

// privacy is the privacy part of verify on its own, for run.ps1 to check
// the sanitized excerpts of a failed run before they may be committed.
func privacy(sandbox string, stdout io.Writer) error {
	problems, err := privacyProblems(sandbox)
	if err != nil {
		return err
	}
	for _, p := range problems {
		_, _ = fmt.Fprintf(stdout, "PROBLEM %s\n", p)
	}
	_, _ = fmt.Fprintf(stdout, "PRIVACY problems=%d\n", len(problems))
	if len(problems) > 0 {
		return fmt.Errorf("%d problem(s); see PROBLEM lines", len(problems))
	}
	return nil
}

// duplicateGUIDs walks every .meta under Assets/ and Packages/ (the folders
// Unity imports) to the end.
func duplicateGUIDs(sandbox string) (map[string][]string, error) {
	seen := map[string][]string{}
	for _, root := range []string{"Assets", "Packages"} {
		base := filepath.Join(sandbox, root)
		if _, err := os.Stat(base); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(base, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() {
				if file != base && (strings.HasPrefix(name, ".") || strings.HasSuffix(name, "~")) {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".meta") {
				return nil
			}
			guid, err := metaGUID(file)
			if err != nil {
				return nil //nolint:nilerr // a .meta without a guid declares nothing
			}
			rel, _ := filepath.Rel(sandbox, file)
			seen[guid] = append(seen[guid], filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	out := map[string][]string{}
	for guid, files := range seen {
		if len(files) > 1 {
			out[guid] = files
		}
	}
	return out, nil
}

// roundTripFindings prints the refusals that did not hold and the values
// Unity did not read back, and returns how many there were.
func roundTripFindings(sandbox, runID string, stdout io.Writer) int {
	findings := 0
	var writes struct {
		RunID    string          `json:"run_id"`
		Writes   []writeResult   `json:"writes"`
		Refusals []refusalResult `json:"refusals"`
	}
	if err := readJSONFile(filepath.Join(sandbox, runDir, "roundtrip-writes.json"), &writes); err != nil || writes.RunID != runID {
		_, _ = fmt.Fprintln(stdout, "FINDING roundtrip writes missing for this run")
		return 1
	}
	for _, w := range writes.Writes {
		if !w.OK {
			findings++
			_, _ = fmt.Fprintf(stdout, "FINDING write_failed id=%s output=%q\n", w.ID, w.Output)
		}
	}
	for _, r := range writes.Refusals {
		switch {
		case !r.OK:
			findings++
			_, _ = fmt.Fprintf(stdout, "FINDING refusal_failed id=%s exit=%d unchanged=%t backup_created=%t restored=%t output=%q\n", r.ID, r.Exit, r.Unchanged, r.BackupCreated, r.Restored, r.Output)
		case !r.CodeMatches:
			_, _ = fmt.Fprintf(stdout, "NOTE refusal_code id=%s code=%s want=%s\n", r.ID, r.Code, r.WantCode)
		}
	}

	var unity struct {
		Summary struct {
			Cases  int `json:"cases"`
			Passed int `json:"passed"`
			Failed int `json:"failed"`
		} `json:"summary"`
		Files []struct {
			File           string   `json:"file"`
			ImportMessages []string `json:"import_messages"`
			Reserialize    struct {
				Changed      bool `json:"changed"`
				ChangedLines int  `json:"changed_lines"`
			} `json:"reserialize"`
		} `json:"files"`
		Cases []struct {
			ID       string `json:"id"`
			Expected string `json:"expected"`
			Actual   string `json:"actual"`
			OK       bool   `json:"ok"`
		} `json:"cases"`
	}
	if err := readJSONFile(filepath.Join(sandbox, sandboxgt.Dir, "roundtrip.json"), &unity); err != nil {
		_, _ = fmt.Fprintf(stdout, "FINDING roundtrip.json missing: %v\n", err)
		return findings + 1
	}
	for _, c := range unity.Cases {
		if !c.OK {
			findings++
			_, _ = fmt.Fprintf(stdout, "FINDING unity_readback id=%s expected=%q actual=%q\n", c.ID, c.Expected, c.Actual)
		}
	}
	for _, f := range unity.Files {
		if len(f.ImportMessages) > 0 {
			findings++
			_, _ = fmt.Fprintf(stdout, "FINDING import_messages file=%s count=%d first=%q\n", f.File, len(f.ImportMessages), f.ImportMessages[0])
		}
		if f.Reserialize.Changed {
			_, _ = fmt.Fprintf(stdout, "NOTE reserialize_changed file=%s lines=%d (review GroundTruth/roundtrip.json)\n", f.File, f.Reserialize.ChangedLines)
		}
	}
	_, _ = fmt.Fprintf(stdout, "ROUNDTRIP cases=%d passed=%d failed=%d writes=%d refusals=%d\n", unity.Summary.Cases, unity.Summary.Passed, unity.Summary.Failed, len(writes.Writes), len(writes.Refusals))
	return findings
}

// environment records the editor and packages of the run, and what
// Library/PackageCache held: evidence for project.ScanCoverage's rules.
func environment(sandbox, runID string) (map[string]any, error) {
	version, versionErr := project.EditorVersion(sandbox)
	packages, packagesErr := project.Packages(sandbox)
	var cache []string
	entries, _ := os.ReadDir(filepath.Join(sandbox, "Library", "PackageCache"))
	for _, e := range entries {
		if e.IsDir() {
			cache = append(cache, e.Name())
		}
	}
	sort.Strings(cache)
	cov := project.ScanCoverage(sandbox)
	return map[string]any{
		"run_id":         runID,
		"editor_version": version,
		"packages":       packages,
		"package_cache":  cache,
		"coverage": map[string]any{
			"complete":     cov.Complete,
			"reason":       cov.Reason,
			"not_unpacked": cov.NotUnpacked,
			"not_scanned":  cov.NotScanned,
		},
	}, errors.Join(versionErr, packagesErr)
}

func readJSONFile(file string, v any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
