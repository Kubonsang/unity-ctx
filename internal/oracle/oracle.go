// Package oracle checks what unity-ctx reads from the ctx-sandbox files
// against what Unity itself reads from them: the ground truth that
// tools/sandbox/run.ps1 records (see internal/sandboxgt).
//
// Every check ends in one of four outcomes:
//
//	correct      unity-ctx's answer equals Unity's
//	wrong        unity-ctx gave an answer and it differs from Unity's
//	unresolved   core data unity-ctx did not answer (an UNKNOWN, a field it
//	             could not find)
//	unsupported  data unity-ctx does not model yet, with the reason
//
// Core data is what a file stores in its own blocks: the objects that are
// not stripped, their scalar fields, their object references and their
// script. Core data must be answered and answered right; unsupported data is
// counted apart, so that it neither hides a core result nor lets a run of
// nothing but UNKNOWNs pass.
package oracle

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/app"
	"github.com/Kubonsang/unity-ctx/internal/core"
	"github.com/Kubonsang/unity-ctx/internal/document"
	"github.com/Kubonsang/unity-ctx/internal/parser"
	"github.com/Kubonsang/unity-ctx/internal/project"
	"github.com/Kubonsang/unity-ctx/internal/sandboxgt"
)

// Outcome is how one check ended.
type Outcome string

const (
	Correct     Outcome = "correct"
	Wrong       Outcome = "wrong"
	Unresolved  Outcome = "unresolved"
	Unsupported Outcome = "unsupported"
)

// Check kinds.
const (
	KindObject    = "object"    // the block exists and has Unity's type
	KindValue     = "value"     // a scalar field
	KindReference = "reference" // an object reference field
	KindScript    = "script"    // the script= annotation of a MonoBehaviour
	KindBroken    = "broken"    // a damaged copy's script= annotation
)

// Unsupported reasons.
const (
	ReasonPrefabInstanceObject = "prefab_instance_object" // the object lives in a prefab instance: no block of its own
	ReasonManagedReference     = "managed_reference"      // [SerializeReference] data, stored apart under references:
	ReasonPairArray            = "pair_array"             // a map stored as key/value pairs (first/second)
	ReasonReferenceInternals   = "reference_internals"    // m_FileID / m_PathID of a reference
	ReasonMissingTarget        = "missing_target"         // Unity cannot load what the reference names
	ReasonBuiltinResource      = "builtin_resource"       // a built-in resource with no .meta to name its GUID
)

// Check is one comparison.
type Check struct {
	File    string  `json:"file"`
	FileID  int64   `json:"file_id"`
	Kind    string  `json:"kind"`
	Field   string  `json:"field,omitempty"`
	Outcome Outcome `json:"outcome"`
	Want    string  `json:"want,omitempty"`
	Got     string  `json:"got,omitempty"`
	Reason  string  `json:"reason,omitempty"`
}

func (c Check) String() string {
	s := fmt.Sprintf("%s %s file=%s id=%d", c.Outcome, c.Kind, c.File, c.FileID)
	if c.Field != "" {
		s += " field=" + c.Field
	}
	if c.Want != "" || c.Got != "" {
		s += fmt.Sprintf(" want=%q got=%q", c.Want, c.Got)
	}
	if c.Reason != "" {
		s += " reason=" + c.Reason
	}
	return s
}

// Report collects checks.
type Report struct {
	Checks []Check
}

func (r *Report) add(c Check) { r.Checks = append(r.Checks, c) }

// Merge appends another report's checks.
func (r *Report) Merge(other Report) { r.Checks = append(r.Checks, other.Checks...) }

// Count is the number of checks with an outcome.
func (r Report) Count(o Outcome) int {
	n := 0
	for _, c := range r.Checks {
		if c.Outcome == o {
			n++
		}
	}
	return n
}

// Core is the number of checks on core data.
func (r Report) Core() int { return len(r.Checks) - r.Count(Unsupported) }

// Resolution is the share of core checks answered right.
func (r Report) Resolution() float64 {
	if r.Core() == 0 {
		return 0
	}
	return float64(r.Count(Correct)) / float64(r.Core())
}

