package document

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/parser"
)

const (
	CodeAmbiguousName = "AMBIGUOUS_NAME"
	CodeNotFound      = "NOT_FOUND"
	CodeAmbiguousType = "AMBIGUOUS_TYPE"
)

type LookupError struct {
	Code  string
	Field string
	Value string
	Count int
}

func (e *LookupError) Error() string {
	if e == nil {
		return ""
	}

	switch e.Code {
	case CodeAmbiguousName:
		return fmt.Sprintf("%s %s=%q matches=%d", e.Code, e.Field, e.Value, e.Count)
	case CodeAmbiguousType:
		return fmt.Sprintf("%s %s=%q matches=%d", e.Code, e.Field, e.Value, e.Count)
	case CodeNotFound:
		return fmt.Sprintf("%s %s=%q", e.Code, e.Field, e.Value)
	default:
		return fmt.Sprintf("%s %s=%q", e.Code, e.Field, e.Value)
	}
}

type Doc struct {
	blocks   []parser.Block
	byFileID map[int64]parser.Block
	byType   map[string][]parser.Block
	byName   map[string][]parser.Block
}

func Build(blocks []parser.Block) *Doc {
	doc := &Doc{
		blocks:   make([]parser.Block, 0, len(blocks)),
		byFileID: make(map[int64]parser.Block, len(blocks)),
		byType:   make(map[string][]parser.Block),
		byName:   make(map[string][]parser.Block),
	}

	for _, block := range blocks {
		cloned := cloneBlock(block)
		doc.blocks = append(doc.blocks, cloned)
		doc.byFileID[cloned.FileID] = cloned
		doc.byType[cloned.TypeName] = append(doc.byType[cloned.TypeName], cloned)

		if name, ok := fieldString(cloned.Fields, "m_Name"); ok {
			doc.byName[name] = append(doc.byName[name], cloned)
		}
		// A prefab instance has no GameObject block in the file; its name
		// is an m_Name override, so it is found by that name.
		for _, name := range PrefabInstanceNames(cloned) {
			doc.byName[name] = append(doc.byName[name], cloned)
		}
	}

	return doc
}

// PrefabInstanceClassID is Unity's PrefabInstance class.
const PrefabInstanceClassID = 1001

// Override is one m_Modifications entry of a PrefabInstance.
type Override struct {
	TargetID     int64
	TargetGUID   string
	PropertyPath string
	Value        any
	RefFileID    int64 // objectReference, 0 when the override is a value
	RefGUID      string
}

// PrefabInstanceOverrides returns a PrefabInstance block's m_Modifications
// entries in file order (nil for any other block).
func PrefabInstanceOverrides(block parser.Block) []Override {
	if block.ClassID != PrefabInstanceClassID {
		return nil
	}
	entries, _ := ResolveField(block.Fields, "m_Modification.m_Modifications")
	list, _ := entries.([]any)
	overrides := make([]Override, 0, len(list))
	for _, entry := range list {
		mod, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		override := Override{Value: mod["value"]}
		override.PropertyPath, _ = mod["propertyPath"].(string)
		if target, ok := mod["target"].(map[string]any); ok {
			override.TargetID, _ = parser.AsInt64(target["fileID"])
			override.TargetGUID, _ = target["guid"].(string)
		}
		if ref, ok := mod["objectReference"].(map[string]any); ok {
			override.RefFileID, _ = parser.AsInt64(ref["fileID"])
			override.RefGUID, _ = ref["guid"].(string)
		}
		overrides = append(overrides, override)
	}
	return overrides
}

