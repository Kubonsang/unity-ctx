# Testing Guide

## Required Command

```bash
go test ./...
```

## Unit Tests Must Not Require Unity Editor

Use small fixtures under `testdata/`.

## Required Fixtures

- `testdata/scenes/simple_scene.unity`
- `testdata/scenes/duplicate_names_scene.unity`
- `testdata/prefabs/enemy.prefab`
- `testdata/assets/enemy_config.asset`
- `testdata/assets/material.mat`
- `testdata/prefabs/unknown_component.prefab`

## Test Categories

### Parser

- split Unity YAML document blocks
- preserve classID and fileID
- preserve unknown classIDs
- parse scalar values
- parse vector-like values
- resolve dot notation

### Commands

- summarize success
- query by id
- query by name
- ambiguous name
- inspect component
- get field
- field not found
- invalid args
- missing file

### Output

- deterministic ordering
- stable compact output
- correct exit codes

## Ground Truth from Unity (ctx-sandbox)

`internal/oracle` compares what unity-ctx reads with what Unity itself reads
from the files in `ctx-sandbox/`. The ground truth is made on a Windows
machine with Unity by `tools/sandbox/run.ps1` and committed; the tests never
start Unity.

- `TestSandboxOracle` skips only when `ctx-sandbox/GroundTruth/` does not
  exist. A stale ground truth (any input file changed since the run) fails.
- It fails on any wrong answer, on any core data left unresolved, and on a
  ground truth too small to compare. Unsupported data is counted by reason.
- `go test -v -run TestSandboxOracle ./internal/oracle` prints the counts,
  the resolution rate and the UNKNOWN ratio.
- `testdata/ctx-sandbox-mini/` is a hand-built miniature of the sandbox for
  `sandboxctl` and the oracle's own tests. It is not Unity output.
- `tools/sandbox/run.ps1 -SelfTest` checks the script's logic without Unity
  (CI runs it on Windows).