// Of lists the checks with an outcome.
func (r Report) Of(o Outcome) []Check {
	var out []Check
	for _, c := range r.Checks {
		if c.Outcome == o {
			out = append(out, c)
		}
	}
	return out
}

// UnsupportedByReason counts unsupported checks per reason.
func (r Report) UnsupportedByReason() map[string]int {
	out := map[string]int{}
	for _, c := range r.Of(Unsupported) {
		out[c.Reason]++
	}
	return out
}

// Summary is one line: the counts, the resolution rate of core data and the
// unknown ratio (unresolved and unsupported over all checks).
func (r Report) Summary() string {
	total := len(r.Checks)
	unknown := 0.0
	if total > 0 {
		unknown = float64(r.Count(Unresolved)+r.Count(Unsupported)) / float64(total)
	}
	reasons := r.UnsupportedByReason()
	keys := make([]string, 0, len(reasons))
	for k := range reasons {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s:%d", k, reasons[k]))
	}
	return fmt.Sprintf("ORACLE checks=%d core=%d correct=%d wrong=%d unresolved=%d unsupported=%d resolution=%.3f unknown_ratio=%.3f unsupported_reasons=%s",
		total, r.Core(), r.Count(Correct), r.Count(Wrong), r.Count(Unresolved), r.Count(Unsupported),
		r.Resolution(), unknown, strings.Join(parts, ","))
}

// builtinGUIDs are the GUIDs Unity writes for its built-in resource files,
// which have no .meta.
var builtinGUIDs = map[string]string{
	"Library/unity default resources": "0000000000000000e000000000000000",
	"Resources/unity_builtin_extra":   "0000000000000000f000000000000000",
}

// fileContext is what the checks of one file share.
type fileContext struct {
	sandbox string
	gt      *sandboxgt.Asset
	file    string // absolute
	svc     *app.Service
	guids   map[string]string
}

// CompareAsset checks one generated file against its ground truth.
func CompareAsset(sandbox string, gt *sandboxgt.Asset) (Report, error) {
	var r Report
	ctx := &fileContext{
		sandbox: sandbox,
		gt:      gt,
		file:    filepath.Join(sandbox, filepath.FromSlash(gt.Path)),
		svc:     app.New(),
		guids:   map[string]string{},
	}
	blocks, err := parser.ParseFile(ctx.file)
	if err != nil {
		return r, err
	}
	byID := map[int64]parser.Block{}
	stripped := map[int64]bool{}
	for _, b := range blocks {
		if b.IsStripped {
			stripped[b.FileID] = true
		} else {
			byID[b.FileID] = b
		}
	}

	seen := map[int64]bool{}
	for _, obj := range gt.Objects {
		id := obj.ID.FileID
		block, ok := byID[id]
		base := Check{File: gt.Path, FileID: id}
		switch {
		case obj.ID.PrefabInstance != 0, stripped[id], !ok && obj.Prefab.PartOfInstance:
			ctx.unsupportedObject(&r, base, obj, ReasonPrefabInstanceObject)
			continue
		case !ok:
			c := base
			c.Kind, c.Outcome, c.Want, c.Reason = KindObject, Unresolved, obj.Type, "no_block"
			r.add(c)
			continue
		}
		seen[id] = true
		ctx.compareObject(&r, base, obj, block)
	}

	// Objects unity-ctx sees that Unity does not load.
	for _, b := range blocks {
		if b.IsStripped || seen[b.FileID] || !isObjectBlock(gt.Path, b) {
			continue
		}
		r.add(Check{File: gt.Path, FileID: b.FileID, Kind: KindObject, Outcome: Wrong, Got: b.TypeName, Reason: "unity_loads_no_such_object"})
	}
	return r, nil
}

// isObjectBlock reports whether a block is an object Unity loads from the
// file: a GameObject or a component, or anything in an .asset or .mat.
func isObjectBlock(path string, b parser.Block) bool {
	if strings.HasSuffix(path, ".asset") || strings.HasSuffix(path, ".mat") {
		return true
	}
	if b.ClassID == 1 {
		return true
	}
	ref, ok := b.Fields["m_GameObject"].(map[string]any)
	if !ok {
		return false
	}
	id, _ := parser.AsInt64(ref["fileID"])
	return id != 0
}

