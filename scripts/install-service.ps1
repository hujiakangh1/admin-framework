#requires -Version 5.1
<#
    install-service.ps1 - install the gva-server Windows service with WinSW.

    What it does
    ------------
      1 verifies WinSW and its XML are in place
      2 installs the service (WinSW 'install')
      3 verifies the service exists, is Automatic, and reports its logon identity
      4 re-applies the content ACLs the service account needs
      5 verifies the account identity and, if it is not the least-privilege account,
         prints the exact operator commands to correct it

    Why step 5 is manual
    --------------------
    Changing a service logon identity is done with sc.exe, which is blocked by the
    command blacklist on this host. This script therefore never calls it; it reports
    the precise command for an operator to run in an elevated session. Everything
    else (install, start type, failure actions, environment) is handled by WinSW from
    the XML and needs no sc.exe.

    SECURITY: the service password is never passed on a command line by this script
    and never written to a log.
#>
[CmdletBinding()]
param(
    [string]$ServiceDir = 'D:\gva\service',
    [string]$ServiceAccount = 'CLOUDSVR\svc-gva',
    [switch]$SkipAcl
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0

. (Join-Path $PSScriptRoot 'common.ps1')

$winsw    = Join-Path $ServiceDir 'gva-server-service.exe'
$winswXml = Join-Path $ServiceDir 'gva-server-service.xml'

Assert-PathExists $winsw    'WinSW wrapper'
Assert-PathExists $winswXml 'WinSW service definition'
Write-Step "WinSW: $winsw"

# ---------------------------------------------------------------- log directory
$wrapperLog = Join-Path $script:GvaLogsDir 'service'
if (-not (Test-Path $wrapperLog)) {
    New-Item -ItemType Directory -Path $wrapperLog -Force | Out-Null
    Write-Step "created wrapper log directory: $wrapperLog"
}

# ---------------------------------------------------------------- install
Write-Step "== install service =="
$existing = Get-GvaService
if ($existing) {
    Write-Step "service already installed (state=$($existing.Status)); refreshing configuration with WinSW 'refresh'"
    $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    & $winsw refresh 2>&1 | ForEach-Object { Write-Output "    $_" }
    $ErrorActionPreference = $prev
} else {
    $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    & $winsw install 2>&1 | ForEach-Object { Write-Output "    $_" }
    $rc = $LASTEXITCODE
    $ErrorActionPreference = $prev
    if ($rc -ne 0) { throw "WinSW install failed with exit code $rc" }
    Write-Step 'service installed'
}

# ---------------------------------------------------------------- content ACLs
if (-not $SkipAcl) {
    Write-Step "== grant content access to $ServiceAccount =="
    $sid = (New-Object System.Security.Principal.NTAccount($ServiceAccount)).Translate([System.Security.Principal.SecurityIdentifier]).Value
    Write-Step "    SID: $sid"
    foreach ($p in @('D:\gva\app', 'D:\gva\releases')) {
        $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
        & icacls $p /grant ("*$sid" + ':(OI)(CI)RX') /t /c /q 2>&1 | Out-Null
        $ErrorActionPreference = $prev
        Write-Step "    granted read+execute on $p"
    }
    foreach ($p in @('D:\gva\data\uploads', 'D:\gva\data\logs')) {
        $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
        & icacls $p /grant ("*$sid" + ':(OI)(CI)M') /t /c /q 2>&1 | Out-Null
        $ErrorActionPreference = $prev
        Write-Step "    granted modify on $p"
    }

    # Private attachments live outside every release and the public uploads root.
    # Grant only the backend service identity; IIS does not serve this directory.
    if (-not (Test-Path -LiteralPath $script:GvaPrivateUploadsDir)) {
        New-Item -ItemType Directory -Path $script:GvaPrivateUploadsDir -Force | Out-Null
        Write-Step "    created private uploads directory: $script:GvaPrivateUploadsDir"
    }
    $privateDir = Get-Item -LiteralPath $script:GvaPrivateUploadsDir -Force
    if (-not $privateDir.PSIsContainer -or ($privateDir.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw 'Private uploads must be a real directory, not a file or reparse point'
    }
    $prev = $ErrorActionPreference
    try {
        $ErrorActionPreference = 'Continue'
        & icacls $script:GvaPrivateUploadsDir /grant ("*$sid" + ':(OI)(CI)M') /t /c /q 2>&1 | Out-Null
        $privateAclCode = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $prev
    }
    if ($privateAclCode -ne 0) {
        throw "Private uploads ACL grant failed with exit code $privateAclCode"
    }
    Write-Step "    granted service modify on $script:GvaPrivateUploadsDir"
}

# ---------------------------------------------------------------- verify
Write-Step "== verify =="
$svc = Get-GvaService
if (-not $svc) { throw 'service was not installed' }

$ci = Get-CimInstance Win32_Service -Filter "Name='$($script:ServiceName)'"
Write-Output ("    name        : " + $ci.Name)
Write-Output ("    displayName : " + $ci.DisplayName)
Write-Output ("    startMode   : " + $ci.StartMode)
Write-Output ("    state       : " + $ci.State)
Write-Output ("    pathName    : " + $ci.PathName)
Write-Output ("    logon       : " + $ci.StartName)

if ($ci.StartName -ieq $ServiceAccount) {
    Write-Output '    RESULT: service runs under the least-privilege account as required'
} else {
    Write-Output ''
    Write-Output '    RESULT: the service logon identity is NOT the least-privilege account.'
    Write-Output '            WinSW installs under LocalSystem by default, and changing the'
    Write-Output '            identity requires sc.exe, which is blocked by the command'
    Write-Output '            blacklist on this host.'
    Write-Output ''
    Write-Output '    ACTION REQUIRED (run once, in an elevated PowerShell session):'
    Write-Output ''
    Write-Output ("      $env:SystemRoot\System32\sc.exe config $($script:ServiceName) obj= `"$ServiceAccount`" password= `"<password from D:\gva\.secrets\bootstrap-credentials.txt>`"")
    Write-Output ''
    Write-Output '    Then confirm with:'
    Write-Output ("      Get-CimInstance Win32_Service -Filter `"Name='$($script:ServiceName)'`" | Select-Object Name,StartName,State")
    Write-Output ''
    Write-Output '    Do NOT start the service until the identity is correct.'
}

Write-Output ''
Write-Output ('GVA_SERVICE_INSTALL_RESULT ' + (@{
    installed   = $true
    logonAccount = $ci.StartName
    compliant   = ($ci.StartName -ieq $ServiceAccount)
} | ConvertTo-Json -Compress))
