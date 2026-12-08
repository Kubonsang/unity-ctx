# 직렬화 컨텍스트 확장 개발 계획서

작성 기준: 브랜치 `claude/friendly-wozniak-2nyp6y`. 1판(`c373dc9`)에 사용자 검토 결정을 반영한 **2판**(`e66a862`)이고, 2판 승인 때 내려진 결정을 아래 "2판 승인 결정"에 더했다. **이 결정이 본문과 다르면 결정이 우선한다.** 본문은 그 결정에 직접 어긋나는 곳만 고쳤다. 진행 기록은 [`M0-LOG.md`](M0-LOG.md)에 남긴다.

## 1판에서 바뀐 것

| 항목 | 1판 | 2판 |
|---|---|---|
| 검증 프로젝트 | 사용자가 Editor에서 손으로 만듦 | 저장소 안 `ctx-sandbox`를 C# Editor 스크립트가 배치 모드로 자동 생성 |
| 지원 범위 | NGO 전용 분석 포함 | Core와 확장으로 나눔. 네트워크 패키지는 일반 MonoBehaviour로 처리 |
| 개발 순서 | M0~M5 | M0 → M1 → **M1.5** → M2 → M3 → M4 → M5. M5는 실제 Agent 벤치마크와 릴리스 준비 |
| MCP | 기능마다 추가 | M3에서 한꺼번에 통합 |
| 심각도 | ERROR/WARN | ERROR/WARN/INFO/UNKNOWN과 검색 범위(coverage) |
| Git 비교 | `changes --against X` | `--against-ref`/`--against-file` 명시 플래그, 모호하면 오류 |
| 중첩 프리팹 식별 | XOR 계산식을 검증한 뒤 사용 | 증거 경로(인스턴스 경로 + 원본 fileID)가 기본. 계산식은 정답으로 검증된 버전에서만 보조로 사용 |
| 토큰 | 추정치만 | `est_tokens`(추정)와 실제 모델 사용량을 따로 기록 |
| 성공 기준 | 토큰 비율 목표 | 정확성과 작업 성공률이 먼저. 토큰은 기록만 하고 목표로 두지 않음 |

## 2판 승인 결정 (2026-12-08)

승인 범위는 **M0 착수까지**다. M1 이후는 M0 결과를 본 뒤 진행한다. 정식 릴리스 태그와 main 병합은 사용자 승인 없이 하지 않는다.

| 항목 | 결정 | 고친 본문 |
|---|---|---|
| Unity 실행 경로 | **경로 C**: 사용자가 PC에서 PowerShell 스크립트를 직접 실행한다. 프로젝트 생성·에셋 생성·정답 추출·왕복 검증은 스크립트가 하고, 사용자에게 Scene·Prefab 제작을 요구하지 않는다. 실패하면 원인과 해결 방법을 출력한다. 경로 A는 나중에 검토한다 | §4.11, §15 |
| Unity 버전 선택 | 첫 실행 때 설치된 에디터 목록을 출력한다. `ProjectVersion.txt`가 있으면 그 버전만 쓴다. 없으면 Unity 6(6000.*) 에디터가 하나일 때 그것을 쓰고, 여럿이면 목록을 보여 주고 사용자가 고른다. **가장 높은 버전 자동 선택과 자동 업그레이드는 하지 않는다.** 고른 버전은 `ProjectVersion.txt`에 남는다. 검증 버전과 예상 호환 버전을 구분하고(§0.3), Input System 등 확장 패키지는 정확한 버전을 기록한다 | §4.10 |
| NGO | 초기 검증 프로젝트의 필수 패키지에서 뺀다 | §0.1 |
| 토큰 측정 | M1.5에서 한다. **Claude Code headless와 기존 구독만 쓰고, 별도 API 키와 유료 API는 쓰지 않는다(추가 API 비용 상한 $0).** `usage`의 입력·출력·캐시 읽기·쓰기를 따로 기록한다. 출력 하나의 정확한 토큰은 API 없이 잴 수 없으므로 추정치(`est_tokens`)로 기록하고 실제 값과 구분한다. 조건마다 예비 1회 → 정상이면 3회. 본 실행 전에 예상 사용량과 구독 한도 영향을 검토하고, 추가 비용이 생기는 방식이나 대규모 반복 실험은 사용자 승인 없이 하지 않는다 | §2.8, §6.2, §12 |
| M0 범위 축소 | M0는 다음만 한다: 기존 브랜치 회귀 확인, 최소 ctx-sandbox 생성기(Core), 기본 정답 추출기, 기존 쓰기 기능의 Unity 왕복 검증, 공통 프로젝트 탐색과 GUID 참조 해석 기반, 최소 실행 스크립트, Linux·Windows CI. Animator, Input System, Build Profiles, 렌더 파이프라인, 2단 이상 중첩 프리팹, 10만 파일 벤치마크, 전체 명령 행렬, testplay 스모크, 기준선 측정은 그 기능을 쓰는 마일스톤에서 필요한 만큼 넣는다 | §4.1, §4.4, §4.13, §4.14 |
| 원칙 추가 | 외부 LLM에 의존하는 기능을 unity-ctx에 넣지 않는다. 영구 캐시·벡터 DB·프로젝트 전체 인덱스는 필요가 입증되기 전에 넣지 않는다 | §1 |
| 정보 해석 측정 | 오답 수와 함께 **해석 성공률과 UNKNOWN 비율**을 잰다. 모두 UNKNOWN이면 오답이 0이어도 통과가 아니다. Core 일반 데이터는 해석해야 하고, 미지원 데이터의 UNKNOWN은 따로 센다. 정확성·지원 범위·해석률을 구분해 보고한다 | §12 |
| 쓰기 검증 | 실제 코드에서 쓰기 지원 범위를 확인한 뒤 왕복 목록을 만든다. 미지원 쓰기는 안전한 거부와 원본 보존을 검증한다. fileID 그래프만이 아니라 Unity import + `SerializedObject`로 확인한다. **검증이 실패해도 기존 안전 검사를 약화하거나 우회하지 않는다** | §4.6 |
| GUID | 원하는 GUID를 다 찾아 **멈춘 탐색**과 **전부 훑어 중복을 확인한 탐색**을 구분한다. 중복을 확인하지 못했으면 유일하다고 주장하지 않는다. 범위가 불완전하면 "없음"으로 단정하지 않는다. ERROR/WARN/INFO/UNKNOWN을 구분한다 | §4.7 |
| 샌드박스·정답 | 손상 파일은 `Assets` 밖(`ctx-sandbox/Broken/`)에 두어 Unity가 import하지 않게 한다. 왕복용 복사본에는 `.meta`를 복사하지 않아 GUID 중복을 막는다. 정답 해시는 에셋뿐 아니라 스크립트·`.meta`·설정·추출기 코드에도 건다. 해시가 맞지 않으면 오래된 정답을 쓰지 않는다. 실패 보고서와 로그는 커밋 전에 개인정보·로컬 경로·인증 정보를 지운다(스크립트가 치환하고 `sandboxctl verify`가 검사). 자동 생성 산출물도 커밋 전에 변경 범위를 검토한다 | §4.4, §4.5, §4.10 |
| M1.5 벤치마크 | M1 기능으로 평가할 수 있는 작업만 쓴다(§6.2). 모델·설정·프롬프트·초기 상태·설치된 Skill·Unity 수정 도구·테스트 조건·완료 판정 기준은 고정하고, unity-ctx 기능만 바꾼다. 정확성·활용성이 토큰 절감보다 우선이다 | §6.2 |
| 명령 이름 | §15의 이름을 승인. `changes --against`(짧은 형태)도 승인. 마일스톤 배치는 유지 | §15 |

## 0. 목적과 범위

unity-ctx는 AI가 Unity의 공간·구조 정보를 몰라서 3D 오브젝트를 잘못 배치하는 문제에서 출발했다. 이 계획은 대상을 **Unity 프로젝트의 직렬화 정보 전반**으로 넓힌다. AI가 씬·프리팹·UI·ScriptableObject를 고치기 전에 필요한 정보를 정확하게, 그리고 적은 토큰으로 알게 하는 것이 목표다. 특정 게임이나 패키지에 맞춘 도구가 아니라 **범용 Unity Context Layer**를 지향한다.

### 0.1 대상 환경
- Unity 6 기반 3D 게임. uGUI/TextMeshPro, Animator, Input System, Netcode for GameObjects(NGO)를 쓴다. 검증 프로젝트에는 NGO를 넣지 않는다.
- AI는 C# 작성과 함께 Scene, Prefab, UI, ScriptableObject도 직접 수정한다.
- NGO는 게임에서 쓰지만, unity-ctx는 NGO 컴포넌트를 일반 MonoBehaviour로 다룬다(§0.2).

### 0.2 지원 범위

| 구분 | 대상 | 다루는 방식 |
|---|---|---|
| **Core** | Scene, Prefab, Prefab Variant, Nested Prefab, GameObject, Transform, RectTransform, MonoBehaviour, ScriptableObject, GUID, FileID, 오브젝트 참조, UnityEvent, ProjectSettings | 검증 프로젝트 정답과 전수 비교한다. 오답 0건이 완료 조건이다 |
| **확장** | Animator, uGUI·TextMeshPro, Input System, 렌더 파이프라인 설정, Build Profiles | Core 위에 얹는 읽기 전용 리더. 검증한 형태만 해석하고 나머지는 UNKNOWN |
| **일반 처리** | NGO, Mirror, FishNet, Photon 등 네트워크 패키지 | 전용 분석은 하지 않는다. 컴포넌트는 스크립트 이름·필드 값·참조를 가진 일반 MonoBehaviour로 보인다 |
| **범위 밖** | 런타임에만 정해지는 값, 컴파일된 어셈블리 내부, Addressables, C# 필드와 YAML 필드 일치 검사, 영구 캐시·프로젝트 인덱스 | §15 후속 후보 |

**확장 항목의 버전 정책**
- **Input System:** `.inputactions`는 JSON이다. Project Names에 필요한 것은 Action Map, Action, Control Scheme뿐이다. 알려진 키(`maps`, `actions`, `bindings`, `controlSchemes`)만 읽고 모르는 키는 무시한다. 검증한 패키지 버전은 기록하지만 해석을 그 버전에 묶지 않는다. 필수 키가 없거나 형식이 다르면 그 자산만 `UNKNOWN reason=unparseable`이 된다.
- **Animator, Build Profiles, 렌더 파이프라인 설정:** YAML 필드명이 Unity 버전에 따라 바뀔 수 있다. 정답 추출기로 확인한 필드명만 해석한다.

**네트워크 전용 기능은 보류한다.** NetworkPrefabsList 등록 검증, `GlobalObjectIdHash` 중복 검사 같은 기능은 실제 작업에서 필요가 관찰되면 별도 계획으로 다룬다. Mirror, FishNet, Photon도 같은 원칙이다.

### 0.3 Unity 버전 정책
- **검증 버전:** 정답 추출기가 `GroundTruth/manifest.json`에 기록한 Unity 버전과 패키지 버전이다. 사용자 PC에 설치된 Unity 6 LTS로 첫 실행 때 정해진다(§4.11). 계획서에 버전 번호를 미리 박아 두지 않는다.
- **지원 주장은 두 단계로 적는다.**
  - **검증됨:** 검증 버전에서 정답과 전수 비교를 통과했다.
  - **예상 동작:** 같은 Unity 6 계열의 다른 버전. 형식이 다르면 UNKNOWN이 나오도록 설계했지만 정답 비교는 하지 않았다.
- **Unity 2022 이하:** 기존 기능은 지금처럼 동작한다(하위 호환). 새 기능도 동작할 수는 있지만 지원한다고 주장하지 않는다.
- 검증 버전을 올리면 정답을 다시 추출하고 차이를 리뷰한다. 여러 버전의 정답을 함께 둘지는 필요해질 때 정한다.

## 1. 개발 원칙을 이 계획에서 지키는 방법

| 원칙 | 이 계획의 구체적 규칙 |
|---|---|
| Editor 없이 확인할 수 있으면 오프라인 처리 | 모든 새 명령은 파일만 읽는다. Editor가 있어야 알 수 있는 정보(활성 빌드 프로필, 현재 빌드 대상 등)는 `UNKNOWN reason=editor_state`로 표시한다. Editor는 검증(정답 추출)에만 쓴다 |
| 확정할 수 없으면 추측하지 않음 | 모르는 값은 `UNKNOWN reason=<코드>`로 표시한다. 검색 범위가 불완전하면 "없음"으로 단정하지 않는다(§2.6). 이유 코드는 §2.7의 고정 목록에서만 고른다 |
| 정확성이 토큰 절감보다 먼저 | 정답 비교에서 오답 0건이 모든 기능의 통과 조건이다. 토큰 수는 기록하지만 목표치로 쓰지 않는다(§12) |
| 기존 파서와 안전 검증 계층 재사용 | 새 로직은 `parser.Block`, `document.Doc`을 입력으로 받는 순수 함수로 만든다. 무결성은 `safety.CheckBytes`, 참조 추출은 `safety.ExtractRefs`를 쓴다 |
| 영구 캐시·인덱스는 필요가 입증된 뒤에만 | 명령 한 번의 실행 안에서만 메모리에 둔다. 성능 예산(§2.9)을 넘는 측정 결과가 나와야 캐시를 검토한다. 기존 `index` 명령은 확장하지 않는다. 벡터 DB도 같다 |
| 외부 LLM 의존 기능 없음 | unity-ctx는 모델을 호출하지 않는다. 모델은 벤치마크(M1.5, M5)에서 unity-ctx를 쓰는 쪽에만 있다 |
| CLI·MCP 출력은 간결하고 결정론적 | 줄 단위 `KEY=value` 형식, 명시한 정렬 규칙, 출력량 상한, 같은 입력이면 바이트 단위로 같은 출력. 테스트로 강제한다 |
| 실제 Unity 프로젝트로 검증 | M0의 `ctx-sandbox`와 정답 추출기, Unity 왕복 검증, testplay-runner 인수 테스트로 확인한다 |
| 하위 호환 유지 | §2.4의 규칙. 기존 골든 테스트는 의도한 "키 추가"가 아니면 바뀌면 안 된다 |

