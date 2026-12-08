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

## M0-d ctx-sandbox 생성기와 GT 추출기 (C#)

**문제.** unity-ctx의 답이 맞는지 판단할 기준이 사람이 만든 픽스처뿐이었다. Unity가 직접 만들고
직접 읽은 결과(Ground Truth)가 필요하다. 사용자가 씬·프리팹을 손으로 만들지 않아야 한다.

**구현.** `ctx-sandbox/`에 Unity 프로젝트 골격.
- `Assets/CtxSandbox/Runtime/`: 고정 GUID `.meta`를 가진 예제 스크립트. Mover(필드 종류 전부:
  float/int/bool/string/여러 줄 string/enum/Vector3/List/참조), 같은 클래스 이름의 다른 네임스페이스
  Mover, UnityEvent 호스트, `[SerializeReference]`를 쓰는 ScriptableObject, 네임스페이스 없는 스크립트.
- `Editor/Generate.cs`: 배치 모드에서 `Assets/Generated`를 만든다(없는 것만 만들어 GUID 유지).
  설정 에셋 2개, 머티리얼, 프리팹 3종(기본·Variant·Nested), 씬 2개, 태그·레이어·빌드 목록.
- `Editor/GroundTruth.cs`: 생성된 파일마다 Unity가 불러오는 모든 오브젝트(ID, 계층, 스크립트,
  SerializedObject 속성, 프리팹 오버라이드)를 `GroundTruth/assets/*.json`으로 기록. 중첩 fileID 공식
  확인, unity-ctx가 쓴 복사본을 Unity가 다시 읽은 값 비교(`roundtrip.json`).
- 모든 보고서는 실행 ID를 담고 절대경로를 담지 않는다(`CtxRun.Sanitize`).

**설계 결정과 이유.** 실행 결과는 Unity 종료 코드가 아니라 보고서의 실행 ID로만 인정한다(이전 실행의
보고서를 이번 결과로 착각하지 않도록). 생성기는 기존 파일을 다시 만들지 않는다(GUID가 바뀌면 GT 전체가
바뀐다). `-ctxRegenerate`로만 새로 만든다.

**테스트 결과.** 이 환경에는 C# 컴파일러가 없고 설치는 허용되지 않아 컴파일하지 않았다. 컴파일 오류는
경로 C 첫 실행에서 드러나며, `run.ps1`이 오류 줄을 정리해 보여 준다.

**알려진 한계.** 컴파일·실행 미확인(위). Animator, Input System, 복잡한 프리팹 체인은 승인 범위대로 뺐다.

**사용자 검증 사항.** 경로 C 실행(아래 M0-e).

## M0-e sandboxctl과 run.ps1 (경로 C 실행기)

**문제.** 사용자가 명령 하나로 프로젝트 생성 → 에셋 생성 → unity-ctx 쓰기 → GT 추출 → 검증을
끝내야 하고, 실패하면 원인과 해결책을 바로 알아야 한다. Unity 단계 사이의 일(손상 파일 생성,
unity-ctx 쓰기, 검증)은 Unity 없이 테스트할 수 있어야 한다.

**구현.**
- `internal/sandboxgt`: GT 로더. 스키마·실행 ID 확인, 입력 파일(스크립트, `.meta`, 설정, 생성 에셋,
  `Broken/`) 해시로 신선도 확인. 하나라도 바뀌면 "stale" 오류(오래된 GT를 쓰지 않음). `ScanPrivate`는
  절대경로·이메일·계정명·호스트명(단어 단위)을 찾는다.
- `tools/sandbox/cmd/sandboxctl`:
  - `derive`: `Broken/`(Assets 밖이라 Unity가 가져오지 않음)에 손상 복사본과, unity-ctx가 내야 할
    답(범위 완전/불완전별)을 담은 `manifest.json`.
  - `roundtrip`: 생성 파일을 새 GUID로 `Assets/_RoundTrip`에 복사. 지원하지 않는 쓰기 10건이
    거부되고 파일이 그대로인지 확인(거부가 안 되면 원본 바이트를 되돌려 다음 사례를 오염시키지 않음).
    지원하는 쓰기 15건(asset set 5, prefab set 3, scene set 4, reposition, reparent, delete) 적용.
    Unity가 다시 읽을 기대값 기록.
  - `verify`: 보고서의 실행 ID·상태, 중복 GUID 전수 검사, 개인정보 검사, `environment.json`·
    `inputs.json` 기록.
  - `privacy`: 실패한 실행의 로그 발췌를 공유하기 전 개인정보 검사.
