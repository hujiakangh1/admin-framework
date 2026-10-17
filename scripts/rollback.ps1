#requires -Version 5.1
<#
    rollback.ps1 - return production to a previously deployed release.

    Targets
    -------
      -TargetVersion <v>   roll back to a specific release directory
      -UsePrevious         roll back to the release deployed immediately before
                           the currently active one

    The release ordering used by -UsePrevious is derived from the release
    directory creation order under D:\gva\releases (each deploy creates exactly
    one new directory), which makes the ordering self-describing and requires no
    extra state file.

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

function Get-ReleasesNewestFirst {
    if (-not (Test-Path -LiteralPath $script:GvaReleases)) { return @() }
    return @(Get-ChildItem -LiteralPath $script:GvaReleases -Directory -Force |
             Where-Object { $_.Name -notlike '.*' } |
             Sort-Object LastWriteTime -Descending)
}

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
}

try {
    $currentTarget = Get-CurrentReleaseTarget
    $record.fromRelease = Get-ReleaseVersionFromTarget -TargetPath $currentTarget
    Write-Step ("current release: " + $record.fromRelease)

    $releases = Get-ReleasesNewestFirst
    if ($releases.Count -eq 0) { throw 'no releases found under D:\gva\releases' }

    if ($PSCmdlet.ParameterSetName -eq 'Previous') {
        $candidates = @($releases | Where-Object { $_.Name -ne $record.fromRelease })
        if ($candidates.Count -eq 0) { throw 'no previous release available to roll back to' }
        $target = $candidates[0]
        Write-Step ("previous release resolved to: " + $target.Name)
    } else {
        $target = $releases | Where-Object { $_.Name -eq $TargetVersion } | Select-Object -First 1
        if (-not $target) {
            $available = ($releases | Select-Object -ExpandProperty Name) -join ', '
            throw "target release '$TargetVersion' not found. Available: $available"
        }
    }

    $record.targetRelease = $target.Name
    if ($target.Name -eq $record.fromRelease) {
        Write-Warn2 "target equals current release ($($target.Name)); nothing to do"
        $record.result = 'noop'
        throw [System.OperationCanceledException]::new('target equals current release')
    }

    Write-Step "== validate target =="
    Assert-ReleaseLayout -ReleaseDir $target.FullName

    try {
        Write-Step "== stop service =="
        Stop-GvaService

        Write-Step "== switch current =="
        Set-CurrentRelease -TargetPath $target.FullName

        Write-Step "== start service =="
        Start-GvaService

        # Same reason as deploy.ps1: the junction repoint alone does not
        # invalidate w3wp's per-URI file cache for the HTML entry point.
        Restart-GvaAppPool
    } catch {
        $switchError = $_
        if ($currentTarget) {
            try {
                Stop-GvaService
                Set-CurrentRelease -TargetPath $currentTarget
                Start-GvaService
                Restart-GvaAppPool
            } catch {
                Write-Warn2 "failed to restore original release: $($_.Exception.Message)"
            }
        }
        throw $switchError
    }

    if ($SkipHealthCheck) {
        Write-Warn2 'health check skipped by request (-SkipHealthCheck)'
    } else {
        Write-Step "== health check =="
        $hcOut = & (Join-Path $scriptDir 'health-check.ps1') -ConfigPath $ConfigPath `
                    -ExpectedVersion $target.Name -SkipIisChecks:$SkipIisChecks 2>&1
        $hcCode = $LASTEXITCODE
        $hcOut | Where-Object { $_ -notmatch '^GVA_HEALTH_RESULT ' } | ForEach-Object { Write-Output $_ }
        $hcLine = $hcOut | Where-Object { $_ -match '^GVA_HEALTH_RESULT ' } | Select-Object -Last 1
        if ($hcLine) { $record.healthCheck = ($hcLine -replace '^GVA_HEALTH_RESULT ', '') | ConvertFrom-Json }
        if ($hcCode -ne 0) {
            $record.failedStage = 'health-check'
            throw 'rollback target failed its own health check; production state requires manual review'
        }
        Write-Step 'rollback health check passed'
    }

    $record.result = 'success'
}
catch [System.OperationCanceledException] {
    if ($record.result -eq 'unknown') { $record.result = 'noop' }
}
catch {
    if ($record.result -eq 'unknown') { $record.result = 'failed' }
    if (-not $record.failedStage) { $record.failedStage = 'rollback' }
    Write-Output ("[{0}] ROLLBACK FAILED: {1}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $_.Exception.Message)
}
finally {
    $record.finishedAt = (Get-Date -Format 'o')
    $record.currentRelease = Get-ReleaseVersionFromTarget -TargetPath (Get-CurrentReleaseTarget)
    try { Write-DeployRecord -Record $record | Out-Null } catch { Write-Warn2 "could not write rollback record: $($_.Exception.Message)" }
}

Write-Output ('GVA_ROLLBACK_RESULT ' + ($record | ConvertTo-Json -Compress -Depth 6))
if ($record.result -eq 'failed') { exit 1 }
exit 0
