#requires -Version 5.1
<#
    health-check.ps1 - layered post-deployment verification.

    Layers (all must pass):
      1  Windows service 'gva-server' is Running
      2  127.0.0.1:8888 is listening
      3  backend /health returns 200 and body "ok"
      4  the running gva-server.exe process belongs to the active release
      5  IIS serves the SPA index page            (skippable)
      5b the served index page is the ACTIVE release's index.html (skippable);
         a junction repoint does not invalidate w3wp's per-URI file cache, so a
         stale previous-release page can otherwise pass as HTTP 200
      6  IIS proxies /api/health through to Go    (skippable)
      7  MySQL port 3306 is reachable and the application account can query
      8  build-info.json matches the expected release version

    An HTTP 404 is always a FAILURE. Nothing is inferred from "the port answers".

    Emits one JSON line prefixed with GVA_HEALTH_RESULT and exits 1 when unhealthy.
#>
[CmdletBinding()]
param(
    [string]$ConfigPath = 'D:\gva\data\config\config.production.yaml',

    # Public site root; the check resolves against LoopbackAddress with this Host header.
    [string]$PublicHostName = 'go.antcycle.co',
    [string]$LoopbackAddress = '127.0.0.1',
    [int]$PublicPort = 443,
    [switch]$UseHttpForPublic,

    [string]$BackendBaseUrl = 'http://127.0.0.1:8888',
    [int]$BackendPort = 8888,

    [string]$ExpectedVersion,

    [switch]$SkipIisChecks,
    [switch]$SkipDatabaseCheck,
    [switch]$AllowUntrustedCertificate,

    [int]$StartupGraceSeconds = 5
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0

. (Join-Path $PSScriptRoot 'common.ps1')

$results = New-Object System.Collections.Generic.List[object]

function Add-Result {
    param([string]$Check, [bool]$Pass, [string]$Detail)
    $results.Add([pscustomobject]@{ check = $Check; pass = $Pass; detail = $Detail })
    $tag = if ($Pass) { 'PASS' } else { 'FAIL' }
    Write-Output ("  [$tag] {0} :: {1}" -f $Check, $Detail)
}

function Invoke-HttpProbe {
    <#
        HTTP probe that can talk to a loopback address while presenting a real
        Host header, and can optionally ignore a certificate chain error.
        Returns @{ StatusCode; Body; Error }
    #>
    param(
        [Parameter(Mandatory=$true)][string]$Url,
        [string]$HostHeader,
        [int]$TimeoutSeconds = 20,
        [switch]$IgnoreCertificate
    )
    $oldCallback = [Net.ServicePointManager]::ServerCertificateValidationCallback
    if ($IgnoreCertificate) {
        [Net.ServicePointManager]::ServerCertificateValidationCallback = { $true }
    }
    try {
        $req = [System.Net.HttpWebRequest]::Create($Url)
        $req.Method = 'GET'
        $req.Timeout = $TimeoutSeconds * 1000
        $req.ReadWriteTimeout = $TimeoutSeconds * 1000
        $req.AllowAutoRedirect = $true
        $req.UserAgent = 'GVA-health-check/1.0'
        if ($HostHeader) { $req.Host = $HostHeader }
        try {
            $resp = $req.GetResponse()
        } catch [System.Net.WebException] {
            if ($_.Exception.Response) {
                $resp = $_.Exception.Response
            } else {
                return @{ StatusCode = 0; Body = ''; Error = $_.Exception.Message }
            }
        }
        try {
            $code = [int]$resp.StatusCode
            $reader = New-Object System.IO.StreamReader($resp.GetResponseStream())
            try { $body = $reader.ReadToEnd() } finally { $reader.Dispose() }
            return @{ StatusCode = $code; Body = $body; Error = $null }
        } finally {
            $resp.Close()
        }
    } catch {
        return @{ StatusCode = 0; Body = ''; Error = $_.Exception.Message }
    } finally {
        [Net.ServicePointManager]::ServerCertificateValidationCallback = $oldCallback
    }
}

function Get-MysqlSettingsForCheck {
    param([Parameter(Mandatory=$true)][string]$Path)
    if (-not (Test-Path -LiteralPath $Path)) { return $null }
    $raw = Get-Content -LiteralPath $Path -Raw -Encoding UTF8
    $m = [regex]::Match($raw, '(?ms)^mysql:\s*\r?\n(?<body>(?:[ \t]+.*\r?\n?)*)')
    if (-not $m.Success) { return $null }
    $body = $m.Groups['body'].Value
    function Get-Key([string]$t, [string]$k) {
        $r = [regex]::Match($t, ('(?m)^[ \t]+{0}:\s*(?<v>.*)$' -f [regex]::Escape($k)))
        if (-not $r.Success) { return $null }
        return $r.Groups['v'].Value.Trim().Trim('"').Trim("'")
    }
    return [pscustomobject]@{
        Host     = Get-Key $body 'path'
        Port     = Get-Key $body 'port'
        Database = Get-Key $body 'db-name'
        Username = Get-Key $body 'username'
        Password = Get-Key $body 'password'
    }
}

Write-Step "health check starting"
Start-Sleep -Seconds $StartupGraceSeconds

# ---- 1. service state -----------------------------------------------------
$svc = Get-GvaService
if ($svc) {
    Add-Result 'service.gva-server' ($svc.Status.ToString() -eq 'Running') ("status=" + $svc.Status)
} else {
    Add-Result 'service.gva-server' $false 'service not installed'
}

# ---- 2. backend port ------------------------------------------------------
$portOpen = Test-TcpPort -ComputerName '127.0.0.1' -Port $BackendPort
Add-Result 'backend.port' $portOpen ("127.0.0.1:$BackendPort listening=" + $portOpen)

# ---- 3. backend health endpoint ------------------------------------------
$be = Invoke-HttpProbe -Url ($BackendBaseUrl.TrimEnd('/') + '/health') -TimeoutSeconds 20
$beOk = ($be.StatusCode -eq 200 -and $be.Body -match 'ok')
$beDetail = 'GET /health -> HTTP ' + $be.StatusCode
if ($be.Error) { $beDetail += ' error=' + $be.Error } else { $beDetail += ' body=' + ($be.Body -replace '\s+', ' ') }
Add-Result 'backend.health' $beOk $beDetail

# ---- 4. running process belongs to the active release --------------------
$activeTarget = Get-CurrentReleaseTarget
$procPath = $null
try {
    $procs = Get-CimInstance Win32_Process -Filter "Name='gva-server.exe'" -ErrorAction SilentlyContinue
    if ($procs) { $procPath = @($procs)[0].ExecutablePath }
} catch { }
if ($activeTarget -and $procPath) {
    $norm = $procPath.ToLowerInvariant()
    $ok = $norm.StartsWith('d:\gva\app\current\') -or $norm.StartsWith(($activeTarget.ToLowerInvariant() + '\'))
    Add-Result 'backend.process' $ok ("exe=" + $procPath + " current=" + $activeTarget)
} elseif (-not $procPath -and $activeTarget) {
    # A non-admin cannot read another service account's ExecutablePath via WMI.
    # Verify the service -> WinSW child -> listening PID chain instead of skipping.
    try {
        $wrapper = Get-CimInstance Win32_Service -Filter "Name='gva-server'" -ErrorAction Stop
        [xml]$serviceXml = Get-Content 'D:\gva\service\gva-server-service.xml' -Raw -ErrorAction Stop
        $expectedExe = 'D:\gva\app\current\server\gva-server.exe'
        $children = @(Get-CimInstance Win32_Process -Filter "Name='gva-server.exe'" -ErrorAction Stop | Where-Object { $_.ParentProcessId -eq $wrapper.ProcessId })
        $listeners = @(Get-NetTCPConnection -LocalPort $BackendPort -State Listen -ErrorAction Stop)
        $linked = @($children | Where-Object { $listeners.OwningProcess -contains $_.ProcessId })
        $ok = ([string]$serviceXml.service.executable -ieq $expectedExe) -and ($wrapper.PathName -match 'gva-server-service\.exe') -and $linked.Count -eq 1
        Add-Result 'backend.process' $ok ("verified service wrapper/child/listener chain; child count=" + $linked.Count + " current=" + $activeTarget)
    } catch {
        Add-Result 'backend.process' $false ("could not verify service process chain: " + $_.Exception.Message)
    }
} elseif (-not $procPath) {
    Add-Result 'backend.process' $false 'no gva-server.exe process found'
} else {
    Add-Result 'backend.process' $false 'no active release junction to compare against'
}

# ---- 5/6. IIS static + reverse proxy ------------------------------------
if (-not $SkipIisChecks) {
    $scheme = if ($UseHttpForPublic) { 'http' } else { 'https' }
    $port = if ($UseHttpForPublic) { 80 } else { $PublicPort }
    $base = '{0}://{1}:{2}' -f $scheme, $LoopbackAddress, $port

    $idx = Invoke-HttpProbe -Url ($base + '/') -HostHeader $PublicHostName -IgnoreCertificate:(-not $UseHttpForPublic) -TimeoutSeconds 30
    $idxOk = ($idx.StatusCode -eq 200 -and $idx.Body -match '<div\s+id="app"|<script')
    $idxDetail = 'GET / (Host: ' + $PublicHostName + ') -> HTTP ' + $idx.StatusCode
    if ($idx.Error) { $idxDetail += ' error=' + $idx.Error }
    Add-Result 'iis.static' $idxOk $idxDetail

    # ---- 5b. static freshness: served / must be the active release's page ----
    # A junction repoint does not invalidate the w3wp worker process cache, so a
    # 200 response can still be the PREVIOUS release's index.html. Compare the
    # served body against the release on disk; retry across the pool-recycle
    # window (a few seconds) before declaring the content stale.
    $freshOk = $false
    $freshDetail = ''
    if ($activeTarget) {
        $releaseIndex = Join-Path $activeTarget 'web\index.html'
        if (Test-Path -LiteralPath $releaseIndex) {
            $diskBody = (Get-Content -LiteralPath $releaseIndex -Raw -Encoding UTF8).Trim()
            for ($attempt = 1; $attempt -le 5; $attempt++) {
                if ($attempt -gt 1) { Start-Sleep -Seconds 5 }
                $probe = Invoke-HttpProbe -Url ($base + '/') -HostHeader $PublicHostName -IgnoreCertificate:(-not $UseHttpForPublic) -TimeoutSeconds 30
                if ($probe.StatusCode -ne 200) {
                    $freshDetail = 'GET / -> HTTP ' + $probe.StatusCode
                    if ($probe.Error) { $freshDetail += ' error=' + $probe.Error }
                    continue
                }
                if ($probe.Body.Trim() -eq $diskBody) {
                    $freshOk = $true
                    $freshDetail = "served page matches release index.html ($($diskBody.Length) bytes)"
                    break
                }
                $freshDetail = "served page ($($probe.Body.Length) bytes) != release index.html ($($diskBody.Length) bytes)"
            }
        } else {
            $freshDetail = "release index.html not found: $releaseIndex"
        }
    } else {
        $freshDetail = 'no active release junction to compare against'
    }
    Add-Result 'iis.static-fresh' $freshOk $freshDetail

    $api = Invoke-HttpProbe -Url ($base + '/api/health') -HostHeader $PublicHostName -IgnoreCertificate:(-not $UseHttpForPublic) -TimeoutSeconds 30
    $apiOk = ($api.StatusCode -eq 200 -and $api.Body -match 'ok')
    $apiDetail = 'GET /api/health (Host: ' + $PublicHostName + ') -> HTTP ' + $api.StatusCode
    if ($api.Error) { $apiDetail += ' error=' + $api.Error } else { $apiDetail += ' body=' + ($api.Body -replace '\s+', ' ') }
    Add-Result 'iis.api-proxy' $apiOk $apiDetail
} else {
    Write-Step 'IIS checks skipped (-SkipIisChecks)'
}

# ---- 7. database ---------------------------------------------------------
if (-not $SkipDatabaseCheck) {
    $db = Get-MysqlSettingsForCheck -Path $ConfigPath
    if (-not $db) {
        Add-Result 'mysql.config' $false "production config not readable or mysql block missing: $ConfigPath"
    } else {
        $dbPort = 3306
        if ($db.Port) { $dbPort = [int]$db.Port }
        $tcp = Test-TcpPort -ComputerName $db.Host -Port $dbPort
        Add-Result 'mysql.port' $tcp ("$($db.Host):$dbPort listening=" + $tcp)

        $optPath = $null
        try {
            $optPath = New-TempFileSecure -Suffix 'health.cnf'
            $opt = @('[client]', ('host=' + $db.Host), ('port=' + $dbPort), ('user=' + $db.Username), ('password=' + $db.Password)) -join "`r`n"
            [System.IO.File]::WriteAllText($optPath, $opt, (New-Object System.Text.ASCIIEncoding))
            $client = $script:MysqlClient
            if (-not (Test-Path -LiteralPath $client)) {
                Add-Result 'mysql.query' $false "mysql client not found: $client"
            } else {
                $out = & $client ('--defaults-extra-file=' + $optPath) '--batch' '--skip-column-names' '-e' 'SELECT 1;' 2>&1
                $code = $LASTEXITCODE
                $ok = ($code -eq 0 -and ($out -join ' ').Trim() -eq '1')
                Add-Result 'mysql.query' $ok ("SELECT 1 as app account -> exit=$code")
            }
        } catch {
            Add-Result 'mysql.query' $false $_.Exception.Message
        } finally {
            if ($optPath) { Remove-TempFileSecure -Path $optPath }
        }
    }
} else {
    Write-Step 'database checks skipped (-SkipDatabaseCheck)'
}

# ---- 8. build-info ------------------------------------------------------
if ($ExpectedVersion) {
    if ($activeTarget) {
        $info = Get-BuildInfo -ReleaseDir $activeTarget
        if ($info) {
            $ok = ($info.version -eq $ExpectedVersion)
            Add-Result 'release.version' $ok ("expected=$ExpectedVersion actual=" + $info.version)
        } else {
            Add-Result 'release.version' $false "build-info.json missing in $activeTarget"
        }
    } else {
        Add-Result 'release.version' $false 'no active release to inspect'
    }
} else {
    Write-Step 'version comparison skipped (no -ExpectedVersion supplied)'
}

# ---- summary -----------------------------------------------------------
$failed = @($results | Where-Object { -not $_.pass })
$ok = ($failed.Count -eq 0)
Write-Step ("health check summary: {0}/{1} passed" -f ($results.Count - $failed.Count), $results.Count)
if (-not $ok) {
    foreach ($f in $failed) { Write-Output ("  FAILED: {0} :: {1}" -f $f.check, $f.detail) }
}

$summary = [ordered]@{
    ok            = $ok
    checkedAt     = (Get-Date -Format 'o')
    expectedVersion = $ExpectedVersion
    currentRelease  = $activeTarget
    checks        = $results
}
Write-Output ('GVA_HEALTH_RESULT ' + ($summary | ConvertTo-Json -Compress -Depth 5))

if (-not $ok) { exit 1 }
exit 0
