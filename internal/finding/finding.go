// Package finding holds the severities and UNKNOWN reason codes that
// unity-ctx's read commands share. A reason code comes only from Reasons;
// docs/COMMANDS.md lists the same codes and a test keeps the two in step.
package finding

// Severity grades a finding of a read command. The safety kernel's
// CHECK/BLOCKED lines keep their own ERROR/WARN meaning.
type Severity string

const (
	// Error: the evidence is complete and the data is wrong.
	Error Severity = "ERROR"
	// Warn: valid serialization a writer should know about.
	Warn Severity = "WARN"
	// Info: not a problem, but a fact that bears on a decision.
	Info Severity = "INFO"
	// Unknown: cannot be settled from the files; always carries a Reason.
	Unknown Severity = "UNKNOWN"
)

// Reason says why a value is UNKNOWN.
type Reason string

const (
	NoProject              Reason = "no_project"
	PackageNotUnpacked     Reason = "package_not_unpacked"
	CoveragePartial        Reason = "coverage_partial"
	BinarySerialization    Reason = "binary_serialization"
	Unparseable            Reason = "unparseable"
	CompiledAssembly       Reason = "compiled_assembly"
	NestedPrefabUnverified Reason = "nested_prefab_unverified"
	ManagedReference       Reason = "managed_reference"
	UnsupportedClass       Reason = "unsupported_class"
	Ambiguous              Reason = "ambiguous"
	EditorState            Reason = "editor_state"
	ProfileDependent       Reason = "profile_dependent"
)

// Reasons is every reason code, in the order docs/COMMANDS.md lists them.
var Reasons = []Reason{
	NoProject, PackageNotUnpacked, CoveragePartial, BinarySerialization,
	Unparseable, CompiledAssembly, NestedPrefabUnverified, ManagedReference,
	UnsupportedClass, Ambiguous, EditorState, ProfileDependent,
}
