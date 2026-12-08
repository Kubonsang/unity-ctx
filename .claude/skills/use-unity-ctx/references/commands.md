# unity-ctx Command Reference

## Global Shape

```bash
unity-ctx <namespace> <command> <file> [flags]
```

Namespaces: `scene` | `prefab` | `asset`

## Exit Codes

| Code | Meaning |
|------|---------|
| `0` | OK / WARN / UNKNOWN / NEED_PREFAB_GUID |
| `1` | ERROR condition (incl. post-write graph corruption) |
| `2` | Tool execution / usage error |
| `3` | BLOCKED — 안전 검사가 쓰기 전에 변형을 거부 (파일 미변경); 성공(`0`)·실패(`1`)와 구분된 코드 |

## Output Prefix Meanings

| Prefix | Meaning |
|--------|---------|
| `OK` | 성공, 이상 없음 |
| `WARN` | 성공이지만 주의 필요 (예: 배치 후보가 겹침) |
| `ERROR` | 실패, 중단 |
| `UNKNOWN` | 정보 부족으로 결정 불가 (예: GUID 미제공) |
| `DRY_RUN` | dry-run 결과 (파일 미변경) |
| `WRITE` | 실제 파일 변경 완료 |
| `FOUND` | 쿼리 결과 있음 |
| `OMITTED` | 토큰 예산 초과로 생략 |
| `INDEX_STALE` | 인덱스가 파일보다 오래됨 |
| `CANDIDATE` | suggest 배치 후보 |
| `PLAN` | patch 계획 라인 |
| `PATCH_OUT` | suggest --out 결과 라인 |
| `SCENES` / `PREFABS` | impact 결과 라인 |
| `BLOCKED` | graph check 실패로 write 거부 (`code=GRAPH_CHECK_FAILED phase=...`) — raw YAML로 우회 금지 |
| `CHECK` | safety check 단계별 상세 라인 (`phase=... status=... errors=N warnings=M`) |
| `REF` | refs 커맨드의 참조 evidence 라인 |
| `NEED_PREFAB_GUID` | `.meta`에서 GUID를 찾지 못함 — `meta guid`로 확인, 추측 금지 |

---

## Read-only Commands

### summarize

씬/프리팹/에셋의 컴팩트 개요 (오브젝트 수, 컴포넌트 타입, PrefabInstance 등).

```bash
unity-ctx scene summarize Assets/Scenes/Stage01.unity
unity-ctx prefab summarize Assets/Prefabs/Enemy.prefab
unity-ctx asset summarize Assets/Configs/EnemyConfig.asset
```

### query

이름 / fileID / 타입으로 오브젝트 필터링.

```bash
unity-ctx scene query Stage01.unity --id 12003
unity-ctx scene query Stage01.unity --name Chair
unity-ctx scene query Stage01.unity --type GameObject
unity-ctx prefab query Enemy.prefab --type NavMeshAgent
unity-ctx scene query Stage01.unity --type PlayerController   # 스크립트 이름 (프로젝트 안)
```

Flags: `--id` | `--name` | `--type`, 선택 `--project DIR`

`--type`/`--component`는 Unity 타입 또는 스크립트(클래스 이름 `PlayerController`,
파일 이름 `PlayerController.cs`, 경로 `Assets/Scripts/PlayerController.cs`)와 맞는다.
프로젝트는 파일에서 위로 `Assets/`+`ProjectSettings/`를 가진 폴더를 찾고, `--project`로 지정할 수도 있다.
MonoBehaviour 단일 결과에는 `script=<경로>`, `--type` 목록에는 `scripts=<경로,...>`가 붙는다.
`script=MISSING`: `m_Script`가 비어 있음 / `script=MISSING script_guid=G`: 프로젝트 전체를 봤는데 G를 선언한 `.meta`가 없음(스크립트 삭제됨).
`script=UNKNOWN script_guid=G reason=R`: 이름을 확정할 수 없음. R은 `package_not_unpacked`(Unity로 한 번 열어야 함), `coverage_partial`(lock 파일 없음 등), `compiled_assembly`(DLL, `dll=`로 위치), `ambiguous`(같은 GUID의 `.meta`가 둘).
이름이 같은 스크립트가 둘이면 경로로 구분한다.

