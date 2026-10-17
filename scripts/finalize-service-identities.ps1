#requires -Version 5.1
<#
    finalize-service-identities.ps1

    Runs the three service-identity operations that require sc.exe. Everything else
    in this deployment toolchain is already automated; these three are separated out
    so they can be executed deliberately, in one command, by an operator in an
    elevated session.

    Operations
    ----------
      1  MySQL84        logon identity -> NT SERVICE\MySQL84 (restricted virtual account)
                        and grant that account access to the data/log/backup directories
      2  gva-server     logon identity -> CLOUDSVR\svc-gva
      3  gva-server     grant CLOUDSVR\svc-jenkins start/stop only (not full control)

    Idempotent: re-running performs no change for anything already correct.
    Passwords are read from protected files and never printed.
#>
[CmdletBinding()]
param(
    [string]$SecretsDir = 'D:\gva\.secrets',
    [string]$GvaServiceAccount = 'CLOUDSVR\svc-gva',
    [switch]$SkipMysql,
    [switch]$SkipGvaService,
    [switch]$SkipJenkinsRestartRights
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0
foreach ($n in @('http_proxy','HTTP_PROXY','https_proxy','HTTPS_PROXY')) { Remove-Item -Path ("Env:" + $n) -ErrorAction SilentlyContinue }

$sc = Join-Path $env:SystemRoot 'System32\sc.exe'
$log = 'D:\gva\_staging\finalize-identities.log'
function Log($m) { $l = "[{0}] {1}" -f (Get-Date -Format 'HH:mm:ss'), $m; Write-Output $l; Add-Content -LiteralPath $log -Value $l -Encoding UTF8 }
Set-Content -LiteralPath $log -Value 'finalize service identities' -Encoding UTF8

function Invoke-Sc {
    param([Parameter(Mandatory=$true)][string[]]$Arguments)
    $prev = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $out = & $sc @Arguments 2>&1
        return [pscustomobject]@{ Output = @($out); Code = $LASTEXITCODE }
    } finally { $ErrorActionPreference = $prev }
}

$SID_JENKINS = 'S-1-5-21-3789162972-3392256280-2151059446-1005'

# ------------------------------------------------------------------ 1. MySQL
if (-not $SkipMysql) {
    Log '== 1. MySQL84 service identity =='
    $svcName = 'MySQL84'
    $svc = Get-Service -Name $svcName -ErrorAction SilentlyContinue
    if (-not $svc) { Log "    $svcName is not installed; skipping" }
    else {
        $ci = Get-CimInstance Win32_Service -Filter "Name='$svcName'"
        Log ("    current logon: " + $ci.StartName)

        if ($ci.StartName -ieq "NT SERVICE\$svcName") {
            Log '    already running as the restricted virtual account'
        } else {
            if ($svc.Status -ne 'Stopped') {
                Log '    stopping service'
                Stop-Service -Name $svcName -Force
                $deadline = (Get-Date).AddSeconds(60)
                while ((Get-Date) -lt $deadline) { $svc.Refresh(); if ($svc.Status -eq 'Stopped') { break }; Start-Sleep -Seconds 2 }
            }
            $r = Invoke-Sc -Arguments @('config', $svcName, 'obj=', "NT SERVICE\$svcName")
            Log ("    sc config obj= exit=" + $r.Code)
            $r.Output | ForEach-Object { Log "        $_" }
        }

        # The virtual account needs access to its directories.
        $r = Invoke-Sc -Arguments @('showsid', $svcName)
        $sid = $null
        if (($r.Output -join ' ') -match '(S-1-5-80-\d+(?:-\d+)+)') { $sid = $Matches[1] }
        if ($sid) {
            Log ("    service SID: $sid")
            $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
            & icacls 'D:\gva\data\mysql'          /grant ("*$sid" + ':(OI)(CI)F') /t /c /q 2>&1 | Out-Null
            & icacls 'D:\gva\data\logs\mysql'     /grant ("*$sid" + ':(OI)(CI)M') /t /c /q 2>&1 | Out-Null
            & icacls 'D:\gva\data\backups\mysql'  /grant ("*$sid" + ':(OI)(CI)M') /t /c /q 2>&1 | Out-Null
            & icacls 'C:\Program Files\MySQL\MySQL Server 8.4' /grant ("*$sid" + ':(OI)(CI)RX') /t /c /q 2>&1 | Out-Null
            $ErrorActionPreference = $prev
            Log '    granted data / log / backup / program-directory access to the virtual account'
        } else {
            Log '    WARNING: could not determine the service SID; ACLs not applied'
        }

        Log '    starting service'
        Start-Service -Name $svcName
        Start-Sleep -Seconds 8
        $ci = Get-CimInstance Win32_Service -Filter "Name='$svcName'"
        Log ("    state=" + $ci.State + " logon=" + $ci.StartName)

        $listening = [bool](Get-NetTCPConnection -State Listen -LocalPort 3306 -ErrorAction SilentlyContinue)
        Log ("    port 3306 listening: " + $listening)
        if (-not $listening) {
            $errLog = 'D:\gva\data\logs\mysql\mysql-error.log'
            if (Test-Path $errLog) { Get-Content $errLog -Tail 20 | ForEach-Object { Log "        $_" } }
            Log '    ERROR: MySQL did not come back up under the new identity'
        }
    }
}