## 2. 공통 설계 결정

### 2.1 현재 코드에서 재사용할 것

| 모듈 | 재사용할 부분 | 쓰이는 기능 |
|---|---|---|
| `internal/parser` | `Parse`/`ParseFile`이 블록(ClassID, FileID, TypeName, Fields, IsStripped, RawBody)을 돌려줌. `ScanInlinePPtrs`, `AsInt64` | 전부 |
| `internal/document` | `Doc`(fileID·이름·타입 조회), `ResolveField`, `PrefabInstanceOverrides`/`Names`/`SourceGUID` | Tree, 참조, 적용 값, Diff |
| `internal/deps` | `FindProjectRoot`, `ResolveScripts`(조기 종료 탐색), `ScriptName`, `unityAssetPath`(PackageCache 경로를 Packages 경로로) | 전부. M0에서 일반화 |
| `internal/app/scripts.go` | `scriptNames`(스크립트 GUID를 이름으로) | Tree, 참조, Names, Diff, Health |
| `internal/mutation/scenereparent.go` | `blockFatherID`, `blockChildIDs`, `blockGameObjectID`, `blockComponentIDs` | Tree. M1에서 공용 패키지로 옮김 |
| `internal/mutation/sceneoverride.go` | `ReadOverrideValue`, `UnityPropertyPath`, `referenceFileID`/`GUID`, 원본 프리팹 검증 로직 | 실제 적용 값 |
| `internal/app/service.go` | `loadSourcePrefab(project, guid)` | Tree(인스턴스 펼치기), 적용 값 |
| `internal/xref` | `ScanInbound`(Assets 아래 YAML 확장자 목록, 파싱 실패 시 indeterminate 처리) | 역참조, Health |
| `internal/impact` | `ScanPrefabImpact`(프리팹 인스턴스 위치, 중첩 깊이) | 역참조(프리팹) |
| `internal/safety` | `ExtractRefs`(블록·필드 경로별 PPtr), `CheckBytes`(그래프 검증), 결과 묶기 | 참조, Health |
| `internal/contextpack` | `Options`, `EstimateTokens`, `enforceBudget`, `OMITTED` 규약 | Context Pack Lite/v2 |
| `internal/bench` | 원본 대비 토큰 비율 측정 | 기준선과 기록 |
| `internal/app` `Changes` | fileID 기준 블록 추가·삭제·변경 비교, `ChangesPayload` | Semantic Diff |
| `internal/mcp` | 읽기 전용 도구 등록 방식 | M3 통합 |

### 2.2 지금 코드의 제약 (계획에 반영함)
- `app/service.go`가 약 3,300줄이다. 새 로직은 **새 `internal/` 패키지**에 넣고, `app`은 조립과 출력 형식만 맡는다. 출력 형식은 `app/format_<기능>.go`로 나눈다.
- `inspect`는 필드 **이름만** 출력한다(`fields=a,b,c`). 값과 참조 해석은 새 플래그 `--values`로 보인다(§5.2).
- `deps.BuildIndex`는 프로젝트 루트 전체를 훑는다. `Library/`가 크면 느릴 수 있어서 M0에서 측정한다.
- `xref.ScanInbound`는 `Assets/`만 훑는다. 로컬 패키지(`Packages/`) 안의 에셋은 빠진다.
- `context-pack`은 `--project`를 거부한다. M1.5에서 게이트를 연다.
- `diff`라는 이름은 패치 계획 요약 명령이 이미 쓰고 있다. Semantic Diff는 기존 `changes` 명령을 확장한다(§9.1).
- `script=` 줄 끝 표기(이 브랜치에서 추가, 아직 릴리스 전)는 검색 범위를 구분하지 않는다. M0에서 심각도 모델에 맞춘다(§4.7).

### 2.3 새 패키지 구성
```
internal/project     프로젝트 루트, ProjectSettings/Packages 읽기, 검색 범위(coverage), 바이너리 직렬화 감지
internal/finding     심각도(ERROR/WARN/INFO/UNKNOWN), 이유 코드 목록, 검색 범위 타입
internal/assetref    PPtr {fileID, guid, type}을 사람이 읽을 형태로 해석 (내장 리소스, 서브 에셋)
internal/hierarchy   Transform/RectTransform/PrefabInstance/stripped/SceneRoots로 트리 구성
internal/unityevent  UnityEvent m_PersistentCalls 해석 (상태, 모드, 인수)
internal/names       태그·레이어·빌드 씬·Build Profile·Animator·InputActions 이름 수집
internal/prefabchain 오버라이드 → Variant → 원본으로 실제 적용 값 계산, 증거 경로 식별
internal/semdiff     두 버전의 블록·필드 의미 단위 비교
internal/gitsource   git 호출만 담당하는 얇은 계층 (테스트에서 함수 주입으로 교체)
internal/health      검진 항목 실행과 결과 묶기
internal/sandboxgt   테스트 전용: 정답 JSON 로더, 해시 검사, 비교 헬퍼
```
의존 방향은 `app` → 새 패키지들 → `parser`/`document`/`deps`/`safety` 한쪽뿐이다. 새 패키지는 안전 커널을 직접 import하지 않는다(seamguard 규칙 유지). 외부 의존성은 추가하지 않는다(JSON은 `encoding/json`, git은 실행 파일 호출).

### 2.4 하위 호환 규칙
1. 기존 명령의 기존 출력 키, 키 순서, 종료 코드, 오류 문자열은 바꾸지 않는다.
2. 새 정보가 나가는 방법은 세 가지뿐이다: **새 명령**, **새 플래그**, **줄 끝에 새 키 추가**. 줄 끝 추가는 프로젝트 안에서만 한다(`script=`가 이미 이 방식이다).
3. 프로젝트 밖에서 기존 명령을 실행하면 출력이 지금과 바이트 단위로 같아야 한다. 테스트로 고정한다.
4. JSON 출력에는 선택 필드만 추가한다. 기존 필드를 지우거나 이름을 바꾸지 않는다.
5. **MCP:** 기존 도구(`unity_summarize`, `unity_query`, `unity_get`, `unity_refs`, `unity_deps`, `unity_impact`, `unity_validate`, `unity_spatial_check`, `unity_suggest_wall`)의 이름, 필수 인자, 응답 필드는 그대로 둔다. 새 기능은 새 도구나 **선택 인자**로만 들어간다.
6. 골든 테스트 변경은 커밋 메시지에 "의도된 키 추가"로 적고, 단언을 약하게 만들지 않는다.
7. 아직 릴리스하지 않은 이 브랜치의 출력(`script=` 등)은 M0에서 한 번 정리할 수 있다. 정리한 뒤에는 1~6번을 똑같이 적용한다.

### 2.5 출력 규약 (새 명령 공통)
- **텍스트:** 첫 줄은 `OK <명령> key=value ...` 요약이다. 그다음 대문자 태그로 시작하는 항목 줄(`NODE`, `FIELD`, `REF`, `USAGE`, `PARAM`, `CHANGE`, `FINDING` 등)이 온다.
- **이름과 경로:** 이름은 항상 `strconv.Quote`로 감싼다. 경로는 프로젝트 기준 `/` 구분 경로다.
- **정렬:** 명령마다 문서에 적고 테스트로 고정한다. 기본은 파일 내 순서, 그다음 fileID다. 프로젝트 단위 결과는 경로 사전순이다. 파일 시스템 순회 순서에 의존하지 않는다.
- **출력량 상한:** 모든 새 명령은 `--max-items N`(기본 200)과 `--max-tokens N`을 받는다. 넘친 부분은 `OMITTED reason=limit section=<이름> items=K`로 남기고, 요약 줄의 개수는 잘리기 전 전체 개수를 보인다.
- **보기 단계:** `--view tiny`는 첫 줄만, `compact`가 기본, `detail`은 추가 키를 보인다.
- **JSON:** 모든 새 명령은 `--json`을 받는다. 기존 읽기 명령과 같은 봉투(`status`, `namespace`, `command`, `file` 또는 `project`, `view`, `body`)에 기능별 구조화 필드 하나를 더하고, 그 필드 안에 `schema_version`을 둔다. 텍스트 `body`와 구조화 필드는 같은 내용이다.

### 2.6 심각도와 검색 범위

| 수준 | 뜻 | 예 |
|---|---|---|
| `ERROR` | 증거가 완전하고 결과가 확실히 잘못됨 | 검색 범위가 완전한데 스크립트 GUID를 선언한 `.meta`가 없음 |
| `WARN` | 유효한 직렬화지만 작업자가 알아야 할 위험 | UnityEvent 대상이 비어 있음, 빌드 씬이 비활성 |
| `INFO` | 문제는 아니지만 판단에 쓰이는 사실 | 컴포넌트가 DLL 스크립트임, 상태가 Off인 리스너 |
| `UNKNOWN` | 확정할 수 없음. 이유 코드를 반드시 붙임 | PackageCache가 없어 패키지 GUID를 찾을 수 없음 |

- **검색 범위(coverage):** GUID를 찾는 명령은 실제로 훑은 범위를 기록한다. `Assets/`, 임베디드·로컬 패키지, `packages-lock.json`의 모든 레지스트리·git 패키지에 대응하는 `Library/PackageCache/` 폴더가 다 있어야 `coverage=complete`다. 하나라도 빠지면 `coverage=partial missing=<패키지 목록>`이다.
- **"없음"은 범위가 완전할 때만 단정한다.** 범위가 불완전한데 못 찾으면 `UNKNOWN reason=package_not_unpacked`(또는 `coverage_partial`)이다. `--scope`로 사용자가 범위를 좁힌 경우도 같다.
- 참조 해석 결과는 네 가지다: `none`(fileID 0), 해석됨(경로·이름), `MISSING`(범위 완전 + 없음), `UNKNOWN reason=…`.
- 기존 명령의 `CHECK`/`BLOCKED` 줄과 안전 커널의 ERROR/WARN 의미는 바꾸지 않는다. 이 모델은 새 명령과 줄 끝 새 키에 적용한다.
- **종료 코드:** 읽기 명령은 결과에 ERROR 항목이 있어도 실행이 끝났으면 0이다. CI용으로 `project health --fail-on error|warn`을 주면 해당 항목이 있을 때 1을 돌려준다. 기존 0/1/2/3 규약은 그대로다.

### 2.7 UNKNOWN 이유 코드
코드는 이 목록에서만 쓴다. 새 코드를 추가하면 `docs/COMMANDS.md`와 테스트도 함께 고친다(목록과 문서가 어긋나면 테스트가 실패하게 한다).

| 코드 | 뜻 |
|---|---|
| `no_project` | 프로젝트 루트를 찾지 못함 |
| `package_not_unpacked` | 대상 GUID가 있을 수 있는 패키지가 PackageCache에 없음 |
| `coverage_partial` | 그 밖의 이유로 검색 범위가 불완전함(읽을 수 없는 폴더, `--scope`) |
| `binary_serialization` | 텍스트가 아닌 직렬화 파일 |
| `unparseable` | 파싱 실패 또는 예상한 형식이 아님 |
| `compiled_assembly` | 스크립트가 DLL 안에 있어 클래스를 특정할 수 없음 |
| `nested_prefab_unverified` | 중첩 프리팹 객체를 증거로도, 검증된 계산식으로도 특정할 수 없음 |
| `managed_reference` | SerializeReference 데이터 |
| `unsupported_class` | 다루지 않는 클래스나 검증하지 않은 필드 형식 |
| `ambiguous` | 후보가 여럿이라 하나로 정할 수 없음 |
| `editor_state` | Editor·사용자 로컬 상태라 파일로 확정할 수 없음(활성 빌드 프로필, 현재 빌드 대상) |
| `profile_dependent` | 활성 빌드 프로필에 따라 값이 달라짐(빌드 씬 인덱스 등) |

### 2.8 토큰 측정의 구분
- **`est_tokens`:** 지금 `contextpack.EstimateTokens`(바이트 수 ÷ 4)로 계산하는 값이다. 출력 예산 집행과 회귀 비교에만 쓰고, 출력과 문서에서 항상 `est_` 접두어를 붙인다.
- **실제 모델 토큰:** 작업 전체 사용량만 잰다. Claude Code headless 실행 기록의 `usage`(입력, 캐시 읽기, 캐시 쓰기, 출력)를 항목별로 합산한다. 유료 API(`count_tokens` 포함)는 쓰지 않는다.
- **출력 하나의 토큰:** API 없이 정확히 잴 수 없으므로 `est_tokens`로만 기록하고 "추정"으로 표시한다.
- 두 값을 섞어 하나의 숫자로 보고하지 않는다. 실제 측정은 M1.5부터 한다. M0에서는 모델 토큰 측정을 구현하지 않는다.

### 2.9 성능 예산 (캐시 도입 여부의 기준)
- 단일 파일 명령(트리, 참조 해석 포함): 검증 프로젝트에서 300ms 이하, 10만 파일 합성 프로젝트에서 1초 이하.
- 프로젝트 전체 명령(역참조, Names, Health): 검증 프로젝트에서 1초 이하, 10만 파일 합성 프로젝트에서 3초 이하.
- 측정은 Go 벤치마크와 CLI 실행 시간으로 하고, 기존 Windows CI에서도 잰다.
- 예산을 넘으면 먼저 탐색 범위를 줄이고 조기 종료를 넣는다. 그래도 넘을 때만 캐시를 제안한다.

