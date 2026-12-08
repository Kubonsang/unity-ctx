package mutation

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/document"
	"github.com/Kubonsang/unity-ctx/internal/parser"
)

// ScalarSetResult is the plan for one scalar field write (asset, prefab, or
// scene set): the old and new rendered values and the candidate bytes.
type ScalarSetResult struct {
	Field    string
	OldValue string
	NewValue string
	TypeHint string
	Changed  bool
	// VerifyValue is the raw value the field must read back as after a
	// committed write (it differs from the requested value for --as bool on a
	// 0/1 field, which is written as 0/1).
	VerifyValue string
	UpdatedData []byte
	// Detail is extra " key=value" pairs for the summary line (a prefab
	// override reports its target, property path, action, and source).
	Detail string
}

// planScalarSet is the namespace-independent core of every set: resolve the
// field on the already-chosen target block, coerce the new value to the old
// value's type (or to the type the caller declared with `as`), and (when
// rewrite is set) produce the candidate bytes.
func planScalarSet(input []byte, target parser.Block, field, value, as string, rewrite bool) (ScalarSetResult, error) {
	if target.ClassID == prefabInstanceClassID {
		return ScalarSetResult{}, fmt.Errorf("UNSUPPORTED_TARGET_CLASS fileID=%d class=%d type=PrefabInstance reason=overrides_live_in_m_Modifications", target.FileID, target.ClassID)
	}

	oldValue, ok := document.ResolveField(target.Fields, field)
	if !ok {
		return ScalarSetResult{}, fmt.Errorf("FIELD_NOT_FOUND field=%s", field)
	}
	if kind := scalarKind(oldValue); kind == "map" || kind == "list" {
		return ScalarSetResult{}, fmt.Errorf("FIELD_NOT_SCALAR field=%s field_type=%s", field, kind)
	}
	if isReferenceMember(target.Fields, field) {
		// {fileID, guid, type} together name one object; rewriting one of
		// them re-points the reference (or breaks it) instead of changing a
		// value, and reference edits go through the graph-aware commands.
		return ScalarSetResult{}, fmt.Errorf("REFERENCE_FIELD_NOT_SETTABLE field=%s reason=object_reference_member", field)
	}

	if _, isInt := oldValue.(int64); isInt && as == "" && impliedFloatMember(target, field) {
		as = AsFloat
	}
	coerced, err := coerceScalar(oldValue, value, as)
	if err != nil {
		return ScalarSetResult{}, err
	}

	newScalar := coerced.rendered
	updated := cloneBytes(input)
	if !coerced.changed {
		newScalar = renderedScalarValue(input, target, field, formatValue(oldValue))
	}
	if rewrite && coerced.changed {
		updated, err = rewriteScalarField(input, target, field, newScalar)
		if err != nil {
			return ScalarSetResult{}, err
		}
		if err := verifyScalarRewrite(updated, target, field, coerced.verify); err != nil {
			return ScalarSetResult{}, err
		}
	}

	return ScalarSetResult{
		Field:       field,
		OldValue:    formatValue(oldValue),
		NewValue:    newScalar,
		TypeHint:    coerced.typeHint,
		Changed:     coerced.changed,
		VerifyValue: coerced.verify,
		UpdatedData: updated,
	}, nil
}

// impliedFloatMember reports whether an integer-looking member of an inline
// vector or color is a float by Unity's type system, so it can be set to a
// fraction without --as float. Unity writes 1.0 as 1, but these have no
// integer form:
//
//   - {r, g, b, a} is a Color (a Color32 serializes as one packed rgba int);
//   - {x, y, z, w} is a Vector4 or Quaternion (there is no Vector4Int);
//   - a member beside a non-integer sibling cannot be in a Vector2Int/3Int;
//   - every vector of a Transform (4) or RectTransform (224) is a float vector.
//
// A plain {x, y} or {x, y, z} of all-integer members elsewhere stays
// ambiguous (it may be a Vector2Int/Vector3Int) and still needs --as.
func impliedFloatMember(target parser.Block, field string) bool {
	dot := strings.LastIndex(field, ".")
	if dot == -1 {
		return false
	}
	parent, ok := document.ResolveField(target.Fields, field[:dot])
	if !ok {
		return false
	}
	members, ok := parent.(map[string]any)
	if !ok || len(members) < 2 || len(members) > 4 {
		return false
	}

	hasFraction := false
	for _, member := range members {
		switch member.(type) {
		case int64:
		case float64:
			hasFraction = true
		default:
			return false
		}
	}
	if hasFraction {
		return true
	}

	switch {
	case hasExactKeys(members, "r", "g", "b", "a"), hasExactKeys(members, "x", "y", "z", "w"):
		return true
	case target.ClassID == 4 || target.ClassID == 224:
		return hasExactKeys(members, "x", "y", "z") || hasExactKeys(members, "x", "y")
	}
	return false
}

