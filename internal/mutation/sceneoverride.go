package mutation

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/document"
	"github.com/Kubonsang/unity-ctx/internal/parser"
)

const modificationsPath = "m_Modification.m_Modifications"

// OverrideTarget is what a prefab-override edit addresses: one PrefabInstance
// in the file, and one object (by its fileID in the source prefab) whose
// property the instance overrides.
type OverrideTarget struct {
	Instance   parser.Block
	TargetID   int64
	SourceGUID string
	SourceType int64
}

// ResolveOverrideTarget resolves --id (and --target) to an OverrideTarget.
// id is either a PrefabInstance, in which case target names the object in the
// source prefab, or a stripped block, which already declares both its
// instance (m_PrefabInstance) and its source object
// (m_CorrespondingSourceObject), so target must be 0.
func ResolveOverrideTarget(blocks []parser.Block, id, target int64) (OverrideTarget, error) {
	block, ok := findBlock(blocks, id)
	if !ok {
		return OverrideTarget{}, fmt.Errorf("NOT_FOUND fileID=%d", id)
	}

	switch {
	case block.IsStripped:
		if target != 0 {
			return OverrideTarget{}, fmt.Errorf("OVERRIDE_TARGET_CONFLICT fileID=%d reason=stripped_block_declares_its_source_object hint=\"omit --target\"", id)
		}
		instanceID, ok := referenceFileID(block.Fields, "m_PrefabInstance")
		if !ok || instanceID == 0 {
			return OverrideTarget{}, fmt.Errorf("UNSUPPORTED_TARGET fileID=%d reason=stripped_block_without_prefab_instance", id)
		}
		sourceID, ok := referenceFileID(block.Fields, "m_CorrespondingSourceObject")
		if !ok || sourceID == 0 {
			return OverrideTarget{}, fmt.Errorf("UNSUPPORTED_TARGET fileID=%d reason=stripped_block_without_source_object", id)
		}
		instance, ok := findBlock(blocks, instanceID)
		if !ok || instance.ClassID != prefabInstanceClassID {
			return OverrideTarget{}, fmt.Errorf("NOT_FOUND prefab_instance=%d stripped=%d", instanceID, id)
		}
		resolved, err := overrideTargetFor(instance, sourceID)
		if err != nil {
			return OverrideTarget{}, err
		}
		if guid := referenceGUID(block.Fields, "m_CorrespondingSourceObject"); guid != resolved.SourceGUID {
			return OverrideTarget{}, fmt.Errorf("OVERRIDE_SOURCE_MISMATCH fileID=%d source_guid=%s instance_source_guid=%s", id, guid, resolved.SourceGUID)
		}
		return resolved, nil
	case block.ClassID == prefabInstanceClassID:
		if target == 0 {
			return OverrideTarget{}, fmt.Errorf("OVERRIDE_TARGET_REQUIRED fileID=%d hint=\"pass --target <fileID of the object in the source prefab>\"", id)
		}
		return overrideTargetFor(block, target)
	default:
		return OverrideTarget{}, fmt.Errorf("UNSUPPORTED_TARGET_CLASS fileID=%d class=%d reason=not_a_prefab_instance", id, block.ClassID)
	}
}

func overrideTargetFor(instance parser.Block, target int64) (OverrideTarget, error) {
	source, ok := instance.Fields["m_SourcePrefab"].(map[string]any)
	if !ok {
		return OverrideTarget{}, fmt.Errorf("UNSUPPORTED_PREFAB_INSTANCE fileID=%d reason=no_m_SourcePrefab", instance.FileID)
	}
	guid, _ := source["guid"].(string)
	if guid == "" {
		return OverrideTarget{}, fmt.Errorf("UNSUPPORTED_PREFAB_INSTANCE fileID=%d reason=m_SourcePrefab_without_guid", instance.FileID)
	}
	sourceType, ok := parser.AsInt64(source["type"])
	if !ok {
		return OverrideTarget{}, fmt.Errorf("UNSUPPORTED_PREFAB_INSTANCE fileID=%d reason=m_SourcePrefab_without_type", instance.FileID)
	}
	return OverrideTarget{Instance: instance, TargetID: target, SourceGUID: guid, SourceType: sourceType}, nil
}