## 3. 마일스톤과 의존 관계

| 단계 | 내용 | 끝나면 할 수 있는 것 |
|---|---|---|
| **M0** | 기존 브랜치 회귀 검증, 검증 프로젝트 자동 생성, 정답 추출기, 공통 참조 해석 기반 | 모든 기능을 실제 Unity 결과와 비교 |
| **M1** | Project Info → 참조 해석 → Scene Tree | 처음 들어온 AI가 프로젝트와 씬을 파악 |
| **M1.5** | Context Pack Lite, 실제 Agent 활용 검증 | M1 기능이 실제 작업에 도움이 되는지 측정하고 M2 이후 방향 조정 |
| **M2** | 역참조, Project Names, Prefab 실제 적용 값 | 연결 관계와 실제 값 파악 |
| **M3** | Context Pack v2, MCP 통합 | 예산 안 선별, MCP로 전 기능 사용 |
| **M4** | Semantic Git Diff, 프로젝트 건강 검진 | 변화와 상태 점검 |
| **M5** | 실제 Agent 벤치마크, 릴리스 준비 | 효과를 수치로 확인하고 릴리스 |
| 전 기간 | 공간 기능 유지(§11) | — |

```
M0 ─┬─ 회귀 검증(기존 브랜치)
    ├─ ctx-sandbox 생성기 ─┐
    ├─ 정답 추출기 ────────┼──▶ 정답 비교·Unity 왕복 검증 (이후 모든 단계)
    └─ project, finding, ResolveGUIDs, assetref 기반
                           │
M1 ── Project Info ◀ project, finding
   ── 참조 해석    ◀ ResolveGUIDs, assetref, unityevent
   ── Scene Tree   ◀ hierarchy(헬퍼 이동), 참조 해석(onClick 요약), scriptNames
                           │
M1.5 ─ Context Pack Lite ◀ M1 (라이브러리로 사용)
     ─ Agent 활용 검증   ◀ testplay-runner 인수 테스트, 실제 토큰 측정
                           │
M2 ── 역참조        ◀ xref 확장, 참조 해석, impact
   ── Project Names ◀ project, Animator/Input/Build Profile 리더
   ── 실제 적용 값  ◀ Tree(인스턴스 처리), sceneoverride, prefabchain
                           │
M3 ── Context Pack v2 ◀ M1 + M2,  MCP 통합 ◀ M1 + M2 + Context Pack v2
                           │
M4 ── Semantic Diff ◀ Tree, 참조 해석, gitsource, (선택) 적용 값
   ── Health        ◀ 참조 해석, Names, 역참조, safety.CheckBytes, finding
                           │
M5 ── Agent 벤치마크 ◀ 전 기능,  릴리스 준비
```

**병렬 가능한 것:** M1의 Project Info는 참조 해석·Tree와 독립이다. M4의 Semantic Diff는 M1만 끝나면 시작할 수 있다.

| 기능 | 난이도 | 규모 | 가장 큰 위험 |
|---|---|---|---|
| M0 생성기·추출기 | 중 | M | 이 환경에서 C#을 컴파일해 볼 수 없음. 첫 실행 오류 |
| Project Info | 하 | S | ProjectSettings·Build Profile 필드명이 버전마다 다름 |
| 참조 해석 | 중 | M | 서브 에셋(FBX 메시)과 내장 리소스 |
| Scene Tree | 중 | M | 프리팹 인스턴스 내부, 추가·제거된 오브젝트 |
| Context Pack Lite | 중하 | S | 기존 골든 무변경 유지 |
| Agent 활용 검증 | 중 | M | 실행 환경(모델 접근, Unity)과 결과 편차 |
| 역참조 | 중하 | S | 프로젝트 전체 탐색 성능 |
| Project Names | 중 | M | Animator·Build Profile 필드명 |
| 실제 적용 값 | 상 | L | 중첩 프리팹 식별, Variant 체인, 배열 |
| Context Pack v2 | 중상 | M | 선별 규칙의 결정론성과 호환 |
| MCP 통합 | 중하 | S | 도구 스키마 일관성 |
| Semantic Diff | 중상 | L | 잡음(Unity가 저절로 바꾸는 값) 분류 |
| Health | 중 | M | 오탐 관리 |

## 4. M0 — 기반 작업 (구현 범위 확정)

### 4.1 목표와 산출물
M0가 끝나면 **"unity-ctx의 답이 실제 Unity의 답과 같은가"를 Editor 없이 CI에서 반복 확인**할 수 있어야 한다.

| ID | 작업 | 산출물 |
|---|---|---|
| M0-1 | 기존 브랜치 회귀 검증 | 출력 차이 감사(`tools/regress/compare.sh`, 결과는 `M0-LOG.md`), Unity 왕복 검증 결과 |
| M0-2 | `ctx-sandbox` 최소 생성(Core) | Unity 프로젝트 골격, C# 생성기, 생성된 에셋(커밋) |
| M0-3 | 기본 정답(Ground Truth) 추출기 | C# 추출기, `GroundTruth/*.json`(커밋) |
| M0-4 | 파생 데이터와 왕복 검증 | Go 도구 `sandboxctl`, 손상 파일, 왕복 기대값 |
| M0-5 | 공통 프로젝트 탐색·참조 해석 기반 | `internal/project`, `internal/finding`, `deps.ResolveGUIDs`, `internal/assetref` 기본형, `internal/sandboxgt` |
| ~~M0-6~~ | 기준선 측정 | **M1.5로 미룸**(승인 결정). 10만 파일 합성 프로젝트는 성능 예산이 문제 될 때 |
| ~~M0-7~~ | testplay-runner | **M1.5로 미룸**. 인수 테스트 용도(§4.9)는 그대로 |

### 4.2 어디서 실행하는가

| 실행 위치 | 하는 일 |
|---|---|
| 클라우드(이 세션)와 CI | Go 코드 전부, C# 코드 작성, `sandboxctl`, 출력 회귀 감사, 정답 비교 테스트, 기준선 측정, 문서 |
| 사용자 PC(Unity 6 + 라이선스) | `run` 스크립트 한 번: 프로젝트 생성, 생성기, 파생 데이터, 정답 추출, Unity 왕복 검증, testplay 스모크 |

Unity는 라이선스 활성화가 필요하고 이 세션에는 Unity가 없다. 그래서 Unity가 필요한 단계를 **스크립트 하나**로 묶고, 그 결과(JSON)를 커밋해서 이후에는 Editor 없이 쓴다(AGENTS 규칙 유지: 단위 테스트는 Editor를 요구하지 않는다).

### 4.3 M0-1 기존 브랜치 회귀 검증
이 브랜치는 2판 작성 시점에 `main`보다 커밋 15개가 앞서 있고(여러 줄 문자열, 결과 묶기, `scene set`, `--as`, 목록·인라인 맵 경로, 프리팹 인스턴스 오버라이드, 스크립트 이름, Windows 쓰기 수정 등), 아직 실제 Unity로 확인하지 않았다.

1. **출력 차이 감사(클라우드, 자동).**
   - 새 도구 `tools/regress`가 `origin/main`과 현재 HEAD를 각각 빌드하고, `testdata/`의 모든 고정 데이터에 대해 명령 행렬을 실행해 출력을 비교한다.
   - 명령 행렬: 읽기 명령 전부(`summarize`, `query`, `inspect`, `get`, `refs`, `deps`, `validate`, `impact`, `changes`, `context-pack`, `index`), 쓰기 명령의 dry-run, 그리고 임시 복사본에 대한 `--write`.
   - 차이마다 원인 커밋을 붙여 `docs/REGRESSION-M0.md`에 표로 남긴다. **의도한 변경 목록에 없는 차이는 버그로 보고 M1 전에 고친다.**
2. **교차 OS(CI, 자동).** Linux·Windows 테스트는 이미 구성돼 있다. 기존 gofmt 위반 두 파일(`internal/patch/file_test.go`, `internal/xref/scan_test.go`)을 정리하고 CI에 gofmt 검사를 넣는다.
3. **Unity 왕복 검증(사용자 PC, `run` 스크립트 안에서).** unity-ctx가 쓴 파일을 실제 Unity가 문제없이 읽는지 확인한다(§4.6).
4. **실제 데이터 오라클(클라우드, 정답 생성 후).** 기존 명령의 답을 정답과 비교한다: `summarize`/`query`의 오브젝트 수·이름, `get`의 스칼라 값, `refs`의 참조 목록, `script=` 스크립트 경로. 기존 기능을 실제 Unity 산출물로 확인하는 첫 검증이다.

### 4.4 M0-2 ctx-sandbox 자동 생성

**저장소 배치**
```
ctx-sandbox/                       Unity 프로젝트
  Assets/CtxSandbox/Editor/        생성기·추출기 C# (asmdef 없음: Editor 폴더라 Editor 어셈블리로 컴파일됨)
  Assets/CtxSandbox/Runtime/       샘플 MonoBehaviour·ScriptableObject (고정 GUID .meta를 직접 커밋)
  Assets/Generated/                생성기가 만든 에셋 (커밋)
  Assets/_RoundTrip/               왕복 검증용 복사본. .meta는 복사하지 않음 (커밋하지 않음)
  Broken/                          sandboxctl이 만든 손상 파일. Assets 밖이라 Unity가 import하지 않음 (커밋)
  GroundTruth/                     추출기 산출물. Assets 밖 (커밋)
  Packages/manifest.json, packages-lock.json, ProjectSettings/   (커밋)
  .gitignore                       Library/ Temp/ Logs/ UserSettings/ obj/ *.csproj *.sln Assets/_RoundTrip/
tools/sandbox/run.ps1              사용자 PC 실행 진입점 (Windows PowerShell 5.1 호환)
tools/sandbox/cmd/sandboxctl       Go: derive / roundtrip / verify / bench
```
- `.gitattributes`에 `ctx-sandbox/** -text`를 추가해 줄바꿈 변환을 막는다. 정답의 파일 해시가 OS와 무관하게 맞아야 하기 때문이다.
- Go 빌드에는 영향이 없다(`.go` 파일이 없다).

**프로젝트 초기화(첫 실행만)**
- 커밋할 수 있는 패키지 버전을 미리 알 수 없으므로 버전을 손으로 적지 않는다.
- 첫 실행 때 `Unity -batchmode -quit -createProject <임시 폴더>`로 그 에디터의 기본 프로젝트를 만들고, `Packages/manifest.json`과 `ProjectSettings/`만 `ctx-sandbox`로 복사한다.
- 이어서 `CtxSandbox.Editor.Setup.EnsurePackages`가 `PackageManager.Client.AddAndRemove`로 URP, Input System, uGUI(Unity 6에서는 TextMeshPro 포함 여부를 확인), Test Framework를 **버전 지정 없이** 추가한다. 그 에디터가 권장하는 버전이 들어가고, 정답에 기록된다.
- 패키지 추가는 재컴파일을 일으키므로 별도 Unity 실행으로 분리한다. `-quit` 없이 실행하고 `EditorApplication.update`에서 요청 완료를 기다린 뒤 `EditorApplication.Exit(code)`로 끝낸다.

**생성기 설계**
- 진입점: `CtxSandbox.Editor.Generate.Run`(`-executeMethod`). 인수 `-ctxRunId <nonce>`, `-ctxRegenerate`.
- **패키지 API는 컴파일 의존 없이 리플렉션으로만 쓴다.** 패키지가 없거나 API가 다르면 그 항목만 `SKIPPED reason=...`으로 보고하고 나머지는 계속 만든다. 이렇게 해야 이 환경에서 컴파일해 볼 수 없는 위험을 줄일 수 있다.
- Build Profile 생성, 바이너리 직렬화 저장처럼 공개 API가 확실하지 않은 항목도 같은 방식으로 "시도 후 SKIPPED"로 처리한다.
- 쓰는 곳은 `Assets/Generated/`, 그리고 `ProjectSettings`의 태그·레이어·빌드 씬·그래픽·품질·입력 설정뿐이다.
- 기본 동작은 "없는 것만 만든다". 그래서 재실행해도 GUID가 바뀌지 않는다. `-ctxRegenerate`를 주면 `Assets/Generated/`를 지우고 다시 만든다(GUID가 바뀜).
- 스크립트 GUID는 직접 쓴 `.meta`로 고정한다. 정답과 테스트에서 스크립트 GUID를 상수로 쓸 수 있다.
- 결과 보고: `GroundTruth/_run/generate.json`(nonce, 항목별 생성·SKIPPED, 오류).

**생성 목록** — M0에서는 Core 행만 만든다(`Nested`는 1단만). 확장 행과 음성 행 중 Unity가 만들어야 하는 것은 해당 마일스톤에서 추가한다.

