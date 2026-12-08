package mutation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/Kubonsang/unity-ctx/internal/durablefs"
	"github.com/Kubonsang/unity-ctx/internal/parser"
)

var renameFile = os.Rename

// syncDirectoryFn persists a directory entry after an atomic rename. It is
// durablefs.SyncDirectory: os.Open(dir).Sync() is refused with "Access is
// denied" on Windows, which needs a directory handle opened for backup
// semantics.
var syncDirectoryFn = durablefs.SyncDirectory

type CommittedWriteError struct {
	Path string
	Err  error
}

func (e *CommittedWriteError) Error() string {
	return fmt.Sprintf("WRITE_COMMITTED path=%s err=%v", e.Path, e.Err)
}

func (e *CommittedWriteError) Unwrap() error {
	return e.Err
}

func (e *CommittedWriteError) WriteCommitted() bool {
	return true
}

type AssetSetRequest struct {
	Path  string
	HasID bool
	ID    int64
	Field string
	Value string
	// As declares the value type when the old value is ambiguous
	// (int|float|bool|string); empty infers it from the old value.
	As      string
	Rewrite bool
}

// AssetSetResult is the plan for one scalar field write.
type AssetSetResult = ScalarSetResult

func PlanAssetSet(input []byte, blocks []parser.Block, req AssetSetRequest) (AssetSetResult, error) {
	if err := validateAssetMutationPath(req.Path); err != nil {
		return AssetSetResult{}, err
	}

	target, err := resolveAssetTarget(blocks, req)
	if err != nil {
		return AssetSetResult{}, err
	}

	return planScalarSet(input, target, req.Field, req.Value, req.As, req.Rewrite)
}

func validateAssetMutationPath(path string) error {
	kind := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	if kind == ".asset" || kind == ".mat" {
		return nil
	}
	if kind == "" {
		kind = "unknown"
	}

	return fmt.Errorf("UNSUPPORTED_FILE_KIND kind=%s allowed=.asset,.mat", kind)
}

func WriteWithBackup(path string, updated []byte) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}

	original, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	backupPath := BackupPath(path)
	mode := info.Mode().Perm()
	if err := writeFileAtomically(backupPath, original, mode); err != nil {
		// The backup was renamed into place but may not survive a crash. The
		// target has not been touched, so this must not read as a committed
		// write of path: report it as a plain failure.
		var committedErr *CommittedWriteError
		if errors.As(err, &committedErr) {
			return "", fmt.Errorf("BACKUP_NOT_DURABLE backup=%s err=%v", backupPath, committedErr.Err)
		}
		return "", err
	}
	if err := writeFileAtomically(path, updated, mode); err != nil {
		var committedErr *CommittedWriteError
		if errors.As(err, &committedErr) {
			return backupPath, err
		}
		return "", err
	}

	return backupPath, nil
}

// BackupPath is the sibling file a committed write saves the original bytes
// to: <file>.bak~. Unity's asset database ignores names ending in "~" (the rule
// that hides a package's Samples~ folder), so a backup beside an asset under
// Assets/ is not imported and gets no .meta file. A plain <file>.bak would be
// imported as an unknown asset, and every write would leave a stray .meta.
func BackupPath(path string) string { return path + ".bak~" }

// LegacyBackupPath is the <file>.bak name v0.9.1 and earlier wrote. restore and
// changes still read it when no <file>.bak~ exists.
func LegacyBackupPath(path string) string { return path + ".bak" }

// ExistingBackupPath returns the backup restore/changes should read: the
// current <file>.bak~ if present, else a legacy <file>.bak. When neither
// exists it returns BackupPath(path) and false.
func ExistingBackupPath(path string) (string, bool) {
	for _, candidate := range []string{BackupPath(path), LegacyBackupPath(path)} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, true
		}
	}
	return BackupPath(path), false
}

// RestoreFromBackup atomically overwrites path with the contents of backupPath,
// returning the number of bytes restored. It is the inverse of the backup
// written by WriteWithBackup, used to recover from a committed write.
func RestoreFromBackup(path, backupPath string) (int, error) {
	data, err := os.ReadFile(backupPath)
	if err != nil {
		return 0, err
	}
	mode := os.FileMode(0o644)
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode().Perm()
	}
	if err := writeFileAtomically(path, data, mode); err != nil {
		return 0, err
	}
	return len(data), nil
}

