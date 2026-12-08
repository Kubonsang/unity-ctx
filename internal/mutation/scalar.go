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
	Field       string
	OldValue    string
	NewValue    string
	TypeHint    string
	Changed     bool
	UpdatedData []byte
}

// planScalarSet is the namespace-independent core of every set: resolve the
// field on the already-chosen target block, coerce the new value to the old
// value's type, and (when rewrite is set) produce the candidate bytes.
func planScalarSet(input []byte, target parser.Block, field, value string, rewrite bool) (ScalarSetResult, error) {
	oldValue, ok := document.ResolveField(target.Fields, field)
	if !ok {
		return ScalarSetResult{}, fmt.Errorf("FIELD_NOT_FOUND field=%s", field)
	}

	newScalar, typeHint, changed, err := coerceScalar(oldValue, value)
	if err != nil {
		return ScalarSetResult{}, err
	}

	updated := cloneBytes(input)
	if !changed {
		newScalar = renderedScalarValue(input, target, field, formatValue(oldValue))
	}
	if rewrite && changed {
		updated, err = rewriteScalarField(input, target, field, newScalar)
		if err != nil {
			return ScalarSetResult{}, err
		}
	}

	return ScalarSetResult{
		Field:       field,
		OldValue:    formatValue(oldValue),
		NewValue:    newScalar,
		TypeHint:    typeHint,
		Changed:     changed,
		UpdatedData: updated,
	}, nil
}

func coerceScalar(oldValue any, raw string) (string, string, bool, error) {
	value := strings.TrimSpace(raw)

	switch typed := oldValue.(type) {
	case int64:
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return "", "", false, fmt.Errorf("TYPE_MISMATCH type_hint=int value=%q", raw)
		}
		return strconv.FormatInt(parsed, 10), "int", parsed != typed, nil
	case float64:
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return "", "", false, fmt.Errorf("TYPE_MISMATCH type_hint=float value=%q", raw)
		}
		return value, "float", parsed != typed, nil
	case bool:
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return "", "", false, fmt.Errorf("TYPE_MISMATCH type_hint=bool value=%q", raw)
		}
		rendered := strconv.FormatBool(parsed)
		return rendered, "bool", parsed != typed, nil
	case string:
		rendered := renderStringScalar(raw)
		return rendered, "string", typed != raw, nil
	default:
		return "", "", false, fmt.Errorf("FIELD_NOT_SCALAR field_type=%T", oldValue)
	}
}

func rewriteScalarField(input []byte, block parser.Block, fieldPath, rendered string) ([]byte, error) {
	lines := splitPreservedLines(input)
	lineIndex, err := findFieldLine(lines, block, fieldPath)
	if err != nil {
		return nil, err
	}

	line := lines[lineIndex].content
	colon := strings.Index(line, ":")
	if colon == -1 {
		return nil, fmt.Errorf("FIELD_NOT_REWRITABLE field=%s", fieldPath)
	}

	// A scalar Unity wrapped across lines must be replaced as a whole: leaving
	// its continuation lines behind would silently splice them onto the new
	// value (or leave a dangling closing quote).
	end := scalarContinuationEnd(lines, lineIndex)
	lines[lineIndex].content = rewriteLineScalar(line, colon, rendered)
	if end > lineIndex+1 {
		lines[lineIndex].ending = lines[end-1].ending
		lines = append(lines[:lineIndex+1], lines[end:]...)
	}
	return joinLines(lines), nil
}

// scalarContinuationEnd returns the exclusive end of the lines that belong to
// the inline scalar on lines[index] (index+1 when it is a single line). Only a
// key that carries an inline value can have continuation lines; a bare `key:`
// introduces nested content instead.
func scalarContinuationEnd(lines []preservedLine, index int) int {
	line := lines[index].content
	colon := strings.Index(line, ":")
	if colon == -1 || strings.TrimSpace(line[colon+1:]) == "" {
		return index + 1
	}
	contents := make([]string, len(lines))
	for i := range lines {
		contents[i] = lines[i].content
	}
	end := parser.ContinuationEnd(contents, index+1, keyColumn(line))
	if end < index+1 {
		return index + 1
	}
	return end
}

// keyColumn is the column of the mapping key on a `key: value` or
// `- key: value` line.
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
	lineIndex, err := findFieldLine(lines, block, fieldPath)
	if err != nil {
		return fallback
	}

	line := lines[lineIndex].content
	colon := strings.Index(line, ":")
	if colon == -1 || scalarContinuationEnd(lines, lineIndex) > lineIndex+1 {
		return fallback
	}

	return strings.TrimSpace(line[colon+1:])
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
