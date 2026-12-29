#requires -Version 5.1
<#
    prepare.ps1 - create the directories, secrets and configuration of the TEST
    environment. Run it once, as administrator, from the unpacked package.

    It refuses to overwrite an existing configuration: a new integration key
    would make every saved connection unreadable. ASCII only (PowerShell 5.1).
#>
[CmdletBinding()]
param(
    [string]$Root = 'D:\gva-test',
    [string]$MysqlPort = '3306'
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0

function New-HexSecret([int]$Bytes) {
    $buffer = New-Object byte[] $Bytes
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($buffer) } finally { $random.Dispose() }
    return -join ($buffer | ForEach-Object { $_.ToString('x2') })
}
function Write-Utf8([string]$Path, [string]$Text) {
    [IO.File]::WriteAllText($Path, $Text, (New-Object Text.UTF8Encoding($false)))
}
function Edit-Text([string]$Text, [string]$Old, [string]$New) {
    if (-not $Text.Contains($Old)) { throw "configuration template no longer contains: $Old" }
    return $Text.Replace($Old, $New)
}

$configDir  = Join-Path $Root 'config'
$serviceDir = Join-Path $Root 'service'
$configFile = Join-Path $configDir 'config.test.yaml'
if (Test-Path -LiteralPath $configFile) { throw "already prepared: $configFile exists. Nothing was changed." }

foreach ($dir in 'app', 'config', 'service', 'backup', 'data/uploads/excel', 'data/private-uploads', 'data/logs/app', 'data/logs/service') {
    New-Item -ItemType Directory -Path (Join-Path $Root $dir) -Force | Out-Null
}

# Restrict access before any secret is written. *S-1-5-32-544 Administrators,
# *S-1-5-18 SYSTEM, *S-1-5-19 LocalService (runs the backend),
# *S-1-5-32-568 IIS_IUSRS and *S-1-5-17 IUSR (serve the static files).
if ($env:OS -eq 'Windows_NT') {
    $rules = @(
        @($configDir,  @('/inheritance:r', '/grant:r', '*S-1-5-32-544:(OI)(CI)F', '*S-1-5-18:(OI)(CI)F', '*S-1-5-19:(OI)(CI)RX')),
        @($serviceDir, @('/inheritance:r', '/grant:r', '*S-1-5-32-544:(OI)(CI)F', '*S-1-5-18:(OI)(CI)F', '*S-1-5-19:(OI)(CI)RX')),
        @((Join-Path $Root 'backup'), @('/inheritance:r', '/grant:r', '*S-1-5-32-544:(OI)(CI)F', '*S-1-5-18:(OI)(CI)F')),
        @((Join-Path $Root 'data'), @('/grant', '*S-1-5-19:(OI)(CI)M')),
        @((Join-Path $Root 'app'), @('/grant', '*S-1-5-19:(OI)(CI)RX', '*S-1-5-32-568:(OI)(CI)RX', '*S-1-5-17:(OI)(CI)RX'))
    )
    foreach ($rule in $rules) {
        $options = $rule[1]
        & icacls $rule[0] @options | Out-Null
        if ($LASTEXITCODE -ne 0) { throw "could not set permissions on $($rule[0])" }
    }
}

$slashRoot  = $Root.Replace('\', '/').TrimEnd('/')
$dbPassword = 'Gt1-' + (New-HexSecret 16)
$text = [IO.File]::ReadAllText((Join-Path $PSScriptRoot 'config.production.yaml.template'))
$text = Edit-Text $text 'store-path: uploads' "store-path: $slashRoot/data/uploads"
$text = Edit-Text $text 'D:/gva/' "$slashRoot/"
$text = Edit-Text $text 'addr: 8888' 'addr: 8890'
$text = Edit-Text $text 'port: "3306"' ('port: "' + $MysqlPort + '"')
$text = Edit-Text $text 'db-name: gva_framework_prod' 'db-name: gva_framework_test'
$text = Edit-Text $text 'username: gva_app' 'username: gva_test'
$text = Edit-Text $text '__MYSQL_APP_PASSWORD__' $dbPassword
$text = Edit-Text $text '__JWT_SIGNING_KEY__' (New-HexSecret 32)

$sql = @"
CREATE DATABASE gva_framework_test CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;
CREATE USER 'gva_test'@'localhost' IDENTIFIED BY '$dbPassword';
GRANT ALL PRIVILEGES ON gva_framework_test.* TO 'gva_test'@'localhost';
"@
$service = @"
<service>
  <id>gva-test-server</id>
  <name>gva-test-server</name>
  <description>GVA Framework TEST API server</description>
  <executable>$Root\app\current\server\gva-server.exe</executable>
  <arguments>-c "$configFile"</arguments>
  <workingdirectory>$Root\app\current\server</workingdirectory>
  <logpath>$Root\data\logs\service</logpath>
  <log mode="roll-by-size" />
  <startmode>Automatic</startmode>
  <stoptimeout>20 sec</stoptimeout>
  <onfailure action="restart" delay="10 sec" />
  <env name="GIN_MODE" value="release" />
  <env name="INTEGRATION_SECRET_KEY" value="$(New-HexSecret 16)" />
</service>
"@

Write-Utf8 (Join-Path $configDir 'create-database.sql') $sql
Write-Utf8 (Join-Path $serviceDir 'gva-test-server.xml') $service
Write-Utf8 $configFile $text
Write-Output "prepared: $Root"
