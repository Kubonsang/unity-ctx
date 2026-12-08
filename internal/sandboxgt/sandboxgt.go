// Package sandboxgt reads the ground truth that tools/sandbox/run.ps1 records
// from the ctx-sandbox Unity project, and checks that it still describes the
// files in the checkout. Tests compare unity-ctx's answers with it; a stale
// ground truth is never used.
package sandboxgt

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Dir is the ground-truth folder inside the sandbox.
const Dir = "GroundTruth"

// InputRoots are the sandbox paths the ground truth depends on: the
// generator's and extractor's own code with its .meta files, the generated
// assets, the damaged copies, and the project's packages and settings.
var InputRoots = []string{
	"Assets/CtxSandbox",
	"Assets/Generated",
	"Broken",
	"Packages/manifest.json",
	"Packages/packages-lock.json",
	"ProjectSettings",
}

// FileHash fingerprints one input file.
type FileHash struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Inputs is GroundTruth/inputs.json, written by `sandboxctl verify` once the
// last Unity step of a run has exited.
type Inputs struct {
	SchemaVersion int        `json:"schema_version"`
	RunID         string     `json:"run_id"`
	Files         []FileHash `json:"files"`
}

// HashInputs hashes every file under InputRoots, sorted by slash path. A root
// that does not exist contributes nothing.
func HashInputs(sandbox string) ([]FileHash, error) {
	var out []FileHash
	for _, root := range InputRoots {
		base := filepath.Join(sandbox, filepath.FromSlash(root))
		info, err := os.Stat(base)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			hash, err := hashFile(base, root)
			if err != nil {
				return nil, err
			}
			out = append(out, hash)
			continue
		}
		err = filepath.WalkDir(base, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(sandbox, file)
			if err != nil {
				return err
			}
			hash, err := hashFile(file, filepath.ToSlash(rel))
			if err != nil {
				return err
			}
			out = append(out, hash)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func hashFile(file, rel string) (FileHash, error) {
	f, err := os.Open(file)
	if err != nil {
		return FileHash{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return FileHash{}, err
	}
	return FileHash{Path: rel, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

// Diff lists how the files on disk differ from recorded hashes, one
// "changed|added|removed <path>" line each, sorted. Empty means fresh.
func Diff(recorded, current []FileHash) []string {
	before := make(map[string]FileHash, len(recorded))
	for _, f := range recorded {
		before[f.Path] = f
	}
	var out []string
	seen := make(map[string]bool, len(current))
	for _, f := range current {
		seen[f.Path] = true
		old, ok := before[f.Path]
		switch {
		case !ok:
			out = append(out, "added "+f.Path)
		case old.SHA256 != f.SHA256 || old.Size != f.Size:
			out = append(out, "changed "+f.Path)
		}
	}
	for _, f := range recorded {
		if !seen[f.Path] {
			out = append(out, "removed "+f.Path)
		}
	}
	sort.Strings(out)
	return out
}

// Manifest is GroundTruth/manifest.json, written by the Unity extractor.
type Manifest struct {
	SchemaVersion    int      `json:"schema_version"`
	ExtractorVersion int      `json:"extractor_version"`
	RunID            string   `json:"run_id"`
	UnityVersion     string   `json:"unity_version"`
	Files            []string `json:"files"`
	NestedFileID     *struct {
		Checked int `json:"checked"`
		Matched int `json:"matched"`
	} `json:"nested_fileid"`
	RoundTrip *struct {
		Files  int `json:"files"`
		Cases  int `json:"cases"`
		Passed int `json:"passed"`
		Failed int `json:"failed"`
	} `json:"roundtrip"`
}

// SchemaVersion is the manifest schema this package reads.
const SchemaVersion = 1

// GroundTruth is a loaded, fresh ground truth.
type GroundTruth struct {
	Sandbox  string
	Manifest Manifest
}

// ErrNoGroundTruth means the sandbox has no GroundTruth folder at all: the
// run script has not been run yet. Every other problem is an error.
var ErrNoGroundTruth = errors.New("ctx-sandbox has no GroundTruth yet: run tools/sandbox/run.ps1")

// Load reads the manifest and refuses a ground truth that does not match the
// checkout: a different run id in inputs.json and manifest.json, an unknown
// schema, or any input file changed since the run.
func Load(sandbox string) (*GroundTruth, error) {
	dir := filepath.Join(sandbox, Dir)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoGroundTruth
	}
	var manifest Manifest
	if err := readJSON(filepath.Join(dir, "manifest.json"), &manifest); err != nil {
		return nil, err
	}
	if manifest.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("GroundTruth/manifest.json: schema_version %d, want %d", manifest.SchemaVersion, SchemaVersion)
	}
	var inputs Inputs
	if err := readJSON(filepath.Join(dir, "inputs.json"), &inputs); err != nil {
		return nil, err
	}
	if inputs.RunID == "" || inputs.RunID != manifest.RunID {
		return nil, fmt.Errorf("GroundTruth: inputs.json run %q does not match manifest.json run %q; run tools/sandbox/run.ps1 again", inputs.RunID, manifest.RunID)
	}
	current, err := HashInputs(sandbox)
	if err != nil {
		return nil, err
	}
	if diff := Diff(inputs.Files, current); len(diff) > 0 {
		const shown = 10
		more := ""
		if len(diff) > shown {
			more = fmt.Sprintf(" (+%d more)", len(diff)-shown)
			diff = diff[:shown]
		}
		return nil, fmt.Errorf("GroundTruth is stale, run tools/sandbox/run.ps1 again: %s%s", strings.Join(diff, ", "), more)
	}
	return &GroundTruth{Sandbox: sandbox, Manifest: manifest}, nil
}

func readJSON(file string, v any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

// ObjectID names an object the way the extractor records it: an asset
// object by asset path and local file id, a scene object by its fileID in
// the scene (or, with PrefabInstance set, its fileID in the source prefab
// and the instance's fileID in the scene).
type ObjectID struct {
	GlobalID       string `json:"global_id"`
	Asset          string `json:"asset"`
	FileID         int64  `json:"file_id"`
	PrefabInstance int64  `json:"prefab_instance"`
}

// Property is one serialized property as Unity reads it.
type Property struct {
	Path        string          `json:"path"`
	Type        string          `json:"type"`
	Value       json.RawMessage `json:"value"`
	Ref         *ObjectID       `json:"ref"`
	Missing     bool            `json:"missing"`
	ManagedType string          `json:"managed_type"`
}

// Object is one object Unity loads from a file.
type Object struct {
	ID           ObjectID  `json:"id"`
	Type         string    `json:"type"`
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	Parent       *ObjectID `json:"parent"`
	SiblingIndex int       `json:"sibling_index"`
	ActiveSelf   *bool     `json:"active_self"`
	Tag          string    `json:"tag"`
	Layer        int       `json:"layer"`
	GameObject   *ObjectID `json:"game_object"`
	Enabled      *bool     `json:"enabled"`
	Script       string    `json:"script"`
	Prefab       struct {
		PartOfInstance bool      `json:"part_of_instance"`
		Added          bool      `json:"added"`
		Source         *ObjectID `json:"source"`
		Instance       *ObjectID `json:"instance"`
		SourceAsset    string    `json:"source_asset"`
	} `json:"prefab"`
	Properties []Property `json:"properties"`
}

// Modification is one prefab-instance override as Unity reports it.
type Modification struct {
	Target   *ObjectID `json:"target"`
	Property string    `json:"property"`
	Value    string    `json:"value"`
	Object   *ObjectID `json:"object"`
}

// Instance is one outermost prefab instance in a file.
type Instance struct {
	Root              ObjectID       `json:"root"`
	Instance          *ObjectID      `json:"instance"`
	SourceAsset       string         `json:"source_asset"`
	Modifications     []Modification `json:"modifications"`
	AddedComponents   []ObjectID     `json:"added_components"`
	AddedGameObjects  []ObjectID     `json:"added_game_objects"`
	RemovedComponents []ObjectID     `json:"removed_components"`
}

// Asset is GroundTruth/assets/<path>.json.
type Asset struct {
	Path            string     `json:"path"`
	GUID            string     `json:"guid"`
	Objects         []Object   `json:"objects"`
	PrefabInstances []Instance `json:"prefab_instances"`
}

// Asset loads the ground truth of one generated file, named by its path under
// Assets/ (as manifest.json lists it, e.g. "Generated/Prefabs/Basic.prefab").
func (g *GroundTruth) Asset(rel string) (*Asset, error) {
	var asset Asset
	file := filepath.Join(g.Sandbox, Dir, "assets", filepath.FromSlash(rel)+".json")
	if err := readJSON(file, &asset); err != nil {
		return nil, err
	}
	return &asset, nil
}

// AssetPath is the sandbox-relative path of a manifest file entry.
func AssetPath(rel string) string { return path.Join("Assets", rel) }

// privatePatterns match what must never be committed from a user's machine:
// absolute paths and e-mail addresses.
var privatePatterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"windows_path", regexp.MustCompile(`(?i)\b[a-z]:[\\/]`)},
	{"unc_path", regexp.MustCompile(`\\\\[A-Za-z0-9._-]+\\`)},
	{"home_path", regexp.MustCompile(`(?:^|[\s"'=(])/(?:Users|home|root)/`)},
	{"email", regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)},
}

// ScanPrivate reports "file:line: kind" (the first kind found) for every line
// of every file under dir that holds an absolute path, an e-mail address, or
// one of the given words (the user's account name, the machine name) standing
// as a word of its own: "root" matches "/root" but not "SceneRoots". Folders
// in skip (slash paths relative to dir) are not read: they are not committed.
func ScanPrivate(dir string, words []string, skip ...string) ([]string, error) {
	var wordRes []*regexp.Regexp
	for _, w := range words {
		if len(w) >= 3 {
			wordRes = append(wordRes, regexp.MustCompile(`(?i)(?:^|[^a-z0-9])`+regexp.QuoteMeta(w)+`(?:[^a-z0-9]|$)`))
		}
	}
	var hits []string
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, file)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if slices.Contains(skip, rel) {
				return fs.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		for n, line := range strings.Split(string(data), "\n") {
			if kind := privateKind(line, wordRes); kind != "" {
				hits = append(hits, fmt.Sprintf("%s:%d: %s", rel, n+1, kind))
			}
		}
		return nil
	})
	return hits, err
}

// privateKind is the first kind of private data a line holds, "" for none.
func privateKind(line string, words []*regexp.Regexp) string {
	for _, p := range privatePatterns {
		if p.re.MatchString(line) {
			return p.name
		}
	}
	for _, w := range words {
		if w.MatchString(line) {
			return "account_or_host_name"
		}
	}
	return ""
}

// RepoSandbox finds ctx-sandbox from a directory inside the repository by
// walking up to the folder that holds go.mod.
func RepoSandbox(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, "ctx-sandbox"), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("go.mod not found above " + start)
		}
		dir = parent
	}
}
