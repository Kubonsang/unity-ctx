#!/usr/bin/env bash
# Compare unity-ctx output between a base ref and the working tree.
#
#   tools/regress/compare.sh [BASE_REF]      (default: origin/main)
#
# Both binaries run the same commands on the working tree's testdata, so a
# difference comes from the code, not the fixtures. Each command's stdout,
# stderr and exit code are compared. Commands only read or dry-run; nothing
# under testdata is written. Prints one line per command and the diff of each
# changed one, and exits 1 if any output differs.
set -euo pipefail

base_ref="${1:-origin/main}"
repo="$(git rev-parse --show-toplevel)"
work="$(mktemp -d)"
trap 'git -C "$repo" worktree remove --force "$work/base" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

git -C "$repo" worktree add --detach "$work/base" "$base_ref" >/dev/null 2>&1
(cd "$work/base" && go build -o "$work/old" ./cmd/unity-ctx)
(cd "$repo" && go build -o "$work/new" ./cmd/unity-ctx)

# One command per line. {F} is replaced by each file of the namespace's list.
scene_files="testdata/scenes/simple_scene.unity testdata/scenes/unity6_sample_scene.unity testdata/scenes/duplicate_names_scene.unity testdata/override/project/Assets/Scenes/Level.unity testdata/impact/project/Assets/Scenes/Stage01.unity testdata/broken/duplicate_fileid.unity"
prefab_files="testdata/prefabs/enemy.prefab testdata/prefabs/refs_warn.prefab testdata/prefabs/unknown_component.prefab testdata/override/project/Assets/Prefabs/Player.prefab testdata/impact/project/Assets/Prefabs/EnemyElite.prefab testdata/broken/duplicate_fileid.prefab testdata/broken/tab_indent.prefab"
asset_files="testdata/assets/enemy_config.asset testdata/assets/item_database.asset testdata/assets/level_layout.asset testdata/assets/material.mat"

per_file_commands='summarize {F}
summarize {F} --json
query {F} --type GameObject
query {F} --type MonoBehaviour
query {F} --type Transform
refs {F}
refs {F} --json
validate {F}
context-pack {F} --task inspect --max-tokens 400'

# Commands with fixed arguments (namespace first).
fixed_commands='scene inspect testdata/scenes/simple_scene.unity --name Main Camera
scene get testdata/scenes/simple_scene.unity --name Main Camera --component Transform --field m_LocalPosition
scene query testdata/override/project/Assets/Scenes/Level.unity --type MonoBehaviour --project testdata/override/project
scene inspect testdata/override/project/Assets/Scenes/Level.unity --name Player --project testdata/override/project
prefab inspect testdata/prefabs/enemy.prefab --name Enemy
prefab get testdata/prefabs/enemy.prefab --name Enemy --component Transform --field m_LocalPosition.x
asset get testdata/assets/enemy_config.asset --field maxHealth
asset get testdata/assets/item_database.asset --field items
asset set testdata/assets/enemy_config.asset --field maxHealth --value 300
asset set testdata/assets/enemy_config.asset --field maxHealth --value 3.5
prefab impact testdata/impact/project/Assets/Prefabs/Enemy.prefab --project testdata/impact/project
scene deps testdata/impact/project/Assets/Scenes/Stage01.unity --project testdata/impact/project'

run() { # binary, args...
  local bin="$1"; shift
  local out err code
  out="$(cd "$repo" && "$bin" "$@" 2>"$work/stderr")" && code=0 || code=$?
  err="$(cat "$work/stderr")"
  printf 'exit=%s\n--- stdout\n%s\n--- stderr\n%s\n' "$code" "$out" "$err"
}

changed=0
total=0
compare() { # args...
  total=$((total + 1))
  run "$work/old" "$@" >"$work/a"
  run "$work/new" "$@" >"$work/b"
  if cmp -s "$work/a" "$work/b"; then
    echo "SAME    $*"
  else
    changed=$((changed + 1))
    echo "CHANGED $*"
    { diff -u "$work/a" "$work/b" || true; } | sed -n '3,40p' | sed 's/^/        /'
  fi
}

for ns in scene prefab asset; do
  files_var="${ns}_files"
  for f in ${!files_var}; do
    while IFS= read -r line; do
      [ -n "$line" ] || continue
      # shellcheck disable=SC2086 # word splitting is the point
      set -- ${line//\{F\}/$f}
      cmd="$1"; shift
      compare "$ns" "$cmd" "$@"
    done <<<"$per_file_commands"
  done
done

while IFS= read -r line; do
  [ -n "$line" ] || continue
  # Names may contain one space ("Main Camera"): split on the first "--name ".
  if [[ "$line" == *"--name "* ]]; then
    head="${line%%--name *}"
    rest="${line#*--name }"
    name="${rest%% --*}"
    tail=""
    [[ "$rest" == *" --"* ]] && tail="--${rest#* --}"
    # shellcheck disable=SC2086
    compare $head --name "$name" $tail
  else
    # shellcheck disable=SC2086
    compare $line
  fi
done <<<"$fixed_commands"

echo "commands=$total changed=$changed base=$base_ref"
[ "$changed" -eq 0 ]