| 분류 | 생성물 | 확인하려는 것 |
|---|---|---|
| Core | `Scenes/Main.unity` | 3단 이상 계층, 비활성 오브젝트, 기본값 아닌 태그·레이어, 같은 부모 아래 같은 이름, 프리팹 인스턴스(아래), UnityEvent 호스트 |
| Core | `Scenes/Empty.unity`, `Scenes/Additive.unity` | 최소 씬, 빌드 목록의 비활성 항목 |
| Core | `Prefabs/Basic.prefab` | 스크립트, 자식 계층, ScriptableObject·머티리얼·같은 파일 안 참조 |
| Core | `Prefabs/Basic Variant.prefab` | Variant 오버라이드: 스칼라, 배열 크기와 원소, 오브젝트 참조, 컴포넌트 추가·제거, 자식 추가 |
| Core | `Prefabs/Nested.prefab`, `Prefabs/NestedDeep.prefab` | 중첩 1단·2단, 안쪽 객체 오버라이드, stripped 블록이 생기는 경우와 안 생기는 경우 |
| Core | 씬 안 인스턴스 | Basic(오버라이드 종류마다 1개 이상), Variant, Nested(안쪽 객체 오버라이드), 같은 프리팹 인스턴스 2개 |
| Core | `Data/*.asset` | 다른 에셋·서브 에셋·SO 목록 참조, `[SerializeReference]` 다형 목록, 여러 줄 문자열 |
| Core | UnityEvent | `UnityEvent`·`UnityEvent<int>`의 void/int/float/bool/string/object/동적 인수, 상태 Off·EditorAndRuntime·RuntimeOnly, 대상 없음, 메서드 이름 빔 |
| Core | ProjectSettings | 사용자 태그·레이어·정렬 레이어, 빌드 씬(활성·비활성), 입력 처리 방식 |
| Core | 스크립트 | 같은 이름 다른 폴더(`Mover.cs` 2개), 네임스페이스 있는 것과 없는 것 |
| 확장 | UI | Canvas, 앵커가 다른 RectTransform들, Button `onClick`, TextMeshProUGUI(TMP 필수 리소스를 가져올 수 있을 때) |
| 확장 | `Animation/Player.controller` | float/int/bool/trigger 파라미터, 레이어 2개, 하위 상태 머신, 조건 있는 전이 |
| 확장 | `Input/Game.inputactions` + PlayerInput | 맵 2개, 액션 종류별, 컨트롤 스킴, Project-wide Actions 등록 |
| 확장 | 렌더 파이프라인 | URP 에셋 2개, 기본 파이프라인 지정, 품질 레벨 하나만 재정의 |
| 확장 | Build Profiles | 씬 목록을 재정의하는 프로필 1개, 재정의하지 않는 프로필 1개, 활성 프로필 지정 |
| 음성(Unity가 만듦) | — | Animator 전이 조건의 없는 파라미터, PlayerInput 기본 맵 이름 오류, 삭제된 에셋을 가리키는 참조(만들고 참조한 뒤 삭제), 바이너리 직렬화 에셋 1개 |
| 형태 | — | 대형 hex 데이터(절차 생성 Mesh `.asset`), 긴 목록 |

중복 이름은 씬 안 형제, 다른 씬 사이, 다른 폴더의 같은 이름 프리팹·스크립트로 만든다. 손상 참조와 미지원 형식 중 Unity API로 만들 수 없는 것은 §4.6의 Go 후처리로 만든다.

### 4.5 M0-3 정답(Ground Truth) 추출기
- 진입점: `CtxSandbox.Editor.GroundTruth.Run`. 결과는 `ctx-sandbox/GroundTruth/`에 쓴다. JSON은 키를 정렬하고 들여쓰기를 고정해서 결정론적으로 만든다.

**`manifest.json`(실행 메타데이터)**
- `schema_version`, `extractor_version`(출력 형식이 바뀌면 올림), `run_id`(nonce), 추출 시각
- Unity 버전(`Application.unityVersion`), 에디터 OS, 설치된 에디터 목록(run 스크립트가 넘김)
- 패키지: 이름·버전·출처(`PackageInfo.GetAllRegisteredPackages`)
- 프로젝트 설정 요약: 직렬화 모드, 입력 처리 방식
- **원본 파일 해시:** `Assets/Generated`, `Assets/CtxSandbox`(생성기·추출기·샘플 스크립트와 `.meta`), `Broken`, `ProjectSettings/*.asset`, `Packages/*.json`의 모든 파일에 대해 경로·바이트 수·SHA-256

**`assets/<경로>.json`(에셋별 Unity 해석)**
- 객체 목록: `GlobalObjectId`, 파일 안 로컬 ID(`AssetDatabase.TryGetGUIDAndLocalFileIdentifier`가 되는 경우), 타입, 스크립트 경로, 이름, 계층 경로, 부모, 형제 순서, 활성, 태그, 레이어
- 프리팹 정보: 인스턴스 루트, 원본 에셋 체인(가장 바깥 → 정의된 프리팹), 인스턴스 안 객체의 원본 객체 ID
- 속성: `SerializedObject`로 순회한 모든 속성(`propertyPath`, 타입, 값). 참조는 대상 GUID·로컬 ID·경로·서브 에셋 이름·누락 여부
- 오버라이드: `PrefabUtility.GetPropertyModifications`(대상 GUID·로컬 ID와 실제 대상 객체), 추가·제거된 컴포넌트와 GameObject
- UnityEvent: 리스너마다 대상, 메서드, 상태(`GetPersistentListenerState`), 직렬화된 모드와 인수
- 확장: Animator 파라미터·레이어·상태 경로·전이 조건, InputActionAsset 맵·액션·스킴, Build Profile의 씬 재정의와 활성 프로필, 렌더 파이프라인(기본, 품질 레벨별, 플랫폼별 기본 품질, 현재 파이프라인)

**`checks/*.json`(검증 기록)**
- `nested_fileid.json`: 중첩 인스턴스에서 온 객체마다 로컬 ID, 인스턴스 fileID, 원본 fileID, 알려진 XOR 계산식이 맞는지. 결과는 `manifest.json`에 `checked=N matched=M`으로 요약한다. unity-ctx는 증거 경로를 기본으로 쓰고, 이 계산식은 해당 Unity 버전에서 N>0, M=N일 때만 보조로 쓴다(§7.3).
- `active_profile_storage.json`: 활성 Build Profile을 바꾸기 전후 파일 해시를 비교해서, 활성 상태가 버전 관리되는 파일에 저장되는지 기록한다. 저장되지 않으면 unity-ctx는 `UNKNOWN reason=editor_state`를 유지한다.
- `enums.json`: 직렬화 정수값과 Unity 열거형 이름의 대응을 실제로 확인한 표. 대상은 UnityEvent 상태·모드, Animator 파라미터 타입, 입력 처리 방식, Build Profile 플랫폼이다. 리더는 이 표에 있는 값만 이름으로 바꾼다.

**`roundtrip.json`과 `_run/extract.json`** — §4.6과 §4.10 참고.

**Go 쪽 검사(`internal/sandboxgt`)**
- 정답의 파일 해시가 현재 파일과 다르면 테스트가 "정답이 오래됨, run 스크립트를 다시 실행" 메시지로 실패한다. 오래된 정답으로 비교하지 않는다.
- `GroundTruth/` 폴더 자체가 없을 때만(첫 실행 전) Skip한다. 폴더가 있는데 파일이 빠졌거나 스키마가 다르면 실패한다.

### 4.6 M0-4 파생 데이터와 Unity 왕복 검증
**`sandboxctl derive`(Go, 결정론적)** — 생성된 파일을 복사해 결함 하나씩을 넣은 `Broken/*`(Assets 밖)를 만든다.

| 결함 | unity-ctx에 기대하는 답 |
|---|---|
| 없는 스크립트 GUID | 범위 완전이면 `MISSING`, 불완전이면 `UNKNOWN reason=package_not_unpacked` |
| 비어 있는 `m_Script` | `MISSING` |
| 같은 파일 안 없는 fileID 참조 | `MISSING` |
| 없는 원본 프리팹 GUID | `MISSING` |
| 모르는 SerializeReference 타입 | `UNKNOWN reason=managed_reference` |
| 모르는 클래스 ID | `UNKNOWN reason=unsupported_class` |

- 기대 답은 `Broken/manifest.json`에 적는다. 이 표는 unity-ctx가 지켜야 할 규격이고, Unity가 그 파일을 어떻게 읽는지는 정답 추출기가 따로 기록한다.

**`sandboxctl roundtrip prepare`** — 방금 빌드한 unity-ctx로 생성된 파일의 복사본(`Assets/_RoundTrip/`, `.meta` 없음)에 실제 `--write`를 적용한다. 적용 대상은 아래와 같고, 기대값을 `roundtrip-expect.json`에 적는다. 미지원 쓰기(참조 필드, stripped 객체, 중첩 프리팹 안쪽 객체 등)는 거부 코드와 **원본 바이트가 그대로인지**를 기록한다.
- `asset set`: int, float, bool, string, 여러 줄 문자열, 목록 원소, 인라인 맵 멤버, `--as`
- `prefab set`, `scene set`(일반 블록, 프리팹 인스턴스 오버라이드의 스칼라·참조·배열)
- `scene apply`(place_prefab, reparent, delete)

**추출기의 왕복 확인** — 위 파일마다 다음을 `roundtrip.json`에 기록한다.
1. import할 때 그 파일에 관한 오류·경고 로그가 없음(`Application.logMessageReceived`로 수집)
2. `SerializedObject`로 읽은 값이 기대값과 같음
3. `AssetDatabase.ForceReserializeAssets` 뒤 텍스트 차이가 없거나, 알려진 잡음 목록에만 해당함
4. 쓰는 시점에 안전 커널 final_check가 통과했음(sandboxctl이 기록)

왕복 파일은 매번 다시 만들 수 있으므로 커밋하지 않고, 결과만 커밋한다.

### 4.7 M0-5 공통 참조 해석 기반 (Go, 클라우드)
- **`internal/project`**
  - `Open(start, explicit)`: 루트를 탐지하거나 `--project`를 검증한다.
  - `Version()`: `ProjectVersion.txt`를 읽는다.
  - `Packages()`: `manifest.json`·`packages-lock.json`을 `encoding/json`으로 읽어 이름·버전·출처를 돌려준다.
  - `Coverage()`: 레지스트리·git 패키지마다 PackageCache 폴더가 있는지 확인해 complete/partial과 빠진 목록을 돌려준다.
  - `IsBinary(file)`: 바이너리 직렬화를 감지한다(`%YAML` 머리글이 없고 이진 바이트가 있음).
- **`internal/finding`**
  - `Severity`(ERROR/WARN/INFO/UNKNOWN), §2.7의 이유 코드 상수, `Coverage` 타입을 둔다.
  - 이유 코드 목록과 `docs/COMMANDS.md`의 표가 일치하는지 검사하는 테스트를 둔다.
- **`deps.ResolveGUIDs(root, wanted, accept)`**
  - `ResolveScripts`를 일반화해 `Assets/`, `Packages/`, `Library/PackageCache/`만 훑고, 원하는 GUID를 다 찾으면 멈춘다.
  - 결과와 함께 `Coverage`를 돌려준다.
  - `ResolveScripts`는 이 함수를 감싸서 남긴다. 기존 테스트는 바꾸지 않고 통과해야 한다.
- **`internal/assetref` 기본형**
  - `Ref{Kind: none|local|external|builtin|missing|unknown, FileID, GUID, Type, Path, Reason}`와 `Resolve`를 둔다.
  - 서브 에셋 이름과 모델 내부 이름은 M1에서 추가한다.
- **`script=` 표기 정리(미출시 출력)**
  - `script=MISSING`: `m_Script`가 비어 있음
  - `script=MISSING script_guid=G`: 범위 완전 + 없음
  - `script=UNKNOWN script_guid=G reason=package_not_unpacked`
  - `script=UNKNOWN reason=compiled_assembly dll=<경로>`
  - `docs/COMMANDS.md`, 스킬 문서, 골든 테스트를 함께 고친다.
- **`internal/sandboxgt`:** 정답 로더, 스키마 검사, 해시 검사, 객체·속성 순회와 비교 헬퍼.

### 4.8 M0-6 기준선 측정
- **클라우드:** 정답 생성 후 샌드박스의 대표 씬·프리팹에 대해 원본 `est_tokens`와 기존 명령 출력의 `est_tokens`를 잰다. 실행 시간도 기록한다: `deps.BuildIndex`, `xref.ScanInbound`, `ResolveScripts`.
- **사용자 PC(`sandboxctl bench`, run 스크립트 안):** `Library/PackageCache`가 실제로 있는 상태에서 같은 시간을 잰다. 클라우드 체크아웃에는 Library가 없기 때문이다.
- **10만 파일 합성 프로젝트:** `internal/testutil/synthproject`가 만든다. 디스크에 임시로만 생성하고 커밋하지 않는다.
- 수치는 `docs/TESTING.md`에 기록한다. `deps.BuildIndex`가 예산을 넘으면 `ResolveGUIDs`로 바꾸되, 샌드박스에서 결과가 완전히 같은지 먼저 확인한다.

### 4.9 M0-7 testplay-runner 활용 범위
testplay-runner(`Kubonsang/testplay-runner`, 현재 v0.13.0)는 Unity Test Framework 실행을 구분된 종료 코드와 JSON으로 감싸는 도구다. 직렬화 내용을 읽는 도구가 아니다.

| 쓰는 곳 | 방법 |
|---|---|
| M0 스모크 | `Assets/CtxSandbox/Tests`의 EditMode 테스트(생성된 모든 씬·프리팹이 예상한 오류만 내며 로드되는지)를 `testplay run`으로 실행한다. 연동 경로가 작동하는지 확인하는 용도다. 실패해도 정답 추출은 막지 않고 따로 보고한다 |
| M1.5·M5 작업 성공 판정 | Agent가 고친 프로젝트에 작업별 인수 테스트를 돌린다. 직렬화 결과는 EditMode, "버튼을 누르면 메서드가 호출된다" 같은 동작은 PlayMode로 확인한다. 이 결과가 "최종 작업 성공률"이 된다 |
| 회귀 | 컴파일 오류(종료 코드 2)와 테스트 실패(3)를 구분해 Agent 수정 결과를 판정한다 |

