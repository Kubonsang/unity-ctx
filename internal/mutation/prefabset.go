package mutation

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Kubonsang/unity-ctx/internal/parser"
)

type PrefabSetRequest struct {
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

// PrefabSetResult is the plan for one scalar field write.
type PrefabSetResult = ScalarSetResult

func PlanPrefabSet(input []byte, blocks []parser.Block, req PrefabSetRequest) (PrefabSetResult, error) {
	if err := validatePrefabMutationPath(req.Path); err != nil {
		return PrefabSetResult{}, err
	}

	target, err := resolvePrefabTarget(blocks, req)
	if err != nil {
		return PrefabSetResult{}, err
	}

	return planScalarSet(input, target, req.Field, req.Value, req.As, req.Rewrite)
}

func validatePrefabMutationPath(path string) error {
	kind := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	if kind == ".prefab" {
		return nil
	}
	if kind == "" {
		kind = "unknown"
	}

	return fmt.Errorf("UNSUPPORTED_FILE_KIND kind=%s allowed=.prefab", kind)
}

func resolvePrefabTarget(blocks []parser.Block, req PrefabSetRequest) (parser.Block, error) {
	if !req.HasID {
		return parser.Block{}, fmt.Errorf("NEED_RULE target=fileID")
	}

	for _, block := range blocks {
		if block.FileID == req.ID {
			return block, nil
		}
	}

	return parser.Block{}, fmt.Errorf("NOT_FOUND fileID=%d", req.ID)
}
