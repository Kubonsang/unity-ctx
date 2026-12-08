package finding

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestReasonsMatchCommandsDoc keeps the reason table in docs/COMMANDS.md and
// Reasons identical, in order: a code added to one must be added to the other.
func TestReasonsMatchCommandsDoc(t *testing.T) {
	data, err := os.ReadFile("../../docs/COMMANDS.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	start := strings.Index(doc, "<!-- reason-codes:begin -->")
	end := strings.Index(doc, "<!-- reason-codes:end -->")
	if start < 0 || end < start {
		t.Fatal("docs/COMMANDS.md has no reason-codes table markers")
	}
	row := regexp.MustCompile("(?m)^\\| `([a-z_]+)` \\|")
	var documented []string
	for _, m := range row.FindAllStringSubmatch(doc[start:end], -1) {
		documented = append(documented, m[1])
	}
	var code []string
	for _, r := range Reasons {
		code = append(code, string(r))
	}
	if strings.Join(documented, ",") != strings.Join(code, ",") {
		t.Fatalf("reason codes differ:\ndocs: %v\ncode: %v", documented, code)
	}
}
