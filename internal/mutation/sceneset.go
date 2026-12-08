package mutation

import (
	"fmt"

	"github.com/Kubonsang/unity-ctx/internal/parser"
)

// prefabInstanceClassID is Unity's PrefabInstance class. Its overrides live in
// m_Modification.m_Modifications and are not plain fields of the instance.
const prefabInstanceClassID = 1001

type SceneSetRequest struct {
	Path  string
	ID    int64
	Field string
	Value string
	// As declares the value type when the old value is ambiguous
	// (int|float|bool|string); empty infers it from the old value.
	As      string
	Rewrite bool
}

// PlanSceneSet plans a scalar field write on one scene block, addressed by
// fileID only (scene object names are not unique). Two targets are refused
// rather than edited, because writing them in place would not do what the
// caller means:
//
//   - a stripped block is a placeholder for an object that lives in a prefab
//     asset; its real fields are not in this file;
//   - a PrefabInstance stores its overrides as m_Modifications entries, which
//     need a dedicated override edit, not a raw field write.
func PlanSceneSet(input []byte, blocks []parser.Block, req SceneSetRequest) (ScalarSetResult, error) {
	if err := validateSceneMutationPath(req.Path); err != nil {
		return ScalarSetResult{}, err
	}

	var target *parser.Block
	for i := range blocks {
		if blocks[i].FileID == req.ID {
			target = &blocks[i]
			break
		}
	}
	if target == nil {
		return ScalarSetResult{}, fmt.Errorf("NOT_FOUND fileID=%d", req.ID)
	}
	if target.IsStripped {
		instance := ""
		if ref, ok := target.Fields["m_PrefabInstance"].(map[string]any); ok {
			if id, ok := parser.AsInt64(ref["fileID"]); ok && id != 0 {
				instance = fmt.Sprintf(" prefab_instance=%d", id)
			}
		}
		return ScalarSetResult{}, fmt.Errorf("STRIPPED_OBJECT_MUTATION_BLOCKED fileID=%d%s reason=fields_live_in_source_prefab hint=\"add --project DIR to set it as a prefab override\"", req.ID, instance)
	}
	if target.ClassID == prefabInstanceClassID {
		return ScalarSetResult{}, fmt.Errorf("UNSUPPORTED_TARGET_CLASS fileID=%d class=%d type=PrefabInstance reason=overrides_live_in_m_Modifications hint=\"add --target <source fileID> --project DIR to set an override\"", req.ID, target.ClassID)
	}
	return planScalarSet(input, *target, req.Field, req.Value, req.As, req.Rewrite)
}
