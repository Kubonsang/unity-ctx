package mutation

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kubonsang/unity-ctx/internal/parser"
)

func TestPlanAssetSetDryRunPreservesSourceAndReportsTypeHint(t *testing.T) {
	input := []byte("" +
		"%YAML 1.1\n" +
		"--- !u!114 &11400000\n" +
		"MonoBehaviour:\n" +
		"  m_Name: EnemyConfig\n" +
		"  maxHealth: 200\n")

	blocks, err := parser.Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	result, err := PlanAssetSet(input, blocks, AssetSetRequest{
		Path:  "enemy_config.asset",
		Field: "maxHealth",
		Value: "300",
	})
	if err != nil {
		t.Fatalf("PlanAssetSet() error = %v", err)
	}
	if string(result.UpdatedData) != string(input) {
		t.Fatal("dry-run plan should not write through to input bytes")
	}
	if result.TypeHint != "int" {
		t.Fatalf("TypeHint mismatch: got %q want %q", result.TypeHint, "int")
	}
	if result.OldValue != "200" || result.NewValue != "300" {
		t.Fatalf("value mismatch: got old=%q new=%q", result.OldValue, result.NewValue)
	}
	if !result.Changed {
		t.Fatal("Changed mismatch: got false want true")
	}
}

func TestPlanAssetSetRewriteProducesUpdatedBytes(t *testing.T) {
	input := []byte("" +
		"%YAML 1.1\n" +
		"--- !u!114 &11400000\n" +
		"MonoBehaviour:\n" +
		"  m_Name: EnemyConfig\n" +
		"  moveSpeed: 3.5\n")

	blocks, err := parser.Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	result, err := PlanAssetSet(input, blocks, AssetSetRequest{
		Path:    "enemy_config.asset",
		Field:   "moveSpeed",
		Value:   "4.0",
		Rewrite: true,
	})
	if err != nil {
		t.Fatalf("PlanAssetSet() error = %v", err)
	}
	if !strings.Contains(string(result.UpdatedData), "  moveSpeed: 4.0\n") {
		t.Fatalf("updated YAML mismatch:\n%s", string(result.UpdatedData))
	}
	if result.TypeHint != "float" {
		t.Fatalf("TypeHint mismatch: got %q want %q", result.TypeHint, "float")
	}
}

func TestPlanAssetSetRewritePreservesOriginalNewlineStyle(t *testing.T) {
	tests := []struct {
		name    string
		newline string
	}{
		{name: "crlf", newline: "\r\n"},
		{name: "cr", newline: "\r"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := []byte(strings.Join([]string{
				"%YAML 1.1",
				"--- !u!114 &11400000",
				"MonoBehaviour:",
				"  m_Name: EnemyConfig",
				"  maxHealth: 200",
				"",
			}, tc.newline))

			blocks, err := parser.Parse(input)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			result, err := PlanAssetSet(input, blocks, AssetSetRequest{
				Path:    "enemy_config.asset",
				Field:   "maxHealth",
				Value:   "300",
				Rewrite: true,
			})
			if err != nil {
				t.Fatalf("PlanAssetSet() error = %v", err)
			}

			want := []byte(strings.Join([]string{
				"%YAML 1.1",
				"--- !u!114 &11400000",
				"MonoBehaviour:",
				"  m_Name: EnemyConfig",
				"  maxHealth: 300",
				"",
			}, tc.newline))
			if string(result.UpdatedData) != string(want) {
				t.Fatalf("updated YAML mismatch:\n%q", string(result.UpdatedData))
			}
		})
	}
}

func TestPlanAssetSetMissingFieldReturnsError(t *testing.T) {
	input := []byte("" +
		"%YAML 1.1\n" +
		"--- !u!114 &11400000\n" +
		"MonoBehaviour:\n" +
		"  m_Name: EnemyConfig\n" +
		"  maxHealth: 200\n")

	blocks, err := parser.Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	_, err = PlanAssetSet(input, blocks, AssetSetRequest{
		Path:  "enemy_config.asset",
		Field: "armor",
		Value: "300",
	})
	if err == nil {
		t.Fatal("expected PlanAssetSet() to reject missing field")
	}
	if got := err.Error(); got != "FIELD_NOT_FOUND field=armor" {
		t.Fatalf("error mismatch: got %q want %q", got, "FIELD_NOT_FOUND field=armor")
	}
}