| 쓰지 않는 곳 | 이유 |
|---|---|
| 직렬화 정답 추출 | 데이터 덤프는 테스트가 아니다. `-executeMethod` 추출기가 맡는다 |
| 네트워크·NGO 동작 | testplay가 아직 네트워크 하네스를 지원하지 않는다. 우리 범위에서도 제외했다 |
| 렌더링·시각 확인 | 배치 모드(`-nographics`)에서는 의미가 없다 |
| Editor 상태(활성 프로필 등) | 추출기가 직접 기록한다 |

설치: run 스크립트가 `go install github.com/Kubonsang/testplay-runner/cmd/testplay@v0.13.0`로 설치한다. Go가 이미 필요하므로 사용자 작업이 늘지 않는다.

### 4.10 실행 파이프라인 (`tools/sandbox/run.ps1`)

| 단계 | 실행 | 내용 |
|---|---|---|
| 0 | 스크립트 | 사전 점검: 설치된 에디터 목록 출력(Hub 기본 경로와 사용자 지정 설치 위치), Go·git 존재, `ctx-sandbox`를 Editor가 열고 있지 않은지(`Temp/UnityLockfile`), 작업 트리 상태. 에디터는 `ProjectVersion.txt` 버전이 있으면 그것만 쓰고(없으면 중단), 없으면 6000.*이 하나일 때 그것을, 여럿이면 사용자에게 고르게 한다(`-UnityVersion`으로 지정 가능). 가장 높은 버전 자동 선택·자동 업그레이드 없음 |
| 1 | Go | `unity-ctx`, `sandboxctl` 빌드 |
| 2 | Unity | (첫 실행만) `-createProject`로 골격 생성 후 복사 |
| 3 | Unity | 패키지 확인·추가 |
| 4 | Unity | 생성기 |
| 5 | Go | `sandboxctl derive`, `sandboxctl roundtrip prepare` |
| 6 | Unity | 정답 추출 + 왕복 확인 |
| 7 | Go | `sandboxctl verify`(nonce·해시·GUID 유일성·보고서 개인정보 검사), 요약 출력 |

- **Unity 종료 코드만 믿지 않는다.** 단계마다 nonce를 넘기고, 그 nonce가 적힌 결과 파일이 있어야 성공으로 본다.
- **실패하면 그 단계에서 멈추되 보고서는 남긴다.** `GroundTruth/_run/`에 단계별 상태, 컴파일 오류, `Editor.log`에서 뽑은 오류 줄을 남긴다. 다음 경우는 원인을 구분해 메시지로 알린다:
  - 라이선스 오류
  - 프로젝트 잠금
  - Safe Mode·컴파일 오류
- 예상 시간: 첫 실행 10~20분(프로젝트 생성과 첫 import), 이후 5분 안팎.
- macOS가 필요하면 같은 단계의 `run.sh`를 추가한다(지금은 Windows 기준).

### 4.11 사용자 작업 (자동화 검토 결과)

| 작업 | 자동화 가능성 | 결론 |
|---|---|---|
| Scene·Prefab·Variant·Nested·SO·UnityEvent·Animator·Input·Build Profile 제작 | 가능(생성기) | **사용자 작업 없음** |
| 정답 추출, 왕복 검증, testplay 스모크, 측정 | 가능(배치 모드 + 스크립트) | **사용자 작업 없음**(실행만) |
| Unity 설치·라이선스 활성화 | 불가(계정 로그인) | 이미 설치돼 있음. 스크립트가 확인만 한다 |
| Unity 실행 자체 | 이 클라우드 세션에서는 불가: Unity와 라이선스가 사용자 PC에만 있음 | 아래 경로 A 또는 C |
| 결과 커밋 | 경로 A는 자동, 경로 C는 명령 3줄 | — |
| GitHub Actions에서 Unity 실행(GameCI) | 가능하지만 Unity 계정 정보를 저장소 비밀값으로 둬야 함 | M0에서는 쓰지 않음. M5에서 지속 검증이 필요해지면 다시 검토 |
| 실제 토큰 측정 | API 키나 Claude Code 실행 환경 필요 | M1.5 착수 때 결정 |

**사용자가 할 일은 Unity가 필요한 단계를 실행하는 것 하나뿐이다.** 방법은 둘 중 하나다.

**경로 A — PC 폴더를 이 세션에 연결 (나중에 검토)**
1. Claude 데스크톱 앱 → 설정 → Claude Code → Remote Control에서 unity-ctx 클론 폴더를 추가한다(1회).
2. 내가 그 폴더 연결을 요청하면 승인한다(연결할 때마다 1회).

그 뒤의 실행, 컴파일 오류 수정, 재실행, 커밋은 내가 한다. 다만 추가한 폴더를 클라우드 세션에서 쓸 수 있는지는 추가한 뒤에야 확인된다.

**경로 C — 스크립트를 직접 실행 (M0에서 쓰는 경로)**

M0 코드를 푸시한 뒤 요청할 절차다(Windows PowerShell, unity-ctx 클론 폴더에서 실행):
```powershell
git fetch origin
git switch claude/friendly-wozniak-2nyp6y
git pull
powershell -ExecutionPolicy Bypass -File tools\sandbox\run.ps1
git add ctx-sandbox
git commit -m "sandbox: generate and extract ground truth"
git push
```
- **전제:** Unity Hub에 로그인돼 라이선스가 활성 상태, Go 1.22 이상, `ctx-sandbox`를 Editor로 열어 두지 않음.
- **실패해도 위 커밋·푸시를 그대로 하면 된다.** 보고서(`GroundTruth/_run/`)가 함께 올라오므로 그것을 보고 고친 뒤 재실행을 요청한다.
- C# 코드는 이 환경에서 컴파일해 볼 수 없으므로 재실행이 한두 번 필요할 수 있다. 이 왕복을 줄이려고 패키지 API는 리플렉션으로만 쓰고, 불확실한 항목은 "시도 후 SKIPPED"로 처리한다.

### 4.12 작업 순서
1. **클라우드:** M0-1의 출력 차이 감사와 gofmt 정리 → M0-5 공통 코드 → `sandboxctl` → C# 생성기·추출기·스모크 테스트 → `run.ps1`. 커밋하고 푸시한다.
2. **사용자 PC(경로 A 또는 C):** run 1회 실행.
3. **클라우드:** 컴파일·실행 오류가 있으면 고치고 2로 돌아간다.
4. **클라우드:** 정답 무결성 테스트, 기존 명령 대 정답 오라클 테스트(M0-1 4번), 왕복 결과 검토, 기준선 기록, 검증 버전 확정(§0.3).
5. M0 완료 보고. 그다음 M1을 시작한다.

### 4.13 완료 조건
- [ ] 출력 차이 감사: 모든 차이가 의도한 변경이고, 의도하지 않은 차이는 0건(발견된 것은 수정 완료). 결과는 `M0-LOG.md`
- [ ] Linux·Windows CI 통과, gofmt 검사 추가
- [ ] `ctx-sandbox`와 `GroundTruth/`가 커밋됨. `manifest.json`에 Unity·패키지·추출기 버전과 모든 원본 파일 해시가 있음
- [ ] 생성 목록(§4.4)의 Core 항목이 생성됨. SKIPPED가 있으면 원인이 기록됨
- [ ] 왕복 검증: 지원 쓰기는 import 오류 0, 값 일치, 재직렬화 차이 0(또는 문서화된 잡음만). 미지원 쓰기는 거부되고 원본이 그대로
- [ ] 기존 명령 대 정답 비교: 오답 0건. Core 일반 데이터의 해석 성공률과 UNKNOWN 비율을 함께 보고
- [ ] `nested_fileid` 검사 결과(1단 중첩)가 기록됨
- [ ] `project.Open`, `Coverage`, `ResolveGUIDs`, `assetref.Resolve` 단위 테스트 통과, 기존 `ResolveScripts` 테스트 무변경 통과
- [ ] `script=` 표기 정리가 골든 테스트·문서·스킬에 반영됨
- [ ] 커밋한 보고서·로그에 로컬 경로·사용자 이름·인증 정보가 없음(`sandboxctl verify` 통과)

### 4.14 M0에서 하지 않는 것
- 새 사용자 명령(`project info` 등)은 M1부터다.
- 계층 헬퍼를 `internal/hierarchy`로 옮기는 일, 서브 에셋 이름 해석은 M1에서 한다.
- 실제 모델 토큰 측정, testplay 스모크, 기준선 측정은 M1.5에서 한다.
- Animator·Input System·Build Profiles·렌더 파이프라인 생성과 정답(`active_profile_storage`, `enums` 포함)은 그 기능의 마일스톤에서 한다.
- 2단 이상 중첩 프리팹 체인, 10만 파일 합성 프로젝트, 전체 명령 행렬 감사는 필요해질 때 한다.
- GameCI 기반 지속 검증은 필요해질 때(M5 이후) 다시 검토한다.

## 5. M1 — 처음 들어왔을 때 파악하기
순서: Project Info → 참조 해석 → Scene Tree. Tree의 UnityEvent 요약이 참조 해석 코드를 쓰기 때문이다. M1의 새 기능은 CLI와 `--json`으로 내보내고, MCP는 M3에서 통합한다.

### 5.1 Project Info
**목표:** 세션 시작 시 한 번 실행해서 프로젝트의 기본 사실을 파악한다.

```
$ unity-ctx project info .                       (값은 예시)
OK project root=. unity=6000.x.yf1 packages=21 coverage=complete build_scenes=3 profiles=2 input=both
PACKAGE name="com.unity.inputsystem" version=1.x.y source=registry
PACKAGE name="com.unity.render-pipelines.universal" version=17.x.y source=registry
PIPELINE installed=urp configured_default=Assets/Settings/PC_RPAsset.asset
QUALITY level="High" index=2 pipeline=override:Assets/Settings/High_RPAsset.asset
QUALITY level="Low" index=0 pipeline=default
PLATFORM_QUALITY platform=Standalone default_level="High"
SCENE index=0 path=Assets/Scenes/Boot.unity enabled=1 source=global
PROFILE path="Assets/Settings/Build Profiles/Demo.asset" overrides_scenes=1 scenes=1
ACTIVE_PROFILE UNKNOWN reason=editor_state
INPUT handler=both project_actions=Assets/InputSystem_Actions.inputactions
```

- **CLI 구조:** `project` 가상 네임스페이스를 새로 만든다(`meta`, `spatial`처럼 따로 분기). 위치 인수는 프로젝트 안의 아무 경로나 된다.
- **읽는 파일:**
  - `ProjectSettings/ProjectVersion.txt`
  - `Packages/manifest.json`, `packages-lock.json`
  - `EditorBuildSettings.asset`(전역 씬 목록, Input System 설정 참조)
  - `ProjectSettings.asset`(입력 처리 방식, 제품명)
  - `GraphicsSettings.asset`, `QualitySettings.asset`
  - Build Profile 에셋(정답으로 확인한 위치와 식별 방법)
- **렌더 파이프라인 — 설치와 설정을 구분한다.**
  - `installed`: lock 파일에 있는 RP 패키지(`urp`, `hdrp`, 없음, 여럿).
  - `configured_default`: GraphicsSettings의 기본 RP 에셋. 없으면 `builtin`이다.
  - `QUALITY`: 품질 레벨별 재정의.
  - `PLATFORM_QUALITY`: 플랫폼별 기본 품질 레벨.
  - "지금 Editor에서 실제로 쓰이는 파이프라인"은 현재 빌드 대상에 달려 있다. 그래서 보이지 않거나 `UNKNOWN reason=editor_state`다.
  - RP 에셋의 종류는 스크립트 이름으로 정한다. 스크립트를 못 찾으면 그 에셋만 `UNKNOWN`이고, 설치 패키지로 추측하지 않는다.
  - URP가 설치됐는데 기본 파이프라인이 비어 있으면 `WARN PIPELINE_INSTALLED_NOT_CONFIGURED`.
- **Build Profiles(Unity 6):**
  - 프로필마다 씬 목록 재정의 여부와 그 목록을 보인다.
  - 활성 프로필이 버전 관리 파일에 저장되지 않으면(M0 `active_profile_storage`로 확인) `ACTIVE_PROFILE UNKNOWN reason=editor_state`.
  - 씬 목록을 재정의하는 프로필이 하나라도 있으면, `SceneManager.LoadScene(index)`에 쓰는 인덱스가 프로필에 따라 달라질 수 있다. 이때 `SCENE` 줄에 `index_note=profile_dependent`를 붙이고, Names의 `scenes` 종류도 같은 규칙을 따른다.
- **재사용:** `deps.FindProjectRoot`, `project`, `ResolveGUIDs`, `parser`, `finding`.
- **신규:** `internal/project`의 설정 리더, `app/format_project.go`, CLI `runProject`.
- **테스트:**
  - 설정 리더 단위 테스트(ProjectSettings 조각 고정 데이터). 정답 하나로는 만들 수 없는 조합은 손으로 만든 조각으로 덮는다: HDRP 설치 + builtin 설정, RP 둘 설치, 품질 레벨 없음.
  - 샌드박스 골든 출력, 정답과 비교(빌드 씬, 프로필, 태그, 입력 방식, 파이프라인)
  - 바이너리 직렬화 설정 파일은 `UNKNOWN reason=binary_serialization`
- **완료 조건:** 샌드박스에서 정답과 100% 일치(나머지는 UNKNOWN, 오답 0), 출력은 직접 의존 패키지 수에 비례하고 상한 적용, 성능 예산 충족, `--json` 지원.

### 5.2 참조 해석
**목표:** `{fileID, guid, type}`을 "무엇을 가리키는지"로 바꾼다.

