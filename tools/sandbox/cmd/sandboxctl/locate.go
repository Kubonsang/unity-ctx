package main

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/parser"
)

// Unity class ids the sandbox targets are found by.
const (
	classGameObject     = 1
	classTransform      = 4
	classMonoBehaviour  = 114
	classPrefabInstance = 1001
)

// Sandbox paths, relative to the sandbox root.
const (
	moverScript  = "Assets/CtxSandbox/Runtime/Mover.cs"
	generated    = "Assets/Generated"
	configAPath  = generated + "/Data/ConfigA.asset"
	basicPath    = generated + "/Prefabs/Basic.prefab"
	nestedPath   = generated + "/Prefabs/Nested.prefab"
	mainPath     = generated + "/Scenes/Main.unity"
	roundTripDir = "Assets/_RoundTrip"
	brokenDir    = "Broken"
	runDir       = "GroundTruth/_run"
)

// metaGUID reads the guid line of a .meta file.
func metaGUID(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if guid, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "guid:"); ok {
			return strings.TrimSpace(guid), nil
		}
	}
	return "", fmt.Errorf("%s: no guid", file)
}

// fixedGUID derives a stable GUID for a file the sandbox creates itself, so
// that re-running gives the same bytes and no GUID is copied from another file.
func fixedGUID(seed string) string {
	sum := md5.Sum([]byte(seed))
	return hex.EncodeToString(sum[:])
}

// unityFile is a parsed Unity file with lookups by fileID and by name.
type unityFile struct {
	path   string
	blocks []parser.Block
	byID   map[int64]parser.Block
}

func loadUnityFile(sandbox, rel string) (*unityFile, error) {
	blocks, err := parser.ParseFile(filepath.Join(sandbox, filepath.FromSlash(rel)))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	f := &unityFile{path: rel, blocks: blocks, byID: make(map[int64]parser.Block, len(blocks))}
	for _, b := range blocks {
		f.byID[b.FileID] = b
	}
	return f, nil
}

// pptr reads a {fileID, guid} reference field.
func pptr(fields map[string]any, key string) (int64, string) {
	ref, ok := fields[key].(map[string]any)
	if !ok {
		return 0, ""
	}
	id, _ := parser.AsInt64(ref["fileID"])
	guid, _ := ref["guid"].(string)
	return id, guid
}

// gameObjects are the non-stripped GameObjects with a name.
func (f *unityFile) gameObjects(name string) []parser.Block {
	var out []parser.Block
	for _, b := range f.blocks {
		if b.ClassID == classGameObject && !b.IsStripped && b.Fields["m_Name"] == name {
			out = append(out, b)
		}
	}
	return out
}

// gameObject is the one GameObject with a name.
func (f *unityFile) gameObject(name string) (parser.Block, error) {
	matches := f.gameObjects(name)
	if len(matches) != 1 {
		return parser.Block{}, fmt.Errorf("%s: %d GameObjects named %q, want 1", f.path, len(matches), name)
	}
	return matches[0], nil
}

// component is the one block of a class on a GameObject (with the given
// script, for a MonoBehaviour).
func (f *unityFile) component(goID int64, classID int, scriptGUID string) (parser.Block, error) {
	var matches []parser.Block
	for _, b := range f.blocks {
		if b.ClassID != classID || b.IsStripped {
			continue
		}
		if owner, _ := pptr(b.Fields, "m_GameObject"); owner != goID {
			continue
		}
		if scriptGUID != "" {
			if _, guid := pptr(b.Fields, "m_Script"); guid != scriptGUID {
				continue
			}
		}
		matches = append(matches, b)
	}
	if len(matches) != 1 {
		return parser.Block{}, fmt.Errorf("%s: %d blocks of class %d on GameObject %d, want 1", f.path, len(matches), classID, goID)
	}
	return matches[0], nil
}

// transformOf is the Transform of the one GameObject with a name.
func (f *unityFile) transformOf(name string) (parser.Block, error) {
	goBlock, err := f.gameObject(name)
	if err != nil {
		return parser.Block{}, err
	}
	return f.component(goBlock.FileID, classTransform, "")
}

// scriptBlock is the one MonoBehaviour with a script.
func (f *unityFile) scriptBlock(scriptGUID string) (parser.Block, error) {
	var matches []parser.Block
	for _, b := range f.blocks {
		if b.ClassID != classMonoBehaviour || b.IsStripped {
			continue
		}
		if _, guid := pptr(b.Fields, "m_Script"); guid == scriptGUID {
			matches = append(matches, b)
		}
	}
	if len(matches) != 1 {
		return parser.Block{}, fmt.Errorf("%s: %d MonoBehaviours with script %s, want 1", f.path, len(matches), scriptGUID)
	}
	return matches[0], nil
}

// prefabInstances are the PrefabInstance blocks of a source prefab GUID.
func (f *unityFile) prefabInstances(sourceGUID string) []parser.Block {
	var out []parser.Block
	for _, b := range f.blocks {
		if b.ClassID != classPrefabInstance {
			continue
		}
		if _, guid := pptr(b.Fields, "m_SourcePrefab"); guid == sourceGUID {
			out = append(out, b)
		}
	}
	return out
}

// overridesName reports whether a PrefabInstance renames its root to name.
func overridesName(instance parser.Block, name string) bool {
	modification, _ := instance.Fields["m_Modification"].(map[string]any)
	list, _ := modification["m_Modifications"].([]any)
	for _, item := range list {
		m, _ := item.(map[string]any)
		if m["propertyPath"] == "m_Name" && fmt.Sprint(m["value"]) == name {
			return true
		}
	}
	return false
}

// firstStripped is the first stripped block of a class, 0 when there is none.
func (f *unityFile) firstStripped(classID int) int64 {
	for _, b := range f.blocks {
		if b.IsStripped && b.ClassID == classID {
			return b.FileID
		}
	}
	return 0
}
