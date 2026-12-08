package mutation

import (
	"fmt"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/document"
	"github.com/Kubonsang/unity-ctx/internal/parser"
)

// fieldLocation is where a field path's scalar value text sits in the file.
// It mirrors how internal/parser reads the same text, so that the value the
// reader resolves for a path is the value the writer rewrites.
type fieldLocation struct {
	line int
	// valueStart is the byte offset in the line where the value text begins.
	valueStart int
	// valueEnd is the exclusive end of a flow-mapping member's value token
	// ({x: 0, y: 1.5}). It is -1 for a block value, which runs to the end of
	// the line and may continue on lines indented deeper than ownerIndent.
	valueEnd    int
	ownerIndent int
	// colon is the key's colon on a `key: value` line, -1 for a sequence item
	// (`- value`) or a flow-mapping member.
	colon int
}

func (loc fieldLocation) inFlow() bool { return loc.valueEnd >= 0 }

type yamlNodeKind int

const (
	blockMapNode yamlNodeKind = iota
	blockSeqNode
	flowMapNode
)

type yamlNode struct {
	kind yamlNodeKind
	// Block nodes cover the lines [start, end). indent is a mapping's key
	// column or a sequence's dash column.
	start, end, indent int
	// itemLine is the `- key: value` line that opens a mapping inside a
	// sequence item (its first key shares the line with the dash), else -1.
	itemLine int
	// A flow mapping opens with '{' at column col of line.
	line, col int
}

// locateField finds the value text for a dotted field path inside block.
// Segments name mapping keys; a canonical non-negative integer segment
// indexes a block sequence (items.1.price). A path may end inside an inline
// flow mapping (spawnOffset.y, m_Color.r). Only a flow mapping written on a
// single line is located: a wrapped one is refused rather than guessed at.
func locateField(lines []preservedLine, block parser.Block, fieldPath string) (fieldLocation, error) {
	loc, child, err := locatePath(lines, block, fieldPath)
	if err != nil {
		return fieldLocation{}, err
	}
	if child != nil {
		return fieldLocation{}, fmt.Errorf("FIELD_NOT_SCALAR field=%s", fieldPath)
	}
	return loc, nil
}

// findFieldLine returns the `key:` line of the block-mapping entry a field
// path names, whatever its value is (scalar, flow mapping, or nested block).
func findFieldLine(lines []preservedLine, block parser.Block, fieldPath string) (int, error) {
	loc, _, err := locatePath(lines, block, fieldPath)
	if err != nil {
		return 0, err
	}
	if loc.colon < 0 {
		return 0, fmt.Errorf("FIELD_NOT_REWRITABLE field=%s", fieldPath)
	}
	return loc.line, nil
}

// locateError is a locate failure; reason, when set, says why the text could
// not be located safely.
type locateError struct{ reason string }

func (e locateError) Error() string { return e.reason }

// locatePath walks fieldPath and returns the final segment's location and,
// when its value is a nested mapping or sequence, that node.
func locatePath(lines []preservedLine, block parser.Block, fieldPath string) (fieldLocation, *yamlNode, error) {
	notRewritable := fmt.Errorf("FIELD_NOT_REWRITABLE field=%s", fieldPath)

	bodyStart := block.StartLine
	bodyEnd := block.EndLine
	if bodyStart < 0 || bodyEnd > len(lines) || bodyStart >= bodyEnd {
		return fieldLocation{}, nil, notRewritable
	}

	typeLine := -1
	for i := bodyStart; i < bodyEnd; i++ {
		trimmed := strings.TrimSpace(lines[i].content)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(lines[i].content, " ") && trimmed == block.TypeName+":" {
			typeLine = i
			break
		}
	}
	if typeLine == -1 {
		return fieldLocation{}, nil, notRewritable
	}

	node := yamlNode{kind: blockMapNode, start: typeLine + 1, end: bodyEnd, indent: 2, itemLine: -1}
	parts := strings.Split(fieldPath, ".")
	for depth, part := range parts {
		var (
			loc   fieldLocation
			child *yamlNode
			err   error
		)
		switch node.kind {
		case blockMapNode:
			loc, child, err = locateMapEntry(lines, node, part)
		case blockSeqNode:
			loc, child, err = locateSeqItem(lines, node, part)
		case flowMapNode:
			loc, child, err = locateFlowMember(lines[node.line].content, node, part)
		}
		if err != nil {
			if reason := err.Error(); reason != "" {
				return fieldLocation{}, nil, fmt.Errorf("FIELD_NOT_REWRITABLE field=%s reason=%s", fieldPath, reason)
			}
			return fieldLocation{}, nil, notRewritable
		}

		if depth == len(parts)-1 {
			return loc, child, nil
		}
		if child == nil {
			return fieldLocation{}, nil, notRewritable
		}
		node = *child
	}

	return fieldLocation{}, nil, notRewritable
}

