#requires -Version 5.1
<#
    deploy.ps1 - promote a staged release directory into production.

    Sequence
    --------
      1  validate the staged artifact layout and version metadata
      2  refuse to overwrite an existing release (releases are immutable)
      3  back up the production database
      4  copy the artifact to D:\gva\releases\<version>
      5  stop the gva-server service
      6  repoint D:\gva\app\current at the new release
      7  start the gva-server service
      7b recycle the IIS application pool (junction repoint does not
         invalidate w3wp's per-URI file cache; without this the site can
         keep serving the previous release's index.html)
      8  run the layered health check
      9  on failure: automatically restore the previous release and fail the build
     10  prune old releases (current + previous + N newest are always kept)
     11  write an auditable deploy record

    Emits one JSON line prefixed with GVA_DEPLOY_RESULT.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory=$true)][string]$ReleaseVersion,
    [Parameter(Mandatory=$true)][string]$ArtifactDir,

    [string]$ConfigPath = 'D:\gva\data\config\config.production.yaml',

    [string]$BuildNumber  = '',
    [string]$GitCommit    = '',
    [string]$GitBranch    = '',
    [string]$TriggeredBy  = '',

    [int]$KeepReleases = 8,

    [switch]$SkipBackup,
    [switch]$SkipHealthCheck,
    [switch]$SkipIisChecks,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0

. (Join-Path $PSScriptRoot 'common.ps1')

$scriptDir = $PSScriptRoot
$destDir   = Join-Path $script:GvaReleases $ReleaseVersion

$record = [ordered]@{
    action          = 'deploy'
    releaseVersion  = $ReleaseVersion
    artifactDir     = $ArtifactDir
    buildNumber     = $BuildNumber
    gitCommit       = $GitCommit
    gitBranch       = $GitBranch
    triggeredBy     = $TriggeredBy
    startedAt       = (Get-Date -Format 'o')
    previousRelease = $null
    backupFile      = $null
    healthCheck     = $null
    result          = 'unknown'
    failedStage     = $null
    rolledBack      = $false
}

