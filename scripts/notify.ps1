#requires -Version 5.1
<#
    notify.ps1 - send the build/deploy outcome by email.

    Credentials are taken from environment variables that Jenkins injects via
    withCredentials, so no password ever reaches a command line, a log, or an
    archive. If the SMTP settings are not present the script reports that the
    notification was skipped instead of failing the build.

    Expected environment variables (set by the pipeline):
        GVA_SMTP_HOST       smtp server host name
        GVA_SMTP_PORT       smtp port
        GVA_SMTP_USER       smtp user name
        GVA_SMTP_PASSWORD   smtp password        (secret)
        GVA_SMTP_FROM       envelope/from address
        GVA_SMTP_SSL        'true' | 'false'     (STARTTLS/SSL)
        GVA_NOTIFY_TO       comma separated recipients
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory=$true)][ValidateSet('success','failure','rollback','info')][string]$Status,

    [string]$Subject  = '',
    [string]$ReleaseVersion = '',
    [string]$GitCommit = '',
    [string]$BuildNumber = '',
    [string]$BuildUrl = '',
    [string]$ExtraDetail = ''
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0

. (Join-Path $PSScriptRoot 'common.ps1')

function Get-EnvOrEmpty([string]$name) {
    $v = [Environment]::GetEnvironmentVariable($name)
    if ($null -eq $v) { return '' }
    return $v.Trim()
}

$smtpHost = Get-EnvOrEmpty 'GVA_SMTP_HOST'
$smtpPort = Get-EnvOrEmpty 'GVA_SMTP_PORT'
$smtpUser = Get-EnvOrEmpty 'GVA_SMTP_USER'
$smtpPass = Get-EnvOrEmpty 'GVA_SMTP_PASSWORD'
$smtpFrom = Get-EnvOrEmpty 'GVA_SMTP_FROM'
$smtpSsl  = Get-EnvOrEmpty 'GVA_SMTP_SSL'
$notifyTo = Get-EnvOrEmpty 'GVA_NOTIFY_TO'

if (-not $notifyTo) { $notifyTo = 'jackhu@runto-hq.com' }

$statusLabel = @{ success = 'SUCCESS'; failure = 'FAILED'; rollback = 'ROLLED BACK'; info = 'INFO' }[$Status]
if (-not $Subject) { $Subject = "[gva-production] $statusLabel - release $ReleaseVersion (build $BuildNumber)" }

# ---------------------------------------------------------------- body
$current = Get-ReleaseVersionFromTarget -TargetPath (Get-CurrentReleaseTarget)
$recordDir = $script:GvaRecords
$latestRecord = $null
if (Test-Path $recordDir) {
    $latestRecord = Get-ChildItem -LiteralPath $recordDir -Filter '*.json' |
        Sort-Object LastWriteTime -Descending | Select-Object -First 1
}

$body = @()
$body += "gva-production deployment report"
$body += "=================================="
$body += ""
$body += "status          : $statusLabel"
$body += "release version : $ReleaseVersion"
$body += "git commit      : $GitCommit"
$body += "jenkins build   : $BuildNumber"
$body += "build url       : $BuildUrl"
$body += "current release : $current"
$body += "finished at     : " + (Get-Date -Format 'yyyy-MM-dd HH:mm:ss')
if ($latestRecord) { $body += "audit record    : " + $latestRecord.FullName }
if ($ExtraDetail)  { $body += ""; $body += "detail          : $ExtraDetail" }
$body += ""
$body += "This message contains no credentials or signing keys."

$bodyText = $body -join "`r`n"

Write-Step "notification: status=$Status recipients=$notifyTo"

if (-not $smtpHost -or -not $smtpFrom) {
    Write-Warn2 'SMTP is not configured (GVA_SMTP_HOST / GVA_SMTP_FROM missing); email notification skipped.'
    Write-Output '--- notification body that would have been sent ---'
    $bodyText -split "`r`n" | ForEach-Object { Write-Output "    $_" }
    Write-Output ('GVA_NOTIFY_RESULT ' + (@{ sent = $false; reason = 'smtp-not-configured'; recipients = $notifyTo } | ConvertTo-Json -Compress))
    exit 0
}

if (-not $smtpPort) { $smtpPort = '587' }
$useSsl = ($smtpSsl -eq 'true')

try {
    $msg = New-Object System.Net.Mail.MailMessage
    $msg.From = New-Object System.Net.Mail.MailAddress($smtpFrom)
    foreach ($to in ($notifyTo -split ',')) {
        $t = $to.Trim()
        if ($t) { $msg.To.Add($t) }
    }
    $msg.Subject = $Subject
    $msg.Body = $bodyText
    $msg.IsBodyHtml = $false

    $client = New-Object System.Net.Mail.SmtpClient($smtpHost, [int]$smtpPort)
    $client.EnableSsl = $useSsl
    $client.DeliveryMethod = [System.Net.Mail.SmtpDeliveryMethod]::Network
    if ($smtpUser) {
        $client.Credentials = New-Object System.Net.NetworkCredential($smtpUser, $smtpPass)
    }
    $client.Send($msg)
    $client.Dispose()
    $msg.Dispose()
    Write-Step 'notification sent'
    Write-Output ('GVA_NOTIFY_RESULT ' + (@{ sent = $true; recipients = $notifyTo } | ConvertTo-Json -Compress))
    exit 0
}
catch {
    Write-Warn2 "notification could not be sent: $($_.Exception.Message)"
    Write-Output ('GVA_NOTIFY_RESULT ' + (@{ sent = $false; reason = $_.Exception.Message; recipients = $notifyTo } | ConvertTo-Json -Compress))
    # A notification failure must never mask the real build outcome.
    exit 0
}