func TestPlanAssetSetUsesExplicitIDTarget(t *testing.T) {
	input := []byte("" +
		"%YAML 1.1\n" +
		"--- !u!114 &11400000\n" +
		"MonoBehaviour:\n" +
		"  m_Name: ConfigA\n" +
		"  maxHealth: 200\n" +
		"--- !u!114 &11400001\n" +
		"MonoBehaviour:\n" +
		"  m_Name: ConfigB\n" +
		"  maxHealth: 350\n")

	blocks, err := parser.Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	result, err := PlanAssetSet(input, blocks, AssetSetRequest{
		Path:    "multi.asset",
		HasID:   true,
		ID:      11400001,
		Field:   "maxHealth",
		Value:   "400",
		Rewrite: true,
	})
	if err != nil {
		t.Fatalf("PlanAssetSet() error = %v", err)
	}
	want := "" +
		"%YAML 1.1\n" +
		"--- !u!114 &11400000\n" +
		"MonoBehaviour:\n" +
		"  m_Name: ConfigA\n" +
		"  maxHealth: 200\n" +
		"--- !u!114 &11400001\n" +
		"MonoBehaviour:\n" +
		"  m_Name: ConfigB\n" +
		"  maxHealth: 400\n"
	if string(result.UpdatedData) != want {
		t.Fatalf("updated YAML mismatch:\n%s", string(result.UpdatedData))
	}
	if result.OldValue != "350" {
		t.Fatalf("OldValue mismatch: got %q want %q", result.OldValue, "350")
	}
}

func TestPlanAssetSetUnchangedValueKeepsBytes(t *testing.T) {
	input := []byte("" +
		"%YAML 1.1\n" +
		"--- !u!114 &11400000\n" +
		"MonoBehaviour:\n" +
		"  m_Name: EnemyConfig\n" +
		"  maxHealth: 200\n")

	blocks, err := parser.Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	result, err := PlanAssetSet(input, blocks, AssetSetRequest{
		Path:  "enemy_config.asset",
		Field: "maxHealth",
		Value: "200",
	})
	if err != nil {
		t.Fatalf("PlanAssetSet() error = %v", err)
	}
	if string(result.UpdatedData) != string(input) {
		t.Fatal("unchanged update should preserve bytes")
	}
	if result.Changed {
		t.Fatal("Changed mismatch: got true want false")
	}
}

func TestPlanAssetSetUnchangedFloatUsesRenderedSourceValue(t *testing.T) {
	input := []byte("" +
		"%YAML 1.1\n" +
		"--- !u!114 &11400000\n" +
		"MonoBehaviour:\n" +
		"  m_Name: EnemyConfig\n" +
		"  moveSpeed: 4.0\n")

	blocks, err := parser.Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	result, err := PlanAssetSet(input, blocks, AssetSetRequest{
		Path:    "enemy_config.asset",
		Field:   "moveSpeed",
		Value:   "4.00",
		Rewrite: true,
	})
	if err != nil {
		t.Fatalf("PlanAssetSet() error = %v", err)
	}
	if result.Changed {
		t.Fatal("Changed mismatch: got true want false")
	}
	if result.NewValue != "4.0" {
		t.Fatalf("NewValue mismatch: got %q want %q", result.NewValue, "4.0")
	}
	if string(result.UpdatedData) != string(input) {
		t.Fatal("unchanged float update should preserve bytes")
	}
}

func TestWriteWithBackupCreatesBackupAndWritesUpdatedBytes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "enemy_config.asset")
	original := []byte("%YAML 1.1\n--- !u!114 &11400000\nMonoBehaviour:\n  maxHealth: 200\n")
	updated := []byte("%YAML 1.1\n--- !u!114 &11400000\nMonoBehaviour:\n  maxHealth: 300\n")

	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	backupPath, err := WriteWithBackup(path, updated)
	if err != nil {
		t.Fatalf("WriteWithBackup() error = %v", err)
	}
	if backupPath != path+".bak~" {
		t.Fatalf("backup path mismatch: got %q want %q", backupPath, path+".bak~")
	}

	gotOriginal, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("ReadFile(backup) error = %v", err)
	}
	if string(gotOriginal) != string(original) {
		t.Fatalf("backup contents mismatch:\n%s", string(gotOriginal))
	}

	gotUpdated, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(path) error = %v", err)
	}
	if string(gotUpdated) != string(updated) {
		t.Fatalf("updated contents mismatch:\n%s", string(gotUpdated))
	}
}