### inspect

특정 오브젝트의 컴포넌트 필드 상세 조회.

```bash
unity-ctx scene inspect Stage01.unity --id 12003 --component BoxCollider
unity-ctx prefab inspect Enemy.prefab --component NavMeshAgent
unity-ctx asset inspect EnemyConfig.asset
unity-ctx prefab inspect Player.prefab --component PlayerController
```

Flags: `--id` | `--name` | `--component`, 선택 `--project DIR`

### get

단일 필드 값 조회.

```bash
unity-ctx scene get Stage01.unity --id 12003 --component Rigidbody --field mass
unity-ctx prefab get Enemy.prefab --component NavMeshAgent --field speed
unity-ctx asset get EnemyConfig.asset --field maxHealth
```

Required: `--component`, `--field` (asset은 `--component` 불필요), 선택 `--project DIR`

### bench

raw 파일 대비 summarize / context-pack의 토큰 절감량 측정.

```bash
unity-ctx scene bench Assets/Scenes/Stage01.unity
unity-ctx scene bench Assets/Scenes/Stage01.unity --task "inspect placement safety"
unity-ctx scene bench Assets/Scenes/Stage01.unity --task "inspect placement safety" --json
```

- `--task` 없으면 raw vs summarize만 측정
- `--task` 있으면 context-pack도 측정

---

## Placement Flow Commands

### scene scan

Unity Editor를 통해 씬의 bounds manifest 생성. **Editor가 해당 프로젝트를 열고 실행 중이어야 한다.**

```bash
unity-ctx scene scan Stage01.unity \
  --mode editor \
  --project /Users/me/MyUnityProject \
  --out /tmp/Stage01.bounds.json

unity-ctx scene scan Stage01.unity \
  --mode editor \
  --project /Users/me/MyUnityProject \
  --prefabs Assets/Prefabs/Chair.prefab,Assets/Prefabs/Table.prefab \
  --out /tmp/Stage01.bounds.json
```

Required: `--mode editor`, `--project`, `--out`
Optional: `--prefabs` (쉼표 구분), `--json`

Output:
```
OK mode=editor project=/Users/me/MyUnityProject scene=Assets/Scenes/Stage01.unity out=/tmp/Stage01.bounds.json objects=2 prefabs=2 source=editor
```

### scene check

특정 위치에 프리팹 배치 시 겹침 여부 확인.

```bash
unity-ctx scene check Stage01.unity \
  --manifest Stage01.bounds.json \
  --prefab Assets/Prefabs/Chair.prefab \
  --position 5,0,0
```

Required: `--manifest`, `--prefab`, `--position` (x,y,z)

Output:
```
OK manifest=... prefab=... position=5,0,0 overlap_ids=none
WARN manifest=... prefab=... position=0.8,0,0 overlap_ids=1000,2000
```

### scene suggest

배치 후보 위치 랭킹. **읽기 전용.** 실제 씬 변경은 apply로.

```bash
unity-ctx scene suggest Stage01.unity \
  --manifest Stage01.bounds.json \
  --prefab Assets/Prefabs/Chair.prefab \
  --near Table_01 \
  --align grid \
  --count 4

# patch 파일까지 바로 생성 (v0.5d)
unity-ctx scene suggest Stage01.unity \
  --manifest Stage01.bounds.json \
  --prefab Assets/Prefabs/Chair.prefab \
  --near Table_01 \
  --prefab-guid abc-guid-123 \
  --out chair.patch.json \
  --pick 1
```

Required: `--manifest`, `--prefab`, `--near` (fileID 또는 오브젝트 이름)
Optional: `--count` (기본 4, 최대 4), `--align floor|grid` (기본 floor), `--json`
Patch output: `--out`, `--pick` (기본 1), `--prefab-guid` — `--pick`과 `--prefab-guid`는 `--out` 없이 사용 불가