- `tools/sandbox/run.ps1`(Windows PowerShell 5.1 이상): 사전 점검(Go, git, ctx-sandbox 미커밋 변경,
  열린 에디터) → 에디터 선택 → 첫 실행이면 임시 폴더에 `-createProject` 후 Packages·ProjectSettings
  복사 → Generate → derive → roundtrip → GroundTruth → verify → 커밋 명령 출력.
- `testdata/ctx-sandbox-mini`: 생성기 출력을 흉내 낸 손작성 미니 샌드박스(Unity가 만든 것 아님).
  derive·roundtrip·verify를 Unity 없이 끝까지 돌린다.

**설계 결정과 이유.**
- 에디터 선택: ProjectVersion.txt에 기록된 버전. 첫 실행은 설치된 Unity 6 LTS(6000.0.x, 6000.3.x
  정식)가 하나면 그것, 여럿이면 목록을 보여 주고 고르게 함. 최신 자동 선택과 자동 업그레이드는
  없음. 다른 버전은 `-UnityVersion X -AcceptVersionChange`로만. 검증된 버전은 `environment.json`에
  기록된 버전 하나이고 나머지는 "호환 예상"으로 표시.
- Unity 프로세스만 기다린다(`Start-Process -Wait`는 Unity가 남기는 라이선스 클라이언트까지 기다려
  멈출 수 있음). 시간 제한(기본 60분) 초과 시 종료하고 원인 보고.
- 실패 시 로그에서 라이선스, 열린 에디터, 컴파일 오류, 패키지 다운로드, 디스크 부족을 찾아 원인과
  해결책을 출력. 원본 로그는 `GroundTruth/_run/logs/`(git 무시), 경로·계정·호스트를 지운 발췌는
  `GroundTruth/_run/<step>-log.txt`. 발췌도 `sandboxctl privacy`로 다시 검사한다. 실패 로그는 커밋하지
  말고 채팅에 붙여 넣도록 안내(공개 저장소에 올리지 않기 위해).
- 개인정보 검사의 계정명은 단어 단위로 맞춘다. 부분 문자열로 맞추면 계정명이 `root`, `user`일 때
  `SceneRoots`, `UserSettings`에서 오탐해 실행이 괜히 실패한다.

**미니 샌드박스로 발견한 것.**
1. `List<int>`를 Unity가 YAML 목록이 아니라 16진 문자열 하나로 쓰는 경우, unity-ctx는 그 값을
   숫자로 읽고(앞자리 0이 사라짐) `--value 1`로 덮어써 버린다(거부하지 않음). Unity가 실제로 어느
   형식을 쓰는지는 이 환경에서 확인할 수 없어, 거부 사례를 문자열 목록(`labels`)과 정수 목록
   (`waypoints`)으로 나눴다. 실제 실행에서 `prefab_int_list_value`가 실패하면 그 형식이라는 뜻이고,
   M1에서 고친다.
2. 안전 커널(unity-fileid-graph v0.9.2)이 stripped GameObject 블록(중첩 프리팹 자식에 컴포넌트를
   추가하면 Unity가 쓰는 블록)에 `ERROR MISSING_TRANSFORM_COMPONENT`를 낸다. 그런 파일은 쓰기가
   BLOCKED 된다(안전한 방향의 오탐). 커널은 별도 저장소라 여기서 고치지 않았고, 우회하거나 검사를
   약화하지 않았다. 실제 Nested.prefab에서 재현되는지 경로 C 결과로 확인한 뒤 커널 쪽 수정을 제안한다.

**테스트 결과.** `go test ./...` 통과(Linux, Windows CI). sandboxctl 테스트: 쓰기 15건 성공, 거부
10건 모두 파일 무변경·코드 일치, 실패한 거부의 복원, verify의 문제 5종(다른 실행의 보고서, 보고서
없음, 중복 GUID, 개인정보, lock 파일 없음) 검출. `run.ps1 -SelfTest`(에디터 선택 11경우, 인자 인용,
로그 정리, 원인 진단)를 CI의 Windows PowerShell 5.1과 PowerShell 7에서 실행해 통과.

