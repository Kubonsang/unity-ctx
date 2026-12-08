package parser

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// ContinuationEnd returns the exclusive end index of the scalar continuation
// lines that follow a `key: value` (or `- value`) line whose key/item column is
// ownerIndent. In YAML a scalar written inline after a key may continue on the
// following lines as long as they are indented deeper than the key; Unity's
// emitter wraps long strings this way:
//
//	tagline: A sturdy blade forged in the northern mountains. It has seen many
//	  battles and still holds a keen edge.
//
// Blank lines inside the run belong to the scalar (they encode line breaks);
// trailing blank lines do not, so they are left to the caller. When no line
// continues the scalar the result is start.
func ContinuationEnd(lines []string, start, ownerIndent int) int {
	end := start
	for i := start; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if leadingSpaces(line) <= ownerIndent {
			break
		}
		end = i + 1
	}
	return end
}

// foldScalar joins an inline scalar's first line with its continuation lines
// following YAML's line-folding rules and returns the raw scalar text (still
// quoted, if it was quoted) ready for parseValue. A single line break between
// two non-empty lines folds to one space; each blank line folds to one "\n".
// Block scalars (`|` / `>` indicators) are resolved here directly.
func foldScalar(first string, continuation []string) string {
	first = strings.TrimSpace(first)
	if isBlockScalarIndicator(first) {
		return strconv.Quote(blockScalarContent(first, continuation))
	}

	doubleQuoted := strings.HasPrefix(first, `"`)
	var builder strings.Builder
	builder.WriteString(first)
	pendingBreak := false // a blank line was folded into "\n"
	for _, raw := range continuation {
		segment := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if segment == "" {
			builder.WriteString("\n")
			pendingBreak = true
			continue
		}
		if doubleQuoted && endsWithEscapedLineBreak(builder.String()) {
			// `\` at end of a double-quoted line escapes the break: no space.
			trimmed := builder.String()
			builder.Reset()
			builder.WriteString(trimmed[:len(trimmed)-1])
			builder.WriteString(segment)
			pendingBreak = false
			continue
		}
		if !pendingBreak {
			builder.WriteString(" ")
		}
		builder.WriteString(segment)
		pendingBreak = false
	}
	return builder.String()
}

func endsWithEscapedLineBreak(text string) bool {
	backslashes := 0
	for i := len(text) - 1; i >= 0 && text[i] == '\\'; i-- {
		backslashes++
	}
	return backslashes%2 == 1
}

func isBlockScalarIndicator(value string) bool {
	if value == "" || (value[0] != '|' && value[0] != '>') {
		return false
	}
	for _, r := range value[1:] {
		if r != '+' && r != '-' && (r < '1' || r > '9') {
			return false
		}
	}
	return len(value) <= 3
}

// blockScalarContent resolves a literal (|) or folded (>) block scalar with
// YAML's default "clip" chomping (one trailing newline), or "strip" (-) and
// "keep" (+) when indicated. Indentation is taken from the first content line.
func blockScalarContent(indicator string, continuation []string) string {
	contentIndent := -1
	var lines []string
	for _, raw := range continuation {
		line := strings.TrimRight(raw, "\r")
		if strings.TrimSpace(line) == "" {
			lines = append(lines, "")
			continue
		}
		if contentIndent == -1 {
			contentIndent = leadingSpaces(line)
		}
		if len(line) >= contentIndent {
			line = line[contentIndent:]
		}
		lines = append(lines, line)
	}

	var text string
	if indicator[0] == '|' {
		text = strings.Join(lines, "\n")
	} else {
		var builder strings.Builder
		for i, line := range lines {
			switch {
			case i == 0:
				builder.WriteString(line)
			case line == "":
				builder.WriteString("\n")
			case lines[i-1] == "":
				builder.WriteString(line)
			default:
				builder.WriteString(" ")
				builder.WriteString(line)
			}
		}
		text = builder.String()
	}

	switch {
	case strings.Contains(indicator, "-"):
		return strings.TrimRight(text, "\n")
	case strings.Contains(indicator, "+"):
		return text + "\n"
	default:
		return strings.TrimRight(text, "\n") + "\n"
	}
}

// unquoteYAMLDouble decodes the inside of a YAML double-quoted scalar. It
// implements YAML 1.1's escape set (a superset of what Unity emits: \n, \t,
// \", \\, \uXXXX ...). An unknown escape is kept verbatim rather than rejected:
// the reader must never fail on a file Unity itself accepted.
func unquoteYAMLDouble(inner string) string {
	if !strings.Contains(inner, `\`) {
		return inner
	}
	var builder strings.Builder
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if c != '\\' || i+1 >= len(inner) {
			builder.WriteByte(c)
			continue
		}
		i++
		switch e := inner[i]; e {
		case '0':
			builder.WriteByte(0)
		case 'a':
			builder.WriteByte('\a')
		case 'b':
			builder.WriteByte('\b')
		case 't', '\t':
			builder.WriteByte('\t')
		case 'n':
			builder.WriteByte('\n')
		case 'v':
			builder.WriteByte('\v')
		case 'f':
			builder.WriteByte('\f')
		case 'r':
			builder.WriteByte('\r')
		case 'e':
			builder.WriteByte(0x1b)
		case ' ', '"', '/', '\\':
			builder.WriteByte(e)
		case 'N':
			builder.WriteString("\u0085")
		case '_':
			builder.WriteString(" ")
		case 'L':
			builder.WriteString(" ")
		case 'P':
			builder.WriteString(" ")
		case 'x', 'u', 'U':
			width := map[byte]int{'x': 2, 'u': 4, 'U': 8}[e]
			if i+width < len(inner) {
				if code, err := strconv.ParseUint(inner[i+1:i+1+width], 16, 32); err == nil && utf8.ValidRune(rune(code)) {
					builder.WriteRune(rune(code))
					i += width
					continue
				}
			}
			builder.WriteByte('\\')
			builder.WriteByte(e)
		default:
			builder.WriteByte('\\')
			builder.WriteByte(e)
		}
	}
	return builder.String()
}
