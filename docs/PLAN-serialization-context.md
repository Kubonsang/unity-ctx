# 직렬화 컨텍스트 확장 개발 계획서

작성 기준: 브랜치 `claude/friendly-wozniak-2nyp6y` (커밋 `61c9ed5`). 아직 구현하지 않은 계획이다.

## 0. 목적과 범위

unity-ctx는 AI가 Unity의 공간·구조 정보를 몰라서 3D 오브젝트를 잘못 배치하는 문제에서 출발했다. 이 계획은 대상을 **Unity 프로젝트의 직렬화 정보 전반**으로 넓혀서, AI가 씬·프리팹·UI·ScriptableObject를 고치기 전에 필요한 정보를 적은 토큰으로 정확히 알게 하는 것을 목표로 한다.

### 대상 환경
- Unity 6 기반 3D 게임.
- 사용하는 시스템: URP(가정, 0단계에서 확인), uGUI/TextMeshPro, Animator, Input System, Netcode for GameObjects(NGO).
- AI의 작업 범위: C# 작성과 함께 Scene, Prefab, UI, ScriptableObject도 직접 수정한다.

### 개발 순서
| 단계 | 내용 |
|---|---|
| 1단계 | Project Info, Scene Tree, 참조 해석 |
| 2단계 | 역참조, Project Names, 실제 적용 값(Prefab Override 포함) |
| 3단계 | 새 정보를 Context Pack에 통합하고 토큰 예산 안에서 선별 |
| 4단계 | Semantic Git Diff, 프로젝트 건강 검진 |
| 5단계 | 기존 공간 분석 기능은 유지하고 대규모 확장은 보류 |

그 앞에 공통 기반을 만드는 **0단계(M0)** 를 둔다. 실제 Unity 프로젝트로 검증하는 수단이 여기서 생긴다.

### 범위 밖
- 런타임에만 정해지는 값(실제 bounds, 물리 결과), 컴파일된 어셈블리 분석.
- Addressables.
- C# 필드와 YAML 필드의 일치 검사(이전 제안 6번). 건강 검진의 후속 항목으로 남긴다(§11).

## 1. 개발 원칙을 이 계획에서 지키는 방법

| 원칙 | 이 계획의 구체적 규칙 |
|---|---|
| Editor 없이 확인할 수 있으면 오프라인 처리 | 모든 새 명령은 파일만 읽는다. Editor가 필요한 정보는 범위에서 뺀다. |
| 확정할 수 없으면 추측하지 않음 | 모르는 값은 `UNKNOWN reason=<코드>`로 표시한다. 이유 코드는 §2.5의 고정 목록에서만 고른다. |
| 기존 파서와 안전 검증 계층 재사용 | 새 로직은 `parser.Block`, `document.Doc`을 입력으로 받는 순수 함수로 만든다. 무결성은 `safety.CheckBytes`, 참조 추출은 `safety.ExtractRefs`를 쓴다. |
| 영구 캐시·인덱스는 필요가 입증된 뒤에만 | 명령 한 번의 실행 안에서만 메모리에 둔다. 성능 예산(§2.6)을 넘는 측정 결과가 나와야 캐시를 검토한다. 기존 `index` 명령은 확장하지 않는다. |
| CLI·MCP 출력은 간결하고 결정론적 | 줄 단위 `KEY=value` 형식을 쓰고 정렬 규칙을 명시한다. 같은 입력이면 바이트 단위로 같은 출력이 나와야 하며, 테스트로 강제한다. |
| 실제 Unity 프로젝트로 검증 | M0의 검증 프로젝트와 Editor 정답 추출기로 만든 정답 파일과 비교한다. 토큰은 `bench`로 측정한다. |
| 하위 호환 유지 | §2.4의 호환 규칙. 기존 골든 테스트는 의도한 "키 추가"가 아니면 바뀌면 안 된다. |

## 2. 공통 설계 결정

### 2.1 현재 코드에서 재사용할 것

| 모듈 | 재사용할 부분 | 쓰이는 기능 |
|---|---|---|
| `internal/parser` | `Parse`/`ParseFile`이 블록(ClassID, FileID, TypeName, Fields, IsStripped, RawBody)을 돌려줌. `ScanInlinePPtrs`, `AsInt64` | 전부 |
| `internal/document` | `Doc`(fileID·이름·타입 조회), `ResolveField`, `PrefabInstanceOverrides`/`Names`/`SourceGUID` | Tree, 참조, 적용 값, Diff |
| `internal/deps` | `FindProjectRoot`, `ResolveScripts`(조기 종료 탐색), `ScriptName`, `unityAssetPath`(PackageCache 경로를 Packages 경로로) | 전부. 일반화 필요(§4) |
| `internal/app/scripts.go` | `scriptNames`(스크립트 GUID를 이름으로) | Tree, 참조, Names, Diff, Health |
| `internal/mutation/scenereparent.go` | `blockFatherID`, `blockChildIDs`, `blockGameObjectID`, `blockComponentIDs` | Tree. 공용 패키지로 옮겨야 함 |
| `internal/mutation/sceneoverride.go` | `ReadOverrideValue`, `UnityPropertyPath`, `referenceFileID`/`GUID`, 원본 프리팹 검증 로직 | 실제 적용 값 |
| `internal/app/service.go` | `loadSourcePrefab(project, guid)` | Tree(인스턴스 펼치기), 적용 값 |
| `internal/xref` | `ScanInbound`(Assets 아래 YAML 확장자 목록, 파싱 실패 시 indeterminate 처리) | 역참조, Health |
| `internal/impact` | `ScanPrefabImpact`(프리팹 인스턴스 위치, 중첩 깊이) | 역참조(프리팹) |
| `internal/safety` | `ExtractRefs`(블록·필드 경로별 PPtr), `CheckBytes`(그래프 검증), 결과 묶기 | 참조, Health |
| `internal/contextpack` | `Options`, `EstimateTokens`, `enforceBudget`, `OMITTED` 규약 | Context Pack v2 |
| `internal/bench` | 원본 대비 토큰 비율 측정 | 전 기능 토큰 검증 |
| `internal/app` `Changes` | fileID 기준 블록 추가·삭제·변경 비교, `ChangesPayload` | Semantic Diff |
| `internal/mcp` | 읽기 전용 도구 등록 방식 | 새 읽기 도구 |

