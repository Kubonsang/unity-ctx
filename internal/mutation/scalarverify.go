package mutation

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/document"
	"github.com/Kubonsang/unity-ctx/internal/parser"
)

// isReferenceMember reports whether field names a member of an object
// reference ({fileID: N, guid: G, type: T}), e.g. m_Script.guid.
func isReferenceMember(fields map[string]any, field string) bool {
	dot := strings.LastIndex(field, ".")
	if dot == -1 {
		return false
	}
	parent, ok := document.ResolveField(fields, field[:dot])
	if !ok {
		return false
	}
	parentMap, ok := parent.(map[string]any)
	if !ok {
		return false
	}
	_, isReference := parentMap["fileID"]
	return isReference
}

// verifyScalarRewrite re-reads the candidate bytes before anything is written
// and checks that the rewrite did exactly what was planned: the target block
// still parses, the field now reads back as want, and every other field of
// the block reads back unchanged. The line-level rewriter and the parser are
// separate code; this keeps a disagreement between them (a wrong list item, a
// half-replaced wrapped scalar) from ever reaching the file.
func verifyScalarRewrite(updated []byte, target parser.Block, field, want string) error {
	fail := func(reason string) error {
		return fmt.Errorf("SET_VERIFY_FAILED field=%s reason=%s", field, reason)
	}

	blocks, err := parser.Parse(updated)
	if err != nil {
		return fail("candidate_unparseable")
	}
	var after *parser.Block
	for i := range blocks {
		if blocks[i].FileID == target.FileID && blocks[i].ClassID == target.ClassID {
			after = &blocks[i]
			break
		}
	}
	if after == nil {
		return fail("target_block_lost")
	}

	got, ok := document.ResolveField(after.Fields, field)
	if !ok {
		return fail("field_lost")
	}
	if !matchesScalar(got, want) {
		return fail("value_mismatch")
	}

	before, ok := document.ResolveField(target.Fields, field)
	if !ok {
		return fail("field_lost")
	}
	restored, ok := replaceAtPath(after.Fields, strings.Split(field, "."), before)
	if !ok || !valuesEqual(restored, target.Fields) {
		return fail("other_fields_changed")
	}
	return nil
}

func matchesScalar(current any, raw string) bool {
	switch typed := current.(type) {
	case string:
		return typed == raw
	case int64:
		want, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		return err == nil && typed == want
	case float64:
		want, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil {
			return false
		}
		return typed == want || (math.IsNaN(typed) && math.IsNaN(want))
	case bool:
		want, err := strconv.ParseBool(strings.TrimSpace(raw))
		return err == nil && typed == want
	}
	return false
}

// replaceAtPath returns a copy of value with the element at parts replaced;
// only the containers along the path are copied.
func replaceAtPath(value any, parts []string, replacement any) (any, bool) {
	if len(parts) == 0 {
		return replacement, true
	}
	switch typed := value.(type) {
	case map[string]any:
		child, ok := typed[parts[0]]
		if !ok {
			return nil, false
		}
		replaced, ok := replaceAtPath(child, parts[1:], replacement)
		if !ok {
			return nil, false
		}
		copied := make(map[string]any, len(typed))
		for key, item := range typed {
			copied[key] = item
		}
		copied[parts[0]] = replaced
		return copied, true
	case []any:
		index, ok := document.ListIndex(parts[0])
		if !ok || index >= len(typed) {
			return nil, false
		}
		replaced, ok := replaceAtPath(typed[index], parts[1:], replacement)
		if !ok {
			return nil, false
		}
		copied := append([]any(nil), typed...)
		copied[index] = replaced
		return copied, true
	}
	return nil, false
}

// valuesEqual compares parsed field values, treating NaN as equal to NaN (a
// block that already holds a NaN must still verify).
func valuesEqual(a, b any) bool {
	switch left := a.(type) {
	case map[string]any:
		right, ok := b.(map[string]any)
		if !ok || len(left) != len(right) {
			return false
		}
		for key, item := range left {
			other, ok := right[key]
			if !ok || !valuesEqual(item, other) {
				return false
			}
		}
		return true
	case []any:
		right, ok := b.([]any)
		if !ok || len(left) != len(right) {
			return false
		}
		for i := range left {
			if !valuesEqual(left[i], right[i]) {
				return false
			}
		}
		return true
	case float64:
		right, ok := b.(float64)
		return ok && (left == right || (math.IsNaN(left) && math.IsNaN(right)))
	}
	return a == b
}