// PlanSceneOverride plans setting field on the source-prefab object
// ot.TargetID as an override of the PrefabInstance ot.Instance. The field is
// resolved and typed against the source prefab itself (source, read from
// sourcePath), so an override is never written for a target, property, or
// value type that does not exist there. An existing m_Modifications entry for
// the same target and property is updated in place; otherwise one entry is
// appended.
func PlanSceneOverride(input []byte, ot OverrideTarget, source []parser.Block, sourcePath, field, value, as string, rewrite bool) (ScalarSetResult, error) {
	targetBlock, ok := findBlock(source, ot.TargetID)
	if !ok {
		return ScalarSetResult{}, fmt.Errorf("OVERRIDE_TARGET_NOT_FOUND target=%d source=%s", ot.TargetID, sourcePath)
	}
	if targetBlock.IsStripped {
		// Its fields live in a prefab nested inside the source prefab.
		return ScalarSetResult{}, fmt.Errorf("UNSUPPORTED_OVERRIDE_TARGET target=%d source=%s reason=nested_prefab_object", ot.TargetID, sourcePath)
	}
	if targetBlock.ClassID == prefabInstanceClassID {
		return ScalarSetResult{}, fmt.Errorf("UNSUPPORTED_OVERRIDE_TARGET target=%d source=%s reason=nested_prefab_instance", ot.TargetID, sourcePath)
	}

	sourceValue, ok := document.ResolveField(targetBlock.Fields, field)
	if !ok {
		return ScalarSetResult{}, fmt.Errorf("FIELD_NOT_FOUND field=%s target=%d source=%s", field, ot.TargetID, sourcePath)
	}
	if kind := scalarKind(sourceValue); kind == "map" || kind == "list" {
		return ScalarSetResult{}, fmt.Errorf("FIELD_NOT_SCALAR field=%s field_type=%s", field, kind)
	}
	if isReferenceMember(targetBlock.Fields, field) {
		return ScalarSetResult{}, fmt.Errorf("REFERENCE_FIELD_NOT_SETTABLE field=%s reason=object_reference_member", field)
	}
	property := UnityPropertyPath(targetBlock.Fields, field)

	entries, ok := document.ResolveField(ot.Instance.Fields, modificationsPath)
	if !ok {
		return ScalarSetResult{}, fmt.Errorf("UNSUPPORTED_PREFAB_INSTANCE fileID=%d reason=no_m_Modifications", ot.Instance.FileID)
	}
	list, _ := entries.([]any)
	index := -1
	for i, entry := range list {
		if !isModificationFor(entry, ot, property) {
			continue
		}
		if index != -1 {
			return ScalarSetResult{}, fmt.Errorf("AMBIGUOUS_OVERRIDE fileID=%d target=%d property=%s", ot.Instance.FileID, ot.TargetID, property)
		}
		index = i
	}

	current := sourceValue
	if index != -1 {
		entry := list[index].(map[string]any)
		if id, ok := referenceFileID(entry, "objectReference"); ok && id != 0 {
			return ScalarSetResult{}, fmt.Errorf("REFERENCE_FIELD_NOT_SETTABLE field=%s reason=object_reference_override", field)
		}
		current = entry["value"]
	}

	// The source prefab types the field. An integer-looking source value is
	// a float when the current override already holds a fraction, or when
	// Unity's type system says so (Color, Quaternion, Transform vectors ...).
	kindValue := sourceValue
	if _, isInt := sourceValue.(int64); isInt && as == "" {
		if _, isFloat := current.(float64); isFloat || impliedFloatMember(targetBlock, field) {
			as = AsFloat
		}
	}
	coerced, err := coerceScalar(kindValue, value, as)
	if err != nil {
		return ScalarSetResult{}, err
	}
	changed := !matchesScalar(current, coerced.verify)
	if coerced.typeHint == AsFloat {
		// 2 and 2.0 are the same float.
		old, okOld := numericValue(current)
		parsed, err := strconv.ParseFloat(coerced.verify, 64)
		if okOld && err == nil {
			changed = parsed != old
		}
	}

	action := "none"
	switch {
	case changed && index != -1:
		action = "update"
	case changed:
		action = "add"
	}
	result := ScalarSetResult{
		Field:       field,
		OldValue:    formatValue(current),
		NewValue:    coerced.rendered,
		TypeHint:    coerced.typeHint,
		Changed:     changed,
		VerifyValue: coerced.verify,
		UpdatedData: cloneBytes(input),
		Detail:      fmt.Sprintf(" target=%d property=%s override=%s source=%s", ot.TargetID, property, action, sourcePath),
	}
	if !changed {
		result.NewValue = formatValue(current)
	}
	if !rewrite || !changed {
		return result, nil
	}

	if index != -1 {
		valuePath := fmt.Sprintf("%s.%d.value", modificationsPath, index)
		updated, err := rewriteScalarField(input, ot.Instance, valuePath, coerced.rendered)
		if err != nil {
			return ScalarSetResult{}, err
		}
		if err := verifyScalarRewrite(updated, ot.Instance, valuePath, coerced.verify); err != nil {
			return ScalarSetResult{}, err
		}
		result.UpdatedData = updated
		return result, nil
	}

	updated, err := appendModification(input, ot, property, coerced.rendered)
	if err != nil {
		return ScalarSetResult{}, err
	}
	if err := verifyAppendedModification(updated, ot, list, property, coerced.verify); err != nil {
		return ScalarSetResult{}, err
	}
	result.UpdatedData = updated
	return result, nil
}