### 2.2 지금 코드의 제약 (계획에 반영함)
- `app/service.go`가 3,300줄이다. 새 로직은 **새 `internal/` 패키지**에 넣고, `app`은 조립과 출력 형식만 맡는다. 출력 형식은 `app/format_<기능>.go`로 나눈다.
- `inspect`는 필드 **이름만** 출력한다(`fields=a,b,c`). 값과 참조 해석을 보여 주려면 새 플래그가 필요하다(§5.3).
- `deps.BuildIndex`는 프로젝트 루트 전체를 훑는다. `Library/`가 크면 느릴 수 있어서 M0에서 측정한다.
- `xref.ScanInbound`는 `Assets/`만 훑는다. 로컬 패키지(`Packages/`) 안의 에셋은 빠진다.
- `context-pack`은 `--project`를 거부한다. 게이트를 열어야 한다.
- `diff`라는 이름은 패치 계획 요약 명령이 이미 쓰고 있다. Semantic Diff는 기존 `changes` 명령에 `--against`를 붙여 확장한다.

### 2.3 새 패키지 구성
```
internal/project     프로젝트 루트, ProjectSettings/Packages 읽기, 바이너리 직렬화 감지
internal/assetref    PPtr {fileID, guid, type}을 사람이 읽을 형태로 해석 (내장 리소스, 서브 에셋)
internal/hierarchy   Transform/RectTransform/PrefabInstance/stripped/SceneRoots로 트리 구성
internal/unityevent  UnityEvent m_PersistentCalls 해석
internal/names       태그·레이어·빌드 씬·Animator·InputActions·NGO 이름 수집
internal/prefabchain 오버라이드 → Variant → 원본으로 실제 적용 값 계산
internal/semdiff     두 버전의 블록·필드 의미 단위 비교
internal/health      검진 항목 실행과 결과 묶기
```
의존 방향은 `app` → 새 패키지들 → `parser`/`document`/`deps`/`safety` 한쪽뿐이다. 새 패키지는 안전 커널을 직접 import하지 않는다(seamguard 규칙 유지).

### 2.4 하위 호환 규칙
1. 기존 명령의 기존 출력 키, 키 순서, 종료 코드, 오류 문자열은 바꾸지 않는다.
2. 새 정보가 나가는 방법은 세 가지뿐이다: **새 명령**, **새 플래그**, **줄 끝에 새 키 추가**. 줄 끝 추가는 프로젝트 안에서만 한다(`script=`가 이미 이 방식이다).
3. 프로젝트 밖에서 기존 명령을 실행하면 출력이 지금과 바이트 단위로 같아야 한다. 테스트로 고정한다.
4. JSON 출력에는 선택 필드만 추가한다. 기존 필드를 지우거나 이름을 바꾸지 않는다.
5. 골든 테스트 변경은 커밋 메시지에 "의도된 키 추가"로 적고, 단언을 약하게 만들지 않는다.

### 2.5 출력 규약
- 첫 줄은 상태와 요약이다: `OK <명령> key=value ...`.
- 그다음 대문자 태그로 시작하는 항목 줄이 온다: `NODE`, `FIELD`, `REF`, `USAGE`, `PARAM`, `CHANGE`, `FINDING` 등.
- 이름은 항상 `strconv.Quote`로 감싼다. 경로는 프로젝트 기준 `/` 구분 경로다.
- 정렬 규칙은 명령마다 문서에 적는다. 기본은 파일 내 순서, 그다음 fileID다.
- `--view tiny`는 첫 줄만, `compact`가 기본, `detail`은 추가 키를 보인다.
- `--json`은 같은 정보를 구조화해서 내보낸다.
- `UNKNOWN reason=` 코드는 이 목록에서만 쓴다. 새 코드를 추가하면 문서와 테스트도 함께 고친다.

| 코드 | 뜻 |
|---|---|
| `no_project` | 프로젝트 루트를 찾지 못함 |
| `guid_not_found` | 어느 .meta도 그 GUID를 선언하지 않음 |
| `binary_serialization` | 텍스트가 아닌 직렬화 파일 |
| `unparseable` | 파싱 실패 |
| `nested_prefab_unverified` | 중첩 프리팹 fileID 계산을 검증하지 못함 |
| `managed_reference` | SerializeReference 데이터 |
| `unsupported_class` | 다루지 않는 클래스 |
| `ambiguous` | 후보가 여럿이라 하나로 정할 수 없음 |
| `package_not_unpacked` | PackageCache에 패키지가 아직 없음 |

### 2.6 성능 예산 (캐시 도입 여부의 기준)
- 단일 파일 명령(트리, 참조 해석 포함): 검증 프로젝트에서 300ms 이하, 10만 파일 합성 프로젝트에서 1초 이하.
- 프로젝트 전체 명령(역참조, Names, Health): 검증 프로젝트에서 1초 이하, 10만 파일 합성 프로젝트에서 3초 이하.
- 측정은 Go 벤치마크와 CLI 실행 시간으로 하고, 기존 Windows CI에서도 잰다.
- 예산을 넘으면 먼저 탐색 범위를 줄이고 조기 종료를 넣는다. 그래도 넘을 때만 캐시를 제안한다.

## 3. 마일스톤과 의존 관계

```
M0 기반 ─┬─ internal/project ─────────────────┐
         ├─ deps.ResolveGUIDs (범위 한정 해석) ─┤
         └─ 검증 프로젝트 + Editor 정답 추출기 ─┼──▶ 모든 기능의 정확성 검증
                                               │
M1 ── Project Info ◀ project                   │
   ── Scene Tree   ◀ parser/document, scripts, (선택) loadSourcePrefab
   ── 참조 해석    ◀ ResolveGUIDs, project, unityevent, Tree(경로 이름)
                                               │
M2 ── 역참조        ◀ xref 확장, 참조 해석, impact
   ── Project Names ◀ project, animator/input/ngo 리더
   ── 실제 적용 값  ◀ Tree(프리팹 처리), sceneoverride, prefabchain
                                               │
M3 ── Context Pack v2 ◀ M1 + M2 (라이브러리로 사용)
                                               │
M4 ── Semantic Diff ◀ Tree, 참조 해석, (선택) 적용 값
   ── Health        ◀ 참조 해석, Names, 역참조, safety.CheckBytes
M5 ── 공간 기능 유지 (전 기간)
```

**병렬 가능한 것:** M1의 Project Info는 Tree·참조 해석과 독립이다. M4의 Semantic Diff는 M1만 끝나면 시작할 수 있다(적용 값 연동은 나중에).