```
$ unity-ctx scene inspect Main.unity --id 140 --values
OK component=MonoBehaviour fileID=140 script=Assets/Scripts/PlayerController.cs fields=...
FIELD moveSpeed=5
FIELD weapon ref=Assets/Prefabs/Sword.prefab
FIELD target ref=#1234 "Enemy" GameObject
FIELD bodyMesh ref=Assets/Models/Hero.fbx:"HeroMesh" Mesh
FIELD icon ref=none
FIELD sfx ref=MISSING guid=8f3a… file_id=8300000
FIELD music ref=UNKNOWN reason=package_not_unpacked guid=…
FIELD onDeath call=GameManager.OnPlayerDied target=#200 "GameManager" mode=void state=runtime_only
FIELD onDeath call=Door.SetOpen target=#300 "Door" mode=bool arg=true state=off
$ unity-ctx scene get Main.unity --id 140 --field weapon
OK field=weapon value={fileID: 1161…, guid: 3c9e…, type: 3} ref=Assets/Prefabs/Sword.prefab
```

- **`inspect --values`(새 플래그):**
  - 한 줄에 필드 하나를 출력한다.
  - Unity 관리용 키는 기본으로 숨긴다: 비어 있는 `m_ObjectHideFlags`, null인 `m_CorrespondingSourceObject`/`m_PrefabInstance`/`m_PrefabAsset`, `m_EditorHideFlags`, `m_EditorClassIdentifier`, `serializedVersion`. `--all`을 주면 보인다.
  - 리스트는 앞 8개까지만 보이고 `items=K`를 붙인다.
- **`get`:** 프로젝트 안에서 값이 참조일 때만 줄 끝에 `ref=`를 붙인다(호환 규칙 2).
- **해석 규칙(`internal/assetref`):**
  1. `fileID: 0`이면 `none`.
  2. GUID가 없으면 같은 파일 안의 블록이다. 이름과 타입을 보인다. 블록이 없으면 `MISSING`.
  3. GUID가 내장 리소스(`0000000000000000e000…`, `…f000…`)면 `builtin:<fileID>`. 이름은 실제 파일로 검증한 소수의 표에 있을 때만 붙인다.
  4. 그 밖에는 `ResolveGUIDs`로 에셋 경로를 찾는다.
     - 대상이 YAML 에셋이고 fileID가 주 객체가 아니면, 그 파일을 읽어 하위 객체 이름을 붙인다. 한 번 실행 안에서만 기억한다.
     - 모델 파일은 `.meta`의 `internalIDToNameTable`로 서브 에셋 이름을 찾는다.
  5. 못 찾으면 범위가 완전할 때 `MISSING`, 아니면 `UNKNOWN`과 이유 코드(§2.6).
- **UnityEvent(`internal/unityevent`):**
  - `m_PersistentCalls.m_Calls[]`의 `m_Target`, `m_TargetAssemblyTypeName`, `m_MethodName`, `m_Mode`, `m_Arguments`, `m_CallState`를 읽는다.
  - 출력: `call=Type.Method target=… mode=… [arg=…] state=…`
  - `state`: `off`, `editor_and_runtime`, `runtime_only`. Off인 리스너도 숨기지 않고 상태를 보인다.
  - `mode`: `dynamic`, `void`, `object`, `int`, `float`, `string`, `bool`. 정수값과 이름의 대응은 M0 `enums.json`에서 확인한 것만 쓴다.
  - 대상이 없거나 메서드 이름이 비면 `call=EMPTY`.
- **재사용:** `safety.ExtractRefs`(필드 경로별 PPtr 목록), `ResolveGUIDs`, `document`, `scriptNames`, `finding`.
- **신규:** `internal/assetref` 확장(서브 에셋, 내장), `internal/unityevent`, `inspect --values` 형식 함수.
- **테스트:**
  - 리졸버 표 테스트(로컬, 외부, 서브 에셋, 내장, 없음, 범위 불완전)
  - 샌드박스의 모든 참조와 UnityEvent를 정답과 비교: **일치율 100%, 나머지는 반드시 UNKNOWN, 틀린 대상은 0건**
  - Broken 파일들이 `Broken/manifest.json`의 기대 답과 같은지
  - 프로젝트 밖에서 `get`, `inspect` 출력이 지금과 같은지
- **완료 조건:** 위 테스트 통과, `--json` 지원, 출력 상한 적용.

### 5.3 Scene Tree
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
- **UI 요약(고정 목록):** Button의 onClick 대상(Off 상태면 `(off)` 표시), TMP 텍스트 앞 24자.
- **프리팹 인스턴스 안 객체의 식별(증거 경로):**
  - 파일에 블록이 없는 인스턴스 안 객체는 `inst=#<인스턴스 fileID>[>#<안쪽 인스턴스 fileID>…] src=<정의된 프리팹>#<원본 fileID>`로 식별한다.
    - 예: `"Blade" inst=#832575519>#7788 src=Assets/Prefabs/Weapon.prefab#91`
  - 이 경로는 파일에 실제로 있는 값(PrefabInstance fileID, `m_SourcePrefab`, 원본 프리팹의 fileID)만으로 만든다. 계산식은 쓰지 않는다.
  - stripped 블록이 있으면 그 fileID도 함께 보인다(`#id stripped`).
  - XOR 계산식으로 만든 "이 파일 안의 fileID"는 M0에서 검증된 Unity 버전일 때만 `derived_id=`로 덧붙인다. 출력의 주 식별자로는 쓰지 않는다.
- **플래그:**
  - `--id N`: 그 오브젝트를 루트로 한 하위 트리
  - `--depth N`
  - `--expand-prefabs`: `--project`가 필요하다. 원본 프리팹을 읽어 인스턴스 내부를 증거 경로와 함께 펼친다.
  - `--max-items`, `--max-tokens`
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
- **재사용:** 계층 헬퍼(`mutation`에서 `internal/hierarchy`로 이동, 동작 무변경), `scriptNames`, `document.PrefabInstance*`, `loadSourcePrefab`, `unityevent`.
- **신규:** `internal/hierarchy`(트리 구성, 결정론적 순회), `app/format_tree.go`.
- **테스트:**
  - 고정 데이터(`simple_scene`, `unity6_sample_scene`, `duplicate_names_scene`, override 프로젝트)로 골든 출력
  - 샌드박스 정답과 **이름·순서·부모·활성·컴포넌트 목록 100% 일치**, 인스턴스 내부 객체의 증거 경로가 정답의 원본 객체와 일치
  - 블록 순서를 섞은 파일로 같은 출력이 나오는지(결정론)
  - 순환 참조나 없는 부모를 가진 손상 파일은 `WARN`을 내고 멈추지 않는지
- **완료 조건:** 위 테스트 통과, `--json` 지원, 출력 상한 적용. 원본 대비 `est_tokens` 비율은 기록만 한다.

## 6. M1.5 — Context Pack Lite와 실제 Agent 활용 검증
**목표:** M1 기능이 실제 작업에 도움이 되는지 M2에 들어가기 전에 확인하고, 결과에 따라 M2·M3의 우선순위를 조정한다.

### 6.1 Context Pack Lite
- 기존 `context-pack`에 `--include project,focus,fields,tree`와 `--project`를 추가한다. M1 패키지를 문자열이 아닌 구조체를 돌려주는 라이브러리로 쓴다.
- **호환:** `--include`가 없으면 지금 출력과 똑같다(골든 그대로).
- **선별:** 섹션 우선순위를 고정한다(`TASK_CONTEXT` > `PROJECT` > `FOCUS` > `FIELDS` > `TREE` > 기존 `OBJECTS`). 줄 단위로 채우고, 예산을 절대 넘지 않으며, 잘린 섹션은 `OMITTED`로 남긴다.
- 이름 일치 기반 우선 정렬 같은 v2 규칙은 M3에서 넣는다.

### 6.2 Agent 활용 검증
- **작업:** `ctx-sandbox` 복사본에서, M1 기능으로 평가할 수 있는 작업만 쓴다.
  1. 처음 보는 프로젝트의 설정 파악
  2. Scene 계층·컴포넌트 구조 파악
  3. Button의 UnityEvent 확인
  4. 컴포넌트가 참조하는 에셋·오브젝트 확인
  5. 이름이 중복된 오브젝트를 정확히 식별
- **고정 조건:** 모델과 설정, 프롬프트, 초기 상태, 설치된 Skill, Unity 수정 도구, 테스트 조건, 완료 판정 기준. 바꾸는 것은 unity-ctx 기능뿐이다.
- **작업마다 미리 정해 두는 것:**
  - 필수 정보 목록: 정답에서 뽑은 사실들
  - testplay 인수 테스트: EditMode 또는 PlayMode
  - 기대 변경: 정답 차이
- **비교 조건:** (a) 기존 unity-ctx만, (b) M1 기능 + Context Pack Lite. 조건마다 예비 1회를 돌려 정상이면 3회씩 실행한다.
- **기록:** §12의 측정 항목 전부. 실제 토큰은 실행 기록의 `usage`로, 출력 하나의 토큰은 `est_tokens`(추정)로 기록한다(§2.8).
- **실행 환경:** Claude Code headless, 기존 구독. 별도 API 키·유료 API는 쓰지 않는다(추가 비용 상한 $0). 본 실행 전에 예상 사용량과 구독 한도 영향을 사용자에게 보고하고, 대규모 반복이나 비용이 생기는 방식은 승인을 받는다.
- **산출물:** `docs/EVAL-M1.5.md`(조건별 결과, 실패 사례 분석, M2·M3 조정안).
- **완료 조건:**
  - (b)의 잘못된 정보 건수 0, 작업 성공률이 (a) 이상
  - 차이가 없거나 나쁘면 원인을 분석해 M2 계획을 수정한 뒤 진행한다. 토큰이 줄었다는 이유만으로 통과시키지 않는다.

## 7. M2 — 연결과 실제 값

### 7.1 역참조 (usages)
**목표:** "이 에셋(또는 그 안의 객체)을 누가 쓰나"에 답한다.

```
$ unity-ctx project usages Assets/Scripts/PlayerController.cs
OK usages target=Assets/Scripts/PlayerController.cs guid=2b4d… files=2 hits=3 indeterminate=0 coverage=complete
USAGE file=Assets/Prefabs/Player.prefab fileID=3456… field=m_Script object="Player"
USAGE file=Assets/Scenes/Main.unity fileID=… field=m_Script object="Player (2)"
$ unity-ctx project usages Assets/Prefabs/Player.prefab --id 5678…   # 프리팹 안 특정 객체
```

- **대상:** `.meta`가 있는 아무 에셋(스크립트, 머티리얼, 텍스처, 프리팹, ScriptableObject). `--id`로 대상 안의 객체를 좁힌다.
- **결과 줄:** 참조하는 블록, 필드 경로, 그 블록이 속한 GameObject 이름을 보인다. 프리팹이면 인스턴스 수와 중첩 깊이도 보인다(`impact` 재사용).
- **"아무도 안 씀"은 범위가 완전할 때만 말한다.** 파싱할 수 없는 파일(`indeterminate`)이나 바이너리 파일이 있으면 `hits=0`이어도 `UNKNOWN reason=coverage_partial`을 붙인다.
- **재사용:** `xref.ScanInbound`. 두 가지를 확장한다:
  - fileID 집합이 비면 "모든 fileID"
  - 결과에 블록·필드 위치 포함

  `xref.isUnityYAMLAssetExt` 목록, indeterminate 규약, `impact.ScanPrefabImpact`, `assetref`(대상 이름)도 쓴다.
- **신규:** `xref.ScanUsages`, `app/format_usages.go`.
- **범위 확장:** `Packages/` 안의 로컬 패키지 에셋 포함 여부는 M0 성능 측정 뒤 결정한다.
- **테스트:**
  - 합성 프로젝트 단위 테스트(직접 참조, 중첩, 읽을 수 없는 파일 → indeterminate)
  - 샌드박스에서 정답의 참조 관계를 뒤집은 것과 완전 일치
  - 결과 정렬의 결정론
- **완료 조건:** 위 테스트 통과, 성능 예산 충족, `--json` 지원. 기존 `prefab impact` 출력은 그대로 둔다.

### 7.2 Project Names
**목표:** C#이 문자열로 참조하는 이름을 한곳에서 보인다. `SetTrigger("Jump")`, `CompareTag("Enemy")`, `actions["Jump"]` 같은 코드를 쓰기 전에 확인하는 용도다.

```
$ unity-ctx project names . --kind animator
OK names kinds=animator controllers=2
PARAM controller=Assets/Animation/Player.controller name="Jump" type=trigger
PARAM controller=Assets/Animation/Player.controller name="Speed" type=float
STATE controller=Assets/Animation/Player.controller layer="Base Layer" path="Locomotion/Run" default=0
$ unity-ctx project names . --find Jump
NAME kind=animator_param name="Jump" where=Assets/Animation/Player.controller
NEAR kind=input_action name="jump" where=Assets/Input/Game.inputactions map="Player"
```

- **종류(`--kind`):**

  | kind | 출처 |
  |---|---|
  | `tags`, `layers`, `sorting_layers` | TagManager |
  | `scenes` | 전역 빌드 씬과 Build Profile별 재정의 목록. 재정의가 있으면 인덱스에 `profile_dependent` 표시 |
  | `animator` | `.controller`: 파라미터와 타입, 레이어, 상태 경로(하위 상태 머신 포함), 전이 조건이 참조하는 파라미터 |
  | `input` | `.inputactions` JSON: Action Map, Action(종류), Control Scheme. Project-wide Actions 표시 |
  | `resources` | `Resources/` 폴더 아래 경로. `Resources.Load`에 쓰는 키 |

  기본값은 전부이고, 종류별 개수만 보인다.