Output:
```
OK manifest=... prefab=... near=1000 align=floor count=4 candidates=4 clear=4 warn=0
CANDIDATE rank=1 direction=east position=1.4,0,0 status=OK overlap_ids=none anchor_id=1000 anchor_name=Table_01
CANDIDATE rank=2 direction=west position=-1.4,0,0 status=OK overlap_ids=none anchor_id=1000 anchor_name=Table_01
...
PATCH_OUT rank=1 file=chair.patch.json status=WARN candidate_status=OK
```

> `PATCH_OUT status`(patch 시맨틱)와 `candidate_status`(suggest 시맨틱)는 다르다.
> suggest는 앵커를 겹침 체크에서 제외하므로 `candidate_status=OK`여도 `status=WARN`일 수 있다.

### scene patch

배치 patch 계획 생성 (읽기 전용 플래너).

```bash
unity-ctx scene patch Stage01.unity \
  --op place_prefab \
  --manifest Stage01.bounds.json \
  --prefab Assets/Prefabs/Chair.prefab \
  --position 5,0,0 \
  --prefab-guid abc-guid-123
```

Required: `--op place_prefab`, `--manifest`, `--prefab`, `--position`
Optional: `--prefab-guid`, `--json`

- `--prefab-guid` 없으면 `UNKNOWN ... NEED_PREFAB_GUID` 반환
- 씬 파일 미변경

### scene diff

저장된 patch 파일 내용 요약 확인.

```bash
unity-ctx scene diff Stage01.unity --patch chair.patch.json
```

Required: `--patch`

Output:
```
OK patch=... op=place_prefab append_ops=2 reserved_fileIDs=2002,2003
WARN patch=... op=place_prefab overlap_ids=2000 append_ops=2 reserved_fileIDs=2002,2003
UNKNOWN patch=... op=place_prefab reason=NEED_PREFAB_GUID append_ops=2 reserved_fileIDs=2002,2003
```

### scene apply

patch를 씬에 적용. `UNKNOWN` 상태 patch는 적용 불가.

```bash
# dry-run (기본)
unity-ctx scene apply Stage01.unity --patch chair.patch.json

# 실제 적용
unity-ctx scene apply Stage01.unity --patch chair.patch.json --write
```

Required: `--patch`
Optional: `--write`, `--json`

- `--write` 없으면 dry-run
- 쓰기 전 `.bak~` 자동 생성
- 쓰기 후 재파싱으로 fileID 검증

Output:
```
DRY_RUN patch=... op=place_prefab append_ops=2 changed=1 verified=1
WRITE backup=Stage01.unity.bak~ patch=... op=place_prefab append_ops=2 changed=1 verified=1
```

---

## Mutation Commands

### asset set

`.asset` / `.mat` 파일 필드 수정.

```bash
# dry-run
unity-ctx asset set EnemyConfig.asset --field maxHealth --value 300

# 실제 적용
unity-ctx asset set EnemyConfig.asset --field maxHealth --value 300 --write

# fileID 지정
unity-ctx asset set EnemyConfig.asset --id 11400000 --field moveSpeed --value 4.0 --write
```

Required: `--field`, `--value`
Optional: `--id`, `--as int|float|bool|string`, `--write`, `--json`

Output:
```
DRY_RUN field=maxHealth old=200 new=300 type_hint=int changed=1
WRITE backup=EnemyConfig.asset.bak~ field=maxHealth old=200 new=300 type_hint=int changed=1 verified=1
OK field=maxHealth old=200 new=200 type_hint=int changed=0 verified=1
```

`--field` 경로 (`get`과 모든 `set` 공통):
- 중첩 키 `bounds.m_Extent.y`, 리스트 인덱스 `items.1.price` / `tags.0`, 인라인 멤버 `spawnOffset.y` / `m_Color.r`
- 값 토큰만 바뀌고 나머지 줄은 바이트 그대로 유지된다. 쓰기 전 후보를 재파싱해 대상 필드 외 변경이 있으면 `ERROR SET_VERIFY_FAILED`로 거부.
- 거부: 오브젝트 참조 멤버(`m_Script.guid`) → `REFERENCE_FIELD_NOT_SETTABLE`, 리스트/맵 값 → `FIELD_NOT_SCALAR field_type=list|map`, 두 줄로 감긴 인라인 맵의 멤버 → `FIELD_NOT_REWRITABLE reason=multiline_flow_mapping`

