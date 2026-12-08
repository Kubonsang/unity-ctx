<#
.SYNOPSIS
Builds ctx-sandbox and its ground truth with Unity in batch mode.

.DESCRIPTION
Run from anywhere inside the unity-ctx repository, in Windows PowerShell 5.1
or later:

    powershell -ExecutionPolicy Bypass -File tools\sandbox\run.ps1

Steps (each one is checked before the next starts):
  1. Preflight: Go, git, the editors installed, ctx-sandbox not open in Unity,
     no uncommitted changes under ctx-sandbox.
  2. Editor choice: the version recorded in ProjectSettings/ProjectVersion.txt;
     on the first run, the one Unity 6 LTS editor installed (several: you
     choose). Never the newest by default, never an upgrade on its own.
  3. First run only: Unity -createProject in a temporary folder; its Packages
     and ProjectSettings are copied into ctx-sandbox.
  4. Unity: Generate.Run builds Assets/Generated.
  5. sandboxctl derive (Broken/) and roundtrip (unity-ctx writes copies).
  6. Unity: GroundTruth.Run records how Unity reads every file.
  7. sandboxctl verify: run reports, duplicate GUIDs, privacy, input hashes.

Nothing is committed: the script prints the git commands at the end.

.PARAMETER UnityVersion
Use this installed version (for example 6000.0.32f1). If ProjectVersion.txt
records another one, -AcceptVersionChange is also needed.

.PARAMETER UnityPath
Path to a Unity.exe the Hub does not list (a custom install). Its version is
used as -UnityVersion unless that is given too.

.PARAMETER AcceptVersionChange
Allow opening ctx-sandbox with a version other than the recorded one. Unity
then upgrades (or downgrades) the project and the ground truth is rebuilt for
the new version.

.PARAMETER Regenerate
Delete Assets/Generated and build it again (new GUIDs). Without it only what
is missing is created.

.PARAMETER Force
Run even though ctx-sandbox has uncommitted changes (they may be overwritten).

.PARAMETER TimeoutMinutes
Stop a Unity step that runs longer than this (default 60; the first run
downloads packages and imports everything).

.PARAMETER SelfTest
Test this script's own logic (editor choice, quoting, log sanitizing and
diagnosis) without Unity, then exit. CI runs it.
#>
[CmdletBinding()]
param(
    [string]$UnityVersion,
    [string]$UnityPath,
    [switch]$AcceptVersionChange,
    [switch]$Regenerate,
    [switch]$Force,
    [int]$TimeoutMinutes = 60,
    [switch]$SelfTest
)

Set-StrictMode -Version 2.0
$ErrorActionPreference = 'Stop'

# Unity 6 LTS streams. Update when Unity names a new LTS.
$LtsStreams = @('6000.0', '6000.3')
$VersionPattern = '^(\d+)\.(\d+)\.(\d+)([abfpx])(\d+)$'

# ---------------------------------------------------------------- editors

function New-EditorInfo([string]$Version, [string]$Path) {
    $m = [regex]::Match($Version, $VersionPattern)
    $stream = ''
    $isRelease = $false
    $isUnity6 = $false
    if ($m.Success) {
        $stream = $m.Groups[1].Value + '.' + $m.Groups[2].Value
        $isRelease = $m.Groups[4].Value -eq 'f'
        $isUnity6 = $m.Groups[1].Value -eq '6000'
    }
    [pscustomobject]@{
        Version   = $Version
        Path      = $Path
        Stream    = $stream
        IsUnity6  = $isUnity6
        IsRelease = $isRelease
        IsLts     = $isRelease -and ($LtsStreams -contains $stream)
    }
}

# Get-VersionKey sorts versions numerically (6000.0.9f1 before 6000.0.10f1).
function Get-VersionKey([string]$Version) {
    $m = [regex]::Match($Version, $VersionPattern)
    if (-not $m.Success) { return $Version }
    $parts = @()
    foreach ($i in 1, 2, 3) { $parts += $m.Groups[$i].Value.PadLeft(6, '0') }
    $parts += $m.Groups[4].Value
    $parts += $m.Groups[5].Value.PadLeft(6, '0')
    return ($parts -join '.')
}

function Get-VersionOfEditor([string]$Exe) {
    $versionDir = Split-Path -Leaf (Split-Path -Parent (Split-Path -Parent $Exe))
    if ($versionDir -match $VersionPattern) { return $versionDir }
    try {
        $product = (Get-Item -LiteralPath $Exe).VersionInfo.ProductVersion
        if ($product) {
            $v = ($product -split '_')[0]
            if ($v -match $VersionPattern) { return $v }
        }
    } catch { }
    return $null
}

