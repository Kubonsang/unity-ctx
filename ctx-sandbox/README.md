# ctx-sandbox

A Unity project that unity-ctx's tests compare against. Nothing here is made by
hand: `tools/sandbox/run.ps1` creates the project, generates the assets in
batch mode, writes test copies with unity-ctx, and records how Unity itself
reads everything.

| Path | What | Committed |
|---|---|---|
| `Assets/CtxSandbox/Runtime/` | sample scripts (fixed GUIDs) | yes |
| `Assets/CtxSandbox/Editor/` | generator (`Generate.Run`) and ground-truth extractor (`GroundTruth.Run`) | yes |
| `Assets/Generated/` | assets the generator made | yes |
| `Assets/_RoundTrip/` | copies unity-ctx wrote to, for the round-trip check | no |
| `Broken/` | damaged copies made by `sandboxctl derive`; outside `Assets/`, so Unity never imports them | yes |
| `GroundTruth/` | Unity's reading of the project (`assets/`, `checks/`, `roundtrip.json`), `inputs.json` hashes, `environment.json`, sanitized run reports in `_run/` | yes |
| `Packages/`, `ProjectSettings/` | from `Unity -createProject` on the first run | yes |

Run (Windows PowerShell, repository root):

```powershell
powershell -ExecutionPolicy Bypass -File tools\sandbox\run.ps1
```

Which Unity: the version in `ProjectSettings/ProjectVersion.txt`; on the first
run, the one Unity 6 LTS editor installed (with several, the script asks).
It never picks the newest by default and never converts the project to
another version unless run with `-UnityVersion X -AcceptVersionChange`. The
ground truth is verified for the version recorded in
`GroundTruth/environment.json`; other Unity 6 versions are expected to work
but are not verified. `Get-Help tools\sandbox\run.ps1 -Full` lists the options.

A failed run prints the cause and what to do, and leaves a sanitized log
excerpt in `GroundTruth/_run/<step>-log.txt` (raw logs stay in
`GroundTruth/_run/logs/`, ignored by git).

Never edit `GroundTruth/` by hand. If `go test` says the ground truth is stale,
run the script again and review the diff before committing.
