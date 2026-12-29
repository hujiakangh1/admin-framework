#requires -Version 5.1
<#
    init-db.ps1 - create the tables, menus and administrator of the EMPTY test
    database. Run it once, as administrator, after create-database.sql.

    The backend is started with a throwaway configuration that has no database
    name, which is what makes it offer the initialization. ASCII only.
#>
[CmdletBinding()]
param(
    [string]$Root = 'D:\gva-test',
    [string]$ServerExe = ''
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0
$ProgressPreference = 'SilentlyContinue'

if (-not $ServerExe) { $ServerExe = Join-Path $Root 'app\current\server\gva-server.exe' }
$base = 'http://127.0.0.1:8890'
$text = [IO.File]::ReadAllText((Join-Path $Root 'config/config.test.yaml'))
function Get-MysqlValue([string]$Key) {
    $found = [regex]::Match($text, "(?ms)^mysql:.*?^  ${Key}:\s*`"?([^`"\r\n]+)")
    if (-not $found.Success) { throw "mysql.$Key not found in the configuration" }
    return $found.Groups[1].Value.Trim()
}
if ((Get-MysqlValue 'db-name') -ne 'gva_framework_test') { throw 'this is not the test database; nothing was changed' }

$busy = New-Object Net.Sockets.TcpClient
try { $busy.Connect('127.0.0.1', 8890) } catch { }
if ($busy.Connected) { $busy.Close(); throw 'port 8890 is in use: stop gva-test-server first' }

$secure = Read-Host -AsSecureString 'New password for the admin account (12 characters or more)'
$adminPassword = (New-Object Net.NetworkCredential('', $secure)).Password
if ($adminPassword.Length -lt 12) { throw 'the password is too short' }

$initConfig = Join-Path $Root 'config/init.tmp.yaml'
$log = Join-Path $Root 'data/logs/init-db.log'
$process = $null
try {
    $init = $text.Replace('db-name: gva_framework_test', 'db-name: ""').Replace('enable-initdb: false', 'enable-initdb: true')
    [IO.File]::WriteAllText($initConfig, $init, (New-Object Text.UTF8Encoding($false)))
    $process = Start-Process -FilePath $ServerExe -ArgumentList @('-c', ('"' + $initConfig + '"')) -PassThru `
        -WorkingDirectory (Split-Path -Parent $ServerExe) -RedirectStandardOutput $log -RedirectStandardError "$log.err"

    $ready = $false
    for ($i = 0; $i -lt 30 -and -not $ready; $i++) {
        Start-Sleep -Seconds 1
        try { $ready = (Invoke-RestMethod -Method Post -Uri "$base/init/checkdb").data.needInit } catch { }
        if ($process.HasExited) { break }
    }
    if (-not $ready) { throw "the backend did not offer the initialization, see $log" }

    $body = @{
        adminPassword = $adminPassword; dbType = 'mysql'; host = (Get-MysqlValue 'path'); port = (Get-MysqlValue 'port')
        userName = (Get-MysqlValue 'username'); password = (Get-MysqlValue 'password'); dbName = 'gva_framework_test'
    } | ConvertTo-Json
    $result = Invoke-RestMethod -Method Post -Uri "$base/init/initdb" -ContentType 'application/json; charset=utf-8' `
        -Body ([Text.Encoding]::UTF8.GetBytes($body)) -TimeoutSec 300
    if ($result.code -ne 0) { throw "initialization failed, see $log" }
    Write-Output 'database initialized'
} finally {
    if ($process -and -not $process.HasExited) { $process.Kill(); $process.WaitForExit() }
    if (Test-Path -LiteralPath $initConfig) { Remove-Item -LiteralPath $initConfig -Force }
}