타입 (`--as`):
- Unity는 정수값 float를 `5`, bool을 `0`/`1`로 쓴다. 기존 값과 종류가 다르면 `TYPE_MISMATCH ... hint="..."`.
- C# 선언을 확인하고 `--as float`(5 → 5.5), `--as bool`(0/1 필드에 true/false, `1`/`0`으로 기록), `--as string`(숫자처럼 보이는 문자열 필드).
- Color `{r,g,b,a}`, Vector4/Quaternion `{x,y,z,w}`, Transform/RectTransform 벡터, 이미 소수 멤버가 있는 인라인 맵의 멤버는 float로 자동 처리.

### scene set

씬 블록(컴포넌트, GameObject, 설정 블록)의 스칼라 필드 1개 수정. asset set과 같은 dry-run/`--write`/백업/3단계 check 파이프라인.

```bash
unity-ctx scene set Stage01.unity --id 410087040 --field m_Intensity --value 3
unity-ctx scene set Stage01.unity --id 410087040 --field m_Color.g --value 0.8 --write
```

Required: `--id`, `--field`, `--value`
Optional: `--as`, `--write`, `--json` (`--name`/`--component`/`--ack-impact` 거부)

- `--project` 없이 stripped 블록 → `ERROR STRIPPED_OBJECT_MUTATION_BLOCKED ... hint="..."`, PrefabInstance → `ERROR UNSUPPORTED_TARGET_CLASS ... class=1001 ... hint="..."`

프리팹 override (`--project` + PrefabInstance `--id`면 `--target`):

```bash
unity-ctx scene set Level.unity --id 832575519 --target 3456789012345678901 --field moveSpeed --value 9 --project .
unity-ctx scene set Level.unity --id 832575520 --field m_LocalPosition.y --value 1.5 --project .   # stripped id
```
```
DRY_RUN field=moveSpeed old=7.5 new=9 type_hint=float changed=1 target=3456789012345678901 property=moveSpeed override=update source=Assets/Prefabs/Player.prefab pre_check=WARN temp_check=WARN
```
- 원본 프리팹(`m_SourcePrefab` GUID → `.meta`)에서 target/필드/타입 검증. 실패 시 `SOURCE_PREFAB_NOT_FOUND` / `OVERRIDE_TARGET_NOT_FOUND` / `FIELD_NOT_FOUND ... target= source=`
- 같은 target+property 항목이 있으면 값만 수정(`override=update`), 없으면 Unity 형식으로 추가(`override=add`), 같은 값이면 쓰지 않음(`override=none`)
- 리스트 인덱스는 Unity 경로로 변환: `items.1.price` → `property=items.Array.data[1].price`
- 중첩 프리팹 내부 오브젝트, 모델(.fbx) 원본, 오브젝트 참조 override는 거부

읽기: `scene query --name X`는 `m_Name` override로 PrefabInstance도 찾고, `scene inspect --id <PrefabInstance>`는 `OVERRIDE target=… property=… value=…` 줄을 출력, `summarize`는 `prefab_instances=N`을 덧붙인다.
- 오브젝트 참조/계층 링크는 수정 불가 → 씬 그래프를 바꿀 수 없다

### prefab impact

프리팹이 참조되는 씬/프리팹 목록. 수정 전 영향 범위 파악에 사용.

```bash
unity-ctx prefab impact Assets/Prefabs/Enemy.prefab \
  --project /Users/me/MyUnityProject

unity-ctx prefab impact Assets/Prefabs/Enemy.prefab \
  --project /Users/me/MyUnityProject \
  --scenes Assets/Scenes/BossRoom.unity,Assets/Scenes/Stage01.unity
```