// locateMapEntry finds key in a block mapping, following parseMap: keys sit at
// exactly the mapping's indent, deeper lines belong to an earlier key, and a
// "- " line at the key indent is a Unity-style sequence under an earlier key.
func locateMapEntry(lines []preservedLine, node yamlNode, key string) (fieldLocation, *yamlNode, error) {
	for i := node.start; i < node.end; i++ {
		content := lines[i].content
		trimmed := strings.TrimSpace(content)
		if trimmed == "" {
			continue
		}

		keyCol := leadingSpaces(content)
		if i == node.itemLine {
			keyCol = keyColumn(content)
		} else {
			if keyCol < node.indent {
				break
			}
			if keyCol != node.indent || strings.HasPrefix(trimmed, "- ") {
				continue
			}
		}

		rel := strings.Index(content[keyCol:], ":")
		if rel <= 0 || strings.TrimSpace(content[keyCol:keyCol+rel]) != key {
			continue
		}

		colon := keyCol + rel
		valueStart := colon + 1
		for valueStart < len(content) && content[valueStart] == ' ' {
			valueStart++
		}
		value := strings.TrimSpace(content[valueStart:])

		loc := fieldLocation{line: i, valueStart: valueStart, valueEnd: -1, ownerIndent: keyCol, colon: colon}
		if value != "" {
			if value[0] == '{' {
				return loc, &yamlNode{kind: flowMapNode, line: i, col: valueStart}, nil
			}
			return loc, nil, nil
		}

		// A bare `key:` introduces nested content, or is an empty scalar.
		next := nextContentIndex(lines, i+1, node.end)
		if next == -1 {
			return loc, nil, nil
		}
		nextContent := lines[next].content
		nextIndent := leadingSpaces(nextContent)
		isDash := strings.HasPrefix(strings.TrimSpace(nextContent), "- ")
		if nextIndent < keyCol || (nextIndent == keyCol && !isDash) {
			return loc, nil, nil
		}

		end := next
		for ; end < node.end; end++ {
			line := lines[end].content
			if strings.TrimSpace(line) == "" {
				continue
			}
			indent := leadingSpaces(line)
			if indent < keyCol || (indent == keyCol && !strings.HasPrefix(strings.TrimSpace(line), "- ")) {
				break
			}
		}
		kind := blockMapNode
		if isDash {
			kind = blockSeqNode
		}
		return loc, &yamlNode{kind: kind, start: next, end: end, indent: nextIndent, itemLine: -1}, nil
	}

	return fieldLocation{}, nil, locateError{}
}

// locateSeqItem finds the index-th item of a block sequence, following
// parseList: items are "- " lines at exactly the dash indent, and the
// sequence ends at the first shallower line or non-dash line at that indent.
func locateSeqItem(lines []preservedLine, node yamlNode, segment string) (fieldLocation, *yamlNode, error) {
	index, ok := document.ListIndex(segment)
	if !ok {
		return fieldLocation{}, nil, locateError{reason: "expected_list_index"}
	}

	count := -1
	for i := node.start; i < node.end; i++ {
		content := lines[i].content
		trimmed := strings.TrimSpace(content)
		if trimmed == "" {
			continue
		}
		indent := leadingSpaces(content)
		if indent < node.indent || (indent == node.indent && !strings.HasPrefix(trimmed, "- ")) {
			break
		}
		if indent != node.indent {
			continue
		}
		count++
		if count != index {
			continue
		}

		end := i + 1
		for ; end < node.end; end++ {
			line := lines[end].content
			if strings.TrimSpace(line) != "" && leadingSpaces(line) <= node.indent {
				break
			}
		}

		valueStart := keyColumn(content)
		itemText := strings.TrimSpace(content[valueStart:])
		if parser.IsScalarListItem(itemText) {
			if itemText[0] == '{' {
				return fieldLocation{line: i, colon: -1}, &yamlNode{kind: flowMapNode, line: i, col: valueStart}, nil
			}
			return fieldLocation{line: i, valueStart: valueStart, valueEnd: -1, ownerIndent: indent, colon: -1}, nil, nil
		}
		return fieldLocation{line: i, colon: -1}, &yamlNode{kind: blockMapNode, start: i, end: end, indent: valueStart, itemLine: i}, nil
	}

	return fieldLocation{}, nil, locateError{}
}