// ReadOverrideValue returns the value of the m_Modifications entry for
// (target, property) on the instance instanceID, re-read from blocks.
func ReadOverrideValue(blocks []parser.Block, instanceID, targetID int64, guid, property string) (any, bool) {
	instance, ok := findBlock(blocks, instanceID)
	if !ok {
		return nil, false
	}
	entries, _ := document.ResolveField(instance.Fields, modificationsPath)
	list, _ := entries.([]any)
	ot := OverrideTarget{TargetID: targetID, SourceGUID: guid}
	for _, entry := range list {
		if isModificationFor(entry, ot, property) {
			return entry.(map[string]any)["value"], true
		}
	}
	return nil, false
}

// MatchesScalar reports whether a parsed field value reads as raw.
func MatchesScalar(current any, raw string) bool { return matchesScalar(current, raw) }

// UnityPropertyPath converts a dotted field path to Unity's serialized
// property path: a list index becomes Array.data[i] (items.1.price →
// items.Array.data[1].price). Whether a segment is an index is decided by the
// value it walks into, so a numeric mapping key stays a key.
func UnityPropertyPath(fields map[string]any, field string) string {
	var current any = fields
	parts := strings.Split(field, ".")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		switch typed := current.(type) {
		case map[string]any:
			current = typed[part]
			out = append(out, part)
		case []any:
			index, _ := document.ListIndex(part)
			if index < len(typed) {
				current = typed[index]
			}
			out = append(out, "Array.data["+strconv.Itoa(index)+"]")
		default:
			out = append(out, part)
		}
	}
	return strings.Join(out, ".")
}

func isModificationFor(entry any, ot OverrideTarget, property string) bool {
	mod, ok := entry.(map[string]any)
	if !ok {
		return false
	}
	if path, _ := mod["propertyPath"].(string); path != property {
		return false
	}
	id, ok := referenceFileID(mod, "target")
	return ok && id == ot.TargetID && referenceGUID(mod, "target") == ot.SourceGUID
}