| 기능 | 난이도 | 규모 | 가장 큰 위험 |
|---|---|---|---|
| Project Info | 하 | S | ProjectSettings 필드명이 버전마다 다름 |
| Scene Tree | 중 | M | 프리팹 인스턴스 내부, 추가·제거된 오브젝트 |
| 참조 해석 | 중 | M | 서브 에셋(FBX 메시)과 내장 리소스 |
| 역참조 | 중하 | S | 프로젝트 전체 탐색 성능 |
| Project Names | 중 | M | NGO·Input System 패키지 버전별 필드명 |
| 실제 적용 값 | 상 | L | 중첩 프리팹 fileID 계산, Variant 체인, 배열 |
| Context Pack v2 | 중상 | M | 선별 규칙의 결정론성과 호환 |
| Semantic Diff | 중상 | L | 잡음(Unity가 저절로 바꾸는 값) 분류 |
| Health | 중 | M | 오탐 관리 |

## 4. M0 — 기반 작업

### 4.1 검증 프로젝트 (사용자 협조 필요)
Editor를 쓰는 작업이라 직접 할 수 없다. 작은 Unity 6 프로젝트 `ctx-sandbox`를 아래 내용으로 만들어 주면 된다. 새 게임 프로젝트를 그대로 써도 된다.
- **설정:** URP, Input System(Project-wide Actions 포함), NGO, TextMeshPro.
- **씬 3개 이상:** Boot / Main(일반 오브젝트, UI Canvas, 프리팹 인스턴스) / NetworkTest.
- **프리팹:**
  - 일반 프리팹(PlayerController 같은 스크립트 포함)
  - Variant 1개
  - 중첩 프리팹(프리팹 안에 프리팹)
  - NetworkObject 프리팹 2개(하나는 NetworkPrefabsList에 등록, 하나는 미등록)
- **오버라이드:** 씬 인스턴스에 일반 값, 배열 크기, 오브젝트 참조, 컴포넌트 추가·제거 오버라이드를 각각 하나 이상.
- **UI:** Button `onClick`에 메서드 연결 1개 이상, 비어 있는 연결 1개.
- **Animator:** 파라미터(float/int/bool/trigger), 레이어 2개, 하위 상태 머신이 있는 컨트롤러.
- **ScriptableObject:** 다른 에셋을 참조하는 것 1개.
- **일부러 망가뜨린 것:** Missing Script 하나(스크립트 파일 삭제), 깨진 참조 하나.
- **커밋 범위:** `Assets/`, `Packages/manifest.json`, `Packages/packages-lock.json`, `ProjectSettings/`를 Force Text 직렬화로 저장한다. `Library/`는 커밋하지 않는다. 스크립트 이름 테스트에 필요한 패키지 `.cs.meta`만 따로 복사한다(소스 없이 메타만).

### 4.2 Editor 정답 추출기
- `tools/unity/CtxGroundTruth.cs`(Editor 전용)를 작성한다. 메뉴 `Tools/unity-ctx/Export Ground Truth`를 한 번 실행하면 `ground-truth/*.json`이 나온다.
- **추출 내용:**
  - 각 씬·프리팹의 계층: 이름, 순서, 활성, 태그, 레이어, `GlobalObjectId`(로컬 fileID, prefab id)
  - 컴포넌트 타입과 스크립트 경로
  - `SerializedObject`로 순회한 모든 속성의 **실제 적용 값**, 참조 대상의 에셋 경로와 서브 에셋 이름
  - `PrefabUtility.GetPropertyModifications`
  - Animator 파라미터·상태
  - InputActionAsset의 맵·액션
  - 빌드 씬, 태그·레이어
  - NGO 네트워크 프리팹 목록과 `GlobalObjectIdHash`
- 이 JSON을 `testdata/sandbox/` 아래에 커밋해서 **테스트 정답(oracle)** 으로 쓴다. CI에는 Editor가 필요 없다(AGENTS 규칙 유지).
- 중첩 프리팹 오브젝트의 fileID 계산식, 즉 `(인스턴스 fileID XOR 원본 fileID) & 0x7FFFFFFFFFFFFFFF`로 알려진 값은 추출된 `GlobalObjectId`로 검증한다. 맞지 않으면 그 기능은 `UNKNOWN reason=nested_prefab_unverified`로 남긴다.

### 4.3 공통 코드
- **`deps.ResolveGUIDs(root, guids, accept func(assetPath) bool)`:** `ResolveScripts`를 일반화해서 `Assets/`, `Packages/`, `Library/PackageCache/`만 훑고, 원하는 GUID를 다 찾으면 멈춘다. `ResolveScripts`는 이 함수를 감싸는 형태로 남겨 호환을 지킨다.
- **`internal/project`:**
  - `Open(path)`: 루트를 탐지하거나 `--project`를 검증한다.
  - `Settings`: 필요한 ProjectSettings 파일만 읽는다.
  - `IsBinary(file)`: 바이너리 직렬화를 감지한다.
- **계층 헬퍼 이동:** `blockFatherID` 등을 `internal/hierarchy`로 옮기고, `mutation`이 그것을 import하게 바꾼다. 동작은 바꾸지 않는다.

### 4.4 기준선 측정
- 검증 프로젝트와 10만 파일 합성 프로젝트에서 측정한다:
  - 기존 `deps`(`BuildIndex`), `xref`, 스크립트 해석 시간
  - 대표 씬·프리팹의 원본 토큰 수
- `deps.BuildIndex`가 예산을 넘으면 `ResolveGUIDs`로 바꾼다. 바꾸기 전에 검증 프로젝트에서 결과가 완전히 같은지 확인한다.

### 완료 조건
- [ ] 검증 프로젝트와 정답 JSON이 저장소에 있음(또는 별도 저장소로 연결됨).
- [ ] 중첩 프리팹 fileID 계산식의 검증 결과가 기록됨.
- [ ] `ResolveGUIDs`, `project.Open`의 단위 테스트, 그리고 기존 `ResolveScripts` 테스트가 그대로 통과.
- [ ] 기준선 수치를 `docs/TESTING.md`에 기록.

## 5. M1 — 처음 들어왔을 때 파악하기

### 5.1 Project Info
**목표:** 세션 시작 시 한 번 실행해서 프로젝트의 기본 사실을 파악한다.

```
$ unity-ctx project info .
OK project root=. unity=6000.0.32f1 pipeline=URP input=input_system packages=21 build_scenes=3 netcode=ngo
PACKAGE name="com.unity.netcode.gameobjects" version=2.1.1 source=registry
PACKAGE name="com.unity.render-pipelines.universal" version=17.0.3 source=registry
SCENE index=0 path=Assets/Scenes/Boot.unity enabled=1
PIPELINE default=Assets/Settings/PC_RPAsset.asset evidence=graphics_settings
QUALITY level="PC" pipeline=Assets/Settings/PC_RPAsset.asset
INPUT handler=input_system project_actions=Assets/InputSystem_Actions.inputactions
```