# Find-UnityEditors lists the editors Unity Hub installed (default and custom
# install folder) and those located in Hub by hand, plus -UnityPath.
function Find-UnityEditors([string]$ExtraExe) {
    $roots = New-Object System.Collections.Generic.List[string]
    foreach ($pf in @($env:ProgramFiles, ${env:ProgramW6432})) {
        if ($pf) { $roots.Add((Join-Path $pf 'Unity\Hub\Editor')) }
    }
    $hubDir = $null
    if ($env:APPDATA) { $hubDir = Join-Path $env:APPDATA 'UnityHub' }
    if ($hubDir) {
        $secondary = Join-Path $hubDir 'secondaryInstallPath.json'
        if (Test-Path -LiteralPath $secondary) {
            try {
                $p = Get-Content -LiteralPath $secondary -Raw | ConvertFrom-Json
                if ($p -is [string] -and $p) { $roots.Add($p) }
            } catch { }
        }
    }
    $exes = New-Object System.Collections.Generic.List[string]
    foreach ($root in $roots) {
        if (-not (Test-Path -LiteralPath $root)) { continue }
        foreach ($dir in Get-ChildItem -LiteralPath $root -Directory -ErrorAction SilentlyContinue) {
            $exe = Join-Path $dir.FullName 'Editor\Unity.exe'
            if (Test-Path -LiteralPath $exe) { $exes.Add($exe) }
        }
    }
    if ($hubDir) {
        # Editors located by hand. The file format differs between Hub
        # versions, so take every quoted path that ends in Unity.exe.
        foreach ($name in 'editors.json', 'editors-v2.json') {
            $file = Join-Path $hubDir $name
            if (-not (Test-Path -LiteralPath $file)) { continue }
            try {
                $text = Get-Content -LiteralPath $file -Raw
                foreach ($m in [regex]::Matches($text, '"([^"]*?Unity\.exe)"')) {
                    $exe = [regex]::Unescape($m.Groups[1].Value)
                    if (Test-Path -LiteralPath $exe) { $exes.Add($exe) }
                }
            } catch { }
        }
    }
    if ($ExtraExe) {
        if (-not (Test-Path -LiteralPath $ExtraExe)) {
            Stop-Run "-UnityPath $ExtraExe does not exist." 'Give the full path to Unity.exe.'
        }
        $exes.Add($ExtraExe)
    }
    $seen = @{}
    $list = @()
    foreach ($exe in $exes) {
        $full = [IO.Path]::GetFullPath($exe)
        $key = $full.ToLowerInvariant()
        if ($seen.ContainsKey($key)) { continue }
        $seen[$key] = $true
        $version = Get-VersionOfEditor $full
        if ($version) { $list += New-EditorInfo $version $full }
    }
    return @($list | Sort-Object { Get-VersionKey $_.Version })
}

# Resolve-Editor decides which editor to use. It only decides: Kind is
# 'use' (Editor, Reason), 'choose' (Choices) or 'stop' (Message). It never
# picks the newest version and never moves the project to another version
# unless asked with -UnityVersion and -AcceptVersionChange.
function Resolve-Editor($Editors, [string]$Recorded, [string]$Requested, [bool]$AcceptChange) {
    $Editors = @($Editors)
    if ($Requested) {
        $match = @($Editors | Where-Object { $_.Version -eq $Requested })
        if ($match.Count -eq 0) {
            return [pscustomobject]@{ Kind = 'stop'; Message = "Unity $Requested is not installed. Install it in Unity Hub, or use one of the versions listed above." }
        }
        if ($Recorded -and $Recorded -ne $Requested -and -not $AcceptChange) {
            return [pscustomobject]@{ Kind = 'stop'; Message = "ctx-sandbox is recorded at Unity $Recorded (ProjectSettings/ProjectVersion.txt). Opening it with $Requested would convert the project. Rerun with -AcceptVersionChange to do that on purpose; the ground truth is then rebuilt for $Requested." }
        }
        return [pscustomobject]@{ Kind = 'use'; Editor = $match[0]; Reason = 'chosen with -UnityVersion' }
    }
    if ($Recorded) {
        $match = @($Editors | Where-Object { $_.Version -eq $Recorded })
        if ($match.Count -gt 0) {
            return [pscustomobject]@{ Kind = 'use'; Editor = $match[0]; Reason = 'recorded in ProjectSettings/ProjectVersion.txt' }
        }
        return [pscustomobject]@{ Kind = 'stop'; Message = "ctx-sandbox is recorded at Unity $Recorded (ProjectSettings/ProjectVersion.txt), which is not installed. Install exactly $Recorded in Unity Hub (Installs > Install Editor > Archive), or rerun with -UnityVersion <installed version> -AcceptVersionChange to move the sandbox to that version. This script never converts the project on its own." }
    }
    $lts = @($Editors | Where-Object { $_.IsLts })
    if ($lts.Count -eq 1) {
        return [pscustomobject]@{ Kind = 'use'; Editor = $lts[0]; Reason = 'the only Unity 6 LTS editor installed' }
    }
    if ($lts.Count -gt 1) {
        return [pscustomobject]@{ Kind = 'choose'; Choices = $lts }
    }
    return [pscustomobject]@{ Kind = 'stop'; Message = "No Unity 6 LTS editor ($($LtsStreams -join '.x or ').x, final release) is installed. Install one in Unity Hub, or rerun with -UnityVersion <version> to use another installed version (not verified)." }
}