// unsupportedObject records every check the object would have had.
func (ctx *fileContext) unsupportedObject(r *Report, base Check, obj sandboxgt.Object, reason string) {
	c := base
	c.Kind, c.Outcome, c.Reason = KindObject, Unsupported, reason
	r.add(c)
	for _, p := range obj.Properties {
		kind := propertyKind(p.Type)
		if kind == "" {
			continue
		}
		c := base
		c.Kind, c.Field, c.Outcome, c.Reason = kind, p.Path, Unsupported, reason
		r.add(c)
	}
	if obj.Script != "" {
		c := base
		c.Kind, c.Outcome, c.Reason = KindScript, Unsupported, reason
		r.add(c)
	}
}

func propertyKind(unityType string) string {
	switch unityType {
	case "Integer", "Boolean", "Float", "String", "Enum":
		return KindValue
	case "ObjectReference", "ManagedReference":
		return KindReference
	}
	return ""
}

func (ctx *fileContext) compareObject(r *Report, base Check, obj sandboxgt.Object, block parser.Block) {
	c := base
	c.Kind, c.Want, c.Got = KindObject, obj.Type, block.TypeName
	c.Outcome = Wrong
	if block.ClassID == 114 {
		// A MonoBehaviour or ScriptableObject: Unity names the script's class.
		if obj.Script != "" {
			c.Outcome = Correct
		}
	} else if lastSegment(obj.Type) == block.TypeName {
		c.Outcome = Correct
	}
	r.add(c)

	var managed []string
	for _, p := range obj.Properties {
		kind := propertyKind(p.Type)
		if kind == "" {
			continue
		}
		c := base
		c.Kind, c.Field = kind, p.Path
		if p.Type == "ManagedReference" {
			managed = append(managed, p.Path+".")
			c.Outcome, c.Reason = Unsupported, ReasonManagedReference
			r.add(c)
			continue
		}
		if under(p.Path, managed) {
			c.Outcome, c.Reason = Unsupported, ReasonManagedReference
			r.add(c)
			continue
		}
		field, reason := agentPath(p.Path)
		if reason != "" {
			c.Outcome, c.Reason = Unsupported, reason
			r.add(c)
			continue
		}
		c.Field = field
		got, ok := document.ResolveField(block.Fields, field)
		if !ok {
			c.Outcome, c.Reason = Unresolved, "field_not_found"
			r.add(c)
			continue
		}
		if kind == KindValue {
			c.Want, c.Got, c.Outcome = compareScalar(p, got)
		} else {
			ctx.compareReference(&c, p, got)
		}
		r.add(c)
	}

	if obj.Script != "" {
		r.add(ctx.compareScript(base, obj.Script))
	}
}

func lastSegment(typeName string) string {
	if i := strings.LastIndex(typeName, "."); i >= 0 {
		return typeName[i+1:]
	}
	return typeName
}