- **CLI 구조:** `project` 가상 네임스페이스를 새로 만든다(`meta`, `spatial`처럼 따로 분기). 위치 인수는 프로젝트 안의 아무 경로나 된다. `--view tiny`는 첫 줄만 보인다.
- **읽는 파일:**
  - `ProjectSettings/ProjectVersion.txt`
  - `Packages/manifest.json`(직접 의존성), `packages-lock.json`(버전·출처) — `encoding/json` 사용
  - `EditorBuildSettings.asset`(`m_Scenes`, Input System 설정 참조)
  - `ProjectSettings.asset`(`activeInputHandler`, 제품명)
  - `GraphicsSettings.asset`, `QualitySettings.asset`(렌더 파이프라인 에셋 참조)
- **추측 금지 규칙:** `pipeline`은 증거로만 정한다.
  - RP 에셋 참조가 없으면 `builtin`이다.
  - 참조가 있으면 그 에셋의 스크립트 이름(예: UniversalRenderPipelineAsset)으로 정한다.
  - 스크립트를 못 찾아도 RP 패키지가 정확히 하나만 설치돼 있으면 그 패키지로 정하고 `evidence=package`를 붙인다.
  - 나머지 경우는 `UNKNOWN`이다.
- **재사용:** `deps.FindProjectRoot`, `ResolveGUIDs`, `parser`.
- **신규:** `internal/project`(설정 리더), `app/format_project.go`, CLI `runProject`.
- **테스트:**
  - 설정 리더 단위 테스트(ProjectSettings 파일 조각 고정 데이터)
  - 검증 프로젝트 골든 출력
  - 정답 JSON과 빌드 씬·태그·입력 방식 비교
  - 바이너리 직렬화 파일이 `UNKNOWN reason=binary_serialization`이 되는지
- **완료 조건:** 검증 프로젝트에서 정답과 100% 일치, 출력 30줄 이하(direct 패키지 수에 비례), 성능 예산 충족, MCP `unity_project_info` 추가.

### 5.2 Scene Tree
**목표:** 씬이나 프리팹의 생김새를 한눈에 보인다.

```
$ unity-ctx scene tree Assets/Scenes/Main.unity --depth 3
OK tree file=Assets/Scenes/Main.unity roots=4 objects=37 shown=21 prefab_instances=3
"Main Camera" #330585546 [Camera, AudioListener, UniversalAdditionalCameraData]
"Player" #832575519 prefab=Assets/Prefabs/Player.prefab overrides=5
"Canvas" #100 layer=UI [Canvas, CanvasScaler, GraphicRaycaster]
  "StartButton" #110 [Image, Button onClick=GameManager.StartGame]
    "Text (TMP)" #120 [TextMeshProUGUI text="Start"]
  "HUD" #130 inactive [CanvasGroup]
OMITTED reason=depth nodes=16
```

- **표기:** 들여쓰기는 깊이당 2칸, `#fileID`는 GameObject의 fileID다.
- **보이는 속성:** 기본값이 아닐 때만 비활성, 태그, 레이어를 보인다.
- **컴포넌트 이름:** 프로젝트 안이면 스크립트 이름, 밖이면 `MonoBehaviour`.
- **UI 요약(고정 목록):** Button의 onClick 대상, TMP 텍스트 앞 24자.
- **플래그:**
  - `--id N`: 그 오브젝트를 루트로 한 하위 트리
  - `--depth N`
  - `--expand-prefabs`: `--project`가 필요하다. 원본 프리팹을 읽어 인스턴스 내부를 `(prefab)` 표시와 함께 펼친다.
  - `--max-tokens`
- **순서:**
  - 루트: `SceneRoots.m_Roots` 순서. 없으면(Unity 2021 이전) Transform의 `m_RootOrder`, 그다음 fileID.
  - 자식: `m_Children` 순서.
  - 프리팹 인스턴스: `m_TransformParent`로 부모 아래에 붙인다.
- **어려운 경우:**
  - stripped Transform으로 연결된 자식
  - `m_AddedGameObjects`/`m_AddedComponents`(인스턴스에 추가된 것)
  - `m_RemovedComponents`/`m_RemovedGameObjects`
  - 인스턴스 안의 인스턴스

  펼치지 않을 때는 인스턴스를 하나의 노드로 보이고 개수만 표시한다.
- **재사용:** 이동한 계층 헬퍼, `scriptNames`, `document.PrefabInstance*`, `loadSourcePrefab`.
- **신규:** `internal/hierarchy`(트리 구성, 결정론적 순회), `internal/unityevent`(onClick 요약), `app/format_tree.go`.
- **테스트:**
  - 고정 데이터(기존 `simple_scene`, `unity6_sample_scene`, override 프로젝트)로 골든 출력
  - 검증 프로젝트 정답과 **이름·순서·부모·활성·컴포넌트 목록 100% 일치**
  - 블록 순서를 섞은 파일로 같은 출력이 나오는지(결정론)
  - 순환 참조·없는 부모를 가진 손상 파일은 `WARN`을 내고 멈추지 않는지
- **완료 조건:**
  - 위 테스트 통과
  - 검증 프로젝트 Main 씬에서 기본 깊이 출력 토큰이 원본의 15% 이하(초기 목표, M0 기준선으로 보정)
  - MCP `unity_tree` 추가

### 5.3 참조 해석
**목표:** `{fileID, guid, type}`을 "무엇을 가리키는지"로 바꾼다.

```
$ unity-ctx scene inspect Main.unity --id 140 --values
OK component=MonoBehaviour fileID=140 script=Assets/Scripts/PlayerController.cs fields=...
FIELD moveSpeed=5
FIELD weapon ref=Assets/Prefabs/Sword.prefab
FIELD target ref=#1234 "Enemy" GameObject
FIELD bodyMesh ref=Assets/Models/Hero.fbx:"HeroMesh" Mesh
FIELD icon ref=none
FIELD sfx ref=UNKNOWN reason=guid_not_found guid=8f3a… file_id=8300000
FIELD onDeath call=GameManager.OnPlayerDied target=#200 "GameManager" mode=void
$ unity-ctx scene get Main.unity --id 140 --field weapon
OK field=weapon value={fileID: 1161…, guid: 3c9e…, type: 3} ref=Assets/Prefabs/Sword.prefab
```

