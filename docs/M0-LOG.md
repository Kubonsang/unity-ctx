# M0 작업 기록

계획: [`PLAN-serialization-context.md`](PLAN-serialization-context.md). 작업 단위마다
해결하려는 문제, 구현, 변경 파일, 설계 결정과 이유, 테스트 결과, 알려진 한계,
사용자가 직접 검증할 사항을 남긴다.

## M0-b 기존 브랜치 회귀 확인 + CI

**문제.** 이 브랜치는 main 대비 커밋 16개를 쌓았다. 그중 출력이 바뀐 것이 의도된
변경인지, 의도하지 않은 회귀인지 확인한 적이 없었다. CI는 main push와 PR에서만 돌아
이 브랜치의 Linux/Windows 결과를 볼 수 없었고, gofmt 위반 파일이 2개 있었다.

**구현.**
- `tools/regress/compare.sh [BASE_REF]`: 기준 ref(기본 `origin/main`)를 git worktree로
  빌드하고 현재 작업 트리를 빌드한 뒤, 같은 명령을 **현재 testdata**에 대해 두 바이너리로
  실행해 stdout/stderr/exit code를 비교한다. 읽기와 dry-run만 실행하므로 testdata를 쓰지
  않는다. 차이가 있으면 diff를 보여 주고 exit 1.
- 회귀 비교에서 나온 결함 2건 수정(아래).
- CI: `claude/**` 브랜치 push에서도 실행, Linux 잡에 gofmt 검사 추가.
- gofmt 위반 2개 정리(`internal/patch/file_test.go`, `internal/xref/scan_test.go`, 정렬만).

**변경 파일.** `tools/regress/compare.sh`(신규), `internal/safety/safety.go`,
`internal/safety/safety_test.go`, `internal/app/scripts.go`, `internal/app/scripts_test.go`,
`.github/workflows/ci.yml`, 위 gofmt 대상 2개.

**회귀 비교 결과** (`compare.sh origin/main`, 명령 165개).

| 차이 | 건수 | 판정 |
|---|---|---|
| `summarize`에 `prefab_instances=N` 추가 (Level, Stage01, unity6_sample, EnemyElite; text/JSON) | 8 | 의도: PrefabInstance 수 노출 |
| `validate`에서 file_id만 다른 반복 finding을 `count=N file_ids=...` 한 줄로 축약 | 5 | 의도: 출력 폭주 방지 (JSON은 개별 finding 유지) |
| 프로젝트 안 `query --type MonoBehaviour`에 `scripts=...` 추가 | 2 | 의도: 스크립트 이름 해석 |
| `query`/`inspect`가 `--project`를 받음 (이전 exit 2) | 2 | 의도: 새 플래그 |
| `asset set ... --value 3.5`의 TYPE_MISMATCH에 `--as float` 힌트 | 1 | 의도 |
| 나머지 | 147 | 동일 |

처음 실행에서는 26건이 달랐고, 그중 8건은 아래 결함 2건 때문이었다.

1. **같은 fileID 반복 나열.** `testdata/broken/tab_indent.prefab`의 TAB_INDENT 4건이 모두
   fileID 1000이라 `file_ids=1000,1000,1000,1000`이 됐다. → `count`는 finding 수, `file_ids`는
   서로 다른 fileID를 한 번씩 나열(`count=4 file_ids=1000`). `more=`도 서로 다른 fileID 기준.
2. **내장 타입에 잘못된 `--project` 힌트.** 스크립트가 있는 `.asset`에서
   `query --type GameObject`가 `hint="scripts match by name only inside a Unity project"`를
   붙였다. GameObject는 스크립트가 아니므로 `--project`를 줘도 찾을 수 없다. → 흔히 묻는 Unity
   내장 클래스 이름(GameObject, Transform, Camera 등 30개)에는 힌트를 붙이지 않는다.

**설계 결정과 이유.**
- 비교는 두 바이너리 모두 *현재* testdata에 대해 실행한다. 픽스처 변경이 아니라 코드 변경으로
  생긴 차이만 보기 위해서다. 그래서 브랜치에서 새로 추가한 픽스처도 비교 대상이 된다.
- compare.sh는 CI 게이트가 아니다. 의도된 변경이 있으면 항상 exit 1이므로 리뷰 도구로 쓴다.
  출력 계약은 기존 골든 테스트가 지킨다.
- 내장 타입 목록은 힌트를 끄는 데만 쓰고 이름 해석에는 쓰지 않는다. 목록에 없는 내장 타입은
  힌트가 붙을 뿐 결과(NOT_FOUND)는 같다. 전체 클래스 ID 표를 들이지 않은 이유는 힌트 하나를
  위해 300개 항목을 유지할 근거가 없기 때문이다.

**테스트 결과.** `go vet ./...`, `go test -count=1 ./...` 통과. 추가한 테스트:
`TestFindingLinesListsRepeatedFileIDOnce`, `notFoundHint`의 내장 타입 케이스. 기존 골든은 바꾸지
않았다(축약 형식의 기존 단언은 fileID가 모두 달라 결과가 같음). CI(`d85635b`): Linux·Windows
통과. advisory lint는 미사용 함수 `mutation.splitField` 1건을 지적해 M0-c에서 지웠다.

**알려진 한계.** 비교 명령은 165개로, 전체 명령 행렬이 아니다. 쓰기(`--write`)와 MCP 경로는
비교하지 않는다. 쓰기는 기존 테스트와 M0-e의 Unity 왕복 검증이 맡는다.

**사용자 검증 사항.** 없음. 원하면 `tools/regress/compare.sh origin/main`으로 재현할 수 있다
(bash, git, Go 필요).

