#requires -Version 5.1
<#
    common.ps1 - shared helpers for the GVA Windows deployment toolchain.

    Conventions
    -----------
    * ASCII only (avoids PowerShell 5.1 ANSI/UTF-8 script encoding pitfalls).
    * No secret is ever written to the console, a log file, or a deploy record.
    * All paths are absolute; nothing is resolved relative to the caller's CWD.
#>

Set-StrictMode -Version 2.0
$ErrorActionPreference = 'Stop'

# --------------------------------------------------------------------------
# Environment hygiene
# --------------------------------------------------------------------------
# Some build shells inject http_proxy/HTTPS_PROXY (and both cases of each), which
# makes Start-Process fail with a duplicate-key error and can force git through a
# proxy that is not present for the Windows services this toolchain manages.
# Jenkins runs as a service and never sees these, so drop them for consistency.
foreach ($name in @('http_proxy','HTTP_PROXY','https_proxy','HTTPS_PROXY','all_proxy','ALL_PROXY')) {
    if (Test-Path -Path ("Env:" + $name)) {
        Remove-Item -Path ("Env:" + $name) -ErrorAction SilentlyContinue
    }
}

# --------------------------------------------------------------------------
# Well-known paths (single source of truth)
# --------------------------------------------------------------------------
$script:GvaRoot        = 'D:\gva'
$script:GvaAppCurrent  = 'D:\gva\app\current'
$script:GvaReleases    = 'D:\gva\releases'
$script:GvaArtifacts   = 'D:\gva\artifacts'
$script:GvaConfig      = 'D:\gva\data\config\config.production.yaml'
$script:GvaDataDir     = 'D:\gva\data'
$script:GvaLogsDir     = 'D:\gva\data\logs'
$script:GvaUploadsDir  = 'D:\gva\data\uploads'
$script:GvaPrivateUploadsDir = Join-Path $script:GvaDataDir 'private-uploads'
$script:GvaBackupMysql = 'D:\gva\data\backups\mysql'
$script:GvaBackupRel   = 'D:\gva\data\backups\releases'
$script:GvaRecords     = 'D:\gva\artifacts\records'
$script:ServiceName    = 'gva-server'
$script:GvaAppPoolName = 'gva-production'
$script:MysqlClient    = 'C:\Program Files\MySQL\MySQL Server 8.4\bin\mysql.exe'
$script:MysqldumpExe   = 'C:\Program Files\MySQL\MySQL Server 8.4\bin\mysqldump.exe'

# --------------------------------------------------------------------------
# Logging
# --------------------------------------------------------------------------
function Write-Step {
    param([Parameter(Mandatory=$true)][string]$Message)
    $line = "[{0}] {1}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $Message
    Write-Output $line
}