- **`inspect --values`(새 플래그):**
  - 한 줄에 필드 하나를 출력한다.
  - Unity 관리용 키는 기본으로 숨긴다: 비어 있는 `m_ObjectHideFlags`, `m_CorrespondingSourceObject`/`m_PrefabInstance`/`m_PrefabAsset`(null일 때), `m_EditorHideFlags`, `m_EditorClassIdentifier`, `serializedVersion`. `--all`을 주면 보인다.
  - 리스트는 앞 8개까지만 보이고 `items=K`를 붙인다.
- **`get`:** 프로젝트 안에서 값이 참조일 때만 줄 끝에 `ref=`를 붙인다(호환 규칙 2).
- **해석 규칙(`internal/assetref`):**
  1. `fileID: 0`이면 `none`.
  2. GUID가 없으면 같은 파일 안의 블록이다. 이름과 타입을 보인다.
  3. GUID가 내장 리소스(`0000000000000000e000…`, `…f000…`)면 `builtin:<fileID>`. 이름은 실제 파일로 검증한 소수의 표에 있을 때만 붙인다.
  4. 그 밖에는 `ResolveGUIDs`로 에셋 경로를 찾는다.
     - 대상이 YAML 에셋이고 fileID가 주 객체가 아니면, 그 파일을 읽어 하위 객체 이름을 붙인다. 한 번 실행 안에서만 기억한다.
     - 모델 파일은 `.meta`의 `internalIDToNameTable`로 서브 에셋 이름을 찾는다.
  5. 끝내 못 찾으면 `UNKNOWN`과 이유 코드.
- **UnityEvent(`internal/unityevent`):** `m_PersistentCalls.m_Calls[]`의 `m_Target`, `m_TargetAssemblyTypeName`, `m_MethodName`, `m_Mode`, `m_Arguments`를 `call=Type.Method target=… mode=…`로 보인다. 대상이 없거나 메서드 이름이 비면 `call=EMPTY`.
- **재사용:** `safety.ExtractRefs`(필드 경로별 PPtr 목록), `ResolveGUIDs`, `document`, `scriptNames`.
- **신규:** `internal/assetref`, `internal/unityevent`, `inspect --values` 형식 함수.
- **테스트:**
  - 리졸버 표 테스트(로컬, 외부, 서브 에셋, 내장, 없음, 미해결)
  - 검증 프로젝트의 모든 참조를 정답의 대상 경로·서브 에셋 이름과 비교(**일치율 100%, 나머지는 반드시 UNKNOWN이고 틀린 이름은 0건**)
  - 프로젝트 밖에서 `get`, `inspect` 출력이 지금과 같은지
- **완료 조건:** 위 테스트 통과, `--values` 출력이 원본 블록 토큰의 40% 이하(초기 목표), MCP `unity_get`이 `ref`를 포함하고 `unity_inspect` 추가.

## 6. M2 — 연결과 실제 값

### 6.1 역참조 (usages)
**목표:** "이 에셋(또는 그 안의 객체)을 누가 쓰나"에 답한다.

```
$ unity-ctx project usages Assets/Scripts/PlayerController.cs
OK usages target=Assets/Scripts/PlayerController.cs guid=2b4d… files=2 hits=3 indeterminate=0
USAGE file=Assets/Prefabs/Player.prefab fileID=3456… field=m_Script object="Player"
USAGE file=Assets/Scenes/Main.unity fileID=… field=m_Script object="Player (2)"
$ unity-ctx project usages Assets/Prefabs/Player.prefab --id 5678…   # 프리팹 안 특정 객체
```

- **대상:** `.meta`가 있는 아무 에셋(스크립트, 머티리얼, 텍스처, 프리팹, ScriptableObject). `--id`로 대상 안의 객체를 좁힌다.
- **결과 줄:** 참조하는 블록, 필드 경로, 그 블록이 속한 GameObject 이름을 보인다. 프리팹이면 인스턴스 수와 중첩 깊이도 보인다(`impact` 재사용).
- **재사용:** `xref.ScanInbound`. 두 가지를 확장한다:
  - fileID 집합이 비면 "모든 fileID"
  - 결과에 블록·필드 위치 포함

  `xref.isUnityYAMLAssetExt` 목록, indeterminate 규약, `impact.ScanPrefabImpact`, `assetref`(대상 이름)도 쓴다.
- **신규:** `xref.ScanUsages`, `app/format_usages.go`.
- **범위 확장:** `Packages/` 안의 로컬 패키지 에셋 포함 여부는 M0 성능 측정 뒤 결정한다.
- **테스트:**
  - 합성 프로젝트 단위 테스트(직접 참조, 중첩, 읽을 수 없는 파일 → indeterminate)
  - 검증 프로젝트에서 정답의 참조 관계를 뒤집은 것과 완전 일치
  - 결과 정렬의 결정론
- **완료 조건:** 위 테스트 통과, 성능 예산 충족, MCP `unity_usages` 추가. 기존 `prefab impact` 출력은 그대로 둔다.

### 6.2 Project Names
**목표:** C#이 문자열로 참조하는 이름을 한곳에서 보인다. `SetTrigger("Jump")`, `CompareTag("Enemy")` 같은 코드를 쓰기 전에 확인하는 용도다.

```
$ unity-ctx project names . --kind animator
OK names kinds=animator controllers=2
PARAM controller=Assets/Animation/Player.controller name="Jump" type=trigger
PARAM controller=Assets/Animation/Player.controller name="Speed" type=float
STATE controller=Assets/Animation/Player.controller layer="Base Layer" path="Locomotion/Run" default=0
$ unity-ctx project names . --find Jump
NAME kind=animator_param name="Jump" where=Assets/Animation/Player.controller
NEAR kind=input_action name="jump" where=Assets/InputSystem_Actions.inputactions map="Player"
```

- **종류(`--kind`):**

  | kind | 출처 |
  |---|---|
  | `tags`, `layers`, `sorting_layers` | TagManager |
  | `scenes` | 빌드 씬. `SceneManager.LoadScene`에 쓰는 이름과 인덱스 |
  | `animator` | `.controller`: 파라미터와 타입, 레이어, 상태 경로(하위 상태 머신 포함), 전이 조건이 참조하는 파라미터 |
  | `input` | `.inputactions` JSON: 맵, 액션, 타입, 컨트롤 스킴 |
  | `network` | NetworkPrefabsList 에셋: 프리팹 경로, `GlobalObjectIdHash` |
  | `resources` | `Resources/` 폴더 아래 경로. `Resources.Load`에 쓰는 키 |

  기본값은 전부이고, 종류별 개수만 보인다.
