package parser

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var headerPattern = regexp.MustCompile(`^--- !u!(\d+) &(-?\d+)(\s+stripped)?\s*$`)

type Block struct {
	ClassID    int
	FileID     int64
	TypeName   string
	Fields     map[string]any
	RawBody    string
	StartLine  int
	EndLine    int
	IsStripped bool
}

func ParseFile(path string) ([]Block, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return Parse(data)
}

func Parse(data []byte) ([]Block, error) {
	// Unity YAML is always UTF-8. Reject malformed bytes up front so callers get
	// a clear, deterministic error instead of having undecodable bytes silently
	// flow into block bodies and field values. Empty/header-only input is valid
	// (it simply yields zero blocks) and is unaffected by this check.
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("input is not valid UTF-8")
	}

	lines := splitLines(data)
	var blocks []Block

	for i := 0; i < len(lines); {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "%") {
			i++
			continue
		}

		match := headerPattern.FindStringSubmatch(line)
		if match == nil {
			return nil, fmt.Errorf("unexpected content outside block header: %q", line)
		}

		classID, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, fmt.Errorf("parse classID %q: %w", match[1], err)
		}
		fileID, err := strconv.ParseInt(match[2], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse fileID %q: %w", match[2], err)
		}

		j := i + 1
		for j < len(lines) {
			trimmed := strings.TrimSpace(lines[j])
			if headerPattern.MatchString(trimmed) {
				break
			}
			if strings.HasPrefix(trimmed, "---") {
				return nil, fmt.Errorf("unexpected block header: %q", trimmed)
			}
			j++
		}

		bodyLines := lines[i+1 : j]
		endLine := j
		if j == len(lines) {
			for endLine > i+1 && strings.TrimSpace(lines[endLine-1]) == "" {
				endLine--
			}
		}
		block := Block{
			ClassID:    classID,
			FileID:     fileID,
			Fields:     make(map[string]any),
			RawBody:    strings.Join(bodyLines, "\n"),
			StartLine:  i + 1,
			EndLine:    endLine,
			IsStripped: strings.TrimSpace(match[3]) == "stripped",
		}
		parseBody(bodyLines, &block)
		blocks = append(blocks, block)
		i = j
	}

	return blocks, nil
}

// ScanInlinePPtrs scans raw Unity YAML text for every balanced inline brace group
// `{...}` that carries a top-level `fileID` key, reporting each fileID and the
// group's optional guid via onPPtr. It reads the actual braces in the raw bytes,
// so — unlike a walk of the parsed field tree — it is independent of how the
// line/value parser happened to structure (or mangle) a PPtr. It is brace-depth
// aware (a PPtr with a nested sub-mapping, or a PPtr nested inside another flow
// map, is handled), spans newlines (multiline-flow list items), and unquotes
// 'single'/"double" keys and values. Block-style PPtrs (no braces) have no brace
// group and are NOT reported here; recover those from the parsed tree.
//
// It intentionally does NOT track quote state. YAML quoting is positional (a
// quote opens a scalar only at a value start), but a plain unquoted scalar can
// contain a literal apostrophe or quote (m_Name: Player's Gun) — tracking quote
// state on every ' / " byte would flip into a phantom "inside a string" mode and
// stop matching braces, silently dropping later PPtrs. Pure brace matching can
// only OVER-detect (a `{fileID: N}` literally inside a quoted string — which Unity
// never emits), never miss a real PPtr, so it is the safe choice for a scanner
// whose job is to never silently report "no refs".
func ScanInlinePPtrs(raw string, onPPtr func(fileID int64, guid string, hasGUID bool)) {
	var stack []int // byte offsets of unmatched '{'
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '{':
			stack = append(stack, i)
		case '}':
			if n := len(stack); n > 0 {
				open := stack[n-1]
				stack = stack[:n-1]
				fileIDs, guid, hasGUID := parseInlinePPtrBody(raw[open+1 : i])
				for _, fileID := range fileIDs {
					onPPtr(fileID, guid, hasGUID)
				}
			}
		}
	}
}