function Fail-Deploy {
    param([string]$Stage, [string]$Message)
    $record.failedStage = $Stage
    $record.result = 'failed'
    Write-Output ("[{0}] FAILED at stage '{1}': {2}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $Stage, $Message)
}

try {
    # ------------------------------------------------------------------ 1
    Write-Step "== stage 1: validate artifact =="
    Assert-PathExists $ArtifactDir 'artifact directory'
    Assert-ReleaseLayout -ReleaseDir $ArtifactDir
    $info = Get-BuildInfo -ReleaseDir $ArtifactDir
    if ($info -and $info.version -and $info.version -ne $ReleaseVersion) {
        throw "build-info.json version '$($info.version)' does not match release '$ReleaseVersion'"
    }
    $record.buildInfo = $info

    # ------------------------------------------------------------------ 2
    Write-Step "== stage 2: immutability check =="
    if (Test-Path -LiteralPath $destDir) {
        if (-not $Force) { throw "release already exists and releases are immutable: $destDir (use -Force only for deliberate re-deploys)" }
        Write-Warn2 "release directory exists; -Force supplied, contents will be refreshed"
    }

    # ------------------------------------------------------------------ 3
    Write-Step "== stage 3: database backup =="
    if ($SkipBackup) {
        Write-Warn2 'database backup skipped by request (-SkipBackup)'
    } else {
        $backupOut = & (Join-Path $scriptDir 'backup-mysql.ps1') -Reason predeploy -ConfigPath $ConfigPath 2>&1
        $backupOut | Where-Object { $_ -notmatch '^GVA_BACKUP_RESULT ' } | ForEach-Object { Write-Output $_ }
        $backupLine = $backupOut | Where-Object { $_ -match '^GVA_BACKUP_RESULT ' } | Select-Object -Last 1
        if (-not $backupLine) { throw 'database backup did not report a result' }
        $backup = ($backupLine -replace '^GVA_BACKUP_RESULT ', '') | ConvertFrom-Json
        if (-not $backup.ok) { throw 'database backup failed; aborting deployment before any change' }
        $record.backupFile = $backup.backupFile
        Write-Step "backup ok: $($backup.backupFile)"
    }

    # ------------------------------------------------------------------ 4
    Write-Step "== stage 4: stage release =="
    if (-not (Test-Path -LiteralPath $script:GvaReleases)) { New-Item -ItemType Directory -Path $script:GvaReleases -Force | Out-Null }
    $prevEap = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    $rcOut = & robocopy $ArtifactDir $destDir /E /COPY:DAT /DCOPY:DAT /R:2 /W:2 /NFL /NDL /NJH /NJS /NP 2>&1
    $rcCode = $LASTEXITCODE
    $ErrorActionPreference = $prevEap
    # robocopy: 0-7 are success codes, 8+ are failures
    if ($rcCode -ge 8) {
        $rcOut | Select-Object -Last 10 | ForEach-Object { Write-Output "    $_" }
        throw "robocopy failed with exit code $rcCode"
    }
    Assert-ReleaseLayout -ReleaseDir $destDir

    # The application serves uploads through gin's StaticFS using local.store-path,
    # which is a URL-safe RELATIVE path resolved against the process working
    # directory. Point that relative path at the persistent data directory with a
    # junction so uploads survive every release switch.
    $uploadsLink = Join-Path (Join-Path $destDir 'server') 'uploads'
    $uploadsReal = $script:GvaUploadsDir
    if (-not (Test-Path -LiteralPath $uploadsReal)) {
        New-Item -ItemType Directory -Path $uploadsReal -Force | Out-Null
    }
    if (Test-Path -LiteralPath $uploadsLink) {
        $li = Get-Item -LiteralPath $uploadsLink -Force
        if ($li.LinkType -ne 'Junction') {
            throw "REFUSING: $uploadsLink exists and is not a junction"
        }
        Write-Step 'uploads junction already present'
    } else {
        $prevEap = $ErrorActionPreference
        $ErrorActionPreference = 'Continue'
        & cmd /c mklink /J "$uploadsLink" "$uploadsReal" | Out-Null
        $linkCode = $LASTEXITCODE
        $ErrorActionPreference = $prevEap
        if ($linkCode -ne 0) { throw "failed to create uploads junction: $uploadsLink -> $uploadsReal" }
        Write-Step "uploads junction created: $uploadsLink -> $uploadsReal"
    }

    # IIS serves this content anonymously as the application pool identity, so that
    # identity must be able to read every staged file. Applied explicitly (and
    # recursively) rather than relying on inheritance from the releases root.
    $poolIdentity = 'IIS AppPool\gva-production'
    $prevEap = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    $aclOut = & icacls (Join-Path $destDir 'web') /grant ($poolIdentity + ':(OI)(CI)RX') /t /c /q 2>&1
    $aclCode = $LASTEXITCODE
    $ErrorActionPreference = $prevEap
    if ($aclCode -ne 0) {
        $aclOut | Select-Object -Last 5 | ForEach-Object { Write-Output "    $_" }
        throw "failed to grant read access to $poolIdentity on $destDir"
    }
    Write-Step "content ACL granted to $poolIdentity"

    Write-Step "release staged at $destDir"

    # ------------------------------------------------------------------ 5..9
    $previousTarget = Get-CurrentReleaseTarget
    $record.previousRelease = Get-ReleaseVersionFromTarget -TargetPath $previousTarget
    $prevLabel = $record.previousRelease
    if (-not $prevLabel) { $prevLabel = '<none>' }
    Write-Step ("previous release: " + $prevLabel)

    Write-Step "== stage 5: stop service =="
    Stop-GvaService

    $switched = $false
    try {
        Write-Step "== stage 6: switch current =="
        Set-CurrentRelease -TargetPath $destDir
        $switched = $true

        Write-Step "== stage 7: start service =="
        Start-GvaService

        # The junction repoint alone does not invalidate w3wp's per-URI file cache;
        # without this the site keeps serving the previous release's index.html.
        Write-Step "== stage 7b: recycle IIS application pool =="
        Restart-GvaAppPool
    } catch {
        Fail-Deploy 'switch-or-start' $_.Exception.Message
        if ($previousTarget) {
            Write-Warn2 'restoring previous release after switch/start failure'
            try {
                Stop-GvaService
                Set-CurrentRelease -TargetPath $previousTarget
                Start-GvaService
                Restart-GvaAppPool
                $record.rolledBack = $true
            } catch {
                Write-Warn2 "automatic restore failed: $($_.Exception.Message)"
            }
        }
        throw
    }

    # ------------------------------------------------------------------ 8
    if ($SkipHealthCheck) {
        Write-Warn2 'health check skipped by request (-SkipHealthCheck)'
    } else {
        Write-Step "== stage 8: health check =="
        $hcArgs = @{
            ConfigPath       = $ConfigPath
            ExpectedVersion  = $ReleaseVersion
            SkipIisChecks    = $SkipIisChecks
        }
        $hcOut = & (Join-Path $scriptDir 'health-check.ps1') @hcArgs 2>&1
        $hcCode = $LASTEXITCODE
        $hcOut | Where-Object { $_ -notmatch '^GVA_HEALTH_RESULT ' } | ForEach-Object { Write-Output $_ }
        $hcLine = $hcOut | Where-Object { $_ -match '^GVA_HEALTH_RESULT ' } | Select-Object -Last 1
        if ($hcLine) {
            $record.healthCheck = ($hcLine -replace '^GVA_HEALTH_RESULT ', '') | ConvertFrom-Json
        }

        if ($hcCode -ne 0) {
            Fail-Deploy 'health-check' 'one or more health checks failed'
            if ($previousTarget) {
                Write-Warn2 "rolling back to previous release: $(Get-ReleaseVersionFromTarget -TargetPath $previousTarget)"
                $rbOut = & (Join-Path $scriptDir 'rollback.ps1') -TargetVersion (Get-ReleaseVersionFromTarget -TargetPath $previousTarget) -ConfigPath $ConfigPath -SkipIisChecks:$SkipIisChecks 2>&1
                $rbOut | ForEach-Object { Write-Output $_ }
                $record.rolledBack = $true
            } else {
                Write-Warn2 'no previous release available; production is left on the failed release and the service is running - manual action required'
            }
            throw 'health check failed'
        }
        Write-Step 'health check passed'
    }

    # ------------------------------------------------------------------ 10
    Write-Step "== stage 10: prune old releases =="
    try {
        & (Join-Path $scriptDir 'cleanup-releases.ps1') -KeepReleases $KeepReleases -CurrentVersion $ReleaseVersion | ForEach-Object { Write-Output $_ }
    } catch {
        Write-Warn2 "release pruning failed (non-fatal): $($_.Exception.Message)"
    }

    $record.result = 'success'
}
catch {
    if ($record.result -eq 'unknown') { $record.result = 'failed' }
    if (-not $record.failedStage) { $record.failedStage = 'unexpected' }
    Write-Output ("[{0}] DEPLOY FAILED: {1}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $_.Exception.Message)
}
finally {
    $record.finishedAt = (Get-Date -Format 'o')
    $record.currentRelease = Get-ReleaseVersionFromTarget -TargetPath (Get-CurrentReleaseTarget)
    try { Write-DeployRecord -Record $record | Out-Null } catch { Write-Warn2 "could not write deploy record: $($_.Exception.Message)" }
}

Write-Output ('GVA_DEPLOY_RESULT ' + ($record | ConvertTo-Json -Compress -Depth 6))
if ($record.result -ne 'success') { exit 1 }
exit 0
