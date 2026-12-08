package deps

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// MonoScriptFileID is the fileID with which a component's m_Script refers to
// a script imported from a .cs file (its MonoScript sub-asset).
const MonoScriptFileID = 11500000

// FindProjectRoot returns the nearest directory at or above start that holds
// both an Assets and a ProjectSettings folder, the layout of a Unity project.
func FindProjectRoot(start string) (string, bool) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	for {
		if isDir(filepath.Join(dir, "Assets")) && isDir(filepath.Join(dir, "ProjectSettings")) {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// scriptFolders hold the C# scripts a Unity file can reference, in lookup
// order: the project's own assets, embedded and local packages, then the
// registry packages Unity has unpacked into its cache.
var scriptFolders = []string{"Assets", "Packages", filepath.Join("Library", "PackageCache")}

// ResolveScripts maps each wanted GUID to the path of the .cs file whose .meta
// declares it, as Unity names that path: project-relative, with a cached
// package shown under Packages/<name>/ rather than Library/PackageCache. Only
// *.cs.meta files are read, folders Unity ignores (hidden, or ending in "~")
// are skipped, and the walk stops once every wanted GUID is found. A GUID that
// is not found is absent from the result.
func ResolveScripts(projectRoot string, guids []string) (map[string]string, error) {
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	wanted := make(map[string]bool, len(guids))
	for _, guid := range guids {
		if guid != "" {
			wanted[guid] = true
		}
	}
	found := make(map[string]string, len(wanted))
	for _, folder := range scriptFolders {
		if len(found) == len(wanted) {
			break
		}
		base := filepath.Join(root, folder)
		if !isDir(base) {
			continue
		}
		err := filepath.WalkDir(base, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() && file != base {
					return fs.SkipDir
				}
				return nil //nolint:nilerr // an unreadable entry just doesn't contribute
			}
			if d.IsDir() {
				if file != base && unityIgnoresFolder(d.Name()) {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".cs.meta") {
				return nil
			}
			guid, err := readMetaGUID(file)
			if err != nil || !wanted[guid] {
				return nil //nolint:nilerr // a malformed .meta just doesn't contribute
			}
			if _, dup := found[guid]; !dup {
				rel, relErr := filepath.Rel(root, strings.TrimSuffix(file, ".meta"))
				if relErr != nil {
					return nil //nolint:nilerr // outside the project root; cannot name it
				}
				found[guid] = unityAssetPath(filepath.ToSlash(rel))
			}
			if len(found) == len(wanted) {
				return fs.SkipAll
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return found, nil
}

// ScriptName is the class name Unity expects a script file to declare: its
// file name without the .cs extension.
func ScriptName(scriptPath string) string {
	return strings.TrimSuffix(path.Base(scriptPath), ".cs")
}

// unityAssetPath turns a cached package path such as
// Library/PackageCache/com.unity.ugui@1.0.0/Runtime/X.cs into the path Unity
// shows for it, Packages/com.unity.ugui/Runtime/X.cs.
func unityAssetPath(rel string) string {
	const cache = "Library/PackageCache/"
	if !strings.HasPrefix(rel, cache) {
		return rel
	}
	pkg, rest, ok := strings.Cut(strings.TrimPrefix(rel, cache), "/")
	if !ok {
		return rel
	}
	if at := strings.IndexByte(pkg, '@'); at > 0 {
		pkg = pkg[:at]
	}
	return "Packages/" + pkg + "/" + rest
}

// unityIgnoresFolder reports whether Unity skips a folder on import: hidden
// folders and those whose name ends in "~" (Samples~, Documentation~).
func unityIgnoresFolder(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasSuffix(name, "~")
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}
