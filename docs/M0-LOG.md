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
않았다(축약 형식의 기존 단언은 fileID가 모두 달라 결과가 같음). CI 결과는 push 후 아래에 기록.

**알려진 한계.** 비교 명령은 165개로, 전체 명령 행렬이 아니다. 쓰기(`--write`)와 MCP 경로는
비교하지 않는다. 쓰기는 기존 테스트와 M0-e의 Unity 왕복 검증이 맡는다.

**사용자 검증 사항.** 없음. 원하면 `tools/regress/compare.sh origin/main`으로 재현할 수 있다
(bash, git, Go 필요).