func under(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

var arrayData = regexp.MustCompile(`\.Array\.data\[(\d+)\]`)

// agentPath turns a SerializedProperty path into the field path an agent
// gives unity-ctx (names.Array.data[1] -> names.1), or says why it has none.
func agentPath(propertyPath string) (string, string) {
	path := arrayData.ReplaceAllString(propertyPath, ".$1")
	for _, seg := range strings.Split(path, ".") {
		switch seg {
		case "first", "second":
			return "", ReasonPairArray
		case "m_FileID", "m_PathID":
			return "", ReasonReferenceInternals
		}
	}
	return path, ""
}

// compareScalar compares a scalar Unity read (JSON value) with what
// unity-ctx resolved, by the property's type.
func compareScalar(p sandboxgt.Property, got any) (want, gotText string, outcome Outcome) {
	gotText = scalarText(got)
	switch p.Type {
	case "String":
		var s string
		if err := json.Unmarshal(p.Value, &s); err != nil {
			return string(p.Value), gotText, Wrong
		}
		// A string must come back as a string: "007" read as 7 is wrong.
		if g, ok := got.(string); ok && g == s {
			return s, gotText, Correct
		}
		return s, gotText, Wrong
	case "Boolean":
		var b bool
		if err := json.Unmarshal(p.Value, &b); err != nil {
			return string(p.Value), gotText, Wrong
		}
		want = "0"
		if b {
			want = "1"
		}
		if gotText == want || (b && gotText == "true") || (!b && gotText == "false") {
			return want, gotText, Correct
		}
		return want, gotText, Wrong
	case "Float":
		f, ok := jsonFloat(p.Value)
		if !ok {
			return string(p.Value), gotText, Wrong
		}
		want = strconv.FormatFloat(f, 'g', -1, 64)
		g, ok := asFloat(got)
		if ok && (g == f || float32(g) == float32(f) || (math.IsNaN(g) && math.IsNaN(f))) {
			return want, gotText, Correct
		}
		return want, gotText, Wrong
	default: // Integer, Enum
		want = strings.TrimSpace(string(p.Value))
		if gotText == want {
			return want, gotText, Correct
		}
		return want, gotText, Wrong
	}
}

// jsonFloat reads a ground-truth float: a JSON number, or the string the
// extractor writes for a value JSON cannot hold (Infinity, -Infinity, NaN).
func jsonFloat(raw json.RawMessage) (float64, bool) {
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return 0, false
	}
	return asFloat(s)
}

func scalarText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case float64:
		return strconv.FormatFloat(t, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	case nil:
		return ""
	}
	data, _ := json.Marshal(v)
	return string(data)
}

func asFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int64:
		return float64(t), true
	case int:
		return float64(t), true
	case string:
		switch t {
		case "Infinity":
			return math.Inf(1), true
		case "-Infinity":
			return math.Inf(-1), true
		case "NaN":
			return math.NaN(), true
		}
		f, err := strconv.ParseFloat(t, 64)
		return f, err == nil
	}
	return 0, false
}

// nestedMask is how Unity derives the local id of an object inside a prefab
// instance from its id in the source prefab and the instance's id.
const nestedMask = 0x7FFFFFFFFFFFFFFF

// compareReference compares a {fileID, guid} unity-ctx read with the object
// Unity resolved the reference to.
func (ctx *fileContext) compareReference(c *Check, p sandboxgt.Property, got any) {
	ref, ok := got.(map[string]any)
	if !ok {
		c.Outcome, c.Got, c.Reason = Wrong, scalarText(got), "not_a_reference"
		return
	}
	gotID, _ := parser.AsInt64(ref["fileID"])
	gotGUID, _ := ref["guid"].(string)
	c.Got = fmt.Sprintf("{fileID: %d, guid: %s}", gotID, gotGUID)

	if p.Missing {
		c.Outcome, c.Reason = Unsupported, ReasonMissingTarget
		return
	}
	if p.Ref == nil {
		c.Want = "{fileID: 0, guid: }"
		c.Outcome = Wrong
		if gotID == 0 {
			c.Outcome = Correct
		}
		return
	}
	wantID, wantGUID := p.Ref.FileID, ""
	switch {
	case p.Ref.Asset == "":
		// A scene object; inside a prefab instance its fileID in the scene
		// is derived from its id in the source prefab.
		if p.Ref.PrefabInstance != 0 {
			wantID = (p.Ref.FileID ^ p.Ref.PrefabInstance) & nestedMask
		}
	case p.Ref.Asset == ctx.gt.Path:
		// The same file: Unity writes no GUID.
	default:
		guid, reason := ctx.guidOf(p.Ref.Asset)
		if reason != "" {
			c.Outcome, c.Reason = Unsupported, reason
			return
		}
		wantGUID = guid
	}
	c.Want = fmt.Sprintf("{fileID: %d, guid: %s}", wantID, wantGUID)
	c.Outcome = Wrong
	if gotID == wantID && gotGUID == wantGUID {
		c.Outcome = Correct
	}
}

