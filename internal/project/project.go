// Package project reads what a Unity project says about itself — its editor
// version and resolved packages — and from that how much of the project a
// file walk can see. It only reads files and never runs Unity.
package project

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/finding"
)

// EditorVersion is m_EditorVersion from ProjectSettings/ProjectVersion.txt,
// such as "6000.0.32f1".
func EditorVersion(root string) (string, error) {
	file, err := os.Open(filepath.Join(root, "ProjectSettings", "ProjectVersion.txt"))
	if err != nil {
		return "", err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if value, ok := strings.CutPrefix(scanner.Text(), "m_EditorVersion:"); ok {
			if version := strings.TrimSpace(value); version != "" {
				return version, nil
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s: no m_EditorVersion", file.Name())
}

// Package is one resolved package from Packages/packages-lock.json.
type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Source  string `json:"source"` // registry, git, builtin, embedded, local
	Depth   int    `json:"depth"`
}

// Packages lists Packages/packages-lock.json sorted by name. The error wraps
// os.ErrNotExist when the project has no lock file.
func Packages(root string) ([]Package, error) {
	data, err := os.ReadFile(filepath.Join(root, "Packages", "packages-lock.json"))
	if err != nil {
		return nil, err
	}
	var lock struct {
		Dependencies map[string]struct {
			Version string `json:"version"`
			Source  string `json:"source"`
			Depth   int    `json:"depth"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, fmt.Errorf("Packages/packages-lock.json: %w", err)
	}
	out := make([]Package, 0, len(lock.Dependencies))
	for name, dep := range lock.Dependencies {
		out = append(out, Package{Name: name, Version: dep.Version, Source: dep.Source, Depth: dep.Depth})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// manifestDependencies are the package names Packages/manifest.json asks for.
func manifestDependencies(root string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, "Packages", "manifest.json"))
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Dependencies map[string]json.RawMessage `json:"dependencies"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("Packages/manifest.json: %w", err)
	}
	names := make([]string, 0, len(manifest.Dependencies))
	for name := range manifest.Dependencies {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// Coverage says whether a walk of Assets/, Packages/ and Library/PackageCache/
// sees every asset the project's packages provide. Only a complete coverage
// lets a reader say that a GUID is declared nowhere.
type Coverage struct {
	Complete bool
	// Reason is empty when Complete, else why not: package_not_unpacked
	// when NotUnpacked is not empty, otherwise coverage_partial.
	Reason finding.Reason
	// NotUnpacked are packages that belong in Library/PackageCache but have
	// no folder there (the project was not opened in Unity since they were
	// added, or Library was deleted).
	NotUnpacked []string
	// NotScanned are what the walk cannot see at all: local packages kept
	// outside the project, packages the manifest asks for but the lock file
	// does not resolve, or a missing or unreadable lock file or manifest.
	NotScanned []string
}

// engineModulePrefix names the built-in engine modules (com.unity.modules.*).
// They are taken to ship no script assets of their own: their components are
// native classes or live in the engine's compiled assemblies. The sandbox
// ground truth records the real PackageCache of the verified editor so this
// can be checked.
const engineModulePrefix = "com.unity.modules."

// ScanCoverage works out Coverage from the lock file and Library/PackageCache.
func ScanCoverage(root string) Coverage {
	var cov Coverage
	packages, err := Packages(root)
	if err != nil {
		cov.NotScanned = append(cov.NotScanned, "Packages/packages-lock.json")
	}
	locked := make(map[string]bool, len(packages))
	cached := cachedPackages(root)
	for _, pkg := range packages {
		locked[pkg.Name] = true
		switch {
		case pkg.Source == "embedded":
			// Lives under Packages/, which the walk covers.
		case pkg.Source == "local":
			cov.NotScanned = append(cov.NotScanned, pkg.Name)
		case pkg.Source == "builtin" && strings.HasPrefix(pkg.Name, engineModulePrefix):
			// No script assets (see engineModulePrefix).
		case pkg.Source == "registry" || pkg.Source == "git" || pkg.Source == "builtin":
			if !cached[pkg.Name] {
				cov.NotUnpacked = append(cov.NotUnpacked, pkg.Name)
			}
		default:
			cov.NotScanned = append(cov.NotScanned, pkg.Name)
		}
	}
	if err == nil {
		wanted, mErr := manifestDependencies(root)
		if mErr != nil {
			cov.NotScanned = append(cov.NotScanned, "Packages/manifest.json")
		}
		for _, name := range wanted {
			if !locked[name] {
				cov.NotScanned = append(cov.NotScanned, name)
			}
		}
	}
	switch {
	case len(cov.NotUnpacked) > 0:
		cov.Reason = finding.PackageNotUnpacked
	case len(cov.NotScanned) > 0:
		cov.Reason = finding.CoveragePartial
	default:
		cov.Complete = true
	}
	return cov
}

// cachedPackages are the package names with a folder in Library/PackageCache.
// Unity names a cache folder <name>@<version or hash>.
func cachedPackages(root string) map[string]bool {
	entries, err := os.ReadDir(filepath.Join(root, "Library", "PackageCache"))
	if err != nil {
		return nil
	}
	out := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if name, _, ok := strings.Cut(entry.Name(), "@"); ok && name != "" {
			out[name] = true
		}
	}
	return out
}