- **`--find X`:** 정확히 일치하는 이름을 `NAME`으로, 대소문자만 다른 것을 `NEAR`로 보인다. 유사도 추측은 하지 않는다.
- **추측 금지:** NGO와 Input System은 패키지 버전마다 직렬화 필드명이 다를 수 있다. 검증 프로젝트의 버전에서 확인한 필드명만 지원하고, 그 밖의 경우는 `UNKNOWN reason=unsupported_class`로 표시한다. 지원 버전은 문서에 적는다.
- **Animator 타입 코드:** float=1, int=3, bool=4, trigger=9로 알려져 있다. 정답 JSON으로 확인한다.
- **재사용:** `internal/project`, `parser`(controller·NetworkPrefabsList는 YAML), `ResolveGUIDs`, `scriptNames`(NetworkPrefabsList 식별).
- **신규:** `internal/names`(종류별 리더 + `--find`), `app/format_names.go`.
- **테스트:**
  - 리더별 고정 데이터 단위 테스트(controller 조각, inputactions JSON)
  - 검증 프로젝트 정답과 종류별 완전 일치
  - `--find`의 대소문자 규칙
- **완료 조건:** 위 테스트 통과, 성능 예산 충족, MCP `unity_names` 추가.

### 6.3 실제 적용 값 (Prefab Override 포함)
**목표:** 프리팹 인스턴스 안 객체의 값이 실제로 얼마인지와 그 값이 어디서 왔는지를 보인다.

```
$ unity-ctx scene get Main.unity --id 832575519 --target 3456… --field moveSpeed --effective --project .
OK field=moveSpeed value=7.5 origin=scene_override chain=scene>Assets/Prefabs/PlayerVariant.prefab>Assets/Prefabs/Player.prefab
$ unity-ctx scene inspect Main.unity --id 832575519 --target 3456… --effective --values --project .
FIELD moveSpeed=7.5 origin=scene_override
FIELD maxHealth=150 origin=Assets/Prefabs/PlayerVariant.prefab
FIELD weapon ref=Assets/Prefabs/Sword.prefab origin=Assets/Prefabs/Player.prefab
```

- **대상 지정:** `scene set` 오버라이드와 같다. `--id <인스턴스> --target <원본 fileID>`이고, stripped 블록 id면 `--target`을 생략한다.
- **계산(`internal/prefabchain`):**
  1. 대상 객체가 정의된 가장 안쪽 프리팹까지 원본 체인을 만든다. Variant는 루트 PrefabInstance의 `m_SourcePrefab`, 중첩은 프리팹 안 PrefabInstance로 따라간다.
  2. 가장 바깥(씬)부터 안쪽 방향으로, 해당 객체·속성 경로의 `m_Modifications`를 찾는다.
     - 처음 찾은 것이 적용 값이다.
     - 없으면 정의된 프리팹의 원래 값이다.
  3. 중첩 단계에서 객체의 fileID를 바꿔 적는 계산식은 M0에서 검증된 경우에만 쓴다.
- **다루는 것:** 스칼라 값, 오브젝트 참조(`objectReference`), 배열 크기(`Array.size`)와 원소(`Array.data[i]`), 추가·제거된 컴포넌트(이 경우 `origin=added_component` 또는 `removed`).
- **다루지 않는 것(`UNKNOWN`):** SerializeReference(`managed_reference`), 검증 안 된 중첩 계산(`nested_prefab_unverified`), 원본 프리팹이 없음(`guid_not_found`).
- **재사용:** `mutation/sceneoverride.go`의 대상 해석·`UnityPropertyPath`·`ReadOverrideValue`, `loadSourcePrefab`, `document.PrefabInstanceOverrides`, `assetref`(참조 값 표시), Tree의 인스턴스 처리.
- **신규:** `internal/prefabchain`, `get`/`inspect`의 `--effective` 플래그.
- **기존 기능 개선:** 지금 `scene set` 오버라이드는 중첩 객체를 `UNSUPPORTED_OVERRIDE_TARGET`으로 거부한다. 계산식이 검증되면 같은 체인으로 이 거부를 풀 수 있지만, 이번 범위에는 넣지 않고 후속 후보로 둔다.
- **테스트:**
  - 체인 단위 테스트(일반 → Variant → 중첩, 배열, 참조, 추가·제거 컴포넌트)
  - **검증 프로젝트 정답의 SerializedObject 값과 모든 인스턴스 객체·속성에서 비교:** 정확 일치 아니면 UNKNOWN. 틀린 값은 0건.
  - 프로젝트 밖에서 `--effective`를 쓰면 `ERROR ... requires --project`.
- **완료 조건:** 위 테스트 통과, UNKNOWN 비율(검증 프로젝트 기준)을 측정해 문서화, MCP `unity_get`에 `effective` 인자 추가.

## 7. M3 — Context Pack v2 (토큰 예산 안에서 선별)
**목표:** "이 작업에 필요한 정보만" 예산 안에서 한 번에 준다.

```
$ unity-ctx scene context-pack Main.unity --focus StartButton \
    --task "시작 버튼이 Jump 애니메이션을 재생하게" --include all --project . --max-tokens 800
TASK_CONTEXT focus="StartButton" task="…"
PROJECT unity=6000.0.32f1 pipeline=URP input=input_system netcode=ngo
FOCUS path="Canvas/StartButton" #110 [Image, Button]
FIELD Button.m_OnClick call=GameManager.StartGame target=#200 "GameManager"
TREE "Canvas" #100 > "StartButton" #110 children=1 siblings=2
NAME kind=animator_param name="Jump" type=trigger controller=Assets/Animation/Player.controller
USAGE …
OMITTED section=objects lines=31 reason=token_budget
```