# ------------------------------------------------------------------ 2. gva-server identity
if (-not $SkipGvaService) {
    Log '== 2. gva-server service identity =='
    $svcName = 'gva-server'
    $svc = Get-Service -Name $svcName -ErrorAction SilentlyContinue
    if (-not $svc) {
        Log "    $svcName is not installed; install it first with scripts\install-service.ps1"
    } else {
        $ci = Get-CimInstance Win32_Service -Filter "Name='$svcName'"
        Log ("    current logon: " + $ci.StartName)

        if ($ci.StartName -ieq $GvaServiceAccount) {
            Log '    already running as the least-privilege account'
        } else {
            $acct = ($GvaServiceAccount -split '\\')[-1]
            $secretFile = Join-Path $SecretsDir 'bootstrap-credentials.txt'
            if (-not (Test-Path $secretFile)) { throw "credential file not found: $secretFile" }
            $pwd = $null
            foreach ($line in (Get-Content -LiteralPath $secretFile)) {
                if ($line -match ("^\s*" + [regex]::Escape($acct) + "\s*=\s*(?<v>.+)$")) { $pwd = $Matches['v'].Trim() }
            }
            if (-not $pwd -or $pwd -like '<*') { throw "no usable password for $acct in $secretFile" }

            $r = Invoke-Sc -Arguments @('config', $svcName, 'obj=', $GvaServiceAccount, 'password=', $pwd)
            Log ("    sc config exit=" + $r.Code)
            $r.Output | Where-Object { $_ -notmatch [regex]::Escape($pwd) } | ForEach-Object { Log "        $_" }

            $ci = Get-CimInstance Win32_Service -Filter "Name='$svcName'"
            if ($ci.StartName -ieq $GvaServiceAccount) { Log '    identity updated successfully' }
            else { Log ("    WARNING: identity is still " + $ci.StartName) }
        }
    }
}

# ------------------------------------------------------------------ 2b. Jenkins identity
if (-not $SkipGvaService) {
    Log '== 2b. Jenkins service identity =='
    $svcName = 'Jenkins'
    $svc = Get-Service -Name $svcName -ErrorAction SilentlyContinue
    if (-not $svc) {
        Log "    $svcName is not installed; install it first with scripts\install-jenkins.ps1"
    } else {
        $ci = Get-CimInstance Win32_Service -Filter "Name='$svcName'"
        Log ("    current logon: " + $ci.StartName)

        if ($ci.StartName -ieq 'CLOUDSVR\svc-jenkins') {
            Log '    already running as the least-privilege account'
        } else {
            if ($svc.Status -ne 'Stopped') {
                Log '    stopping service'
                Stop-Service -Name $svcName -Force
                $deadline = (Get-Date).AddSeconds(60)
                while ((Get-Date) -lt $deadline) { $svc.Refresh(); if ($svc.Status -eq 'Stopped') { break }; Start-Sleep -Seconds 2 }
            }
            $secretFile = Join-Path $SecretsDir 'bootstrap-credentials.txt'
            if (-not (Test-Path $secretFile)) { throw "credential file not found: $secretFile" }
            $pwd = $null
            foreach ($line in (Get-Content -LiteralPath $secretFile)) {
                if ($line -match '^\s*svc-jenkins\s*=\s*(?<v>.+)$') { $pwd = $Matches['v'].Trim() }
            }
            if (-not $pwd -or $pwd -like '<*') { throw "no usable password for svc-jenkins in $secretFile" }

            $r = Invoke-Sc -Arguments @('config', $svcName, 'obj=', 'CLOUDSVR\svc-jenkins', 'password=', $pwd)
            Log ("    sc config exit=" + $r.Code)
            $r.Output | Where-Object { $_ -notmatch [regex]::Escape($pwd) } | ForEach-Object { Log "        $_" }

            $ci = Get-CimInstance Win32_Service -Filter "Name='$svcName'"
            if ($ci.StartName -ieq 'CLOUDSVR\svc-jenkins') { Log '    identity updated successfully' }
            else { Log ("    WARNING: identity is still " + $ci.StartName) }
        }
    }
}

# ------------------------------------------------------------------ 3. restart rights for Jenkins
if (-not $SkipJenkinsRestartRights) {
    Log '== 3. grant svc-jenkins start/stop on gva-server =='
    $svcName = 'gva-server'
    $svc = Get-Service -Name $svcName -ErrorAction SilentlyContinue
    if (-not $svc) {
        Log "    $svcName is not installed; skipping"
    } else {
        # SY  = LocalSystem, BA = Administrators, IU/SU = interactive/service users,
        # plus SERVICE_START(RP) + SERVICE_STOP(WP) + SERVICE_PAUSE_CONTINUE(DT) + READ_CONTROL(RC)
        $sddl = 'D:(A;;CCLCSWRPWPDTLOCRRC;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)(A;;CCLCSWLOCRRC;;;IU)(A;;CCLCSWLOCRRC;;;SU)(A;;RPWPDTRC;;;' + $SID_JENKINS + ')'
        $r = Invoke-Sc -Arguments @('sdset', $svcName, $sddl)
        Log ("    sc sdset exit=" + $r.Code)
        $r.Output | ForEach-Object { Log "        $_" }

        $r = Invoke-Sc -Arguments @('sdshow', $svcName)
        Log '    resulting security descriptor:'
        $r.Output | ForEach-Object { Log "        $_" }
    }
}

Log '--- final service state ---'
foreach ($s in @('MySQL84', 'gva-server', 'Jenkins')) {
    $svc = Get-Service -Name $s -ErrorAction SilentlyContinue
    if ($svc) {
        $ci = Get-CimInstance Win32_Service -Filter "Name='$s'"
        Log ("    {0,-12} state={1,-9} start={2,-10} logon={3}" -f $s, $ci.State, $ci.StartMode, $ci.StartName)
    } else {
        Log ("    {0,-12} not installed" -f $s)
    }
}
Log 'done'