function Write-Warn2 {
    param([Parameter(Mandatory=$true)][string]$Message)
    Write-Output ("[{0}] WARN  {1}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $Message)
}

function New-TempFileSecure {
    <# Creates a private temp directory for the caller, Administrators and SYSTEM. #>
    param([Parameter(Mandatory=$true)][string]$Suffix)
    $dir = Join-Path $env:TEMP ('gva-sec-' + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $dir -Force | Out-Null
    & icacls $dir /inheritance:r | Out-Null
    $callerSid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    & icacls $dir /grant:r '*S-1-5-32-544:(OI)(CI)F' '*S-1-5-18:(OI)(CI)F' ('*' + $callerSid + ':(OI)(CI)F') | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Failed to secure temporary directory' }
    return (Join-Path $dir $Suffix)
}

function Remove-TempFileSecure {
    param([Parameter(Mandatory=$true)][string]$Path)
    try {
        $dir = Split-Path -Parent $Path
        if (Test-Path -LiteralPath $dir) { Remove-Item -LiteralPath $dir -Recurse -Force }
    } catch {
        Write-Warn2 "could not remove temp secret dir: $($_.Exception.Message)"
    }
}

# --------------------------------------------------------------------------
# Service helpers
# --------------------------------------------------------------------------
function Get-GvaService {
    return Get-Service -Name $script:ServiceName -ErrorAction SilentlyContinue
}

function Wait-ServiceStatus {
    param(
        [Parameter(Mandatory=$true)][string]$Status,
        [int]$TimeoutSeconds = 60
    )
    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        $svc = Get-Service -Name $script:ServiceName -ErrorAction SilentlyContinue
        if ($svc -and $svc.Status.ToString() -eq $Status) { return $true }
        Start-Sleep -Seconds 2
    }
    return $false
}

function Stop-GvaService {
    param([int]$TimeoutSeconds = 60)
    $svc = Get-GvaService
    if (-not $svc) { throw "service '$($script:ServiceName)' not found" }
    if ($svc.Status.ToString() -eq 'Stopped') { Write-Step "service already stopped"; return }
    Write-Step "stopping service $($script:ServiceName)"
    Stop-Service -Name $script:ServiceName -Force -ErrorAction Stop
    if (-not (Wait-ServiceStatus -Status 'Stopped' -TimeoutSeconds $TimeoutSeconds)) {
        throw "service did not reach Stopped within ${TimeoutSeconds}s"
    }
    Write-Step "service stopped"
}

function Start-GvaService {
    param([int]$TimeoutSeconds = 60)
    $svc = Get-GvaService
    if (-not $svc) { throw "service '$($script:ServiceName)' not found" }
    if ($svc.Status.ToString() -eq 'Running') { Write-Step "service already running"; return }
    Write-Step "starting service $($script:ServiceName)"
    Start-Service -Name $script:ServiceName -ErrorAction Stop
    if (-not (Wait-ServiceStatus -Status 'Running' -TimeoutSeconds $TimeoutSeconds)) {
        throw "service did not reach Running within ${TimeoutSeconds}s"
    }
    Write-Step "service running"
}

function Restart-GvaAppPool {
    <#
        Recycles the IIS application pool that serves the frontend.

        Why this exists: repointing the 'current' junction does NOT invalidate the
        w3wp worker process's per-URI file resolution cache. After a junction
        switch the site can keep serving the previous release's index.html (with
        HTTP 200 and correct headers) for hours, while fresh asset URLs resolve
        into the new release. Recycling the pool forces a clean re-resolution.
    #>
    param([string]$PoolName = $script:GvaAppPoolName)

    $recycled = $false
    try {
        Import-Module WebAdministration -ErrorAction Stop
        if (Test-Path ("IIS:\AppPools\$PoolName")) {
            Restart-WebAppPool -Name $PoolName
            $recycled = $true
        }
    } catch {
        Write-Warn2 ("WebAdministration recycle failed, falling back to appcmd: " + $_.Exception.Message)
    }
    if (-not $recycled) {
        $appcmd = Join-Path $env:windir 'system32\inetsrv\appcmd.exe'
        if (Test-Path -LiteralPath $appcmd) {
            $prevEap = $ErrorActionPreference
            $ErrorActionPreference = 'Continue'
            & $appcmd recycle apppool /apppool.name:"$PoolName" 2>&1 | Out-Null
            $code = $LASTEXITCODE
            $ErrorActionPreference = $prevEap
            if ($code -eq 0) { $recycled = $true }
        }
    }
    if (-not $recycled) {
        throw "could not recycle IIS application pool '$PoolName' (WebAdministration and appcmd both unavailable or pool missing)"
    }
    Write-Step "IIS application pool recycled: $PoolName"
}

# --------------------------------------------------------------------------
# Release switching (junction)
# --------------------------------------------------------------------------
function Get-CurrentReleaseTarget {
    <# Returns the absolute path the 'current' junction points at, or $null. #>
    $cur = $script:GvaAppCurrent
    if (-not (Test-Path -LiteralPath $cur)) { return $null }
    $item = Get-Item -LiteralPath $cur -Force
    if ($item.LinkType -eq 'Junction' -or $item.Attributes -band [IO.FileAttributes]::ReparsePoint) {
        return [string]$item.Target
    }
    return $null
}