// PrefabInstanceNames returns the distinct m_Name override values of a
// PrefabInstance, in file order: the names its objects show in the scene.
func PrefabInstanceNames(block parser.Block) []string {
	var names []string
	seen := map[string]bool{}
	for _, override := range PrefabInstanceOverrides(block) {
		name, ok := override.Value.(string)
		if override.PropertyPath != "m_Name" || !ok || name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

// PrefabInstanceSourceGUID returns the GUID of a PrefabInstance's source
// prefab (m_SourcePrefab).
func PrefabInstanceSourceGUID(block parser.Block) string {
	source, _ := block.Fields["m_SourcePrefab"].(map[string]any)
	guid, _ := source["guid"].(string)
	return guid
}

func (d *Doc) FindByFileID(fileID int64) (parser.Block, bool) {
	if d == nil {
		return parser.Block{}, false
	}

	block, ok := d.byFileID[fileID]
	if !ok {
		return parser.Block{}, false
	}

	return cloneBlock(block), true
}

func (d *Doc) FindUniqueByName(name string) (parser.Block, error) {
	if d == nil {
		return parser.Block{}, &LookupError{
			Code:  CodeNotFound,
			Field: "name",
			Value: name,
		}
	}

	blocks := d.byName[name]
	switch len(blocks) {
	case 0:
		return parser.Block{}, &LookupError{
			Code:  CodeNotFound,
			Field: "name",
			Value: name,
		}
	case 1:
		return cloneBlock(blocks[0]), nil
	default:
		return parser.Block{}, &LookupError{
			Code:  CodeAmbiguousName,
			Field: "name",
			Value: name,
			Count: len(blocks),
		}
	}
}

func (d *Doc) FindBlocksByType(typeName string) []parser.Block {
	if d == nil {
		return nil
	}

	blocks := d.byType[typeName]
	cloned := make([]parser.Block, 0, len(blocks))
	for _, block := range blocks {
		cloned = append(cloned, cloneBlock(block))
	}

	return cloned
}

func (d *Doc) FindUniqueByType(typeName string) (parser.Block, error) {
	if d == nil {
		return parser.Block{}, &LookupError{
			Code:  CodeNotFound,
			Field: "type",
			Value: typeName,
		}
	}

	blocks := d.byType[typeName]
	switch len(blocks) {
	case 0:
		return parser.Block{}, &LookupError{
			Code:  CodeNotFound,
			Field: "type",
			Value: typeName,
		}
	case 1:
		return cloneBlock(blocks[0]), nil
	default:
		return parser.Block{}, &LookupError{
			Code:  CodeAmbiguousType,
			Field: "type",
			Value: typeName,
			Count: len(blocks),
		}
	}
}

func ResolveField(fields map[string]any, path string) (any, bool) {
	if fields == nil || path == "" {
		return nil, false
	}

	current := any(fields)
	parts := strings.Split(path, ".")
	for _, part := range parts {
		switch typed := current.(type) {
		case map[string]any:
			value, ok := typed[part]
			if !ok {
				return nil, false
			}
			current = value
		case []any:
			index, ok := ListIndex(part)
			if !ok || index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		default:
			return nil, false
		}
	}

	return cloneValue(current), true
}

// ListIndex parses a field-path segment that addresses a list element
// (items.1.price). Only the canonical decimal form is accepted: "01", "+1"
// and "-1" are not indices.
func ListIndex(part string) (int, bool) {
	index, err := strconv.Atoi(part)
	if err != nil || index < 0 || strconv.Itoa(index) != part {
		return 0, false
	}
	return index, true
}

func SortedFieldKeys(fields map[string]any) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func fieldString(fields map[string]any, key string) (string, bool) {
	if fields == nil {
		return "", false
	}

	value, ok := fields[key]
	if !ok {
		return "", false
	}

	text, ok := value.(string)
	if !ok || text == "" {
		return "", false
	}

	return text, true
}

func cloneBlock(block parser.Block) parser.Block {
	return parser.Block{
		ClassID:  block.ClassID,
		FileID:   block.FileID,
		TypeName: block.TypeName,
		Fields:   cloneMap(block.Fields),
		RawBody:  block.RawBody,
	}
}

func cloneMap(input map[string]any) map[string]any {
	if input == nil {
		return nil
	}

	cloned := make(map[string]any, len(input))
	for key, value := range input {
		cloned[key] = cloneValue(value)
	}

	return cloned
}

func cloneSlice(input []any) []any {
	if input == nil {
		return nil
	}

	cloned := make([]any, len(input))
	for i, value := range input {
		cloned[i] = cloneValue(value)
	}

	return cloned
}

func cloneValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneMap(typed)
	case []any:
		return cloneSlice(typed)
	default:
		return typed
	}
}