- **`--find X`:** 정확히 일치하는 이름을 `NAME`으로, 대소문자만 다른 것을 `NEAR`로 보인다. 유사도 추측은 하지 않는다.
- **추측 금지:**
  - Animator 파라미터 타입 코드는 M0 `enums.json`으로 확인한 값만 이름으로 바꾼다. 나머지는 `type=UNKNOWN code=N`.
  - Input은 JSON 키 기반이라 버전에 강하게 묶지 않는다(§0.2).
- **재사용:** `internal/project`, `parser`(controller는 YAML), `ResolveGUIDs`.
- **신규:** `internal/names`(종류별 리더 + `--find`), `app/format_names.go`.
- **테스트:**
  - 리더별 고정 데이터 단위 테스트(controller 조각, inputactions JSON, 모르는 키가 섞인 JSON)
  - 샌드박스 정답과 종류별 완전 일치
  - `--find`의 대소문자 규칙
- **완료 조건:** 위 테스트 통과, 성능 예산 충족, `--json` 지원.

### 7.3 실제 적용 값 (Prefab Override 포함)
**목표:** 프리팹 인스턴스 안 객체의 값이 실제로 얼마인지와 그 값이 어디서 왔는지를 보인다.

```
$ unity-ctx scene get Main.unity --id 832575519 --target 3456… --field moveSpeed --effective --project .
OK field=moveSpeed value=7.5 origin=scene_override chain=scene>Assets/Prefabs/PlayerVariant.prefab>Assets/Prefabs/Player.prefab
$ unity-ctx scene inspect Main.unity --id 832575519 --target 3456… --effective --values --project .
FIELD moveSpeed=7.5 origin=scene_override
FIELD maxHealth=150 origin=Assets/Prefabs/PlayerVariant.prefab
FIELD weapon ref=Assets/Prefabs/Sword.prefab origin=Assets/Prefabs/Player.prefab
```

- **대상 지정:**
  - 직접 소속 객체: `scene set` 오버라이드와 같다. `--id <인스턴스> --target <원본 fileID>`이고, stripped 블록 id면 `--target`을 생략한다.
  - 중첩 객체: `--target 7788>91`처럼 증거 경로(안쪽 인스턴스 fileID > 정의된 프리팹의 원본 fileID)로 지정한다.
- **객체 식별 규칙(XOR에 의존하지 않음):** 수정 항목의 `target {fileID, guid}`를 실제 객체에 대응시키는 근거는 아래 순서로 쓴다.
  1. 대상 fileID가 그 프리팹에 블록으로 있음(직접 소속 객체)
  2. 그 프리팹에 stripped 블록이 있어 `m_CorrespondingSourceObject`와 `m_PrefabInstance`로 대응이 명시됨
  3. M0에서 **현재 프로젝트의 Unity 버전으로** 계산식이 검증됨(N>0, M=N)
  4. 그 밖에는 `UNKNOWN reason=nested_prefab_unverified`
- **계산(`internal/prefabchain`):**
  1. 대상 객체가 정의된 가장 안쪽 프리팹까지 원본 체인을 만든다. Variant는 루트 PrefabInstance의 `m_SourcePrefab`, 중첩은 프리팹 안 PrefabInstance로 따라간다.
  2. 가장 바깥(씬)부터 안쪽 방향으로, 해당 객체·속성 경로의 `m_Modifications`를 찾는다.
     - 처음 찾은 것이 적용 값이다.
     - 없으면 정의된 프리팹의 원래 값이다.
- **다루는 것:** 스칼라 값, 오브젝트 참조(`objectReference`), 배열 크기(`Array.size`)와 원소(`Array.data[i]`), 추가·제거된 컴포넌트(이 경우 `origin=added_component` 또는 `removed`).
- **다루지 않는 것(`UNKNOWN`):**
  - SerializeReference(`managed_reference`)
  - 식별 근거가 없는 중첩 객체(`nested_prefab_unverified`)
  - 원본 프리팹이 없음: 범위가 완전하면 `MISSING`, 아니면 범위 관련 이유
- **재사용:** `mutation/sceneoverride.go`의 대상 해석·`UnityPropertyPath`·`ReadOverrideValue`, `loadSourcePrefab`, `document.PrefabInstanceOverrides`, `assetref`(참조 값 표시), Tree의 인스턴스 처리와 증거 경로.
- **신규:** `internal/prefabchain`, `get`/`inspect`의 `--effective` 플래그.
- **기존 기능 개선 후보:** 지금 `scene set` 오버라이드는 중첩 객체를 `UNSUPPORTED_OVERRIDE_TARGET`으로 거부한다. 증거 경로로 대상을 확정할 수 있으면 이 거부를 풀 수 있지만, 쓰기 기능이므로 이번 범위에는 넣지 않고 후속 후보로 둔다.
- **테스트:**
  - 체인 단위 테스트(일반 → Variant → 중첩, 배열, 참조, 추가·제거 컴포넌트)
  - **샌드박스 정답의 SerializedObject 값과 모든 인스턴스 객체·속성에서 비교:** 정확 일치 아니면 UNKNOWN. 틀린 값은 0건.
  - 정답의 `GetPropertyModifications` 대상 대응과 증거 경로가 일치하는지
  - 프로젝트 밖에서 `--effective`를 쓰면 `ERROR ... requires --project`
- **완료 조건:** 위 테스트 통과, UNKNOWN 비율(샌드박스 기준)을 측정해 문서화, `--json` 지원.

## 8. M3 — Context Pack v2와 MCP 통합

### 8.1 Context Pack v2 (토큰 예산 안에서 선별)
**목표:** "이 작업에 필요한 정보만" 예산 안에서 한 번에 준다. M1.5 결과로 섹션과 규칙을 조정한 뒤 확정한다.

```
$ unity-ctx scene context-pack Main.unity --focus StartButton \
    --task "시작 버튼이 Jump 애니메이션을 재생하게" --include all --project . --max-tokens 800
TASK_CONTEXT focus="StartButton" task="…"
PROJECT unity=6000.x.yf1 pipeline=urp input=both
FOCUS path="Canvas/StartButton" #110 [Image, Button]
FIELD Button.m_OnClick call=GameManager.StartGame target=#200 "GameManager" state=runtime_only
TREE "Canvas" #100 > "StartButton" #110 children=1 siblings=2
NAME kind=animator_param name="Jump" type=trigger controller=Assets/Animation/Player.controller
USAGE …
OMITTED section=objects lines=31 reason=token_budget
```

- **호환:** `--include`가 없으면 지금 출력과 똑같다. `--include project,focus,fields,tree,overrides,names,usages,objects|all`로 켠다.
- **선별 규칙(결정론):**
  1. 섹션 우선순위는 고정이다: `TASK_CONTEXT` > `PROJECT`(1~2줄) > `FOCUS` > `FIELDS`(초점 컴포넌트의 값과 해석된 참조) > `OVERRIDES`(초점이 인스턴스 안이면 적용 값) > `NAMES` > `TREE` > `USAGES` > `OBJECTS`(기존 목록).
  2. 섹션 안의 줄 순서:
     - `TREE`는 초점에서 가까운 순서(조상 → 자식 → 형제)
     - `NAMES`는 초점과의 연관 순서: 초점에 Animator가 있으면 그 컨트롤러, PlayerInput이 있으면 그 액션 자산, 그다음 태그와 레이어
     - 같은 우선순위면 이름순, 그다음 fileID순
  3. **작업 문장 반영:** 이름 단어 일치만 쓴다. `--task` 문장을 단어로 나눠 이름(오브젝트, 스크립트, 파라미터, 액션)과 정확히(대소문자 무시) 일치하면 그 줄을 섹션 안 맨 앞으로 올린다. 의미 추론은 하지 않는다.
  4. 예산 배분은 우선순위 순으로 줄 단위로 채운다. 각 섹션에서 잘린 개수는 `OMITTED section=… lines=N`으로 남기며, 이 줄들의 자리는 미리 확보한다. **예산을 절대 넘지 않는다.**
- **재사용:** Context Pack Lite, 기존 `contextpack.Build`(objects 섹션), `EstimateTokens`, `enforceBudget`의 OMITTED 규약.
- **신규:** `contextpack/sections.go`(섹션 모델, 선별기), 섹션별 수집기.
- **테스트:**
  - 예산 경계 테스트(1토큰 단위로 줄이면서 절대 초과하지 않음, OMITTED 정확)
  - 결정론(같은 입력 반복 실행, 블록 순서 섞기)
  - 기존 골든 무변경
  - M1.5 작업의 필수 정보 목록으로 800/1500 `est_tokens` 예산에서 포함률 측정
- **완료 조건:** 위 테스트 통과, 필수 정보 포함률 100%(1500) · 80% 이상(800)(M1.5 결과로 조정), `bench`에 v2 측정 추가.

### 8.2 MCP 통합
- **새 도구:** `unity_project_info`, `unity_tree`, `unity_inspect`(values), `unity_usages`, `unity_names`, `unity_context_pack`.
- **기존 도구 확장(선택 인자만):** `unity_get`에 `effective`를 추가하고 응답에 `ref`를 추가한다.
- **규약:**
  - 모든 새 도구의 응답은 CLI `--json`과 같은 구조체를 쓴다. 텍스트 본문은 CLI 출력과 바이트 단위로 같다.
  - 출력 상한 인자(`max_items`, `max_tokens`)를 같은 이름으로 받는다.
  - 기존 도구의 이름·필수 인자·응답 필드는 바꾸지 않는다(§2.4).
- **테스트:**
  - MCP 계층에서 도구마다 CLI와 같은 결과인지 비교
  - 기존 MCP 테스트 무변경
  - 도구 목록과 스키마의 골든
- **완료 조건:** 위 테스트 통과, `docs/AGENT-USAGE.md`와 스킬 문서 갱신.

## 9. M4 — 변화와 상태

### 9.1 Semantic Git Diff
**목표:** "무엇이 바뀌었나"를 오브젝트 단위로 보인다.

```
$ unity-ctx scene changes Main.unity --against-ref HEAD
OK changes file=Assets/Scenes/Main.unity vs=ref:HEAD objects_added=1 objects_removed=0 changed=4 noise=2
ADDED_OBJECT path="Canvas/QuitButton" #150 [Image, Button]
MOVED path="Enemy" #300 m_LocalPosition=(0,0,0)->(2,0,1)
REPARENTED path="Enemy" from="Spawners" to="Level"
CHANGED path="GameManager" component=GameManager field=startDelay 1->2
OVERRIDE_ADDED path="Player" target=3456… property=moveSpeed value=7.5
$ unity-ctx scene changes Main.unity --against-file /tmp/Main.old.unity
$ unity-ctx project changes . --against-ref main     # 바뀐 Unity 파일 목록과 파일별 요약
```

- **비교 대상 지정(모호성 제거):**
  - `--against-ref REF`: git 리비전. `git rev-parse --verify REF^{commit}`로 확인한다.
  - `--against-file PATH`: 파일 대 파일 비교.
  - 짧은 형태 `--against X`도 받되, 해석이 하나일 때만 허용한다.
    - X가 파일로도 있고 리비전으로도 해석되면 `ERROR AMBIGUOUS_AGAINST value=X hint="use --against-ref or --against-file"`.
    - 둘 다 아니면 `ERROR AGAINST_NOT_FOUND value=X`.
  - 플래그가 없으면 지금처럼 `.bak~` 백업과 비교하고 출력도 같다.
- **git 연동(`internal/gitsource`):**
  - `git show REV:<경로>`로 옛 바이트를 읽는다(git 실행 파일 사용, Go 의존성 추가 없음).
  - `project changes`는 `git diff --name-status REV`와 추적되지 않은 Unity 파일(`git ls-files --others --exclude-standard`)을 합친다.
  - git이 없거나 저장소가 아니면 `ERROR GIT_UNAVAILABLE`/`NOT_A_REPOSITORY`. 새 파일이면 전체가 `ADDED`.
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
  | UnityEvent 리스너 | `EVENT_ADDED/REMOVED/CHANGED`(상태 변화 포함) |

- **잡음 규칙:** `serializedVersion`만 바뀐 경우, 같은 내용에서 수정 목록 순서만 바뀐 경우는 따로 세고(`noise=N`) 줄로 내지 않는다. `--all`이면 보인다. 잡음 목록은 문서에 고정하고, M0 왕복 검증에서 관찰한 Unity 재직렬화 잡음으로 보강한다.
- **재사용:** 기존 `Changes`(fileID 비교, `ChangesPayload` 확장), `hierarchy`(경로 이름), `assetref`, `unityevent`, `document.PrefabInstanceOverrides`, `scriptNames`.
- **신규:** `internal/semdiff`, `internal/gitsource`.
- **테스트:**
  - 분류별 단위 테스트(두 고정 데이터 쌍)
  - 임시 git 저장소를 만드는 CLI 테스트(git이 없으면 Skip — 전제 조건)
  - 모호성 규칙 테스트(같은 이름의 파일과 브랜치)
  - 샌드박스에서 생성기가 만든 변경 쌍(정답에 기대 변화 목록 포함)과 비교. 이 쌍은 M4 착수 때 생성기에 추가한다.
  - 결정론
- **완료 조건:** 위 테스트 통과, 백업 비교 기존 골든 무변경, `--json` 지원, MCP `unity_changes` 추가.

### 9.2 프로젝트 건강 검진
**목표:** 프로젝트 전체의 확실한 문제를 찾는다. 오프라인으로 확정할 수 있는 것만 ERROR로 내고, 확정할 수 없으면 UNKNOWN으로 남긴다.

