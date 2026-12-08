package project

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Kubonsang/unity-ctx/internal/finding"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const lockJSON = `{
  "dependencies": {
    "com.unity.inputsystem": {"version": "1.11.2", "depth": 0, "source": "registry", "dependencies": {}, "url": "https://packages.unity.com"},
    "com.unity.modules.audio": {"version": "1.0.0", "depth": 0, "source": "builtin", "dependencies": {}},
    "com.unity.ugui": {"version": "2.0.0", "depth": 0, "source": "builtin", "dependencies": {}},
    "com.example.tools": {"version": "file:com.example.tools", "depth": 0, "source": "embedded", "dependencies": {}}
  }
}`

const manifestJSON = `{"dependencies": {"com.unity.inputsystem": "1.11.2", "com.unity.modules.audio": "1.0.0", "com.unity.ugui": "2.0.0"}}`

func TestEditorVersion(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.0.32f1\nm_EditorVersionWithRevision: 6000.0.32f1 (b2e806cf271c)\n")
	if got, err := EditorVersion(root); err != nil || got != "6000.0.32f1" {
		t.Fatalf("EditorVersion = %q, %v", got, err)
	}
	if _, err := EditorVersion(t.TempDir()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no ProjectVersion.txt: err = %v", err)
	}
}

func TestPackagesSortedFromLockFile(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Packages/packages-lock.json", lockJSON)
	got, err := Packages(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []Package{
		{Name: "com.example.tools", Version: "file:com.example.tools", Source: "embedded"},
		{Name: "com.unity.inputsystem", Version: "1.11.2", Source: "registry"},
		{Name: "com.unity.modules.audio", Version: "1.0.0", Source: "builtin"},
		{Name: "com.unity.ugui", Version: "2.0.0", Source: "builtin"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Packages =\n%+v\nwant\n%+v", got, want)
	}
}

func TestScanCoverage(t *testing.T) {
	complete := func(t *testing.T) string {
		root := t.TempDir()
		write(t, root, "Packages/packages-lock.json", lockJSON)
		write(t, root, "Packages/manifest.json", manifestJSON)
		write(t, root, "Library/PackageCache/com.unity.inputsystem@7fe2a8b2c1d0/package.json", "{}")
		write(t, root, "Library/PackageCache/com.unity.ugui@1a2b3c4d5e6f/package.json", "{}")
		return root
	}

	t.Run("every package unpacked", func(t *testing.T) {
		cov := ScanCoverage(complete(t))
		if !cov.Complete || cov.Reason != "" || cov.NotUnpacked != nil || cov.NotScanned != nil {
			t.Fatalf("coverage = %+v, want complete", cov)
		}
	})

	t.Run("registry package not unpacked", func(t *testing.T) {
		root := complete(t)
		if err := os.RemoveAll(filepath.Join(root, "Library", "PackageCache", "com.unity.inputsystem@7fe2a8b2c1d0")); err != nil {
			t.Fatal(err)
		}
		cov := ScanCoverage(root)
		if cov.Complete || cov.Reason != finding.PackageNotUnpacked || !reflect.DeepEqual(cov.NotUnpacked, []string{"com.unity.inputsystem"}) {
			t.Fatalf("coverage = %+v", cov)
		}
	})

	t.Run("no Library at all", func(t *testing.T) {
		root := complete(t)
		if err := os.RemoveAll(filepath.Join(root, "Library")); err != nil {
			t.Fatal(err)
		}
		cov := ScanCoverage(root)
		// Engine modules are not expected in the cache; the others are.
		if cov.Complete || !reflect.DeepEqual(cov.NotUnpacked, []string{"com.unity.inputsystem", "com.unity.ugui"}) {
			t.Fatalf("coverage = %+v", cov)
		}
	})

	t.Run("no lock file", func(t *testing.T) {
		root := t.TempDir()
		cov := ScanCoverage(root)
		if cov.Complete || cov.Reason != finding.CoveragePartial || !reflect.DeepEqual(cov.NotScanned, []string{"Packages/packages-lock.json"}) {
			t.Fatalf("coverage = %+v", cov)
		}
	})

	t.Run("local package outside the project", func(t *testing.T) {
		root := complete(t)
		write(t, root, "Packages/packages-lock.json", `{"dependencies": {"com.example.shared": {"version": "file:../../Shared", "depth": 0, "source": "local"}}}`)
		write(t, root, "Packages/manifest.json", `{"dependencies": {"com.example.shared": "file:../../Shared"}}`)
		cov := ScanCoverage(root)
		if cov.Complete || cov.Reason != finding.CoveragePartial || !reflect.DeepEqual(cov.NotScanned, []string{"com.example.shared"}) {
			t.Fatalf("coverage = %+v", cov)
		}
	})

	t.Run("manifest asks for a package the lock does not resolve", func(t *testing.T) {
		root := complete(t)
		write(t, root, "Packages/manifest.json", `{"dependencies": {"com.unity.inputsystem": "1.11.2", "com.unity.timeline": "1.8.7"}}`)
		cov := ScanCoverage(root)
		if cov.Complete || !reflect.DeepEqual(cov.NotScanned, []string{"com.unity.timeline"}) {
			t.Fatalf("coverage = %+v", cov)
		}
	})
}