func TestWriteWithBackupRenameFailureKeepsOriginalAndCleansTempFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "enemy_config.asset")
	original := []byte("%YAML 1.1\n--- !u!114 &11400000\nMonoBehaviour:\n  maxHealth: 200\n")
	updated := []byte("%YAML 1.1\n--- !u!114 &11400000\nMonoBehaviour:\n  maxHealth: 300\n")

	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	originalRename := renameFile
	renameFile = func(oldPath, newPath string) error {
		if newPath == path {
			return errors.New("rename blocked")
		}
		return originalRename(oldPath, newPath)
	}
	t.Cleanup(func() {
		renameFile = originalRename
	})

	backupPath, err := WriteWithBackup(path, updated)
	if err == nil {
		t.Fatal("expected WriteWithBackup() to fail when rename fails")
	}
	if backupPath != "" {
		t.Fatalf("backup path mismatch on error: got %q want empty", backupPath)
	}

	gotOriginal, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("ReadFile(path) error = %v", readErr)
	}
	if string(gotOriginal) != string(original) {
		t.Fatalf("original file changed on rename failure:\n%s", string(gotOriginal))
	}

	gotBackup, readErr := os.ReadFile(path + ".bak~")
	if readErr != nil {
		t.Fatalf("ReadFile(backup) error = %v", readErr)
	}
	if string(gotBackup) != string(original) {
		t.Fatalf("backup contents mismatch:\n%s", string(gotBackup))
	}

	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatalf("ReadDir() error = %v", readErr)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if got := strings.Join(names, ","); got != "enemy_config.asset,enemy_config.asset.bak~" &&
		got != "enemy_config.asset.bak~,enemy_config.asset" {
		t.Fatalf("unexpected directory contents after failed write: %q", got)
	}
}

// Files a write leaves beside an asset must be invisible to Unity's asset
// database: a backup ends in "~" and the in-flight temp file starts with ".",
// so neither is imported (and neither gets a stray .meta) under Assets/.
func TestWriteWithBackupLeavesOnlyUnityIgnoredFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "enemy_config.asset")
	if err := os.WriteFile(path, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var tempNames []string
	originalRename := renameFile
	renameFile = func(oldPath, newPath string) error {
		tempNames = append(tempNames, filepath.Base(oldPath))
		return originalRename(oldPath, newPath)
	}
	t.Cleanup(func() { renameFile = originalRename })

	backupPath, err := WriteWithBackup(path, []byte("b\n"))
	if err != nil {
		t.Fatalf("WriteWithBackup() error = %v", err)
	}
	if !strings.HasSuffix(backupPath, "~") {
		t.Fatalf("backup %q does not end in ~", backupPath)
	}
	if len(tempNames) != 2 {
		t.Fatalf("expected 2 atomic renames, got %v", tempNames)
	}
	for _, name := range tempNames {
		if !strings.HasPrefix(name, ".") {
			t.Fatalf("temp file %q is not dot-prefixed", name)
		}
	}
}

func TestWriteWithBackupSyncFailureReportsCommittedWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "enemy_config.asset")
	original := []byte("%YAML 1.1\n--- !u!114 &11400000\nMonoBehaviour:\n  maxHealth: 200\n")
	updated := []byte("%YAML 1.1\n--- !u!114 &11400000\nMonoBehaviour:\n  maxHealth: 300\n")

	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	originalSyncDirectory := syncDirectoryFn
	syncCalls := 0
	syncDirectoryFn = func(path string) error {
		syncCalls++
		if syncCalls == 2 {
			return errors.New("directory sync blocked")
		}
		return originalSyncDirectory(path)
	}
	t.Cleanup(func() {
		syncDirectoryFn = originalSyncDirectory
	})

	backupPath, err := WriteWithBackup(path, updated)
	if err == nil {
		t.Fatal("expected WriteWithBackup() to fail when directory sync fails")
	}
	if backupPath != path+".bak~" {
		t.Fatalf("backup path mismatch: got %q want %q", backupPath, path+".bak~")
	}

	var committedErr *CommittedWriteError
	if !errors.As(err, &committedErr) {
		t.Fatalf("error type mismatch: got %T want *CommittedWriteError", err)
	}
	if !committedErr.WriteCommitted() {
		t.Fatal("WriteCommitted mismatch: got false want true")
	}
	if committedErr.Path != path {
		t.Fatalf("committed path mismatch: got %q want %q", committedErr.Path, path)
	}

	gotUpdated, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("ReadFile(path) error = %v", readErr)
	}
	if string(gotUpdated) != string(updated) {
		t.Fatalf("updated contents mismatch:\n%s", string(gotUpdated))
	}

	gotBackup, readErr := os.ReadFile(backupPath)
	if readErr != nil {
		t.Fatalf("ReadFile(backup) error = %v", readErr)
	}
	if string(gotBackup) != string(original) {
		t.Fatalf("backup contents mismatch:\n%s", string(gotBackup))
	}
}

