package app

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/deps"
	"github.com/Kubonsang/unity-ctx/internal/finding"
	"github.com/Kubonsang/unity-ctx/internal/parser"
	"github.com/Kubonsang/unity-ctx/internal/project"
)

// scriptClassID is MonoBehaviour: every C# component, and every
// ScriptableObject asset, is serialized under this class with an m_Script
// reference to its script.
const scriptClassID = 114

// scriptNames resolves the C# script behind each MonoBehaviour block, so that
// reads can name it and --type/--component can match it by script name. It
// needs the Unity project the file belongs to: --project when given, else the
// nearest ancestor of the file that holds Assets/ and ProjectSettings/.
// Outside a project it resolves nothing and reads behave as if it did not
// exist.
type scriptNames struct {
	root      string
	paths     map[string]string // GUID -> Unity asset path of the .cs or .dll that declares it
	ambiguous map[string]bool   // GUIDs declared by more than one .meta
	searched  map[string]bool   // GUIDs already looked up, found or not
	// coverage says whether a GUID that was not found is known to be absent
	// (MISSING) or only unseen (UNKNOWN); nil until a lookup misses.
	coverage *project.Coverage
}

func newScriptNames(file, projectDir string) (*scriptNames, error) {
	names := &scriptNames{paths: map[string]string{}, ambiguous: map[string]bool{}, searched: map[string]bool{}}
	if strings.TrimSpace(projectDir) != "" {
		info, err := os.Stat(projectDir)
		if err != nil || !info.IsDir() {
			return nil, serviceError{body: fmt.Sprintf("ERROR PROJECT_NOT_FOUND project=%s", projectDir)}
		}
		names.root = projectDir
		return names, nil
	}
	if root, ok := deps.FindProjectRoot(file); ok {
		names.root = root
	}
	return names, nil
}

// resolve looks up, in one walk of the project, the scripts of the given
// blocks that have not been looked up yet: .cs scripts and the DLLs that
// compiled scripts come from.
func (n *scriptNames) resolve(blocks ...parser.Block) error {
	if n == nil || n.root == "" {
		return nil
	}
	var pending []string
	for _, block := range blocks {
		ref, _ := scriptOf(block)
		if ref.missing() || ref.guid == "" || n.searched[ref.guid] {
			continue
		}
		n.searched[ref.guid] = true
		pending = append(pending, ref.guid)
	}
	if len(pending) == 0 {
		return nil
	}
	found, err := deps.ResolveGUIDs(n.root, deps.GUIDQuery{GUIDs: pending, Accept: func(name string) bool {
		return deps.IsScriptMeta(name) || strings.HasSuffix(name, ".dll.meta")
	}})
	if err != nil {
		return err
	}
	for guid, path := range found.Paths {
		n.paths[guid] = path
	}
	for guid := range found.Duplicates {
		n.ambiguous[guid] = true
	}
	if len(found.Paths) < len(pending) || len(found.Unreadable) > 0 {
		cov := project.ScanCoverage(n.root)
		if cov.Complete && len(found.Unreadable) > 0 {
			cov = project.Coverage{Reason: finding.CoveragePartial, NotScanned: found.Unreadable}
		}
		if n.coverage == nil || n.coverage.Complete {
			n.coverage = &cov
		}
	}
	return nil
}

// path is the script of a resolved block, "" when it has none or it was not
// found.
func (n *scriptNames) path(block parser.Block) string {
	ref, _ := scriptOf(block)
	guid := ref.source()
	if path := n.paths[guid]; strings.HasSuffix(path, ".cs") && !n.ambiguous[guid] {
		return path
	}
	return ""
}

// matches reports whether block answers to name: its Unity type, or, for a
// MonoBehaviour, its script name (PlayerController), file name
// (PlayerController.cs) or asset path (Assets/Scripts/PlayerController.cs).
func (n *scriptNames) matches(block parser.Block, name string) bool {
	if block.TypeName == name {
		return true
	}
	if n == nil {
		return false
	}
	script := n.path(block)
	if script == "" {
		return false
	}
	return name == script || name == deps.ScriptName(script) || name == deps.ScriptName(script)+".cs"
}

// describe names the script of a MonoBehaviour's m_Script: its .cs path,
// MISSING or UNKNOWN, with the keys that explain MISSING and UNKNOWN.
//
//	Assets/A.cs
//	MISSING                                   m_Script names nothing
//	MISSING script_guid=G                     no .meta declares G and the walk saw the whole project
//	UNKNOWN script_guid=G reason=package_not_unpacked|coverage_partial
//	UNKNOWN script_guid=G reason=compiled_assembly [dll=Assets/Plugins/X.dll]
//	UNKNOWN script_guid=G reason=ambiguous    two .meta files declare G
func (n *scriptNames) describe(ref scriptRef) (label, detail string) {
	unknown := func(reason finding.Reason) (string, string) {
		if ref.guid == "" {
			return "UNKNOWN", " reason=" + string(reason)
		}
		return "UNKNOWN", " script_guid=" + ref.guid + " reason=" + string(reason)
	}
	switch path := n.paths[ref.guid]; {
	case ref.missing():
		return "MISSING", ""
	case ref.guid == "":
		return unknown(finding.Unparseable)
	case n.ambiguous[ref.guid]:
		return unknown(finding.Ambiguous)
	case ref.fileID != deps.MonoScriptFileID:
		label, detail := unknown(finding.CompiledAssembly)
		if strings.HasSuffix(path, ".dll") {
			detail += " dll=" + path
		}
		return label, detail
	case strings.HasSuffix(path, ".cs"):
		return path, ""
	case path != "":
		// A .cs script reference whose GUID belongs to something else.
		return unknown(finding.Unparseable)
	case n.coverage != nil && n.coverage.Complete && n.searched[ref.guid]:
		return "MISSING", " script_guid=" + ref.guid
	case n.coverage != nil && n.searched[ref.guid]:
		return unknown(n.coverage.Reason)
	default:
		return unknown(finding.CoveragePartial)
	}
}

