#requires -Version 5.1
<#
    init-schema.ps1 - ONE-TIME schema bootstrap for the production database.

    Why this exists
    ---------------
    The production configuration deliberately sets
        system.enable-initdb: false
        system.disable-auto-migrate: true
    so a normal release never creates or alters tables. The database therefore has
    to be seeded exactly once, under explicit control.

    How it stays safe
    -----------------
    * The production config is NOT touched. A throwaway copy is written with
      disable-auto-migrate temporarily set to false, ACL-restricted, and deleted
      immediately afterwards.
    * A full database backup is taken before anything runs.
    * The backend is started with the throwaway config, given a bounded window to
      run its migration, then stopped.
    * The result is verified by listing the tables that actually exist.
    * An audit record is written that states exactly what was done.

    This is the "option B" bootstrap described in the deployment plan. It must only
    ever be run on an empty or deliberately re-seeded database.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory=$true)][string]$ServerExe,

    [string]$WorkingDirectory = '',
    [string]$ConfigPath = 'D:\gva\data\config\config.production.yaml',
    [int]$MigrationWindowSeconds = 45,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0

. (Join-Path $PSScriptRoot 'common.ps1')

if (-not (Test-Path -LiteralPath $ServerExe)) { throw "backend executable not found: $ServerExe" }
if (-not $WorkingDirectory) { $WorkingDirectory = Split-Path -Parent $ServerExe }
if (-not (Test-Path -LiteralPath $WorkingDirectory)) { throw "working directory not found: $WorkingDirectory" }

$tempConfig = Join-Path (Split-Path -Parent $ConfigPath) '.schema-bootstrap.tmp.yaml'
$record = [ordered]@{
    action          = 'schema-bootstrap'
    startedAt       = (Get-Date -Format 'o')
    serverExe       = $ServerExe
    configUsed      = $tempConfig
    backupFile      = $null
    tablesBefore    = @()
    tablesAfter     = @()
    result          = 'unknown'
}

$mysql = $script:MysqlClient
$rootCnf = 'D:\gva\.secrets\mysql-root-admin.cnf'
if (-not (Test-Path -LiteralPath $rootCnf)) { throw "root credential file not found: $rootCnf" }

function Invoke-MysqlRoot {
    param([string]$Sql)
    $prev = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $out = & $mysql ('--defaults-extra-file=' + $rootCnf) '--batch' '--skip-column-names' ('--execute=' + $Sql) 2>&1
        return [pscustomobject]@{ Output = @($out); Code = $LASTEXITCODE }
    } finally { $ErrorActionPreference = $prev }
}

function Get-TableList {
    # Returns a List[string] rather than an array: an empty PowerShell array collapses
    # to $null on return, which then breaks .Count under StrictMode.
    $r = Invoke-MysqlRoot -Sql 'SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA=''gva_framework_prod'' ORDER BY TABLE_NAME;'
    if ($r.Code -ne 0) { throw 'could not read the table list' }
    $list = New-Object System.Collections.Generic.List[string]
    foreach ($row in $r.Output) {
        if ($row -and $row -notmatch 'insecure') { [void]$list.Add([string]$row) }
    }
    # The leading comma is required: without it PowerShell enumerates the collection
    # on return, and an empty list produces no output at all (so the caller would
    # receive $null and .Count would throw under StrictMode).
    return ,$list
}