func TestWriteWithBackupBackupSyncFailureLeavesTargetUntouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "enemy_config.asset")
	original := []byte("%YAML 1.1\n--- !u!114 &11400000\nMonoBehaviour:\n  maxHealth: 200\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}

	originalSyncDirectory := syncDirectoryFn
	syncDirectoryFn = func(string) error { return errors.New("directory sync blocked") }
	t.Cleanup(func() { syncDirectoryFn = originalSyncDirectory })

	backupPath, err := WriteWithBackup(path, []byte("%YAML 1.1\n--- !u!114 &11400000\nMonoBehaviour:\n  maxHealth: 300\n"))
	want := "BACKUP_NOT_DURABLE backup=" + path + ".bak~ err=directory sync blocked"
	if err == nil || err.Error() != want || backupPath != "" {
		t.Fatalf("WriteWithBackup() = %q, %v; want \"\", %s", backupPath, err, want)
	}
	// The caller must not report the target as written: it was not.
	var committedErr *CommittedWriteError
	if errors.As(err, &committedErr) {
		t.Fatalf("a backup that is not durable must not read as a committed write: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != string(original) {
		t.Fatalf("target was modified:\n%s", got)
	}
}

func TestPlanAssetSetRewriteAllowsMaterialFiles(t *testing.T) {
	input := []byte("" +
		"%YAML 1.1\n" +
		"%TAG !u! tag:unity3d.com,2011:\n" +
		"--- !u!21 &2100000\n" +
		"Material:\n" +
		"  m_Name: Stone\n" +
		"  m_CustomRenderQueue: -1\n")

	blocks, err := parser.Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	result, err := PlanAssetSet(input, blocks, AssetSetRequest{
		Path:    "material.mat",
		Field:   "m_CustomRenderQueue",
		Value:   "2500",
		Rewrite: true,
	})
	if err != nil {
		t.Fatalf("PlanAssetSet() error = %v", err)
	}
	if !strings.Contains(string(result.UpdatedData), "  m_CustomRenderQueue: 2500\n") {
		t.Fatalf("updated YAML mismatch:\n%s", string(result.UpdatedData))
	}
	if result.TypeHint != "int" {
		t.Fatalf("TypeHint mismatch: got %q want %q", result.TypeHint, "int")
	}
}

func TestPlanAssetSetRejectsUnsupportedFileKind(t *testing.T) {
	input := []byte("" +
		"%YAML 1.1\n" +
		"--- !u!114 &11400000\n" +
		"MonoBehaviour:\n" +
		"  m_Name: EnemyConfig\n" +
		"  maxHealth: 200\n")

	blocks, err := parser.Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	_, err = PlanAssetSet(input, blocks, AssetSetRequest{
		Path:  "enemy.prefab",
		Field: "maxHealth",
		Value: "300",
	})
	if err == nil {
		t.Fatal("expected PlanAssetSet() to reject unsupported file kinds")
	}
	if got := err.Error(); got != "UNSUPPORTED_FILE_KIND kind=.prefab allowed=.asset,.mat" {
		t.Fatalf("error mismatch: got %q want %q", got, "UNSUPPORTED_FILE_KIND kind=.prefab allowed=.asset,.mat")
	}
}

func TestPlanAssetSetRewriteStringLookingScalarsStayStrings(t *testing.T) {
	tests := []struct {
		name         string
		value        string
		wantRendered string
	}{
		{name: "bool true", value: "true", wantRendered: `"true"`},
		{name: "bool false", value: "false", wantRendered: `"false"`},
		{name: "int", value: "123", wantRendered: `"123"`},
		{name: "float", value: "3.5", wantRendered: `"3.5"`},
		{name: "quoted", value: `say "hi"`, wantRendered: `"say \"hi\""`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := []byte("" +
				"%YAML 1.1\n" +
				"--- !u!114 &11400000\n" +
				"MonoBehaviour:\n" +
				"  m_Name: EnemyConfig\n" +
				"  label: starter\n")

			blocks, err := parser.Parse(input)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			result, err := PlanAssetSet(input, blocks, AssetSetRequest{
				Path:    "enemy_config.asset",
				Field:   "label",
				Value:   tc.value,
				Rewrite: true,
			})
			if err != nil {
				t.Fatalf("PlanAssetSet() error = %v", err)
			}
			if result.TypeHint != "string" {
				t.Fatalf("TypeHint mismatch: got %q want %q", result.TypeHint, "string")
			}
			if result.NewValue != tc.wantRendered {
				t.Fatalf("NewValue mismatch: got %q want %q", result.NewValue, tc.wantRendered)
			}
			if !strings.Contains(string(result.UpdatedData), "  label: "+tc.wantRendered+"\n") {
				t.Fatalf("updated YAML mismatch:\n%s", string(result.UpdatedData))
			}

			updatedBlocks, err := parser.Parse(result.UpdatedData)
			if err != nil {
				t.Fatalf("Parse(updated) error = %v", err)
			}
			gotValue, ok := updatedBlocks[0].Fields["label"]
			if !ok {
				t.Fatal("updated field missing")
			}
			gotString, ok := gotValue.(string)
			if !ok {
				t.Fatalf("updated field type mismatch: got %T want string", gotValue)
			}
			if gotString != tc.value {
				t.Fatalf("updated field value mismatch: got %q want %q", gotString, tc.value)
			}
		})
	}
}