// parseInlinePPtrBody parses the inside of one brace group, splitting on
// top-level commas, and returns every fileID it carries (so a malformed
// duplicate-key group cannot silently drop one) plus the group's optional guid.
func parseInlinePPtrBody(body string) (fileIDs []int64, guid string, hasGUID bool) {
	for _, part := range splitTopLevelCommas(body) {
		key, val, found := strings.Cut(part, ":")
		if !found {
			continue
		}
		switch unquoteToken(strings.TrimSpace(key)) {
		case "fileID":
			if n, err := strconv.ParseInt(unquoteToken(strings.TrimSpace(val)), 10, 64); err == nil {
				fileIDs = append(fileIDs, n)
			}
		case "guid":
			if g := unquoteToken(strings.TrimSpace(val)); g != "" {
				guid, hasGUID = g, true
			}
		}
	}
	return fileIDs, guid, hasGUID
}

// splitTopLevelCommas splits s on commas that are not inside a nested {}/[] group.
// (No quote tracking — a PPtr field value never contains a comma, and tracking
// quotes here would inherit the same stray-apostrophe hazard as the scanner.)
func splitTopLevelCommas(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{', '[':
			depth++
		case '}', ']':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}

func unquoteToken(s string) string {
	if len(s) >= 2 {
		if (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// AsInt64 coerces a parsed scalar value (as produced by Parse) to int64. Parse
// yields integer scalars as int64 and floating scalars as float64; a plain int is
// accepted defensively. Any other type yields ok=false.
func AsInt64(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	default:
		return 0, false
	}
}

func parseBody(lines []string, block *Block) {
	typeLine := -1
	for i, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if block.TypeName == "" && !strings.HasPrefix(line, " ") && strings.HasSuffix(trimmed, ":") {
			block.TypeName = strings.TrimSuffix(trimmed, ":")
			typeLine = i
			break
		}
	}

	if typeLine == -1 {
		return
	}

	fields, _ := parseMap(lines, typeLine+1, 2)
	block.Fields = fields
}

func splitField(line string) (string, string, bool) {
	index := strings.Index(line, ":")
	if index <= 0 {
		return "", "", false
	}

	key := strings.TrimSpace(line[:index])
	value := strings.TrimSpace(line[index+1:])
	return key, value, true
}

func parseValue(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	// A trailing YAML comment after a top-level inline flow collection must not
	// defeat collection detection (e.g. `{x: 1, y: 2, z: 3}  # note`). Strip the
	// comment only for collection detection; scalar parsing below keeps the
	// original value so scalars that merely contain '#' are not altered.
	flow := strings.TrimSpace(stripTrailingComment(value))

	if flow == "[]" {
		return []any{}
	}

	if strings.HasPrefix(flow, "{") && strings.HasSuffix(flow, "}") {
		if parsed, ok := parseInlineMap(flow); ok {
			return parsed
		}
	}

	if unquoted, ok := parseQuotedString(value); ok {
		return unquoted
	}

	if integer, err := strconv.ParseInt(value, 10, 64); err == nil {
		return integer
	}

	if floating, err := strconv.ParseFloat(value, 64); err == nil {
		return floating
	}

	switch value {
	case "true":
		return true
	case "false":
		return false
	}

	return value
}

func parseMap(lines []string, start, indent int) (map[string]any, int) {
	result := make(map[string]any)
	i := start

	for i < len(lines) {
		line := strings.TrimRight(lines[i], "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}

		currentIndent := leadingSpaces(line)
		if currentIndent < indent {
			break
		}
		if currentIndent != indent || strings.HasPrefix(strings.TrimSpace(line), "- ") {
			i++
			continue
		}

		key, value, ok := splitField(strings.TrimSpace(line))
		if !ok {
			i++
			continue
		}

		if value != "" {
			end := ContinuationEnd(lines, i+1, currentIndent)
			if end > i+1 {
				value = foldScalar(value, lines[i+1:end])
			}
			result[key] = parseValue(value)
			i = end
			continue
		}

		next := nextContentLine(lines, i+1)
		if next == -1 {
			result[key] = ""
			i++
			continue
		}

		nextLine := strings.TrimRight(lines[next], "\r")
		nextIndent := leadingSpaces(nextLine)
		nextTrimmed := strings.TrimSpace(nextLine)
		if nextIndent < currentIndent || (nextIndent == currentIndent && !strings.HasPrefix(nextTrimmed, "- ")) {
			result[key] = ""
			i++
			continue
		}

		if strings.HasPrefix(nextTrimmed, "- ") {
			listIndent := nextIndent
			if listIndent < indent {
				listIndent = indent
			}
			listValue, nextIndex := parseList(lines, next, listIndent)
			result[key] = listValue
			i = nextIndex
			continue
		}

		mapValue, nextIndex := parseMap(lines, next, nextIndent)
		result[key] = mapValue
		i = nextIndex
	}

	return result, i
}

func parseList(lines []string, start, indent int) ([]any, int) {
	var result []any
	i := start

	for i < len(lines) {
		line := strings.TrimRight(lines[i], "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}

		currentIndent := leadingSpaces(line)
		if currentIndent < indent {
			break
		}
		if currentIndent == indent && !strings.HasPrefix(trimmed, "- ") {
			break
		}
		if currentIndent != indent {
			i++
			continue
		}

		itemText := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
		next := nextContentLine(lines, i+1)
		var childIndent int
		if next != -1 {
			childIndent = leadingSpaces(strings.TrimRight(lines[next], "\r"))
		}

		// A scalar or flow item (`- text`, `- "quoted`, `- {fileID: 1,`) may
		// wrap onto deeper-indented continuation lines; fold them in.
		if isScalarListItem(itemText) {
			end := ContinuationEnd(lines, i+1, currentIndent)
			if end > i+1 {
				itemText = foldScalar(itemText, lines[i+1:end])
			}
			result = append(result, parseValue(itemText))
			i = end
			continue
		}

		if looksLikeListMapEntry(itemText) {
			key, value, ok := splitField(itemText)
			if !ok {
				result = append(result, parseValue(itemText))
				i++
				continue
			}

			item := map[string]any{}
			if value != "" {
				// The first key sits at the dash column + 2; its inline value
				// continues on lines indented deeper than that key.
				end := ContinuationEnd(lines, i+1, currentIndent+2)
				if end > i+1 {
					value = foldScalar(value, lines[i+1:end])
					next = nextContentLine(lines, end)
					if next != -1 {
						childIndent = leadingSpaces(strings.TrimRight(lines[next], "\r"))
					}
				}
				item[key] = parseValue(value)
				if next != -1 && childIndent > currentIndent {
					childMap, nextIndex := parseMap(lines, next, childIndent)
					for childKey, childValue := range childMap {
						item[childKey] = childValue
					}
					result = append(result, item)
					i = nextIndex
					continue
				}
				result = append(result, item)
				i = end
				continue
			}

			if next != -1 && childIndent > currentIndent {
				var nextIndex int
				if strings.HasPrefix(strings.TrimSpace(strings.TrimRight(lines[next], "\r")), "- ") {
					item[key], nextIndex = parseList(lines, next, childIndent)
				} else {
					item[key], nextIndex = parseMap(lines, next, childIndent)
				}
				// The item's remaining keys follow the nested value at the
				// first key's column (dash + 2):
				//
				//	- spawn:
				//	    count: 3
				//	  delay: 2
				rest, restEnd := parseMap(lines, nextIndex, currentIndent+2)
				for restKey, restValue := range rest {
					item[restKey] = restValue
				}
				result = append(result, item)
				i = restEnd
				continue
			}

			item[key] = ""
			result = append(result, item)
			i++
			continue
		}

		result = append(result, parseValue(itemText))
		i++
	}

	return result, i
}

// isScalarListItem reports whether a `- ` item is a scalar or flow collection
// rather than the first entry of a block mapping. Quoted and flow items are
// recognised by their opening character so that an item whose text wraps onto
// continuation lines (and so has no closing quote/brace on this line) is still
// classified correctly.
// IsScalarListItem reports whether the text after a block sequence's "- " is a
// scalar or flow item rather than the first key of a block mapping, using the
// same rule the parser applies.
func IsScalarListItem(itemText string) bool {
	return isScalarListItem(strings.TrimSpace(itemText))
}

func isScalarListItem(itemText string) bool {
	if itemText == "" {
		return false
	}
	switch itemText[0] {
	case '"', '\'', '{', '[':
		return true
	}
	return !looksLikeListMapEntry(itemText)
}

// stripTrailingComment returns value with a top-level YAML comment removed. A
// '#' begins a comment only when it is outside any quote, outside any nested
// {}/[] flow collection, and preceded by whitespace (or at the start) — matching
// YAML's rule. A '#' inside quotes or braces (or with no preceding space, e.g.
// "a#b") is data, not a comment, and is preserved.
func stripTrailingComment(value string) string {
	inSingleQuote := false
	inDoubleQuote := false
	escaped := false
	depth := 0
	bracketDepth := 0
	prevSpace := true // start-of-value counts as preceded by whitespace

	for i, r := range value {
		if escaped {
			escaped = false
			prevSpace = false
			continue
		}

		switch r {
		case '\\':
			if inDoubleQuote {
				escaped = true
				prevSpace = false
				continue
			}
		case '\'':
			if !inDoubleQuote {
				inSingleQuote = !inSingleQuote
			}
		case '"':
			if !inSingleQuote {
				inDoubleQuote = !inDoubleQuote
			}
		case '{':
			if !inSingleQuote && !inDoubleQuote {
				depth++
			}
		case '}':
			if !inSingleQuote && !inDoubleQuote && depth > 0 {
				depth--
			}
		case '[':
			if !inSingleQuote && !inDoubleQuote {
				bracketDepth++
			}
		case ']':
			if !inSingleQuote && !inDoubleQuote && bracketDepth > 0 {
				bracketDepth--
			}
		case '#':
			if !inSingleQuote && !inDoubleQuote && depth == 0 && bracketDepth == 0 && prevSpace {
				return value[:i]
			}
		}

		prevSpace = r == ' ' || r == '\t'
	}

	return value
}

func parseInlineMap(value string) (map[string]any, bool) {
	content := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(value, "{"), "}"))
	result := make(map[string]any)
	if content == "" {
		return result, true
	}

	parts := splitInlineMapEntries(content)
	for _, part := range parts {
		key, rawValue, ok := splitField(strings.TrimSpace(part))
		if !ok {
			return nil, false
		}
		result[key] = parseValue(rawValue)
	}

	return result, true
}

func splitInlineMapEntries(content string) []string {
	var parts []string
	var current strings.Builder
	depth := 0
	bracketDepth := 0
	inSingleQuote := false
	inDoubleQuote := false
	escaped := false

	for _, r := range content {
		if escaped {
			current.WriteRune(r)
			escaped = false
			continue
		}

		switch r {
		case '\\':
			if inDoubleQuote {
				current.WriteRune(r)
				escaped = true
				continue
			}
		case '\'':
			if !inDoubleQuote {
				inSingleQuote = !inSingleQuote
			}
		case '"':
			if !inSingleQuote {
				inDoubleQuote = !inDoubleQuote
			}
		case '{':
			if !inSingleQuote && !inDoubleQuote {
				depth++
			}
		case '}':
			if !inSingleQuote && !inDoubleQuote && depth > 0 {
				depth--
			}
		case '[':
			if !inSingleQuote && !inDoubleQuote {
				bracketDepth++
			}
		case ']':
			if !inSingleQuote && !inDoubleQuote && bracketDepth > 0 {
				bracketDepth--
			}
		case ',':
			if !inSingleQuote && !inDoubleQuote && depth == 0 && bracketDepth == 0 {
				parts = append(parts, current.String())
				current.Reset()
				continue
			}
		}

		current.WriteRune(r)
	}

	if current.Len() > 0 {
		parts = append(parts, current.String())
	}

	return parts
}

func parseQuotedString(value string) (string, bool) {
	if len(value) < 2 {
		return "", false
	}

	if value[0] == '"' && value[len(value)-1] == '"' {
		return unquoteYAMLDouble(value[1 : len(value)-1]), true
	}

	if value[0] == '\'' && value[len(value)-1] == '\'' {
		return strings.ReplaceAll(value[1:len(value)-1], "''", "'"), true
	}

	return "", false
}

func splitLines(data []byte) []string {
	normalized := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	normalized = bytes.ReplaceAll(normalized, []byte("\r"), []byte("\n"))
	return strings.Split(string(normalized), "\n")
}

func nextContentLine(lines []string, start int) int {
	for i := start; i < len(lines); i++ {
		if strings.TrimSpace(strings.TrimRight(lines[i], "\r")) != "" {
			return i
		}
	}

	return -1
}

func leadingSpaces(line string) int {
	count := 0
	for _, r := range line {
		if r != ' ' {
			break
		}
		count++
	}

	return count
}

func looksLikeListMapEntry(itemText string) bool {
	return strings.Contains(itemText, ": ") || strings.HasSuffix(itemText, ":")
}