```
$ unity-ctx project health .
OK health files=124 coverage=complete errors=2 warnings=3 info=1 unknown=0
ERROR MISSING_SCRIPT count=2 files=Assets/Prefabs/Old.prefab,Assets/Scenes/Main.unity
WARN EMPTY_EVENT_TARGET count=1 files=Assets/Scenes/Main.unity
WARN ANIMATOR_UNKNOWN_PARAM count=1 files=Assets/Animation/Player.controller
INFO EVENT_LISTENER_OFF count=1 files=Assets/Scenes/Main.unity
```

| 코드 | 수준 | 판정 근거 |
|---|---|---|
| `MISSING_SCRIPT` | ERROR / UNKNOWN | `m_Script`가 비었거나, 범위가 완전한데 스크립트 GUID가 없음. 범위가 불완전하면 UNKNOWN. DLL 스크립트는 정상 |
| `MISSING_PREFAB_SOURCE` | ERROR / UNKNOWN | PrefabInstance의 `m_SourcePrefab` GUID가 없음(범위 규칙 동일) |
| `GRAPH_INTEGRITY` | ERROR/WARN | 파일별 `safety.CheckBytes` 결과 요약 |
| `BROKEN_REF` | WARN / UNKNOWN | 내장 리소스가 아닌 GUID가 어디에도 없음. 범위가 불완전하면 UNKNOWN |
| `BUILD_SCENE_MISSING` | ERROR | 전역 또는 프로필 씬 목록의 경로·GUID가 없음 |
| `PIPELINE_INSTALLED_NOT_CONFIGURED` | WARN | RP 패키지는 있는데 기본 RP 에셋이 없음 |
| `EMPTY_EVENT_TARGET` | WARN / INFO | 활성 리스너의 대상이 없거나 메서드 이름이 비어 있음. 상태가 Off면 INFO |
| `EVENT_LISTENER_OFF` | INFO | 상태가 Off인 리스너 |
| `ANIMATOR_UNKNOWN_PARAM` | WARN | 전이 조건이 없는 파라미터 이름을 참조 |
| `INPUT_UNKNOWN_ACTION_MAP` | WARN | PlayerInput 기본 액션 맵이 액션 자산에 없음 |
| `BINARY_SERIALIZED` | UNKNOWN | 바이너리 파일이 있어 그 파일 안은 검사하지 못함 |

- **출력:** 기본은 코드별로 묶고(기존 결과 묶기 방식), `--detail`은 위치별 줄을 보인다. `--checks`로 항목을 고르고, `--scope`로 폴더를 좁힌다(좁히면 `coverage=partial`). 종료 코드는 §2.6을 따른다(`--fail-on`).
- **재사용:** `assetref`, `names`(Animator·Input·씬), `xref`의 파일 순회, `safety.CheckBytes`, 결과 묶기, `scriptNames`, `finding`.
- **신규:** `internal/health`(항목 인터페이스: `Check(project, files) []Finding`), `app/format_health.go`.
- **테스트:**
  - 항목별 양성·음성 고정 데이터
  - 샌드박스에서 음성 항목(§4.4, §4.6)만 정확히 잡히는지(**오탐 0건, 미탐 0건**)
  - PackageCache를 지운 복사본에서 ERROR가 UNKNOWN으로 바뀌는지
  - 결정론, 성능 예산
- **완료 조건:** 위 테스트 통과, 각 항목의 판정 근거를 `docs/COMMANDS.md`에 기록, `--json` 지원, MCP `unity_health` 추가.

## 10. M5 — 실제 Agent 벤치마크와 릴리스 준비
- **벤치마크:**
  - 작업 세트를 10개 이상으로 늘린다. M1.5의 5개에 역참조, 적용 값, 변경 검토, 건강 검진을 쓰는 작업을 더한다.
  - 비교 조건은 세 가지다: (a) unity-ctx 없이 원본 YAML만, (b) 기존 unity-ctx, (c) 전 기능.
  - 각 조건을 3회 이상 실행하고, §12의 항목을 모두 기록한다.
  - 결과는 `docs/BENCHMARK-v1.md`에 남긴다. 숫자와 함께 실패 사례를 분석한다.
- **회귀 확인:**
  - 전체 골든과 정답 비교
  - Unity 왕복 검증 재실행
  - M0-1 출력 차이 감사를 `main` 대비로 다시 실행
- **문서:**
  - `docs/COMMANDS.md`, `docs/AGENT-USAGE.md`, 스킬 문서
  - 호환성 표: 검증 버전과 예상 동작 범위를 구분(§0.3)
  - 릴리스 노트: 줄 끝 키 추가 등 소비자에게 보이는 변경을 명시
- **릴리스:** 버전 번호와 태그 생성은 사용자가 결정한다.
- **완료 조건:** 오답 0건, 기존 기능 회귀 0건, (c)의 작업 성공률이 (a)·(b) 이상이고 근거가 문서화됨.

## 11. 공간 기능 유지 정책 (전 기간)
- `scan`/`check`/`suggest`/`patch`/`spatial*`/`arrangement`의 기존 테스트는 계속 통과해야 한다. 버그 수정만 하고 새 기능은 받지 않는다.
- **알려진 제약(유지):** `scan`의 Editor 쪽 C# 코드가 `UnityDecoScene.DungeonDecorator.RoomSurface` 타입을 직접 찾는다. 범용으로 만드는 일은 확장에 해당하므로 보류하고, `docs/COMMANDS.md`에 제약으로 적는다.
- M1의 Tree와 M2의 적용 값은 나중에 공간 기능이 다시 쓸 수 있도록 공간 패키지에 의존하지 않게 만든다.

## 12. 측정 항목
정확성과 실제 활용성을 토큰 절감보다 우선한다. 아래 순서가 판단 우선순위다. 앞 항목이 나빠지면 뒤 항목이 좋아져도 통과로 보지 않는다.

| 순서 | 항목 | 정의 | 측정 방법 |
|---|---|---|---|
| 1 | 잘못된 정보 반환 건수 | 정답과 모순되는 출력 수(UNKNOWN은 오답이 아님) | 정답 비교 테스트(CI, 매 커밋). Agent 실행에서는 잘못된 unity-ctx 정보 때문에 생긴 잘못된 행동 수 |
| 2 | 기존 기능 회귀 여부 | 의도하지 않은 출력 변화, 쓰기 결과의 Unity 오류 | 골든 테스트, 출력 차이 감사, Unity 왕복 검증 |
| 3 | 최종 작업 성공률 | 작업을 끝까지 올바르게 마친 비율 | testplay 인수 테스트 통과 + 기대 변경과 정답 차이 일치 + 새 ERROR 없음(health) |
| 4 | 작업 관련 필수 정보 포함률 | 미리 정한 필수 사실 중 Agent가 본 도구 출력에 들어 있던 비율 | 작업별 필수 정보 목록(정답에서 생성)과 실행 기록 대조. Context Pack은 결정론적으로 검사 |
| 5 | 정보 해석 성공률, UNKNOWN 비율 | Core 일반 데이터 중 값을 확정해 낸 비율, UNKNOWN으로 남긴 비율. 미지원 데이터의 UNKNOWN은 따로 센다 | 정답 비교 테스트. 전부 UNKNOWN이면 1이 0건이어도 통과가 아님 |
| 6 | 추가 도구 호출 횟수 | 첫 컨텍스트 호출 이후의 도구 호출 수(종류별: unity-ctx, 원본 YAML 읽기, 검색 등) | 실행 기록 집계 |
| 7 | 전체 작업 시간 | 시작부터 최종 답까지의 실제 시간. Unity 인수 테스트 시간은 따로 | 실행 기록의 시간, testplay 결과의 시간 |
| 8 | 실제 토큰 사용량 | 모델이 보고한 입력·출력·캐시 읽기·캐시 쓰기 토큰 | Claude Code headless 실행 기록의 `usage` |
| 9 | 추정 토큰 | 도구 출력 하나하나의 `est_tokens` | unity-ctx 출력 기록. 8과 섞지 않음(§2.8) |

- 1과 2는 **게이트**다. 0건이 아니면 다음 단계로 가지 않는다.
- 토큰 절감률 목표는 두지 않는다. 1~5가 같거나 나을 때만 6~9를 비교해 개선으로 본다.

## 13. 테스트 전략 총괄

| 층 | 무엇을 | 어디서 |
|---|---|---|
| 단위 | 새 패키지의 순수 함수(리더, 해석, 트리, 체인, diff 분류, 선별기) | `internal/<pkg>/*_test.go` |
| 골든 | CLI·서비스 출력 바이트 일치 | `internal/cli/run_test.go`, `internal/app/service_test.go` |
| 정답 비교 | 샌드박스 정답 JSON과 비교. `GroundTruth/`가 없을 때(첫 실행 전)만 Skip, 해시가 다르면 "정답이 오래됨"으로 실패 | `internal/<pkg>/sandbox_test.go` + `internal/sandboxgt` |
| 규격 | 손상 파일의 기대 답(`Broken/manifest.json`) | 기능별 sandbox 테스트 |
| Unity 왕복 | unity-ctx 쓰기 결과를 Unity가 오류 없이 읽고 같은 값을 보는지 | `run` 스크립트(사용자 PC), 결과는 `roundtrip.json`으로 CI에서 검사 |
| 호환 | 프로젝트 밖 출력 무변경, 기존 골든 무변경, `--include`/`--against-*` 없을 때 무변경, MCP 기존 도구 무변경 | 기존 테스트 + 추가 단언 |
| 결정론 | 반복 실행, 블록 순서 섞기, 파일 순회 순서 무관 | 기능별 1개 이상 |
| 교차 OS | 리눅스 + Windows CI(이미 구성됨) | `ci.yml` |
| 작업 성공 | Agent 작업 결과의 인수 테스트 | testplay-runner(M1.5, M5) |
| 토큰·성능 | `est_tokens` 기록, §2.9 예산 | `bench`, Go 벤치마크, 합성 대형 프로젝트(`internal/testutil/synthproject`) |

**정답 데이터 갱신 절차:** 생성기나 추출기를 고치면 `run` 스크립트를 다시 실행하고, JSON 차이를 리뷰한 뒤 커밋한다. 정답 JSON은 손으로 고치지 않는다.

## 14. 위험과 대응

| 위험 | 대응 |
|---|---|
| 이 환경에서 C#을 컴파일해 볼 수 없음 | 패키지 API는 리플렉션으로만 쓰고 불확실한 항목은 "시도 후 SKIPPED". 실행 보고서에 컴파일 오류를 남겨 한 번의 왕복으로 고침. 경로 A면 왕복이 자동 |
| 첫 실행에 사용자 PC가 필요 | 스크립트 하나로 묶고, 실패해도 보고서를 커밋하게 함. 그 전에는 손으로 만든 고정 데이터로 개발하되 정답 비교 통과를 완료 조건에 넣음 |
| 생성된 GUID가 재생성마다 바뀜 | 기본은 "없는 것만 생성". 스크립트 GUID는 `.meta`로 고정 |
| 중첩 프리팹 식별 오류 | 증거 경로가 기본. 계산식은 검증된 버전에서 보조로만. 근거가 없으면 UNKNOWN |
| Build Profile·Animator 필드명이 버전마다 다름 | 정답으로 확인한 필드명만 해석, 나머지는 UNKNOWN. 검증 버전을 문서에 명시 |
| PackageCache 유무에 따라 결과가 달라짐 | 검색 범위를 출력하고, 범위가 불완전하면 단정하지 않음 |
| 대형 프로젝트 성능 | 조기 종료와 범위 한정 탐색. 예산 초과가 측정되면 그때 캐시 제안 |
| `service.go` 비대화 | 새 로직은 새 패키지, 출력 형식은 파일 분리 |
| Mixed/Binary 직렬화 프로젝트 | 감지해서 `UNKNOWN reason=binary_serialization` |
| 줄 끝 키 추가가 정확 일치 소비자를 깨뜨림 | 프로젝트 안에서만 추가. 변경 사항을 릴리스 노트에 명시 |
| Agent 실험 결과의 편차 | 조건마다 3회 이상 실행, 같은 모델·지시문 고정, 실패 사례를 정성 분석으로 함께 기록 |

## 15. 결정 기록과 남은 결정

**확정(2판):**
1. 검증 프로젝트는 저장소 안 `ctx-sandbox`이고 배치 모드로 자동 생성한다.
2. 지원 범위는 Core/확장으로 나눈다. 네트워크 패키지 전용 분석은 하지 않는다.
3. 명령 이름: `project info|names|usages|health|changes`, `scene tree`, `prefab tree`, `inspect --values`, `get --effective`, `inspect --effective`, `context-pack --include`, `changes --against-ref|--against-file`(짧은 형태 `--against`는 모호하지 않을 때만).
4. 개발 순서: M0 → M1 → M1.5 → M2 → M3 → M4 → M5.
5. 측정 항목과 우선순위는 §12와 같다.

**확정(2판 승인):** 맨 위 "2판 승인 결정" 표. 경로 C, 버전 선택 규칙, Claude Code headless + 추가 API 비용 $0, M0 범위 축소.

**남은 결정:**
1. **검증 Unity 버전:** 첫 실행에서 정해진다(여럿이면 사용자가 고름).
2. **M1.5 본 실행 규모:** 예비 실행 뒤 예상 사용량을 보고하고 승인받는다.

**후속 후보(이번 범위 밖):**
- C# 필드와 YAML 필드 일치 검사(이름 변경 시 값 초기화 경고). Health 항목으로 추가.
- 증거 경로를 이용한 중첩 프리팹 오버라이드 쓰기.
- 네트워크 패키지 전용 검사(NetworkPrefabsList 등록, `GlobalObjectIdHash` 중복). 수요가 확인되면.
- Addressables 키 수집.
- GameCI 기반 지속 Unity 검증.