func hasExactKeys(members map[string]any, keys ...string) bool {
	if len(members) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := members[key]; !ok {
			return false
		}
	}
	return true
}

// Declared value types accepted by set's --as flag.
const (
	AsInt    = "int"
	AsFloat  = "float"
	AsBool   = "bool"
	AsString = "string"
)

// ValidAs reports whether as is empty (infer from the old value) or one of
// the declared value types.
func ValidAs(as string) bool {
	switch as {
	case "", AsInt, AsFloat, AsBool, AsString:
		return true
	}
	return false
}

type coercedScalar struct {
	rendered string // text written after "field: "
	typeHint string
	changed  bool
	verify   string // raw value the re-read field must match after a write
}

// coerceScalar renders raw for a field whose current parsed value is oldValue.
//
// Unity's YAML carries no type information, and it writes a whole-number float
// as an integer (moveSpeed: 5) and a bool as 0/1 (isHardMode: 1). From the file
// alone, "5" may be an int or a float and "1" may be an int or a bool, so the
// type is never guessed: by default the new value must match the old value's
// parsed kind (TYPE_MISMATCH otherwise, with a hint), and the caller — who can
// read the C# declaration — states the type explicitly with as=float|bool to
// widen an integer-looking value. as=string writes a string field whose current
// value happens to look numeric.
func coerceScalar(oldValue any, raw, as string) (coercedScalar, error) {
	value := strings.TrimSpace(raw)

	switch as {
	case AsFloat:
		old, ok := numericValue(oldValue)
		if !ok {
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH as=float field_type=%s value=%q", scalarKind(oldValue), raw)
		}
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH type_hint=float value=%q", raw)
		}
		return coercedScalar{rendered: value, typeHint: AsFloat, changed: parsed != old, verify: value}, nil
	case AsBool:
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH type_hint=bool value=%q", raw)
		}
		switch typed := oldValue.(type) {
		case bool:
			rendered := strconv.FormatBool(parsed)
			return coercedScalar{rendered: rendered, typeHint: AsBool, changed: parsed != typed, verify: rendered}, nil
		case int64:
			if typed != 0 && typed != 1 {
				return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH as=bool old=%d reason=not_0_or_1", typed)
			}
			// Unity serializes bool as 0/1.
			rendered := "0"
			if parsed {
				rendered = "1"
			}
			return coercedScalar{rendered: rendered, typeHint: AsBool, changed: (typed == 1) != parsed, verify: rendered}, nil
		default:
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH as=bool field_type=%s value=%q", scalarKind(oldValue), raw)
		}
	case AsString:
		switch typed := oldValue.(type) {
		case string:
			return coercedScalar{rendered: renderStringScalar(raw), typeHint: AsString, changed: typed != raw, verify: raw}, nil
		case int64, float64, bool:
			// The current value only looks non-string; it is replaced as text.
			return coercedScalar{rendered: renderStringScalar(raw), typeHint: AsString, changed: formatValue(typed) != raw, verify: raw}, nil
		default:
			return coercedScalar{}, fmt.Errorf("FIELD_NOT_SCALAR field_type=%s", scalarKind(oldValue))
		}
	case AsInt, "":
	default:
		return coercedScalar{}, fmt.Errorf("INVALID_AS as=%q allowed=int,float,bool,string", as)
	}

	switch typed := oldValue.(type) {
	case int64:
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH type_hint=int value=%q%s", raw, intMismatchHint(typed, value, as))
		}
		rendered := strconv.FormatInt(parsed, 10)
		return coercedScalar{rendered: rendered, typeHint: AsInt, changed: parsed != typed, verify: rendered}, nil
	case float64:
		if as == AsInt {
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH as=int field_type=float value=%q", raw)
		}
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH type_hint=float value=%q", raw)
		}
		return coercedScalar{rendered: value, typeHint: AsFloat, changed: parsed != typed, verify: value}, nil
	case bool:
		if as == AsInt {
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH as=int field_type=bool value=%q", raw)
		}
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH type_hint=bool value=%q", raw)
		}
		rendered := strconv.FormatBool(parsed)
		return coercedScalar{rendered: rendered, typeHint: AsBool, changed: parsed != typed, verify: rendered}, nil
	case string:
		if as == AsInt {
			return coercedScalar{}, fmt.Errorf("TYPE_MISMATCH as=int field_type=string value=%q", raw)
		}
		return coercedScalar{rendered: renderStringScalar(raw), typeHint: AsString, changed: typed != raw, verify: raw}, nil
	default:
		return coercedScalar{}, fmt.Errorf("FIELD_NOT_SCALAR field_type=%s", scalarKind(oldValue))
	}
}

