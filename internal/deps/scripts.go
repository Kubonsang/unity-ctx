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
	result, err := ResolveGUIDs(projectRoot, GUIDQuery{GUIDs: guids, Accept: IsScriptMeta})
	if err != nil {
		return nil, err
	}
	return result.Paths, nil
}

// IsScriptMeta accepts the .meta of a C# script.
func IsScriptMeta(name string) bool { return strings.HasSuffix(name, ".cs.meta") }

// GUIDQuery asks ResolveGUIDs for the assets that declare some GUIDs.
type GUIDQuery struct {
	GUIDs []string
	// Accept picks the .meta files to read by file name; nil reads every
	// .meta file.
	Accept func(metaName string) bool
	// Exhaustive walks every folder even after each GUID is found, so that
	// a GUID declared twice is always caught. Without it the walk stops at
	// the last GUID it needs and duplicates are only caught by chance.
	Exhaustive bool
}

// GUIDResult is what one walk found.
type GUIDResult struct {
	// Paths maps each found GUID to the first asset that declares it, in
	// walk order (Assets/, Packages/, Library/PackageCache/), as Unity names
	// the asset.
	Paths map[string]string
	// Duplicates maps a GUID declared by more than one accepted .meta to
	// every such asset, in walk order.
	Duplicates map[string][]string
	// Exhausted is true when every folder was walked to its end. Only then
	// is a GUID missing from Duplicates known to be declared once, and a
	// GUID missing from Paths known to be absent from the walked folders.
	// (Whether the walked folders are the whole project is
	// project.ScanCoverage's question.)
	Exhausted bool
	// Unreadable are project-relative paths the walk could not read; a GUID
	// could hide there.
	Unreadable []string
}

// ResolveGUIDs finds the assets whose .meta files declare the wanted GUIDs.
// It walks Assets/, Packages/ and Library/PackageCache/ in that order,
// skipping the folders Unity ignores (hidden, or ending in "~").
func ResolveGUIDs(projectRoot string, query GUIDQuery) (GUIDResult, error) {
	result := GUIDResult{Paths: map[string]string{}, Duplicates: map[string][]string{}}
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return result, err
	}
	wanted := make(map[string]bool, len(query.GUIDs))
	for _, guid := range query.GUIDs {
		if guid != "" {
			wanted[guid] = true
		}
	}
	accept := query.Accept
	if accept == nil {
		accept = func(name string) bool { return strings.HasSuffix(name, ".meta") }
	}
	assetPath := func(file string) (string, bool) {
		rel, err := filepath.Rel(root, strings.TrimSuffix(file, ".meta"))
		if err != nil {
			return "", false
		}
		return unityAssetPath(filepath.ToSlash(rel)), true
	}
	if len(wanted) == 0 {
		result.Exhausted = true
		return result, nil
	}
	stopped := false
	for _, folder := range scriptFolders {
		base := filepath.Join(root, folder)
		if !isDir(base) {
			continue
		}
		err := filepath.WalkDir(base, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				if rel, ok := assetPath(file); ok {
					result.Unreadable = append(result.Unreadable, rel)
				}
				if d != nil && d.IsDir() && file != base {
					return fs.SkipDir
				}
				return nil //nolint:nilerr // recorded in Unreadable
			}
			if d.IsDir() {
				if file != base && unityIgnoresFolder(d.Name()) {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".meta") || !accept(d.Name()) {
				return nil
			}
			guid, err := readMetaGUID(file)
			if err != nil {
				if rel, ok := assetPath(file); ok {
					result.Unreadable = append(result.Unreadable, rel)
				}
				return nil //nolint:nilerr // recorded in Unreadable
			}
			if !wanted[guid] {
				return nil
			}
			rel, ok := assetPath(file)
			if !ok {
				return nil
			}
			if first, dup := result.Paths[guid]; dup {
				if len(result.Duplicates[guid]) == 0 {
					result.Duplicates[guid] = []string{first}
				}
				result.Duplicates[guid] = append(result.Duplicates[guid], rel)
			} else {
				result.Paths[guid] = rel
			}
			if !query.Exhaustive && len(result.Paths) == len(wanted) {
				stopped = true
				return fs.SkipAll
			}
			return nil
		})
		if err != nil {
			return result, err
		}
		if stopped {
			break
		}
	}
	result.Exhausted = !stopped
	return result, nil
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