func TestPlanAssetSetRewriteAllowsEmptyStringScalarFields(t *testing.T) {
	tests := []struct {
		name      string
		field     string
		inputLine string
		value     string
		wantLine  string
	}{
		{
			name:      "label",
			field:     "label",
			inputLine: "  label:",
			value:     "starter",
			wantLine:  "  label: starter\n",
		},
		{
			name:      "m_Name",
			field:     "m_Name",
			inputLine: "  m_Name:",
			value:     "EnemyConfig",
			wantLine:  "  m_Name: EnemyConfig\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := []byte("" +
				"%YAML 1.1\n" +
				"--- !u!114 &11400000\n" +
				"MonoBehaviour:\n" +
				tc.inputLine + "\n" +
				"  maxHealth: 200\n")

			blocks, err := parser.Parse(input)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			result, err := PlanAssetSet(input, blocks, AssetSetRequest{
				Path:    "enemy_config.asset",
				Field:   tc.field,
				Value:   tc.value,
				Rewrite: true,
			})
			if err != nil {
				t.Fatalf("PlanAssetSet() error = %v", err)
			}
			if result.TypeHint != "string" {
				t.Fatalf("TypeHint mismatch: got %q want %q", result.TypeHint, "string")
			}
			if !strings.Contains(string(result.UpdatedData), tc.wantLine) {
				t.Fatalf("updated YAML mismatch:\n%s", string(result.UpdatedData))
			}
		})
	}
}