// annotation renders the script of a MonoBehaviour block for a single-block
// read (see describe). It is empty outside a project and for blocks without
// m_Script, such as stripped prefab components.
func (n *scriptNames) annotation(block parser.Block) string {
	if n == nil || n.root == "" {
		return ""
	}
	ref, ok := scriptOf(block)
	if !ok {
		return ""
	}
	label, detail := n.describe(ref)
	return " script=" + label + detail
}

// listAnnotation renders the distinct scripts among blocks for a list read:
// " scripts=<path>,..." sorted, with MISSING and UNKNOWN standing in for
// scripts that cannot be named. It is empty when no block is a script.
func (n *scriptNames) listAnnotation(blocks []parser.Block) string {
	if n == nil || n.root == "" {
		return ""
	}
	seen := map[string]bool{}
	var labels []string
	for _, block := range blocks {
		ref, ok := scriptOf(block)
		if !ok {
			continue
		}
		label, _ := n.describe(ref)
		if !seen[label] {
			seen[label] = true
			labels = append(labels, label)
		}
	}
	if len(labels) == 0 {
		return ""
	}
	sort.Strings(labels)
	return " scripts=" + strings.Join(labels, ",")
}

// builtinTypeNames are Unity built-in class names an agent commonly asks for.
// They only silence notFoundHint: a missing GameObject is not a script that
// --project would name. It is not a class table and resolves nothing.
var builtinTypeNames = map[string]bool{
	"GameObject": true, "Transform": true, "RectTransform": true, "MonoBehaviour": true,
	"PrefabInstance": true, "Camera": true, "Light": true, "MeshFilter": true,
	"MeshRenderer": true, "SkinnedMeshRenderer": true, "SpriteRenderer": true,
	"Rigidbody": true, "Rigidbody2D": true, "BoxCollider": true, "SphereCollider": true,
	"CapsuleCollider": true, "MeshCollider": true, "BoxCollider2D": true,
	"CircleCollider2D": true, "Animator": true, "AudioSource": true, "AudioListener": true,
	"Canvas": true, "CanvasRenderer": true, "CanvasGroup": true, "ParticleSystem": true,
	"Material": true, "Mesh": true, "Texture2D": true, "AnimationClip": true,
}

// notFoundHint explains, outside a project, why a script name found nothing:
// the file has scripts, but they can only be named inside a Unity project.
func (n *scriptNames) notFoundHint(blocks []parser.Block, name string) string {
	if n == nil || n.root != "" || builtinTypeNames[name] {
		return ""
	}
	hasScripts := false
	for _, block := range blocks {
		if block.TypeName == name {
			return ""
		}
		if _, ok := scriptOf(block); ok {
			hasScripts = true
		}
	}
	if !hasScripts {
		return ""
	}
	return ` hint="scripts match by name only inside a Unity project; pass --project DIR"`
}

// scriptRef is a MonoBehaviour's m_Script reference.
type scriptRef struct {
	fileID int64
	guid   string
}

// missing reports a reference that names no script at all.
func (r scriptRef) missing() bool { return r.fileID == 0 }

// source is the GUID to look up among .cs.meta files, "" for a script that
// does not come from a .cs file (one compiled into a DLL).
func (r scriptRef) source() string {
	if r.fileID != deps.MonoScriptFileID {
		return ""
	}
	return r.guid
}

// scriptOf reads a MonoBehaviour's m_Script reference; ok is false for blocks
// that carry none.
func scriptOf(block parser.Block) (scriptRef, bool) {
	if block.ClassID != scriptClassID {
		return scriptRef{}, false
	}
	ref, ok := block.Fields["m_Script"].(map[string]any)
	if !ok {
		return scriptRef{}, false
	}
	fileID, _ := parser.AsInt64(ref["fileID"])
	guid, _ := ref["guid"].(string)
	return scriptRef{fileID: fileID, guid: guid}, true
}

// scriptBlocks are the blocks whose scripts a name lookup has to resolve.
func scriptBlocks(blocks []parser.Block) []parser.Block {
	var out []parser.Block
	for _, block := range blocks {
		if _, ok := scriptOf(block); ok {
			out = append(out, block)
		}
	}
	return out
}