function Read-ProjectVersion([string]$Sandbox) {
    $file = Join-Path $Sandbox 'ProjectSettings\ProjectVersion.txt'
    if (-not (Test-Path -LiteralPath $file)) { return $null }
    foreach ($line in Get-Content -LiteralPath $file) {
        if ($line -match '^m_EditorVersion:\s*(\S+)') { return $Matches[1] }
    }
    return $null
}

# ---------------------------------------------------------------- processes

# ConvertTo-ArgString quotes arguments the way Windows programs split them.
function ConvertTo-ArgString([string[]]$Arguments) {
    $quoted = foreach ($a in $Arguments) {
        if ($a -eq '') {
            '""'
        } elseif ($a -match '[\s"]') {
            $escaped = [regex]::Replace($a, '(\\*)"', '$1$1\"')
            $escaped = [regex]::Replace($escaped, '(\\+)$', '$1$1')
            '"' + $escaped + '"'
        } else {
            $a
        }
    }
    return ($quoted -join ' ')
}

# ---------------------------------------------------------------- logs

# ConvertTo-Sanitized removes what must not leave this machine: the
# repository and home folders, the account and machine names, any other
# absolute path and e-mail addresses.
function ConvertTo-Sanitized([string]$Text, [hashtable]$Known) {
    # E-mail first: once the account name is replaced, kim@example.com would
    # no longer look like an address.
    $Text = [regex]::Replace($Text, '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}', '<email>')
    foreach ($label in $Known.Keys | Sort-Object { - ([string]$Known[$_]).Length }) {
        $value = [string]$Known[$label]
        if (-not $value -or $value.Length -lt 3) { continue }
        if ($label -in 'user', 'host') {
            $Text = [regex]::Replace($Text, '(?<![A-Za-z0-9])' + [regex]::Escape($value) + '(?![A-Za-z0-9])', "<$label>", 'IgnoreCase')
        } else {
            foreach ($form in @($value, $value.Replace('\', '/'))) {
                $Text = [regex]::Replace($Text, [regex]::Escape($form.TrimEnd('\', '/')), "<$label>", 'IgnoreCase')
            }
        }
    }
    $Text = [regex]::Replace($Text, '(?i)\b[a-z]:[\\/][^\s"''<>|]*', '<path>')
    $Text = [regex]::Replace($Text, '\\\\[A-Za-z0-9._-]+\\[^\s"''<>|]*', '<path>')
    $Text = [regex]::Replace($Text, '(?:^|(?<=[\s"''=(]))/(?:Users|home|root)/[^\s"''<>|]*', '<path>')
    return $Text
}

# Diagnoses: what a failed Unity log shows, and what to do about it.
$Diagnoses = @(
    @{ Pattern = 'No valid Unity Editor license|License is not active|Unity has not been activated|No ULF license|\[Licensing::Module\] Error|Failed to activate'
       Cause = 'Unity could not get a license.'
       Fix = 'Open Unity Hub, sign in, and check Preferences > Licenses shows an active license (Unity Personal is enough). Then rerun.' },
    @{ Pattern = 'another Unity instance is running with this project open|Multiple Unity instances cannot open the same project'
       Cause = 'Another Unity Editor has ctx-sandbox open.'
       Fix = 'Close that Editor window and rerun.' },
    @{ Pattern = 'error CS\d{4}'
       Cause = 'The C# scripts in ctx-sandbox did not compile.'
       Fix = 'Send Claude the error lines shown below (from the sanitized excerpt). Do not change the scripts to get past it.' },
    @{ Pattern = 'executeMethod (class|method) .* could not be found|Aborting batchmode due to failure|Scripts have compiler errors'
       Cause = 'The batch-mode entry point did not run.'
       Fix = 'Usually a compile error (see above). If there is none, send Claude the sanitized excerpt.' },
    @{ Pattern = 'Safe Mode'
       Cause = 'Unity entered Safe Mode (compile errors at startup).'
       Fix = 'Send Claude the sanitized excerpt; do not fix it in the Editor.' },
    @{ Pattern = 'error occurred while resolving packages|Failed to resolve packages|Cannot connect to .*registry|Unable to connect to the package registry'
       Cause = 'Unity could not download packages.'
       Fix = 'Check the internet connection or proxy (Unity Hub must be able to sign in), then rerun.' },
    @{ Pattern = 'not enough space|disk full|No space left'
       Cause = 'The disk is full.'
       Fix = 'Free some space and rerun.' }
)

function Get-Diagnosis([string[]]$Lines) {
    $found = @()
    foreach ($d in $Diagnoses) {
        if (@($Lines | Where-Object { $_ -match $d.Pattern }).Count -gt 0) { $found += $d }
    }
    return $found
}

# Get-Excerpt keeps the lines of a log worth reading after a failure.
function Get-Excerpt([string[]]$Lines, [int]$Max = 200) {
    $keep = @($Lines | Where-Object { $_ -match '(?i)error|exception|failed|licens|aborting|safe mode|could not|not found' })
    if ($keep.Count -gt $Max) { $keep = $keep[0..($Max - 1)] }
    return $keep
}

# ---------------------------------------------------------------- self test

function Invoke-SelfTest {
    $failures = New-Object System.Collections.Generic.List[string]
    function Check([bool]$Condition, [string]$Name) {
        if ($Condition) { Write-Host "ok   $Name" } else { Write-Host "FAIL $Name"; $failures.Add($Name) }
    }
    $lts0 = New-EditorInfo '6000.0.32f1' 'A'
    $lts0b = New-EditorInfo '6000.0.40f1' 'B'
    $tech = New-EditorInfo '6000.2.5f1' 'C'
    $beta = New-EditorInfo '6000.3.0b4' 'D'
    $old = New-EditorInfo '2022.3.50f1' 'E'

    Check ($lts0.IsLts -and -not $tech.IsLts -and -not $beta.IsLts -and -not $old.IsLts) 'LTS: 6000.0 final only; not 6000.2, betas or 2022.3'
    Check ((Get-VersionKey '6000.0.9f1') -lt (Get-VersionKey '6000.0.10f1')) 'versions sort numerically'

    $r = Resolve-Editor @($lts0, $tech, $old) '' '' $false
    Check ($r.Kind -eq 'use' -and $r.Editor.Version -eq '6000.0.32f1') 'first run: the one LTS is used'
    $r = Resolve-Editor @($lts0, $lts0b, $tech) '' '' $false
    Check ($r.Kind -eq 'choose' -and @($r.Choices).Count -eq 2) 'first run: several LTS means a choice, not the newest'
    $r = Resolve-Editor @($tech, $old) '' '' $false
    Check ($r.Kind -eq 'stop') 'first run: no LTS stops'
    $r = Resolve-Editor @($tech, $old) '' '6000.2.5f1' $false
    Check ($r.Kind -eq 'use' -and $r.Editor.Version -eq '6000.2.5f1') 'first run: -UnityVersion uses a non-LTS on request'
    $r = Resolve-Editor @($lts0, $lts0b) '6000.0.32f1' '' $false
    Check ($r.Kind -eq 'use' -and $r.Editor.Version -eq '6000.0.32f1') 'recorded version is used, not the newest'
    $r = Resolve-Editor @($lts0b) '6000.0.32f1' '' $false
    Check ($r.Kind -eq 'stop') 'recorded version missing stops (no upgrade)'
    $r = Resolve-Editor @($lts0b) '6000.0.32f1' '6000.0.40f1' $false
    Check ($r.Kind -eq 'stop') 'another version needs -AcceptVersionChange'
    $r = Resolve-Editor @($lts0b) '6000.0.32f1' '6000.0.40f1' $true
    Check ($r.Kind -eq 'use' -and $r.Editor.Version -eq '6000.0.40f1') 'another version with -AcceptVersionChange'
    $r = Resolve-Editor @() '' '6000.0.32f1' $false
    Check ($r.Kind -eq 'stop') '-UnityVersion not installed stops'

    $s = ConvertTo-ArgString @('-projectPath', 'C:\My Projects\ctx-sandbox', '-x', 'a"b', 'C:\dir with space\', '')
    Check ($s -eq '-projectPath "C:\My Projects\ctx-sandbox" -x "a\"b" "C:\dir with space\\" ""') "quoting: $s"

    $known = @{ repo = 'C:\Users\kim\src\unity-ctx'; home = 'C:\Users\kim'; user = 'kim'; host = 'KIM-PC' }
    $t = ConvertTo-Sanitized 'Opening C:/Users/kim/src/unity-ctx/ctx-sandbox/Assets on KIM-PC as kim, mail kim@example.com, D:\Other\x.cs and skimmed' $known
    Check ($t -eq 'Opening <repo>/ctx-sandbox/Assets on <host> as <user>, mail <email>, <path> and skimmed') "sanitize: $t"

    $d = @(Get-Diagnosis @('Assets/CtxSandbox/Editor/Generate.cs(10,5): error CS0246: The type or namespace name', 'Aborting batchmode due to failure:'))
    Check (@($d).Count -eq 2 -and $d[0].Cause -like '*did not compile*') 'diagnosis: compile error'
    $d = @(Get-Diagnosis @('[Licensing::Module] Error: Access token is unavailable; failed to update'))
    Check (@($d).Count -ge 1 -and $d[0].Cause -like '*license*') 'diagnosis: license'
    $d = @(Get-Diagnosis @('Refreshing native plugins compatible for Editor in 12.3 ms'))
    Check (@($d).Count -eq 0) 'diagnosis: nothing on a normal line'

    if ($failures.Count -gt 0) {
        Write-Host "SELFTEST failed=$($failures.Count)"
        return 1
    }
    Write-Host 'SELFTEST ok'
    return 0
}

if ($SelfTest) { exit (Invoke-SelfTest) }

# ---------------------------------------------------------------- run

function Write-Step([string]$Text) { Write-Host ''; Write-Host "== $Text" -ForegroundColor Cyan }

function Stop-Run([string]$Cause, [string]$Fix) {
    Write-Host ''
    Write-Host "STOPPED: $Cause" -ForegroundColor Red
    if ($Fix) { Write-Host "What to do: $Fix" -ForegroundColor Yellow }
    exit 1
}

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$Sandbox = Join-Path $RepoRoot 'ctx-sandbox'
$RunDir = Join-Path $Sandbox 'GroundTruth\_run'
$LogDir = Join-Path $RunDir 'logs'
$Known = @{
    repo = $RepoRoot
    home = $env:USERPROFILE
    temp = [IO.Path]::GetTempPath()
    user = $env:USERNAME
    host = $env:COMPUTERNAME
}

Write-Step 'Preflight'
Write-Host "PowerShell $($PSVersionTable.PSVersion)"
if ($PSVersionTable.PSVersion.Major -lt 5) { Stop-Run 'PowerShell 5.1 or later is needed.' 'Use Windows PowerShell 5.1 (built into Windows 10/11) or PowerShell 7.' }
if (-not (Test-Path -LiteralPath (Join-Path $Sandbox 'Assets\CtxSandbox'))) {
    Stop-Run "ctx-sandbox not found next to this script ($Sandbox)." 'Run the script from a full checkout of the unity-ctx repository.'
}

$go = Get-Command go -ErrorAction SilentlyContinue
if (-not $go) { Stop-Run 'Go is not installed (or not on PATH).' 'Install Go 1.22 or later from https://go.dev/dl/ and open a new PowerShell window.' }
$goVersion = (& go env GOVERSION).Trim()
if ($goVersion -notmatch '^go1\.(\d+)' -or [int]$Matches[1] -lt 22) { Stop-Run "Go 1.22 or later is needed; found $goVersion." 'Install a newer Go from https://go.dev/dl/.' }
Write-Host "Go $goVersion"

$git = Get-Command git -ErrorAction SilentlyContinue
if (-not $git) { Stop-Run 'git is not installed (or not on PATH).' 'Install Git for Windows and open a new PowerShell window.' }
$branch = (& git -C $RepoRoot rev-parse --abbrev-ref HEAD).Trim()
Write-Host "git branch $branch"
$dirty = @(& git -C $RepoRoot status --porcelain -- ctx-sandbox)
if ($dirty.Count -gt 0) {
    $dirty | Select-Object -First 20 | ForEach-Object { Write-Host "  $_" }
    if (-not $Force) {
        Stop-Run 'ctx-sandbox has uncommitted changes (above). A run rewrites Assets/Generated, Broken and GroundTruth.' 'Commit them (or discard them with git), then rerun. Or rerun with -Force to overwrite them.'
    }
    Write-Host 'Continuing with -Force: uncommitted changes under ctx-sandbox may be overwritten.' -ForegroundColor Yellow
}

$lock = Join-Path $Sandbox 'Temp\UnityLockfile'
if (Test-Path -LiteralPath $lock) {
    try {
        $stream = [IO.File]::Open($lock, 'Open', 'ReadWrite', 'None')
        $stream.Close()
    } catch {
        Stop-Run 'A Unity Editor has ctx-sandbox open (Temp/UnityLockfile is locked).' 'Close that Editor window and rerun.'
    }
}

Write-Step 'Unity editors'
$editors = @(Find-UnityEditors $UnityPath)
if ($editors.Count -eq 0) {
    Stop-Run 'No Unity editor found (Unity Hub default and custom install folders, editors located in Hub).' 'Install a Unity 6 LTS editor with Unity Hub, or pass -UnityPath <path to Unity.exe>.'
}
for ($i = 0; $i -lt $editors.Count; $i++) {
    $e = $editors[$i]
    $kind = if ($e.IsLts) { 'Unity 6 LTS' } elseif ($e.IsUnity6 -and $e.IsRelease) { 'Unity 6, not LTS' } elseif ($e.IsRelease) { 'older than Unity 6' } else { 'pre-release' }
    Write-Host ("  [{0}] {1,-14} {2,-18} {3}" -f ($i + 1), $e.Version, $kind, $e.Path)
}

$requested = $UnityVersion
if (-not $requested -and $UnityPath) { $requested = Get-VersionOfEditor ([IO.Path]::GetFullPath($UnityPath)) }
$recorded = Read-ProjectVersion $Sandbox
if ($recorded) { Write-Host "ctx-sandbox is recorded at Unity $recorded" } else { Write-Host 'ctx-sandbox has no ProjectVersion.txt yet: first run' }
$choice = Resolve-Editor $editors $recorded $requested $AcceptVersionChange.IsPresent
if ($choice.Kind -eq 'stop') { Stop-Run $choice.Message '' }
if ($choice.Kind -eq 'choose') {
    $choices = @($choice.Choices)
    $interactive = [Environment]::UserInteractive -and -not [Console]::IsInputRedirected
    if (-not $interactive) {
        Stop-Run 'Several Unity 6 LTS editors are installed.' "Rerun with -UnityVersion and one of: $(($choices | ForEach-Object { $_.Version }) -join ', ')."
    }
    Write-Host 'Several Unity 6 LTS editors are installed. Which one should ctx-sandbox use?'
    for ($i = 0; $i -lt $choices.Count; $i++) { Write-Host ("  {0}) {1}" -f ($i + 1), $choices[$i].Version) }
    $answer = Read-Host "Number (1-$($choices.Count))"
    $n = 0
    if (-not [int]::TryParse($answer, [ref]$n) -or $n -lt 1 -or $n -gt $choices.Count) {
        Stop-Run "'$answer' is not one of the numbers." 'Rerun and type a number from the list, or pass -UnityVersion.'
    }
    $choice = [pscustomobject]@{ Kind = 'use'; Editor = $choices[$n - 1]; Reason = 'chosen at the prompt' }
}
$Editor = $choice.Editor
Write-Host "Using Unity $($Editor.Version) ($($choice.Reason))" -ForegroundColor Green
if (-not $Editor.IsUnity6) { Write-Host 'Warning: ctx-sandbox targets Unity 6; this version is not verified.' -ForegroundColor Yellow }
if ($recorded -and $recorded -ne $Editor.Version) { Write-Host "Unity will convert ctx-sandbox from $recorded to $($Editor.Version) (-AcceptVersionChange)." -ForegroundColor Yellow }

$RunId = '{0:yyyyMMdd-HHmmss}-{1}' -f (Get-Date), ([guid]::NewGuid().ToString('N').Substring(0, 8))
Write-Host "Run id $RunId"
New-Item -ItemType Directory -Force -Path $LogDir | Out-Null

Write-Step 'Build sandboxctl'
$Ctl = Join-Path ([IO.Path]::GetTempPath()) "ctx-sandboxctl-$RunId.exe"
Push-Location $RepoRoot
try {
    & go build -o $Ctl ./tools/sandbox/cmd/sandboxctl
    if ($LASTEXITCODE -ne 0) { Stop-Run 'go build failed (output above).' 'Make sure the checkout is complete (git pull), then rerun. If it still fails, send Claude the output.' }
} finally {
    Pop-Location
}

# Report-Failure explains a failed Unity step from its log and leaves a
# sanitized excerpt to share; the raw log stays in GroundTruth/_run/logs
# (ignored by git).
function Report-Failure([string]$Step, [string]$Log, [string]$Cause) {
    $lines = @()
    if (Test-Path -LiteralPath $Log) { $lines = @(Get-Content -LiteralPath $Log) }
    $excerptFile = Join-Path $RunDir "$Step-log.txt"
    $excerpt = @(Get-Excerpt $lines | ForEach-Object { ConvertTo-Sanitized $_ $Known })
    [IO.File]::WriteAllText($excerptFile, (($excerpt -join "`n") + "`n"), (New-Object System.Text.UTF8Encoding $false))
    Write-Host ''
    Write-Host "Unity step '$Step' failed: $Cause" -ForegroundColor Red
    $found = @(Get-Diagnosis $lines)
    foreach ($d in $found) {
        Write-Host "  Cause: $($d.Cause)" -ForegroundColor Red
        Write-Host "  Fix:   $($d.Fix)" -ForegroundColor Yellow
    }
    $compile = @($excerpt | Where-Object { $_ -match 'error CS\d{4}' } | Select-Object -First 5)
    foreach ($c in $compile) { Write-Host "    $c" }
    if ($found.Count -eq 0) { Write-Host '  No known cause found in the log.' -ForegroundColor Yellow }
    & $Ctl privacy -sandbox $Sandbox | Out-Host
    if ($LASTEXITCODE -eq 0) {
        Write-Host "Sanitized excerpt: $excerptFile (checked for your paths, account and machine names; you can paste it to Claude)."
    } else {
        Write-Host "The excerpt $excerptFile still holds private data (PROBLEM lines above): remove those lines before sharing it." -ForegroundColor Yellow
    }
    Write-Host "Full log (stays on this machine): $Log"
    exit 1
}

function Invoke-Unity([string]$Step, [string[]]$Arguments) {
    $log = Join-Path $LogDir "$Step.log"
    if (Test-Path -LiteralPath $log) { Remove-Item -LiteralPath $log -Force }
    $excerptFile = Join-Path $RunDir "$Step-log.txt"
    if (Test-Path -LiteralPath $excerptFile) { Remove-Item -LiteralPath $excerptFile -Force }
    $all = @('-batchmode', '-nographics', '-quit') + $Arguments + @('-logFile', $log)
    Write-Step "Unity: $Step"
    Write-Host "log: $log"
    $started = Get-Date
    $proc = Start-Process -FilePath $Editor.Path -ArgumentList (ConvertTo-ArgString $all) -PassThru -WindowStyle Hidden
    $null = $proc.Handle  # keeps ExitCode readable once the process is gone
    # Wait for Unity alone: Start-Process -Wait would also wait for helper
    # processes Unity leaves running (the licensing client).
    if (-not $proc.WaitForExit($TimeoutMinutes * 60 * 1000)) {
        try { $proc.Kill() } catch { }
        Report-Failure $Step $log "it ran longer than $TimeoutMinutes minutes and was stopped (raise -TimeoutMinutes if the log shows it still working)."
    }
    $proc.WaitForExit()
    Write-Host ("exit code {0}, {1:N0} s" -f $proc.ExitCode, ((Get-Date) - $started).TotalSeconds)
    return $log
}

# Assert-Report trusts a Unity step only through its report carrying this
# run's id, never through the exit code alone.
function Assert-Report([string]$Step, [string]$Log) {
    $file = Join-Path $RunDir "$Step.json"
    if (-not (Test-Path -LiteralPath $file)) { Report-Failure $Step $Log "it wrote no report (GroundTruth/_run/$Step.json)." }
    $report = Get-Content -LiteralPath $file -Raw | ConvertFrom-Json
    $runId = if ($report.PSObject.Properties['run_id']) { $report.run_id } else { '' }
    $status = if ($report.PSObject.Properties['status']) { $report.status } else { '' }
    if ($runId -ne $RunId) { Report-Failure $Step $Log "its report is from another run ($runId)." }
    if ($report.PSObject.Properties['items']) {
        foreach ($item in @($report.items)) {
            if ($item.status -in 'FAILED', 'SKIPPED') {
                $detail = if ($item.PSObject.Properties['detail']) { $item.detail } else { '' }
                Write-Host "  $($item.status) $($item.name) $detail" -ForegroundColor Yellow
            }
        }
    }
    if ($status -ne 'OK') {
        if ($report.PSObject.Properties['errors']) {
            foreach ($e in @($report.errors)) { Write-Host "  ERROR $($e.name): $($e.message)" -ForegroundColor Red }
        }
        Report-Failure $Step $Log "its report says $status (errors above)."
    }
    Write-Host "$Step report OK"
}

function Invoke-Ctl([string[]]$Arguments) {
    Write-Step "sandboxctl $($Arguments[0])"
    & $Ctl @Arguments | Out-Host
    return $LASTEXITCODE
}

try {
    if (-not $recorded) {
        # First run: let Unity make a project of its own, then take its
        # Packages and ProjectSettings (ProjectVersion.txt records the editor).
        $created = Join-Path ([IO.Path]::GetTempPath()) "ctx-sandbox-create-$RunId"
        $log = Invoke-Unity 'create' @('-createProject', $created)
        if (-not (Test-Path -LiteralPath (Join-Path $created 'ProjectSettings\ProjectVersion.txt'))) {
            Report-Failure 'create' $log 'no project was created.'
        }
        New-Item -ItemType Directory -Force -Path (Join-Path $Sandbox 'Packages'), (Join-Path $Sandbox 'ProjectSettings') | Out-Null
        foreach ($f in 'manifest.json', 'packages-lock.json') {
            $src = Join-Path $created "Packages\$f"
            if (Test-Path -LiteralPath $src) { Copy-Item -LiteralPath $src -Destination (Join-Path $Sandbox 'Packages') -Force }
        }
        Copy-Item -Path (Join-Path $created 'ProjectSettings\*') -Destination (Join-Path $Sandbox 'ProjectSettings') -Recurse -Force
        Remove-Item -LiteralPath $created -Recurse -Force -ErrorAction SilentlyContinue
        Write-Host 'Packages and ProjectSettings copied into ctx-sandbox'
    }

    foreach ($step in 'generate', 'extract') {
        $f = Join-Path $RunDir "$step.json"
        if (Test-Path -LiteralPath $f) { Remove-Item -LiteralPath $f -Force }
    }

    $generateArgs = @('-projectPath', $Sandbox, '-executeMethod', 'CtxSandbox.EditorTools.Generate.Run', '-ctxRunId', $RunId)
    if ($Regenerate) { $generateArgs += '-ctxRegenerate' }
    $log = Invoke-Unity 'generate' $generateArgs
    Assert-Report 'generate' $log

    if ((Invoke-Ctl @('derive', '-sandbox', $Sandbox)) -ne 0) { Stop-Run 'sandboxctl derive failed (output above).' 'Send Claude the output.' }
    if ((Invoke-Ctl @('roundtrip', '-sandbox', $Sandbox, '-run-id', $RunId)) -ne 0) { Stop-Run 'sandboxctl roundtrip failed (output above).' 'Send Claude the output.' }

    $log = Invoke-Unity 'extract' @('-projectPath', $Sandbox, '-executeMethod', 'CtxSandbox.EditorTools.GroundTruth.Run', '-ctxRunId', $RunId)
    Assert-Report 'extract' $log

    $verify = Invoke-Ctl @('verify', '-sandbox', $Sandbox, '-run-id', $RunId)
} finally {
    if (Test-Path -LiteralPath $Ctl) { Remove-Item -LiteralPath $Ctl -Force -ErrorAction SilentlyContinue }
}

if ($verify -ne 0) {
    Stop-Run 'verify found problems (PROBLEM lines above). Do not commit this run.' 'Fix what the PROBLEM lines name and rerun; send Claude the output if the cause is unclear.'
}

Write-Step 'Done'
Write-Host "Ground truth built with Unity $($Editor.Version): the verified version for this ground truth. Other Unity 6 versions are expected to work but are not verified."
Write-Host 'FINDING and NOTE lines above are results for Claude to review, not failures of the run.'
Write-Host ''
Write-Host 'Changed files under ctx-sandbox:'
& git -C $RepoRoot status --short -- ctx-sandbox | Out-Host
Write-Host ''
Write-Host 'Review them, then commit and push:'
Write-Host '  git add ctx-sandbox'
Write-Host "  git commit -m `"ctx-sandbox: ground truth from Unity $($Editor.Version)`""
Write-Host '  git push'
exit 0