- **호환:** `--include`가 없으면 지금 출력과 똑같다(골든 그대로). `--include project,focus,fields,tree,overrides,names,usages,objects|all`로 켠다. `--project`를 허용한다.
- **선별 규칙(결정론):**
  1. 섹션 우선순위는 고정이다: `TASK_CONTEXT` > `PROJECT`(1~2줄) > `FOCUS` > `FIELDS`(초점 컴포넌트의 값과 해석된 참조) > `OVERRIDES`(초점이 인스턴스 안이면 적용 값) > `NAMES` > `TREE` > `USAGES` > `OBJECTS`(기존 목록).
  2. 섹션 안의 줄 순서:
     - `TREE`는 초점에서 가까운 순서(조상 → 자식 → 형제)
     - `NAMES`는 초점과의 연관 순서: 초점에 Animator가 있으면 그 컨트롤러, PlayerInput이 있으면 그 액션 자산, 태그와 레이어
     - 같은 우선순위면 이름순, 그다음 fileID순
  3. **작업 문장 반영:** 이름 단어 일치만 쓴다. `--task` 문장을 단어로 나눠 이름(오브젝트, 스크립트, 파라미터, 액션)과 정확히(대소문자 무시) 일치하면 그 줄을 섹션 안 맨 앞으로 올린다. 의미 추론은 하지 않는다.
  4. 예산 배분은 우선순위 순으로 줄 단위로 채운다. 각 섹션에서 잘린 개수는 `OMITTED section=… lines=N`으로 남기며, 이 줄들의 자리는 미리 확보한다. **예산을 절대 넘지 않는다.**
- **재사용:** 기존 `contextpack.Build`(objects 섹션), `EstimateTokens`, `enforceBudget`의 OMITTED 규약. M1·M2 패키지들은 문자열이 아닌 구조체를 돌려주는 라이브러리로 쓴다.
- **신규:** `contextpack/sections.go`(섹션 모델, 선별기), 섹션별 수집기.
- **테스트:**
  - 예산 경계 테스트(1토큰 단위로 줄이면서 절대 초과하지 않음, OMITTED 정확)
  - 결정론(같은 입력 반복 실행, 블록 순서 섞기)
  - 기존 골든 무변경
  - 검증 프로젝트의 대표 작업 5개로 "포함돼야 할 줄 목록"을 정해 두고, 800/1500 토큰 예산에서 포함률 측정
- **완료 조건:** 위 테스트 통과, 대표 작업에서 필수 줄 포함률 100%(1500 토큰)·80% 이상(800 토큰)(초기 목표), `bench`에 context-pack v2 측정 추가, MCP `unity_context_pack` 추가.

## 8. M4 — 변화와 상태

### 8.1 Semantic Git Diff
**목표:** "무엇이 바뀌었나"를 오브젝트 단위로 보인다.

```
$ unity-ctx scene changes Main.unity --against HEAD
OK changes file=Assets/Scenes/Main.unity vs=HEAD objects_added=1 objects_removed=0 changed=4
ADDED_OBJECT path="Canvas/QuitButton" #150 [Image, Button]
MOVED path="Enemy" #300 m_LocalPosition=(0,0,0)->(2,0,1)
REPARENTED path="Enemy" from="Spawners" to="Level"
CHANGED path="GameManager" component=GameManager field=startDelay 1->2
OVERRIDE_ADDED path="Player" target=3456… property=moveSpeed value=7.5
$ unity-ctx project changes . --against main     # 바뀐 Unity 파일 목록과 파일별 요약
```

- **호환:** `--against`가 없으면 지금처럼 `.bak~` 백업과 비교하고 출력도 같다. `--against REV`는 git, `--against FILE`은 파일 대 파일 비교다.
- **git 연동:** `git show REV:<경로>`로 옛 바이트를 읽는다(git 실행 파일 사용, Go 의존성 추가 없음). git이 없거나 저장소가 아니면 `ERROR GIT_UNAVAILABLE`/`NOT_A_REPOSITORY`. 새 파일이면 전체가 `ADDED`.
- **분류(`internal/semdiff`):** 블록을 fileID로 맞춘다(Unity fileID는 편집해도 유지됨).

  | 변화 | 분류 |
  |---|---|
  | GameObject 추가·삭제 | 계층 경로와 함께 |
  | 컴포넌트 추가·삭제 | 스크립트 이름과 함께 |
  | Transform 위치·회전·크기 | `MOVED`/`ROTATED`/`SCALED` |
  | `m_Father` 변화 | `REPARENTED` |
  | `m_Name` 변화 | `RENAMED` |
  | `m_Children` 순서만 변화 | `REORDERED` 한 줄 |
  | 일반 필드 | `CHANGED` (참조는 해석해서) |
  | `m_Modifications` | (target, propertyPath)로 맞춰 `OVERRIDE_ADDED/REMOVED/CHANGED` |

- **잡음 규칙:** `serializedVersion`만 바뀐 경우, 같은 내용에서 수정 목록 순서만 바뀐 경우는 따로 세고(`noise=N`) 줄로 내지 않는다. `--all`이면 보인다. 잡음 목록은 문서에 고정한다.
- **재사용:** 기존 `Changes`(fileID 비교, `ChangesPayload` 확장), `hierarchy`(경로 이름), `assetref`, `document.PrefabInstanceOverrides`, `scriptNames`.
- **신규:** `internal/semdiff`, `internal/gitsource`(git 호출만 담당하는 얇은 계층. 테스트에서 가짜로 바꿀 수 있게 함수 주입).
- **테스트:**
  - 분류별 단위 테스트(두 고정 데이터 쌍)
  - 임시 git 저장소를 만드는 CLI 테스트(git이 없으면 Skip — 전제 조건)
  - 검증 프로젝트에서 Editor로 만든 변경 커밋 몇 개의 기대 변화 목록과 비교
  - 결정론
- **완료 조건:** 위 테스트 통과, 백업 비교 기존 골든 무변경, MCP `unity_changes` 추가.

### 8.2 프로젝트 건강 검진
**목표:** 프로젝트 전체의 확실한 문제를 찾는다. 모든 항목은 오프라인으로 확정할 수 있는 것만 넣는다.

```
$ unity-ctx project health .
OK health files=124 errors=2 warnings=3
ERROR MISSING_SCRIPT count=2 files=Assets/Prefabs/Old.prefab,Assets/Scenes/Main.unity
WARN NETWORK_PREFAB_UNREGISTERED count=1 files=Assets/Prefabs/Bullet.prefab
WARN EMPTY_EVENT_TARGET count=1 files=Assets/Scenes/Main.unity
```