// appendModification adds one m_Modifications entry at the end of the list,
// in Unity's layout (dash at the list key's column). An empty inline list
// (`m_Modifications: []`) becomes a block list.
func appendModification(input []byte, ot OverrideTarget, property, rendered string) ([]byte, error) {
	if property == "" || strings.ContainsAny(property[:1], "-?:,[]{}#&*!|>'\"%@` ") || strings.ContainsAny(property, "\r\n#") {
		return nil, fmt.Errorf("FIELD_NOT_REWRITABLE field=%s reason=property_path_needs_quoting", property)
	}
	lines := splitPreservedLines(input)
	loc, child, err := locatePath(lines, ot.Instance, modificationsPath)
	if err != nil {
		return nil, err
	}
	ending := lines[loc.line].ending
	if ending == "" {
		ending = "\n"
	}

	var insertAt, dashIndent int
	switch {
	case child != nil && child.kind == blockSeqNode:
		insertAt, dashIndent = child.end, child.indent
		for insertAt > child.start && strings.TrimSpace(lines[insertAt-1].content) == "" {
			insertAt--
		}
	case child == nil && loc.colon >= 0 && strings.TrimSpace(lines[loc.line].content[loc.valueStart:]) == "[]":
		lines[loc.line].content = lines[loc.line].content[:loc.colon+1]
		insertAt, dashIndent = loc.line+1, loc.ownerIndent
	default:
		return nil, fmt.Errorf("UNSUPPORTED_LIST_SHAPE field=%s", modificationsPath)
	}

	pad := strings.Repeat(" ", dashIndent)
	entry := []preservedLine{
		{content: fmt.Sprintf("%s- target: {fileID: %d, guid: %s, type: %d}", pad, ot.TargetID, ot.SourceGUID, ot.SourceType), ending: ending},
		{content: pad + "  propertyPath: " + property, ending: ending},
		{content: pad + "  value: " + rendered, ending: ending},
		{content: pad + "  objectReference: {fileID: 0}", ending: ending},
	}
	if insertAt > 0 && lines[insertAt-1].ending == "" {
		lines[insertAt-1].ending = ending
	}
	out := make([]preservedLine, 0, len(lines)+len(entry))
	out = append(out, lines[:insertAt]...)
	out = append(out, entry...)
	out = append(out, lines[insertAt:]...)
	return joinLines(out), nil
}

// verifyAppendedModification re-reads the candidate: the instance must hold
// exactly the old entries plus the new one, and nothing else may change.
func verifyAppendedModification(updated []byte, ot OverrideTarget, before []any, property, want string) error {
	fail := func(reason string) error {
		return fmt.Errorf("SET_VERIFY_FAILED field=%s reason=%s", modificationsPath, reason)
	}
	blocks, err := parser.Parse(updated)
	if err != nil {
		return fail("candidate_unparseable")
	}
	after, ok := findBlock(blocks, ot.Instance.FileID)
	if !ok || after.ClassID != ot.Instance.ClassID {
		return fail("target_block_lost")
	}
	entries, _ := document.ResolveField(after.Fields, modificationsPath)
	list, _ := entries.([]any)
	if len(list) != len(before)+1 || !valuesEqual(list[:len(before)], before) {
		return fail("other_entries_changed")
	}
	added, ok := list[len(before)].(map[string]any)
	if !ok || !isModificationFor(added, ot, property) || !matchesScalar(added["value"], want) {
		return fail("value_mismatch")
	}
	if id, ok := referenceFileID(added, "objectReference"); !ok || id != 0 {
		return fail("value_mismatch")
	}
	if typ, ok := added["target"].(map[string]any); !ok || typ["type"] != ot.SourceType {
		return fail("value_mismatch")
	}

	original := append([]any(nil), before...)
	restored, ok := replaceAtPath(after.Fields, strings.Split(modificationsPath, "."), original)
	beforeFields, ok2 := replaceAtPath(ot.Instance.Fields, strings.Split(modificationsPath, "."), original)
	if !ok || !ok2 || !valuesEqual(restored, beforeFields) {
		return fail("other_fields_changed")
	}
	return nil
}

func findBlock(blocks []parser.Block, id int64) (parser.Block, bool) {
	for _, block := range blocks {
		if block.FileID == id {
			return block, true
		}
	}
	return parser.Block{}, false
}

func referenceFileID(fields map[string]any, key string) (int64, bool) {
	ref, ok := fields[key].(map[string]any)
	if !ok {
		return 0, false
	}
	return parser.AsInt64(ref["fileID"])
}

func referenceGUID(fields map[string]any, key string) string {
	ref, ok := fields[key].(map[string]any)
	if !ok {
		return ""
	}
	guid, _ := ref["guid"].(string)
	return guid
}
