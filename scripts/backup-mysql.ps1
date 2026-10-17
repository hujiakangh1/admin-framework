#requires -Version 5.1
<#
    backup-mysql.ps1 - full logical backup of the production database.

    Credential handling
    -------------------
    The dump runs under a dedicated least-privilege account (gva_backup) whose
    credentials live in an ACL-restricted MySQL option file. That file is passed
    straight to mysqldump via --defaults-extra-file, so no password is ever
    placed on a command line, echoed to the console, or written to a log.

    Verification
    ------------
    exit code 0  +  dump file exists  +  non-zero size  +  gzip stream reopens
    and yields bytes. Only then is the plain .sql removed.

    Emits one JSON line prefixed with GVA_BACKUP_RESULT.
#>
[CmdletBinding()]
param(
    [ValidateSet('daily','predeploy','manual')]
    [string]$Reason = 'manual',

    [string]$ConfigPath = 'D:\gva\data\config\config.production.yaml',

    [string]$CredentialsFile = 'D:\gva\.secrets\mysql-backup.cnf',

    [int]$RetentionDays = 30,

    [int]$KeepMinimum = 5,

    [switch]$SkipRetention
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0

. (Join-Path $PSScriptRoot 'common.ps1')

if (-not (Test-Path -LiteralPath $CredentialsFile)) { throw "backup credentials file not found: $CredentialsFile" }
if (-not (Test-Path -LiteralPath $script:MysqldumpExe)) { throw "mysqldump not found: $($script:MysqldumpExe)" }

# Database name is not a secret; read it from the production config.
$database = $null
if (Test-Path -LiteralPath $ConfigPath) {
    $raw = Get-Content -LiteralPath $ConfigPath -Raw -Encoding UTF8
    $m = [regex]::Match($raw, '(?ms)^mysql:\s*\r?\n(?<body>(?:[ \t]+.*\r?\n?)*)')
    if ($m.Success) {
        $r = [regex]::Match($m.Groups['body'].Value, '(?m)^[ \t]+db-name:\s*(?<v>.*)$')
        if ($r.Success) { $database = $r.Groups['v'].Value.Trim().Trim('"').Trim("'") }
    }
}
if ([string]::IsNullOrWhiteSpace($database)) { throw 'could not determine db-name from production config' }

if (-not (Test-Path -LiteralPath $script:GvaBackupMysql)) {
    New-Item -ItemType Directory -Path $script:GvaBackupMysql -Force | Out-Null
}

$stamp   = Get-Date -Format 'yyyyMMdd-HHmmss-fffffff'
$baseName = '{0}_{1}_{2}' -f $database, $stamp, $Reason
$gzPath  = Join-Path $script:GvaBackupMysql ($baseName + '.sql.gz')
$sqlPath = Join-Path $env:TEMP ($baseName + '.sql')
$errPath = Join-Path $env:TEMP ($baseName + '.err')

try {
    Write-Step "mysqldump starting (reason=$Reason, db=$database)"
    $dumpArgs = @(
        ('--defaults-extra-file=' + $CredentialsFile),
        '--single-transaction',
        '--routines',
        '--triggers',
        '--events',
        '--set-gtid-purged=OFF',
        '--hex-blob',
        '--default-character-set=utf8mb4',
        ('--result-file=' + $sqlPath),
        $database
    )
    $proc = $null
    $prevEap = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'   # native stderr must not abort the script
    $dumpOut = & $script:MysqldumpExe @dumpArgs 2>&1
    $dumpCode = $LASTEXITCODE
    $ErrorActionPreference = $prevEap

    if ($dumpCode -ne 0) {
        $detail = ($dumpOut | Out-String) -replace '\s+', ' '
        throw "mysqldump failed with exit code $dumpCode : $detail"
    }
    if (-not (Test-Path -LiteralPath $sqlPath)) { throw 'mysqldump reported success but produced no file' }
    $sqlLen = (Get-Item -LiteralPath $sqlPath).Length
    if ($sqlLen -le 0) { throw 'mysqldump produced an empty file' }
    Write-Step ("dump complete: {0:N0} bytes" -f $sqlLen)

    # compress
    $in = [System.IO.File]::OpenRead($sqlPath)
    try {
        $out = [System.IO.File]::Create($gzPath)
        try {
            $gz = New-Object System.IO.Compression.GZipStream($out, [System.IO.Compression.CompressionMode]::Compress)
            try { $in.CopyTo($gz) } finally { $gz.Dispose() }
        } finally { $out.Dispose() }
    } finally { $in.Dispose() }

    $gzLen = (Get-Item -LiteralPath $gzPath).Length
    if ($gzLen -le 0) { throw 'gzip output is empty' }

    # verify the archive reopens and yields bytes
    $zin = [System.IO.File]::OpenRead($gzPath)
    try {
        $zgz = New-Object System.IO.Compression.GZipStream($zin, [System.IO.Compression.CompressionMode]::Decompress)
        try {
            $buf = New-Object byte[] 4096
            $read = $zgz.Read($buf, 0, $buf.Length)
            if ($read -le 0) { throw 'gzip archive is not readable' }
        } finally { $zgz.Dispose() }
    } finally { $zin.Dispose() }

    $hash = (Get-FileHash -LiteralPath $gzPath -Algorithm SHA256).Hash
    Write-Step ("backup verified: {0} ({1:N0} bytes, sha256 {2}...)" -f (Split-Path -Leaf $gzPath), $gzLen, $hash.Substring(0, 16))

    $result = [ordered]@{
        ok          = $true
        reason      = $Reason
        database    = $database
        backupFile  = $gzPath
        sizeBytes   = $gzLen
        sha256      = $hash
        sourceBytes = $sqlLen
        createdAt   = (Get-Date -Format 'o')
    }
}
finally {
    if (Test-Path -LiteralPath $sqlPath) { [System.IO.File]::Delete($sqlPath) }
    if (Test-Path -LiteralPath $errPath) { [System.IO.File]::Delete($errPath) }
}

# ---------------------------------------------------------------- retention
if (-not $SkipRetention) {
    $all = @(Get-ChildItem -LiteralPath $script:GvaBackupMysql -Filter '*.sql.gz' | Sort-Object LastWriteTime -Descending)
    $cutoff = (Get-Date).AddDays(-$RetentionDays)
    $idx = 0
    foreach ($f in $all) {
        $idx++
        if ($idx -le $KeepMinimum) { continue }
        if ($f.LastWriteTime -lt $cutoff) {
            Write-Step "retention: removing $($f.Name)"
            [System.IO.File]::Delete($f.FullName)
        }
    }
    $remaining = @(Get-ChildItem -LiteralPath $script:GvaBackupMysql -Filter '*.sql.gz').Count
    Write-Step "retention: $remaining backup file(s) kept"
}

Write-Output ('GVA_BACKUP_RESULT ' + ($result | ConvertTo-Json -Compress))