try {
    # ------------------------------------------------------------ safety check
    Write-Step "== pre-flight =="
    $record.tablesBefore = Get-TableList
    Write-Step ("existing tables: {0}" -f $record.tablesBefore.Count)

    if ($record.tablesBefore.Count -gt 0 -and -not $Force) {
        throw "database already contains $($record.tablesBefore.Count) table(s); refusing to bootstrap. Use -Force only for a deliberate re-seed."
    }

    # ------------------------------------------------------------ backup
    Write-Step "== database backup =="
    $backupOut = & (Join-Path $PSScriptRoot 'backup-mysql.ps1') -Reason manual -ConfigPath $ConfigPath 2>&1
    $backupOut | Where-Object { $_ -notmatch '^GVA_BACKUP_RESULT ' } | ForEach-Object { Write-Output $_ }
    $line = $backupOut | Where-Object { $_ -match '^GVA_BACKUP_RESULT ' } | Select-Object -Last 1
    if (-not $line) { throw 'backup did not report a result' }
    $backup = ($line -replace '^GVA_BACKUP_RESULT ', '') | ConvertFrom-Json
    if (-not $backup.ok) { throw 'backup failed; aborting schema bootstrap' }
    $record.backupFile = $backup.backupFile
    Write-Step "backup ok: $($backup.backupFile)"

    # ------------------------------------------------------------ throwaway config
    Write-Step "== build throwaway config (auto-migrate ON, this run only) =="
    $content = Get-Content -LiteralPath $ConfigPath -Raw -Encoding UTF8
    if ($content -notmatch '(?m)^\s*disable-auto-migrate:\s*true\s*$') {
        throw 'production config does not show disable-auto-migrate: true; refusing to continue'
    }
    $content = [regex]::Replace($content, '(?m)^(\s*)disable-auto-migrate:\s*true\s*$', '$1disable-auto-migrate: false')
    [System.IO.File]::WriteAllText($tempConfig, $content, (New-Object System.Text.UTF8Encoding($false)))

    # keep the throwaway file Administrators-only
    $SID_ADMINS = New-Object System.Security.Principal.SecurityIdentifier('S-1-5-32-544')
    $SID_SYSTEM = New-Object System.Security.Principal.SecurityIdentifier('S-1-5-18')
    $acl = New-Object System.Security.AccessControl.FileSecurity
    $acl.SetAccessRuleProtection($true, $false)
    $acl.AddAccessRule((New-Object System.Security.AccessControl.FileSystemAccessRule($SID_ADMINS, 'FullControl', 'Allow')))
    $acl.AddAccessRule((New-Object System.Security.AccessControl.FileSystemAccessRule($SID_SYSTEM, 'FullControl', 'Allow')))
    Set-Acl -LiteralPath $tempConfig -AclObject $acl
    Write-Step "throwaway config written: $tempConfig"

    # ------------------------------------------------------------ run the backend once
    Write-Step "== run the backend once to create the schema =="
    $logDir = $script:GvaLogsDir
    if (-not (Test-Path $logDir)) { New-Item -ItemType Directory -Path $logDir -Force | Out-Null }
    $stdout = Join-Path $logDir 'schema-bootstrap.out.log'
    $stderr = Join-Path $logDir 'schema-bootstrap.err.log'

    $proc = Start-Process -FilePath $ServerExe `
        -ArgumentList @('-c', $tempConfig) `
        -WorkingDirectory $WorkingDirectory `
        -RedirectStandardOutput $stdout -RedirectStandardError $stderr `
        -PassThru -WindowStyle Hidden
    Write-Step "backend started, pid=$($proc.Id); migration window ${MigrationWindowSeconds}s"

    $deadline = (Get-Date).AddSeconds($MigrationWindowSeconds)
    $tables = New-Object System.Collections.Generic.List[string]
    while ((Get-Date) -lt $deadline) {
        Start-Sleep -Seconds 5
        $tables = Get-TableList
        if ($tables.Count -gt 0 -and $proc.HasExited) { break }
    }
    $record.tablesAfter = Get-TableList
    Write-Step ("tables now: {0}" -f $record.tablesAfter.Count)

    if (-not $proc.HasExited) {
        Write-Step 'stopping the temporary backend process'
        try { $proc.Kill(); $proc.WaitForExit(15000) | Out-Null } catch { Write-Warn2 "could not stop pid $($proc.Id): $($_.Exception.Message)" }
    }
    $exitLabel = 'still running'
    if ($proc.HasExited) { $exitLabel = [string]$proc.ExitCode }
    Write-Step ("backend exit code: " + $exitLabel)

    # ------------------------------------------------------------ verify
    Write-Step "== verify =="
    if ($record.tablesAfter.Count -lt 10) {
        Write-Output '--- backend stdout tail ---'
        if (Test-Path $stdout) { Get-Content -LiteralPath $stdout -Tail 20 | ForEach-Object { Write-Output "    $_" } }
        Write-Output '--- backend stderr tail ---'
        if (Test-Path $stderr) { Get-Content -LiteralPath $stderr -Tail 20 | ForEach-Object { Write-Output "    $_" } }
        throw "schema bootstrap created only $($record.tablesAfter.Count) table(s); investigate before continuing"
    }
    $record.tablesAfter | ForEach-Object { Write-Output "    table: $_" }

    # ------------------------------------------------------------ confirm production config untouched
    $prod = Get-Content -LiteralPath $ConfigPath -Raw -Encoding UTF8
    if ($prod -notmatch '(?m)^\s*disable-auto-migrate:\s*true\s*$') {
        throw 'PRODUCTION CONFIG WAS MODIFIED: disable-auto-migrate is no longer true'
    }
    Write-Step 'production config still has disable-auto-migrate: true'

    $record.result = 'success'
}
catch {
    $record.result = 'failed'
    $record.error = $_.Exception.Message
    Write-Output ("[{0}] SCHEMA BOOTSTRAP FAILED: {1}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $_.Exception.Message)
}
finally {
    if (Test-Path -LiteralPath $tempConfig) {
        [System.IO.File]::Delete($tempConfig)
        Write-Step 'throwaway config deleted'
    }
    $record.finishedAt = (Get-Date -Format 'o')
    try { Write-DeployRecord -Record $record | Out-Null } catch { Write-Warn2 "could not write audit record: $($_.Exception.Message)" }
}

Write-Output ('GVA_SCHEMA_BOOTSTRAP_RESULT ' + ($record | ConvertTo-Json -Compress -Depth 5))
if ($record.result -ne 'success') { exit 1 }
exit 0