// guidOf is the GUID of an asset path: its .meta, or a known built-in file.
func (ctx *fileContext) guidOf(assetPath string) (string, string) {
	if guid, ok := builtinGUIDs[assetPath]; ok {
		return guid, ""
	}
	if guid, ok := ctx.guids[assetPath]; ok {
		return guid, ""
	}
	data, err := os.ReadFile(filepath.Join(ctx.sandbox, filepath.FromSlash(assetPath)+".meta"))
	if err != nil {
		return "", ReasonBuiltinResource
	}
	for _, line := range strings.Split(string(data), "\n") {
		if guid, ok := strings.CutPrefix(strings.TrimSpace(line), "guid:"); ok {
			guid = strings.TrimSpace(guid)
			ctx.guids[assetPath] = guid
			return guid, ""
		}
	}
	return "", ReasonBuiltinResource
}

var scriptAnnotation = regexp.MustCompile(` script=(\S+)((?: script_guid=\S+)?(?: reason=\S+)?(?: dll=\S+)?)`)

// namespace is the unity-ctx command namespace for a file.
func namespace(path string) string {
	switch {
	case strings.HasSuffix(path, ".unity"):
		return "scene"
	case strings.HasSuffix(path, ".prefab"):
		return "prefab"
	}
	return "asset"
}

// annotation runs `query --id` the way an agent would and returns the
// script= part of the answer ("" when there is none).
func annotation(svc *app.Service, file, project string, id int64) (string, string) {
	result, code := svc.Query(namespace(file), file, core.ViewCompact, false, app.QueryArgs{HasID: true, ID: id, Project: project})
	if code != 0 {
		return "", result.Body
	}
	m := scriptAnnotation.FindStringSubmatch(result.Body)
	if m == nil {
		return "", result.Body
	}
	return "script=" + m[1] + m[2], result.Body
}

func (ctx *fileContext) compareScript(base Check, want string) Check {
	c := base
	c.Kind, c.Want = KindScript, "script="+want
	got, body := annotation(ctx.svc, ctx.file, ctx.sandbox, base.FileID)
	c.Got = got
	switch {
	case got == "":
		c.Outcome, c.Got, c.Reason = Unresolved, body, "no_annotation"
	case got == c.Want:
		c.Outcome = Correct
	case strings.HasPrefix(got, "script=UNKNOWN"):
		c.Outcome, c.Reason = Unresolved, "unknown"
	default:
		// MISSING when Unity found the script, or another path.
		c.Outcome = Wrong
	}
	return c
}

// BrokenCase is one entry of Broken/manifest.json (written by sandboxctl
// derive).
type BrokenCase struct {
	File   string            `json:"file"`
	FileID int64             `json:"file_id"`
	Defect string            `json:"defect"`
	Expect map[string]string `json:"expect"`
}

// CompareBroken checks unity-ctx's script= answer for each damaged copy
// against the answer the manifest says it owes, given the project's package
// coverage ("<coverage>" stands for the coverage's reason).
func CompareBroken(sandbox string) (Report, error) {
	var r Report
	var cases []BrokenCase
	data, err := os.ReadFile(filepath.Join(sandbox, "Broken", "manifest.json"))
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		return r, err
	}
	coverage := project.ScanCoverage(sandbox)
	key := "partial"
	if coverage.Complete {
		key = "complete"
	}
	svc := app.New()
	for _, bc := range cases {
		c := Check{File: bc.File, FileID: bc.FileID, Kind: KindBroken, Field: bc.Defect}
		want, ok := bc.Expect[key]
		if !ok {
			c.Outcome, c.Reason = Unresolved, "manifest_has_no_"+key+"_answer"
			r.add(c)
			continue
		}
		c.Want = strings.ReplaceAll(want, "<coverage>", string(coverage.Reason))
		got, body := annotation(svc, filepath.Join(sandbox, filepath.FromSlash(bc.File)), sandbox, bc.FileID)
		c.Got = got
		switch {
		case got == "":
			c.Outcome, c.Got, c.Reason = Unresolved, body, "no_annotation"
		case got == c.Want:
			c.Outcome = Correct
		default:
			c.Outcome = Wrong
		}
		r.add(c)
	}
	return r, nil
}