## M0-c 프로젝트 탐색과 GUID 해석 기반

**문제.** 스크립트 이름 해석(`script=`)은 GUID를 못 찾으면 이유 없이 `UNKNOWN`이라고만 했다.
"스크립트가 정말 없다"와 "패키지가 아직 풀리지 않아 못 봤다"를 구분할 수 없었고, 같은 GUID를
선언한 `.meta`가 둘이어도 첫 번째를 조용히 골랐다. M1의 참조 해석도 같은 문제를 갖게 된다.

**구현.**
- `deps.ResolveGUIDs(root, GUIDQuery)`: `Assets/` → `Packages/` → `Library/PackageCache/`를 훑어
  GUID를 선언한 에셋을 찾는다. 결과에 `Paths`(첫 발견), `Duplicates`, `Exhausted`(끝까지 훑었는지),
  `Unreadable`을 담는다. `Exhaustive: true`면 다 찾은 뒤에도 끝까지 훑어 중복을 확실히 잡는다.
  `ResolveScripts`는 이 함수를 감싼다(기존 테스트 무변경 통과).
- `internal/project`: `EditorVersion`(ProjectVersion.txt), `Packages`(packages-lock.json),
  `ScanCoverage`. registry·git·builtin 패키지마다 `Library/PackageCache/<name>@*` 폴더가 있는지,
  local 패키지(프로젝트 밖), manifest에는 있는데 lock에 없는 패키지, lock 파일 자체가 없는 경우를
  구분해 `Complete`/`package_not_unpacked`/`coverage_partial`을 낸다.
- `internal/finding`: ERROR/WARN/INFO/UNKNOWN과 UNKNOWN 이유 코드 12개. `docs/COMMANDS.md`의
  표와 순서까지 같은지 테스트가 검사한다.
- `script=` 표기(미출시 출력) 정리: `MISSING script_guid=G`(범위 완전 + 없음),
  `UNKNOWN script_guid=G reason=package_not_unpacked|coverage_partial|compiled_assembly|ambiguous`,
  DLL 스크립트는 `.dll.meta`를 찾으면 `dll=<경로>`.

**변경 파일.** `internal/deps/scripts.go`, `internal/deps/scripts_test.go`, `internal/project/`(신규),
`internal/finding/`(신규), `internal/app/scripts.go`, `internal/app/scripts_test.go`,
`internal/cli/run_test.go`(골든 1줄), `internal/mutation/assetset.go`(미사용 함수 삭제),
`docs/COMMANDS.md`, `docs/AGENT-USAGE.md`, `.claude/skills/use-unity-ctx/{SKILL.md,references/commands.md}`.

**설계 결정과 이유.**
- `MISSING`은 범위가 완전할 때만 쓴다. 범위 판단이 틀리면 오답(존재하는 스크립트를 없다고 함)이
  되므로, 판단할 수 없는 경우(lock 없음, local 패키지, 읽을 수 없는 폴더)는 모두 UNKNOWN으로 둔다.
- `script=` 조회는 지금처럼 다 찾으면 멈춘다(PackageCache 전체를 매번 훑지 않기 위해). 그래서
  중복은 "걸릴 때만" `ambiguous`로 보이고, 이를 문서에 적었다. 유일성 확인이 필요한 곳
  (`sandboxctl verify`, 이후 `project health`)은 `Exhaustive`를 쓴다.
- 계획의 `project.Open`, `IsBinary`, `assetref.Resolve`는 M0에서 쓰는 곳이 없어 만들지 않았다.
  루트 탐지는 기존 `deps.FindProjectRoot`를 그대로 쓴다. `assetref`는 첫 소비자인
  `inspect --values`(M1)와 함께 만든다.
- 테스트 픽스처 `testdata/override/project`에는 lock 파일을 넣지 않았다. 픽스처의 PackageCache는
  일부 파일만 담고 있어서, lock을 넣으면 "완전"으로 판단해 실제로는 있는 스크립트를 `MISSING`으로
  말하게 된다. 그래서 그 픽스처의 답은 `reason=coverage_partial`이다.

**테스트 결과.** `go vet ./...`, `go test -count=1 ./...` 통과. 회귀 비교는 M0-b와 같은 18건(새로
바뀐 명령 없음; `script=` 표기는 main에 없는 출력). 추가 테스트: `TestScanCoverage`(6가지 경우),
`TestEditorVersion`, `TestPackagesSortedFromLockFile`, `TestResolveGUIDsEarlyStopDoesNotClaimUniqueness`,
`TestScriptNamesResolveAgainstCoverage`(실제 폴더 구조로 4가지 표기 확인), `TestReasonsMatchCommandsDoc`.

**알려진 한계.**
- `com.unity.modules.*`(엔진 모듈)는 스크립트 에셋이 없다고 보고 범위 계산에서 뺐다. 이 가정과,
  Unity 6에서 builtin 패키지(예: `com.unity.ugui`)가 `Library/PackageCache`에 풀리는지는 아직 실제
  Unity로 확인하지 않았다. 풀리지 않는다면 범위가 항상 "불완전"이 되어 `MISSING` 대신 UNKNOWN이
  나온다(오답이 아니라 해석률 손실). M0-e의 실행 결과(`environment.json`에 PackageCache 목록 기록)로
  확인한다.
- 중복 GUID는 조기 종료 때문에 놓칠 수 있다(위 설계 결정).

**사용자 검증 사항.** 경로 C 실행 뒤 `ctx-sandbox/GroundTruth/environment.json`의 PackageCache 목록으로
위 가정을 확인한다(내가 확인하고 보고한다. 사용자가 따로 할 일은 없다).