// locateFlowMember finds key inside a single-line flow mapping that opens at
// node.col: `{x: 0, y: 1.5, z: 0}`. Only the member's value token is located;
// braces, separators and every other member stay untouched.
func locateFlowMember(content string, node yamlNode, key string) (fieldLocation, *yamlNode, error) {
	text := content[node.col:]
	closeIdx := matchFlowClose(text)
	if closeIdx == -1 {
		return fieldLocation{}, nil, locateError{reason: "multiline_flow_mapping"}
	}

	for _, span := range flowEntrySpans(text, 1, closeIdx) {
		entry := text[span[0]:span[1]]
		rel := strings.Index(entry, ":")
		if rel <= 0 || strings.TrimSpace(entry[:rel]) != key {
			continue
		}
		start := span[0] + rel + 1
		end := span[1]
		for start < end && text[start] == ' ' {
			start++
		}
		for end > start && text[end-1] == ' ' {
			end--
		}
		if start == end {
			return fieldLocation{}, nil, locateError{reason: "empty_flow_value"}
		}
		if text[start] == '{' {
			return fieldLocation{line: node.line, colon: -1}, &yamlNode{kind: flowMapNode, line: node.line, col: node.col + start}, nil
		}
		return fieldLocation{line: node.line, valueStart: node.col + start, valueEnd: node.col + end, colon: -1}, nil, nil
	}

	return fieldLocation{}, nil, locateError{}
}

// matchFlowClose returns the index of the '}' closing the flow mapping that
// opens at text[0], skipping quoted scalars; -1 when it does not close on
// this line.
func matchFlowClose(text string) int {
	if text == "" || text[0] != '{' {
		return -1
	}
	depth := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '"':
			i = skipDoubleQuoted(text, i)
		case '\'':
			i = skipSingleQuoted(text, i)
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				if text[i] != '}' {
					return -1
				}
				return i
			}
		}
		if i < 0 {
			return -1
		}
	}
	return -1
}

// flowEntrySpans splits text[open:close] on top-level commas and returns each
// entry's [start, end) span in text coordinates.
func flowEntrySpans(text string, open, close int) [][2]int {
	var spans [][2]int
	depth := 0
	start := open
	for i := open; i < close; i++ {
		switch text[i] {
		case '"':
			i = skipDoubleQuoted(text, i)
		case '\'':
			i = skipSingleQuoted(text, i)
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case ',':
			if depth == 0 {
				spans = append(spans, [2]int{start, i})
				start = i + 1
			}
		}
		if i < 0 {
			return nil
		}
	}
	if strings.TrimSpace(text[start:close]) != "" {
		spans = append(spans, [2]int{start, close})
	}
	return spans
}

// skipDoubleQuoted returns the index of the quote closing the double-quoted
// scalar that opens at text[open], or -1 if it does not close.
func skipDoubleQuoted(text string, open int) int {
	for i := open + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

// skipSingleQuoted is skipDoubleQuoted for a single-quoted scalar, where ”
// is an escaped quote.
func skipSingleQuoted(text string, open int) int {
	for i := open + 1; i < len(text); i++ {
		if text[i] != '\'' {
			continue
		}
		if i+1 < len(text) && text[i+1] == '\'' {
			i++
			continue
		}
		return i
	}
	return -1
}

func nextContentIndex(lines []preservedLine, start, limit int) int {
	for i := start; i < limit; i++ {
		if strings.TrimSpace(lines[i].content) != "" {
			return i
		}
	}
	return -1
}