function Get-ReleaseVersionFromTarget {
    param([string]$TargetPath)
    if ([string]::IsNullOrWhiteSpace($TargetPath)) { return $null }
    return (Split-Path -Leaf $TargetPath.TrimEnd('\'))
}

function Set-CurrentRelease {
    <#
        Atomically-ish repoints D:\gva\app\current at the given release directory.
        Uses 'rmdir' which removes the junction only - the target directory and its
        contents are never touched. 'mklink /J' then creates the new junction.
    #>
    param([Parameter(Mandatory=$true)][string]$TargetPath)

    if (-not (Test-Path -LiteralPath $TargetPath)) { throw "release target not found: $TargetPath" }
    $cur = $script:GvaAppCurrent

    if (Test-Path -LiteralPath $cur) {
        $existing = Get-Item -LiteralPath $cur -Force
        if ($existing.LinkType -ne 'Junction') {
            throw "REFUSING: '$cur' exists and is not a junction. Manual inspection required."
        }
        Write-Step "removing junction $cur"
        & cmd /c rmdir "$cur"
        if ($LASTEXITCODE -ne 0) { throw "failed to remove junction $cur" }
    }

    Write-Step "creating junction $cur -> $TargetPath"
    & cmd /c mklink /J "$cur" "$TargetPath" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "failed to create junction $cur -> $TargetPath" }

    $verify = Get-CurrentReleaseTarget
    if ($verify -ne $TargetPath) { throw "junction verification failed: expected '$TargetPath', got '$verify'" }
    Write-Step "current -> $(Get-ReleaseVersionFromTarget -TargetPath $verify)"
}

function Invoke-GvaVerifiedHealth {
    param(
        [Parameter(Mandatory=$true)][string]$ExpectedVersion,
        [Parameter(Mandatory=$true)][string]$ConfigPath,
        [switch]$SkipIisChecks
    )

    $target = Get-CurrentReleaseTarget
    if (-not $target -or (Get-ReleaseVersionFromTarget -TargetPath $target) -ne $ExpectedVersion) {
        throw "current junction does not match expected release '$ExpectedVersion'"
    }

    $resultLines = New-Object System.Collections.Generic.List[string]
    $global:LASTEXITCODE = -1
    & (Join-Path $PSScriptRoot 'health-check.ps1') -ConfigPath $ConfigPath `
        -ExpectedVersion $ExpectedVersion -SkipIisChecks:$SkipIisChecks 2>&1 |
        ForEach-Object {
            $line = [string]$_
            if ($line -match '^GVA_HEALTH_RESULT ') {
                $resultLines.Add($line)
            } else {
                Write-Information -MessageData $line -InformationAction Continue
            }
        }
    $healthCode = $LASTEXITCODE
    if ($healthCode -ne 0) { throw "health check failed with exit code $healthCode" }
    if ($resultLines.Count -ne 1) { throw 'health check must report exactly one structured result' }

    try {
        $health = $resultLines[0].Substring('GVA_HEALTH_RESULT '.Length) | ConvertFrom-Json -ErrorAction Stop
    } catch {
        throw "malformed health result JSON: $($_.Exception.Message)"
    }
    if ($null -eq $health -or $health -isnot [pscustomobject] -or
        -not $health.PSObject.Properties['ok'] -or $health.ok -isnot [bool] -or
        -not $health.PSObject.Properties['expectedVersion'] -or $health.expectedVersion -isnot [string] -or
        -not $health.PSObject.Properties['currentRelease'] -or $health.currentRelease -isnot [string] -or
        -not $health.PSObject.Properties['checks'] -or $health.checks -isnot [System.Array] -or
        $health.checks.Count -eq 0) {
        throw 'malformed health result structure'
    }
    if (-not $health.ok) { throw 'health result reports ok=false' }
    foreach ($check in $health.checks) {
        if ($null -eq $check -or -not $check.PSObject.Properties['pass'] -or
            $check.pass -isnot [bool] -or -not $check.pass) {
            throw 'health result contains a malformed or failed check'
        }
    }
    $verifiedTarget = Get-CurrentReleaseTarget
    if ($health.expectedVersion -ne $ExpectedVersion -or $health.currentRelease -ne $target -or
        $verifiedTarget -ne $target -or
        (Get-ReleaseVersionFromTarget -TargetPath $verifiedTarget) -ne $ExpectedVersion) {
        throw "health result or current junction does not match expected release '$ExpectedVersion'"
    }
    return $health
}

function Restore-GvaVerifiedRelease {
    param(
        [Parameter(Mandatory=$true)][string]$TargetPath,
        [Parameter(Mandatory=$true)][string]$ConfigPath,
        [switch]$SkipIisChecks
    )

    $version = Get-ReleaseVersionFromTarget -TargetPath $TargetPath
    if ([string]::IsNullOrWhiteSpace($version)) { throw 'restore target has no release version' }
    Stop-GvaService | ForEach-Object { Write-Information -MessageData $_ -InformationAction Continue }
    Set-CurrentRelease -TargetPath $TargetPath | ForEach-Object { Write-Information -MessageData $_ -InformationAction Continue }
    Start-GvaService | ForEach-Object { Write-Information -MessageData $_ -InformationAction Continue }
    Restart-GvaAppPool | ForEach-Object { Write-Information -MessageData $_ -InformationAction Continue }
    return (Invoke-GvaVerifiedHealth -ExpectedVersion $version -ConfigPath $ConfigPath -SkipIisChecks:$SkipIisChecks)
}

# --------------------------------------------------------------------------
# Connectivity / build-info
# --------------------------------------------------------------------------
function Test-TcpPort {
    param(
        [Parameter(Mandatory=$true)][string]$ComputerName,
        [Parameter(Mandatory=$true)][int]$Port,
        [int]$TimeoutMs = 3000
    )
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $iar = $client.BeginConnect($ComputerName, $Port, $null, $null)
        if (-not $iar.AsyncWaitHandle.WaitOne($TimeoutMs, $false)) { return $false }
        $client.EndConnect($iar)
        return $true
    } catch {
        return $false
    } finally {
        $client.Close()
    }
}

function Get-BuildInfo {
    param([Parameter(Mandatory=$true)][string]$ReleaseDir)
    $f = Join-Path $ReleaseDir 'build-info.json'
    if (-not (Test-Path -LiteralPath $f)) { return $null }
    return (Get-Content -LiteralPath $f -Raw -Encoding UTF8 | ConvertFrom-Json)
}

# --------------------------------------------------------------------------
# Deploy record (audit trail; contains no secrets)
# --------------------------------------------------------------------------
function Write-DeployRecord {
    param(
        [Parameter(Mandatory=$true)][hashtable]$Record
    )
    if (-not (Test-Path -LiteralPath $script:GvaRecords)) {
        New-Item -ItemType Directory -Path $script:GvaRecords -Force | Out-Null
    }
    $stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
    $file = Join-Path $script:GvaRecords ("deploy-$stamp.json")
    $Record['recordedAt'] = (Get-Date -Format 'o')
    ($Record | ConvertTo-Json -Depth 6) | Set-Content -LiteralPath $file -Encoding UTF8
    Write-Step "deploy record written: $file"
    return $file
}

function Assert-PathExists {
    param(
        [Parameter(Mandatory=$true)][string]$Path,
        [Parameter(Mandatory=$true)][string]$Label
    )
    if (-not (Test-Path -LiteralPath $Path)) { throw "$Label missing: $Path" }
}

function Assert-ReleaseLayout {
    param([Parameter(Mandatory=$true)][string]$ReleaseDir)
    Assert-PathExists (Join-Path $ReleaseDir 'server\gva-server.exe') 'backend executable'
    Assert-PathExists (Join-Path $ReleaseDir 'server\resource')      'backend resource directory'
    Assert-PathExists (Join-Path $ReleaseDir 'web\index.html')       'frontend index.html'
    Assert-PathExists (Join-Path $ReleaseDir 'build-info.json')      'build-info.json'
    Write-Step "release layout verified: $ReleaseDir"
}
