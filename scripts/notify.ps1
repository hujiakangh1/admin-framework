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
$smtpPass = [Environment]::GetEnvironmentVariable('GVA_SMTP_PASSWORD')
$smtpFrom = Get-EnvOrEmpty 'GVA_SMTP_FROM'
$smtpSsl  = Get-EnvOrEmpty 'GVA_SMTP_SSL'
$notifyTo = Get-EnvOrEmpty 'GVA_NOTIFY_TO'

if (-not $notifyTo) { $notifyTo = 'jackhu@runto-hq.com' }

$statusLabel = @{ success = 'SUCCESS'; failure = 'FAILED'; rollback = 'ROLLED BACK'; info = 'INFO' }[$Status]
if (-not $Subject) { $Subject = "[gva-production] $statusLabel - release $ReleaseVersion (build $BuildNumber)" }

# ---------------------------------------------------------------- body
$currentTarget = Get-CurrentReleaseTarget
$current = Get-ReleaseVersionFromTarget -TargetPath $currentTarget
$currentInfo = if ($currentTarget) { Get-BuildInfo -ReleaseDir $currentTarget } else { $null }
if ($Status -eq 'rollback' -and -not $ReleaseVersion) { $ReleaseVersion = $current }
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
if ($currentInfo) { $body += "current commit  : " + $currentInfo.gitCommit }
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

    # Port 465 uses implicit TLS, which System.Net.Mail.SmtpClient does not support.
    # Use a verified TLS 1.2 stream; never accept invalid certificates or log AUTH.
    if ([int]$smtpPort -eq 465) {
        if (-not $useSsl) { throw 'Port 465 requires GVA_SMTP_SSL=true' }
        $tcp = New-Object System.Net.Sockets.TcpClient
        $tls = $null
        try {
            $pending = $tcp.BeginConnect($smtpHost, 465, $null, $null)
            if (-not $pending.AsyncWaitHandle.WaitOne(15000)) { throw 'SMTP connection timed out' }
            $tcp.EndConnect($pending)
            $tls = New-Object System.Net.Security.SslStream($tcp.GetStream(), $false)
            $tls.ReadTimeout = 30000
            $tls.WriteTimeout = 30000
            $tls.AuthenticateAsClient($smtpHost, $null, [System.Security.Authentication.SslProtocols]::Tls12, $true)
            $reader = New-Object System.IO.StreamReader($tls, [System.Text.Encoding]::ASCII)
            $writer = New-Object System.IO.StreamWriter($tls, [System.Text.Encoding]::ASCII)
            $writer.NewLine = "`r`n"
            $writer.AutoFlush = $true
            function Read-SmtpReply([int[]]$Expected) {
                $count = 0
                do {
                    $line = $reader.ReadLine()
                    if ($null -eq $line -or $line -notmatch '^([0-9]{3})([ -])') { throw 'Invalid SMTP reply' }
                    $code = [int]$Matches[1]
                    $more = $Matches[2] -eq '-'
                    $count++
                    if ($count -gt 100) { throw 'SMTP response limit exceeded' }
                } while ($more)
                if ($Expected -notcontains $code) { throw "SMTP command rejected (code $code)" }
            }
            function Send-SmtpCommand([string]$Command, [int[]]$Expected) {
                $writer.WriteLine($Command)
                Read-SmtpReply $Expected
            }
            Read-SmtpReply @(220)
            Send-SmtpCommand 'EHLO localhost' @(250)
            if ($smtpUser) {
                Send-SmtpCommand 'AUTH LOGIN' @(334)
                Send-SmtpCommand ([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($smtpUser))) @(334)
                Send-SmtpCommand ([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($smtpPass))) @(235)
            }
            Send-SmtpCommand ('MAIL FROM:<' + $msg.From.Address + '>') @(250)
            foreach ($recipient in $msg.To) { Send-SmtpCommand ('RCPT TO:<' + $recipient.Address + '>') @(250,251) }
            Send-SmtpCommand 'DATA' @(354)
            $encodedSubject = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($Subject))
            $writer.WriteLine('From: ' + $msg.From.Address)
            $writer.WriteLine('To: ' + (($msg.To | ForEach-Object {$_.Address}) -join ', '))
            $writer.WriteLine('Subject: =?UTF-8?B?' + $encodedSubject + '?=')
            $writer.WriteLine('Date: ' + [DateTimeOffset]::Now.ToString('r'))
            $writer.WriteLine('MIME-Version: 1.0')
            $writer.WriteLine('Content-Type: text/plain; charset=utf-8')
            $writer.WriteLine('Content-Transfer-Encoding: base64')
            $writer.WriteLine('')
            $encodedBody = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($bodyText), [Base64FormattingOptions]::InsertLineBreaks)
            $writer.WriteLine($encodedBody)
            Send-SmtpCommand '.' @(250)
            # Delivery is accepted at 250; a failed QUIT must not report a failed send.
            try { Send-SmtpCommand 'QUIT' @(221) } catch { }
        } finally {
            if ($tls) { $tls.Dispose() }
            $tcp.Dispose()
            $msg.Dispose()
        }
        Write-Step 'notification sent using implicit TLS'
        Write-Output ('GVA_NOTIFY_RESULT ' + (@{ sent = $true; recipients = $notifyTo } | ConvertTo-Json -Compress))
        exit 0
    }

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