// intMismatchHint explains the two common Unity cases behind an int
// TYPE_MISMATCH: a float field holding a whole number, and a bool stored 0/1.
func intMismatchHint(old int64, value, as string) string {
	if as == AsInt {
		return ""
	}
	if _, err := strconv.ParseFloat(value, 64); err == nil {
		return ` hint="Unity writes whole-number floats as integers; if the C# field is a float, retry with --as float"`
	}
	if _, err := strconv.ParseBool(value); err == nil && (old == 0 || old == 1) {
		return ` hint="Unity writes bools as 0/1; if the C# field is a bool, retry with --as bool (or --value 0|1)"`
	}
	return ""
}

func scalarKind(value any) string {
	switch value.(type) {
	case int64:
		return "int"
	case float64:
		return "float"
	case bool:
		return "bool"
	case string:
		return "string"
	case map[string]any:
		return "map"
	case []any:
		return "list"
	}
	return fmt.Sprintf("%T", value)
}

func rewriteScalarField(input []byte, block parser.Block, fieldPath, rendered string) ([]byte, error) {
	lines := splitPreservedLines(input)
	loc, err := locateField(lines, block, fieldPath)
	if err != nil {
		return nil, err
	}

	line := lines[loc.line].content
	if loc.inFlow() {
		// Only the member's token changes: `{x: 0, y: 1.5, z: 0}` keeps its
		// braces, separators and other members byte for byte.
		lines[loc.line].content = line[:loc.valueStart] + rendered + line[loc.valueEnd:]
		return joinLines(lines), nil
	}

	// A scalar Unity wrapped across lines must be replaced as a whole: leaving
	// its continuation lines behind would silently splice them onto the new
	// value (or leave a dangling closing quote).
	end := scalarContinuationEnd(lines, loc)
	if loc.colon >= 0 {
		lines[loc.line].content = rewriteLineScalar(line, loc.colon, rendered)
	} else {
		lines[loc.line].content = line[:loc.valueStart] + rendered
	}
	if end > loc.line+1 {
		lines[loc.line].ending = lines[end-1].ending
		lines = append(lines[:loc.line+1], lines[end:]...)
	}
	return joinLines(lines), nil
}

// scalarContinuationEnd returns the exclusive end of the lines that belong to
// the block scalar at loc (loc.line+1 when it is a single line). Only a value
// written inline can have continuation lines; a bare `key:` has none.
func scalarContinuationEnd(lines []preservedLine, loc fieldLocation) int {
	if loc.inFlow() || strings.TrimSpace(lines[loc.line].content[loc.valueStart:]) == "" {
		return loc.line + 1
	}
	contents := make([]string, len(lines))
	for i := range lines {
		contents[i] = lines[i].content
	}
	end := parser.ContinuationEnd(contents, loc.line+1, loc.ownerIndent)
	if end < loc.line+1 {
		return loc.line + 1
	}
	return end
}

// keyColumn is the column of the mapping key on a `key: value` or
// `- key: value` line (the item text's column on a `- value` line).
func keyColumn(line string) int {
	column := leadingSpaces(line)
	if strings.HasPrefix(line[column:], "- ") {
		column += 2
		for column < len(line) && line[column] == ' ' {
			column++
		}
	}
	return column
}

func renderedScalarValue(input []byte, block parser.Block, fieldPath, fallback string) string {
	lines := splitPreservedLines(input)
	loc, err := locateField(lines, block, fieldPath)
	if err != nil {
		return fallback
	}

	line := lines[loc.line].content
	if loc.inFlow() {
		return line[loc.valueStart:loc.valueEnd]
	}
	if scalarContinuationEnd(lines, loc) > loc.line+1 {
		return fallback
	}
	return strings.TrimSpace(line[loc.valueStart:])
}

func formatValue(value any) string {
	switch typed := value.(type) {
	case int64:
		return strconv.FormatInt(typed, 10)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	case string:
		return renderStringScalar(typed)
	default:
		return fmt.Sprintf("%v", typed)
	}
}

func cloneBytes(input []byte) []byte {
	return append([]byte(nil), input...)
}