// Unity wraps long string scalars onto deeper-indented continuation lines.
// Rewriting only the key line used to leave those lines behind, silently
// splicing them onto the new value (plain) or leaving a stray closing quote
// (double-quoted) while verification still reported success.
func TestPlanAssetSetRewriteReplacesWholeMultilineScalar(t *testing.T) {
	cases := []struct {
		name   string
		ending string
		field  string
		value  string
		want   string
	}{
		{"plain", "\n", "tagline", "Short", "  tagline: Short\n"},
		{"double-quoted", "\n", "lore", "New lore", "  lore: New lore\n"},
		{"plain-crlf", "\r\n", "tagline", "Short", "  tagline: Short\r\n"},
		{"newline-value", "\n", "tagline", "a\nb", "  tagline: \"a\\nb\"\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.ending
			input := []byte("%YAML 1.1" + e +
				"--- !u!114 &11400000" + e +
				"MonoBehaviour:" + e +
				"  m_Name: Items" + e +
				"  tagline: A sturdy blade forged in the northern mountains. It has seen many" + e +
				"    battles and still holds a keen edge." + e +
				"  lore: \"Line one\\nLine two keeps going" + e +
				"    until Unity wraps it\"" + e +
				"  after: 7" + e)

			blocks, err := parser.Parse(input)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			result, err := PlanAssetSet(input, blocks, AssetSetRequest{
				Path:    "items.asset",
				Field:   tc.field,
				Value:   tc.value,
				Rewrite: true,
			})
			if err != nil {
				t.Fatalf("PlanAssetSet() error = %v", err)
			}

			updated := string(result.UpdatedData)
			if !strings.Contains(updated, tc.want) {
				t.Fatalf("rewritten line missing %q in:\n%s", tc.want, updated)
			}
			if strings.Contains(updated, "keen edge") == (tc.field == "tagline") {
				t.Fatalf("tagline continuation handling wrong:\n%s", updated)
			}
			if strings.Contains(updated, "until Unity wraps it") == (tc.field == "lore") {
				t.Fatalf("lore continuation handling wrong:\n%s", updated)
			}
			if !strings.HasSuffix(updated, "  after: 7"+e) {
				t.Fatalf("sibling after the scalar was disturbed:\n%s", updated)
			}

			reparsed, err := parser.Parse(result.UpdatedData)
			if err != nil {
				t.Fatalf("re-Parse() error = %v", err)
			}
			if got := reparsed[0].Fields[tc.field]; got != tc.value {
				t.Fatalf("re-read value mismatch: got %#v want %#v", got, tc.value)
			}
			if got := reparsed[0].Fields["after"]; got != int64(7) {
				t.Fatalf("sibling value mismatch: got %#v", got)
			}
		})
	}
}

func TestCoerceScalarDeclaredTypes(t *testing.T) {
	cases := []struct {
		name     string
		old      any
		raw, as  string
		rendered string
		hint     string
		changed  bool
		verify   string
		err      string
	}{
		{name: "whole float stored as int needs --as", old: int64(5), raw: "5.5", err: `TYPE_MISMATCH type_hint=int value="5.5" hint="Unity writes whole-number floats as integers; if the C# field is a float, retry with --as float"`},
		{name: "as float widens int-looking value", old: int64(5), raw: "5.5", as: "float", rendered: "5.5", hint: "float", changed: true, verify: "5.5"},
		{name: "as float on float", old: 3.5, raw: "3.5", as: "float", rendered: "3.5", hint: "float", changed: false, verify: "3.5"},
		{name: "as float rejects string field", old: "abc", raw: "1.5", as: "float", err: `TYPE_MISMATCH as=float field_type=string value="1.5"`},
		{name: "bool stored as 0/1 needs --as", old: int64(0), raw: "true", err: `TYPE_MISMATCH type_hint=int value="true" hint="Unity writes bools as 0/1; if the C# field is a bool, retry with --as bool (or --value 0|1)"`},
		{name: "as bool writes unity 1", old: int64(0), raw: "true", as: "bool", rendered: "1", hint: "bool", changed: true, verify: "1"},
		{name: "as bool unchanged", old: int64(1), raw: "true", as: "bool", rendered: "1", hint: "bool", changed: false, verify: "1"},
		{name: "as bool refuses non 0/1", old: int64(7), raw: "true", as: "bool", err: "TYPE_MISMATCH as=bool old=7 reason=not_0_or_1"},
		{name: "as string replaces numeric-looking", old: int64(2), raw: "2.0a", as: "string", rendered: "2.0a", hint: "string", changed: true, verify: "2.0a"},
		{name: "as string quotes numeric text", old: int64(2), raw: "3", as: "string", rendered: `"3"`, hint: "string", changed: true, verify: "3"},
		{name: "as int on float refused", old: 1.5, raw: "2", as: "int", err: `TYPE_MISMATCH as=int field_type=float value="2"`},
		{name: "plain int mismatch has no hint", old: int64(5), raw: "abc", err: `TYPE_MISMATCH type_hint=int value="abc"`},
		{name: "invalid as", old: int64(5), raw: "1", as: "double", err: `INVALID_AS as="double" allowed=int,float,bool,string`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := coerceScalar(tc.old, tc.raw, tc.as)
			if tc.err != "" {
				if err == nil || err.Error() != tc.err {
					t.Fatalf("error mismatch: got %v want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.rendered != tc.rendered || got.typeHint != tc.hint || got.changed != tc.changed || got.verify != tc.verify {
				t.Fatalf("got %+v want rendered=%q hint=%q changed=%v verify=%q", got, tc.rendered, tc.hint, tc.changed, tc.verify)
			}
		})
	}
}