func writeFileAtomically(path string, data []byte, mode os.FileMode) (err error) {
	dir := filepath.Dir(path)
	// The leading dot hides the in-flight temp file from Unity's asset
	// database (and from a running Editor's refresh), like the "~" backup.
	pattern := "." + filepath.Base(path) + ".tmp-*"

	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return err
	}

	tempPath := file.Name()
	closed := false
	defer func() {
		if !closed {
			_ = file.Close()
		}
		if err != nil {
			_ = os.Remove(tempPath)
		}
	}()

	if err = file.Chmod(mode); err != nil {
		return err
	}
	if _, err = file.Write(data); err != nil {
		return err
	}
	if err = file.Sync(); err != nil {
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	closed = true

	if err = renameFile(tempPath, path); err != nil {
		return err
	}

	if err = syncDirectoryFn(dir); err != nil {
		return &CommittedWriteError{
			Path: path,
			Err:  err,
		}
	}

	return nil
}

func resolveAssetTarget(blocks []parser.Block, req AssetSetRequest) (parser.Block, error) {
	if req.HasID {
		for _, block := range blocks {
			if block.FileID == req.ID {
				return block, nil
			}
		}
		return parser.Block{}, fmt.Errorf("NOT_FOUND fileID=%d", req.ID)
	}

	if len(blocks) == 0 {
		return parser.Block{}, fmt.Errorf("NOT_FOUND asset_block")
	}
	if len(blocks) > 1 {
		return parser.Block{}, fmt.Errorf("NEED_RULE fileID matches=%d", len(blocks))
	}

	return blocks[0], nil
}

func renderStringScalar(raw string) string {
	if raw == "" {
		return `""`
	}
	if strings.TrimSpace(raw) != raw || strings.ContainsAny(raw, ":#{}[],&*!|>'\"%@`\\") || containsControl(raw) || startsWithBlockIndicator(raw) || looksLikeNonStringScalar(raw) {
		return strconv.Quote(raw)
	}
	return raw
}

// startsWithBlockIndicator reports a "- " or "? " (or a lone "-" / "?") start:
// written plain, YAML reads it as a sequence entry or a complex mapping key.
func startsWithBlockIndicator(raw string) bool {
	if raw == "" || (raw[0] != '-' && raw[0] != '?') {
		return false
	}
	return len(raw) == 1 || raw[1] == ' ' || raw[1] == '\t'
}

// containsControl reports a line break, tab, or other control character. Such
// a string can only be written as a double-quoted scalar with escapes; written
// plain, a raw newline would end the scalar and corrupt the block structure.
func containsControl(raw string) bool {
	for _, r := range raw {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func looksLikeNonStringScalar(raw string) bool {
	lower := strings.ToLower(raw)
	switch lower {
	case "~", "null", "true", "false", "yes", "no", "on", "off":
		return true
	}

	if _, err := strconv.ParseBool(raw); err == nil {
		return true
	}
	if _, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return true
	}
	if _, err := strconv.ParseFloat(raw, 64); err == nil {
		return true
	}

	return false
}

type preservedLine struct {
	content string
	ending  string
}

func splitPreservedLines(data []byte) []preservedLine {
	text := string(data)
	lines := make([]preservedLine, 0, strings.Count(text, "\n")+strings.Count(text, "\r")+1)
	start := 0

	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			lines = append(lines, preservedLine{content: text[start:i], ending: "\n"})
			start = i + 1
		case '\r':
			ending := "\r"
			if i+1 < len(text) && text[i+1] == '\n' {
				ending = "\r\n"
				i++
			}
			lines = append(lines, preservedLine{content: text[start : i-len(ending)+1], ending: ending})
			start = i + 1
		}
	}

	lines = append(lines, preservedLine{content: text[start:], ending: ""})
	return lines
}

func joinLines(lines []preservedLine) []byte {
	var builder strings.Builder
	for _, line := range lines {
		builder.WriteString(line.content)
		builder.WriteString(line.ending)
	}
	return []byte(builder.String())
}

func rewriteLineScalar(line string, colon int, rendered string) string {
	valueStart := colon + 1
	for valueStart < len(line) && line[valueStart] == ' ' {
		valueStart++
	}

	if valueStart < len(line) {
		return line[:valueStart] + rendered
	}
	if valueStart == colon+1 {
		return line + " " + rendered
	}
	return line + rendered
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