Required: `--project`
Optional: `--scenes` (쉼표 구분), `--json`

- nested 순회 depth cap: 3
- depth 초과 시 `WARN IMPACT_DEPTH_LIMIT` 추가 출력

Output:
```
OK prefab=... guid=... scenes=2 scene_refs=3 prefabs=1 prefab_refs=2 nested_depth=1
SCENES Assets/Scenes/BossRoom.unity refs=1 fileIDs=4000 Assets/Scenes/Stage01.unity refs=2 fileIDs=1000,2000
PREFABS Assets/Prefabs/EnemyElite.prefab refs=2 fileIDs=3000,3001
```

### prefab set

프리팹 필드 수정. **impact 확인 후 진행 권장.**

```bash
# dry-run (impact 자동 포함)
unity-ctx prefab set Assets/Prefabs/Enemy.prefab \
  --project /Users/me/MyUnityProject \
  --id 11400000 \
  --field moveSpeed \
  --value 4.0

# 실제 적용 (--ack-impact 필수)
unity-ctx prefab set Assets/Prefabs/Enemy.prefab \
  --project /Users/me/MyUnityProject \
  --id 11400000 \
  --field moveSpeed \
  --value 4.0 \
  --write --ack-impact
```

Required: `--project`, `--id`, `--field`, `--value`
Optional: `--write`, `--ack-impact`, `--json`

- targeting은 fileID 전용 (`--name`, `--component` 미지원)
- dry-run 출력에 impact 요약 + `ack_required=1` 포함
- `--write` 없이 `--ack-impact` 사용 불가
- `--write` 있고 `--ack-impact` 없으면 `ERROR set requires --ack-impact for prefab writes`

Output:
```
DRY_RUN field=moveSpeed old=3.5 new=4.0 type_hint=float changed=1 impact_status=OK scenes=2 scene_refs=3 prefabs=1 prefab_refs=2 nested_depth=1 ack_required=1
SCENES Assets/Scenes/BossRoom.unity refs=1 fileIDs=4000 ...
PREFABS Assets/Prefabs/EnemyElite.prefab refs=2 fileIDs=3000,3001
```

## Structural Scene Mutation Commands (v0.8)

### scene reposition

Transform의 `m_LocalPosition`을 in-place 교체. `--id`는 GameObject가 아니라
**Transform** fileID (class 4 또는 RectTransform 224).

```bash
# dry-run
unity-ctx scene reposition Stage01.unity --id 1001 --position 1.5,2,-3.4

# 실제 적용
unity-ctx scene reposition Stage01.unity --id 1001 --position 1.5,2,-3.4 --write
```

Required: `--id`, `--position x,y,z`
Optional: `--write`, `--json`

- 세 축 숫자만 교체, 나머지 바이트 보존
- transform 클래스가 아니면 `ERROR UNSUPPORTED_TARGET_CLASS ... allowed=4,224`
- `{x,y,z}` 숫자가 아니면 `ERROR FIELD_NOT_VECTOR3` (Quaternion 오지정 방지)
- 프리팹 인스턴스의 실제 위치는 `m_Modifications`에 있어 raw Transform 이동은
  효과가 없을 수 있음 (비인스턴스 오브젝트에서 사용)

Output:
```
DRY_RUN id=1001 field=m_LocalPosition old=5,0,3 new=1.5,2,-3.4 changed=1 pre_check=OK temp_check=OK
WRITE backup=Stage01.unity.bak~ id=1001 field=m_LocalPosition old=5,0,3 new=1.5,2,-3.4 changed=1 verified=1 pre_check=OK temp_check=OK final_check=OK
```

### scene reparent (v2 patch)

Transform을 새 부모 아래로 이동. patch → diff → apply 파이프라인 사용.

```bash
unity-ctx scene patch Stage01.unity --op reparent --id 4001 --new-parent 4002 --json > reparent.patch.json
unity-ctx scene diff  Stage01.unity --patch reparent.patch.json
unity-ctx scene apply Stage01.unity --patch reparent.patch.json --write --ack-impact
```