| 코드 | 수준 | 판정 근거 |
|---|---|---|
| `MISSING_SCRIPT` | ERROR | MonoBehaviour의 스크립트 GUID가 어떤 .meta에도 없거나 `m_Script`가 비어 있음. DLL에 있으면 정상 |
| `MISSING_PREFAB_SOURCE` | ERROR | PrefabInstance의 `m_SourcePrefab` GUID가 없음 |
| `GRAPH_INTEGRITY` | ERROR/WARN | 파일별 `safety.CheckBytes` 결과 요약 |
| `BROKEN_REF` | WARN | 내장 리소스가 아닌 GUID가 어디에도 없음. `package_not_unpacked`이면 따로 표시 |
| `BUILD_SCENE_MISSING` | ERROR | 빌드 씬 경로·GUID가 없음 |
| `EMPTY_EVENT_TARGET` | WARN | UnityEvent 대상이 없거나 메서드 이름이 비어 있음 |
| `ANIMATOR_UNKNOWN_PARAM` | WARN | 전이 조건이 없는 파라미터 이름을 참조 |
| `INPUT_UNKNOWN_ACTION_MAP` | WARN | PlayerInput 기본 액션 맵이 액션 자산에 없음 |
| `NETWORK_PREFAB_UNREGISTERED` | WARN | NetworkObject가 있는 프리팹이 어떤 NetworkPrefabsList에도 없음 |
| `NETWORK_HASH_DUPLICATE` | ERROR | 같은 `GlobalObjectIdHash`를 가진 서로 다른 프리팹 |

- **출력:** 기본은 코드별로 묶고(기존 결과 묶기 방식), `--detail`은 위치별 줄을 보인다. `--checks`로 항목을 고르고, `--scope`로 폴더를 좁힌다. ERROR가 있으면 종료 코드 1(CI 연동 가능). 기존 종료 코드 규약과 같다.
- **재사용:** `assetref`, `names`(Animator·Input·NGO), `xref`의 파일 순회, `safety.CheckBytes`, 결과 묶기, `scriptNames`.
- **신규:** `internal/health`(항목 인터페이스: `Check(project, files) []Finding`), `app/format_health.go`.
- **테스트:**
  - 항목별 양성·음성 고정 데이터
  - 검증 프로젝트에서 "일부러 망가뜨린 것"만 정확히 잡히는지(**오탐 0건, 미탐 0건**)
  - 결정론
  - 성능 예산
- **완료 조건:** 위 테스트 통과, 각 항목의 판정 근거를 `docs/COMMANDS.md`에 기록, MCP `unity_health` 추가.

## 9. M5 — 공간 기능 유지 정책
- `scan`/`check`/`suggest`/`patch`/`spatial*`/`arrangement`의 기존 테스트는 계속 통과해야 한다. 버그 수정만 하고 새 기능은 받지 않는다.
- **알려진 제약(유지):** `scan`의 Editor 쪽 C# 코드가 `UnityDecoScene.DungeonDecorator.RoomSurface` 타입을 직접 찾는다. 범용으로 만드는 일은 확장에 해당하므로 보류하고, `docs/COMMANDS.md`에 제약으로 적는다.
- M1의 Tree와 M2의 적용 값은 나중에 공간 기능이 다시 쓸 수 있도록 공간 패키지에 의존하지 않게 만든다.

## 10. 테스트 전략 총괄

| 층 | 무엇을 | 어디서 |
|---|---|---|
| 단위 | 새 패키지의 순수 함수(리더, 해석, 트리, 체인, diff 분류, 선별기) | `internal/<pkg>/*_test.go` |
| 골든 | CLI·서비스 출력 바이트 일치 | `internal/cli/run_test.go`, `internal/app/service_test.go` |
| 정답 비교 | 검증 프로젝트 정답 JSON과 비교 | `internal/<pkg>/sandbox_test.go`. 데이터가 없으면 Skip이 아니라 실패 — 필수 데이터로 커밋 |
| 호환 | 프로젝트 밖 출력 무변경, 기존 골든 무변경, `--include`/`--against` 없을 때 무변경 | 기존 테스트 + 추가 단언 |
| 결정론 | 반복 실행, 블록 순서 섞기, 파일 순회 순서 무관 | 기능별 1개 이상 |
| 교차 OS | 리눅스 + Windows CI(이미 구성됨) | `ci.yml` |
| 토큰 | 원본 대비 비율과 예산 준수 | `bench` 확장, 수치를 `docs/TESTING.md`에 기록 |
| 성능 | §2.6 예산 | Go 벤치마크 + 합성 대형 프로젝트 생성기(신규 `internal/testutil`) |

**정답 데이터 갱신 절차:** 검증 프로젝트를 고치면 Editor에서 추출기를 다시 실행하고, JSON 차이를 리뷰한 뒤 커밋한다. 정답 JSON은 사람이 손으로 고치지 않는다.

## 11. 위험과 대응

| 위험 | 대응 |
|---|---|
| 실제 프로젝트 검증에 사용자 Editor 작업이 필요 | M0 첫 작업으로 진행. 그 전에는 손으로 만든 고정 데이터로 개발하되 "정답 비교 통과"를 완료 조건에 넣는다 |
| 중첩 프리팹 fileID 계산식이 틀릴 가능성 | M0에서 정답으로 검증. 틀리면 해당 경우는 UNKNOWN |
| NGO·Input System 버전별 필드명 차이 | 검증 프로젝트 버전만 지원 표기, 나머지는 UNKNOWN |
| 대형 프로젝트 성능 | 조기 종료와 범위 한정 탐색. 예산 초과가 측정되면 그때 캐시 제안 |
| `service.go` 비대화 | 새 로직은 새 패키지, 출력 형식은 파일 분리 |
| Mixed/Binary 직렬화 프로젝트 | 감지해서 `UNKNOWN reason=binary_serialization` |
| 줄 끝 키 추가가 정확 일치 소비자를 깨뜨림 | 프로젝트 안에서만 추가. 변경 사항을 릴리스 노트에 명시 |

**후속 후보(이번 범위 밖):**
- C# 필드와 YAML 필드 일치 검사(이름 변경 시 값 초기화 경고). Health 항목으로 추가.
- 검증된 체인을 이용한 중첩 프리팹 오버라이드 쓰기.
- Addressables 키 수집.

## 12. 진행에 필요한 결정
1. **검증 프로젝트:** 새 게임 프로젝트를 그대로 쓸지, 별도 `ctx-sandbox`를 만들지 정한다. 저장소에 넣을지(`testdata/sandbox/`), 별도 저장소로 둘지도 정한다.
2. **NGO·Input System 버전:** 검증 프로젝트에서 쓰는 버전이 곧 지원 버전이 된다.
3. **명령 이름:** `project info|names|usages|health|changes`, `<ns> tree`, `inspect --values`, `--effective`, `context-pack --include`, `changes --against`. 바꾸고 싶은 이름이 있는지.
4. **M1 착수 순서:** Project Info → 참조 해석 → Tree를 제안한다. Tree의 UnityEvent 표시가 참조 해석 코드를 쓰기 때문이다.
