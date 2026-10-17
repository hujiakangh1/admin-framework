#requires -Version 5.1
<#
    rollback.ps1 - return production to a previously deployed release.

    Targets
    -------
      -TargetVersion <v>   roll back to a specific release directory
      -UsePrevious         rejected; specify -TargetVersion explicitly

    Directory timestamps do not establish successful deployment history.

    Emits one JSON line prefixed with GVA_ROLLBACK_RESULT.
#>
[CmdletBinding(DefaultParameterSetName='ByVersion')]
param(
    [Parameter(ParameterSetName='ByVersion', Mandatory=$true)]
    [string]$TargetVersion,

    [Parameter(ParameterSetName='Previous', Mandatory=$true)]
    [switch]$UsePrevious,

    [string]$ConfigPath = 'D:\gva\data\config\config.production.yaml',

    [string]$TriggeredBy = '',
    [string]$Reason      = '',

    [switch]$SkipHealthCheck,
    [switch]$SkipIisChecks
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0

. (Join-Path $PSScriptRoot 'common.ps1')

$scriptDir = $PSScriptRoot

$record = [ordered]@{
    action         = 'rollback'
    startedAt      = (Get-Date -Format 'o')
    fromRelease    = $null
    targetRelease  = $null
    reason         = $Reason
    triggeredBy    = $TriggeredBy
    healthCheck    = $null
    result         = 'unknown'
    failedStage    = $null
    restoredOriginal = $false
    restoreError   = $null
    error          = $null
}

try {
    if ($PSCmdlet.ParameterSetName -eq 'Previous') {
        throw '-UsePrevious is not supported: directory timestamps cannot identify the previous successful release. Specify -TargetVersion explicitly.'
    }

    $currentTarget = Get-CurrentReleaseTarget
    $record.fromRelease = Get-ReleaseVersionFromTarget -TargetPath $currentTarget
    Write-Step ("current release: " + $record.fromRelease)

    $releases = @(Get-ChildItem -LiteralPath $script:GvaReleases -Directory -Force |
        Where-Object { $_.Name -notlike '.*' })
    if ($releases.Count -eq 0) { throw 'no releases found under D:\gva\releases' }
    $target = $releases | Where-Object { $_.Name -eq $TargetVersion } | Select-Object -First 1
    if (-not $target) {
        $available = ($releases | Select-Object -ExpandProperty Name) -join ', '
        throw "target release '$TargetVersion' not found. Available: $available"
    }

    $record.targetRelease = $target.Name
    if ($target.Name -eq $record.fromRelease) {
        Write-Warn2 "target equals current release ($($target.Name)); nothing to do"
        $record.result = 'noop'
        throw [System.OperationCanceledException]::new('target equals current release')
    }

    Write-Step "== validate target =="
    Assert-ReleaseLayout -ReleaseDir $target.FullName

    $failureStage = 'switch-or-start'
    try {
        Write-Step "== stop service =="
        Stop-GvaService

        Write-Step "== switch current =="
        Set-CurrentRelease -TargetPath $target.FullName

        Write-Step "== start service =="
        Start-GvaService

        # Same reason as deploy.ps1: the junction repoint alone does not
        # invalidate w3wp's per-URI file cache for the HTML entry point.
        $failureStage = 'pool-recycle'
        Restart-GvaAppPool

        $failureStage = 'health-check'
        if ($SkipHealthCheck) {
            Write-Warn2 'health check skipped by request (-SkipHealthCheck)'
        } else {
            Write-Step "== health check =="
            $record.healthCheck = Invoke-GvaVerifiedHealth -ExpectedVersion $target.Name `
                -ConfigPath $ConfigPath -SkipIisChecks:$SkipIisChecks
            Write-Step 'rollback health check passed'
        }
    } catch {
        $rollbackError = $_
        $record.failedStage = $failureStage
        $record.error = $rollbackError.Exception.Message
        $record.result = 'failed'
        if ($currentTarget) {
            try {
                Restore-GvaVerifiedRelease -TargetPath $currentTarget -ConfigPath $ConfigPath `
                    -SkipIisChecks:$SkipIisChecks | Out-Null
                $record.restoredOriginal = $true
            } catch {
                $record.restoreError = $_.Exception.Message
                Write-Warn2 "failed to restore original release: $($record.restoreError)"
            }
        } else {
            $record.restoreError = 'no original release available; manual action required'
            Write-Warn2 $record.restoreError
        }
        throw $rollbackError
    }

    $record.result = 'success'
}
catch {
    if ($record.result -ne 'noop') {
        $record.result = 'failed'
        if (-not $record.failedStage) { $record.failedStage = 'rollback' }
        if (-not $record.error) { $record.error = $_.Exception.Message }
        Write-Output ("[{0}] ROLLBACK FAILED: {1}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $_.Exception.Message)
    }
}
finally {
    $record.finishedAt = (Get-Date -Format 'o')
    $record.currentRelease = Get-ReleaseVersionFromTarget -TargetPath (Get-CurrentReleaseTarget)
    try { Write-DeployRecord -Record $record | Out-Null } catch { Write-Warn2 "could not write rollback record: $($_.Exception.Message)" }
}

Write-Output ('GVA_ROLLBACK_RESULT ' + ($record | ConvertTo-Json -Compress -Depth 6))
if ($record.result -eq 'failed') { exit 1 }
exit 0