**알려진 한계.** run.ps1의 Unity 호출 부분은 실제 Unity로 돌려 보지 못했다(첫 실행이 검증).
Hub의 수동 등록 에디터 목록 파일 형식은 버전마다 달라 경로 문자열만 뽑는다. 못 찾으면
`-UnityPath`로 지정. `scene apply place_prefab`은 공간 매니페스트가 필요해 왕복 범위에서 뺐다.

**사용자 검증 사항.** 경로 C 실행(최종 보고에 명령 정리).

## M0-f GT 오라클 테스트

**문제.** GT가 있어도 unity-ctx의 답과 비교하는 기준이 없으면 "UNKNOWN만 내서 통과"하거나 "지원하지
않는 데이터 때문에 핵심 결과가 묻히는" 일이 생긴다.

**구현.** `internal/oracle`.
- 판정 4종: correct, wrong(답했는데 틀림), unresolved(핵심 데이터를 답하지 못함), unsupported(아직
  모델링하지 않는 데이터, 이유별 집계).
- 핵심 데이터 = 파일에 자기 블록이 있는(stripped가 아닌) 오브젝트, 그 스칼라 필드, 오브젝트 참조,
  스크립트. 비교 대상:
  - 오브젝트: 블록 존재와 타입. Unity가 불러오지 않는 블록을 unity-ctx가 보이면 wrong.
  - 스칼라: `get`과 같은 경로(`document.ResolveField`)로 읽은 값. 문자열이 숫자로 읽히면("007"→7)
    wrong.
  - 참조: `{fileID, guid}`. 다른 에셋은 `.meta` GUID와, 씬의 프리팹 인스턴스 안 오브젝트는
    `(source ^ instance) & 0x7FFF…`와 비교.
  - `script=`: 실제 `query --id` 출력.
  - `Broken/`: manifest가 요구하는 답을 프로젝트 범위에 맞춰 비교.
- unsupported 이유: `prefab_instance_object`, `managed_reference`, `pair_array`(머티리얼 속성 같은
  키/값 배열), `reference_internals`, `missing_target`, `builtin_resource`.
- 요약 한 줄: 전체, 핵심, 각 판정 수, 해석률(correct/핵심), UNKNOWN 비율((unresolved+unsupported)/전체),
  unsupported 이유별 수.
- `TestSandboxOracle`: 커밋된 GT로 전체 비교. GT 폴더가 없을 때만 skip. stale이면 실패. wrong이
  하나라도, 핵심 unresolved가 하나라도 있으면 실패. 핵심 검사가 100건 미만이거나, 오브젝트가 있는
  파일에서 correct가 0이면 실패(전부 UNKNOWN인 통과 방지).
- 생성기 `labels`에 `"007"`, `"1.50"`, `"true"`, `""`를 넣었다. Unity가 따옴표 없이 쓰면 unity-ctx가
  숫자·불리언으로 읽는지 오라클이 잡는다.

**설계 결정과 이유.** 출력 문자열 파싱 대신 `get`이 쓰는 해석 함수로 값을 비교했다(형식은 골든
테스트가 고정한다). `script=`는 새 로직이라 실제 출력으로 비교했다. 실패 기준을 "핵심 데이터 100%"로
둔 것은 지시("핵심 데이터는 해석돼야 함")를 그대로 따른 것이다. 첫 실제 실행에서는 실패 항목이 나올
가능성이 높고, 그 목록이 M1 작업 목록이 된다.

**테스트 결과.** 미니 샌드박스와 합성 GT로 판정 규칙 확인(틀린 값, 없는 필드, 중첩 오브젝트, 참조
경계 사례 11종, 스칼라 19종, 경로 변환, Broken의 범위 완전·불완전). `TestSandboxOracle`은 GT가 없어
현재 skip.

**알려진 한계.** 프리팹 인스턴스 오버라이드 값, 계층 경로, UnityEvent 의미 해석은 비교하지 않는다
(M1 범위). 머티리얼 속성(pair_array)은 unsupported로만 센다.

**사용자 검증 사항.** 경로 C 실행 결과를 커밋·푸시하면 내가 `go test -v -run TestSandboxOracle
./internal/oracle`로 수치를 내고 보고한다.