- `--id`/`--new-parent`는 **Transform** fileID, `--new-parent 0` = 씬 루트
- 엔드포인트는 순수 Transform(class 4)만 — RectTransform/stripped는
  `BLOCKED UNSUPPORTED_ENDPOINT_CLASS`
- 사이클 생성 이동은 `BLOCKED phase=plan code=WOULD_CREATE_CYCLE`
- apply에 `--project .` 추가 시 교차 파일 inbound 참조 보고
  (`WARN REPARENT_HAS_INBOUND_REFS` — 정보 제공용, 차단 아님)
- 씬이 patch 생성 후 바뀌었으면 `ERROR PATCH_STALE` → patch 재생성

### scene delete (v2 patch)

GameObject + 컴포넌트(+`--cascade` 시 서브트리) 제거. `--id`는 **GameObject** fileID.

```bash
unity-ctx scene patch Stage01.unity --op delete --id 1001 --cascade --json > delete.patch.json
unity-ctx scene diff  Stage01.unity --patch delete.patch.json
unity-ctx scene apply Stage01.unity --patch delete.patch.json --write --ack-impact --project .
```

- 자식 있는 오브젝트 + no `--cascade` → `BLOCKED WOULD_ORPHAN_CHILDREN`
- 프리팹 인스턴스 블록 포함 → `BLOCKED STRIPPED_IN_SUBTREE` (raw 삭제 금지)
- 같은 파일의 살아남는 참조 → `BLOCKED IN_FILE_REFERENCED`
- **`--write`는 `--project` 필수** — 교차 파일 검증에서 inbound/판정불가
  참조가 있으면 `BLOCKED code=CROSS_FILE_REFERENCED` (파일 미변경)
- dry-run은 `block_on_write=1`로 write 시 차단될 것을 예고

## v0.6 Safety Integration Commands

### meta guid

프리팹/에셋의 GUID를 옆의 `.meta` 파일에서 읽는다. 추측하지 않는다.

```bash
unity-ctx meta guid Assets/Prefabs/Chair.prefab
unity-ctx meta guid Assets/Prefabs/Chair.prefab --project /Users/me/MyUnityProject
```

Optional: `--project` (상대 경로일 때 `<project>/<file>`로 재시도), `--json`

Output:
```
OK guid=3e8a1f2b4c5d6e7f8a9b0c1d2e3f4a5b file=... meta=....meta
NEED_PREFAB_GUID file=... reason=meta_not_found|guid_missing
```

### refs

파일이 참조하는 fileID/GUID evidence를 raw YAML 없이 추출한다 (read-only).

```bash
unity-ctx prefab refs Assets/Prefabs/Enemy.prefab
unity-ctx scene refs Assets/Scenes/Stage01.unity --json
```

Output:
```
OK refs file=Assets/Prefabs/Enemy.prefab count=4 warnings=0
REF block=1000 class=GameObject field=m_Component[0].component file_id=2000
REF block=3000 class=MonoBehaviour field=m_Script file_id=11500000 guid=a1b2... type=3
```

### write 커맨드 공통 safety check

`asset set` / `prefab set` / `scene set` / `scene reposition` / `scene apply`(place_prefab·reparent·delete)는 fileid-graph 안전 검증을 3단계로 수행한다:

- `pre_check` — 대상 파일이 이미 깨져 있으면 `BLOCKED` (dry-run 포함, exit 3, 파일 미변경)
- `temp_check` — 변경 결과 후보 바이트 검증, 실패 시 `BLOCKED` (exit 3)
- `final_check` — write 후 재독 검증, 실패 시 `ERROR WRITE_COMMITTED ... backup=<경로>` (exit 1) → `unity-ctx <ns> restore <file>`로 `<file>.bak~`에서 복원

`WARN`은 차단하지 않으며 summary 라인(`pre_check=WARN`)과 `CHECK` 상세 라인으로 표시된다. fileID만 다른 finding은 `WARN code=X count=N file_ids=a,b,... [more=N]` 한 줄로 묶인다(ERROR는 fileID를 생략하지 않음).
