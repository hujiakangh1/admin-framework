#requires -Version 5.1
<#
    install-jenkins.ps1 - install Jenkins LTS on this single-server host.

    Scope
    -----
      * installs Jenkins from the MSI in D:\gva\_staging
      * pins it to 127.0.0.1:8080 so it is never reachable from the network
      * points JENKINS_HOME at D:\gva\workspace\jenkins-home (non-system drive)
      * verifies the service exists and reports its logon identity

    NOT done here
    -------------
      The service logon identity. The Jenkins MSI installs as LocalSystem and offers
      no property for the account, and changing it afterwards needs sc.exe. Run
      scripts\finalize-service-identities.ps1 for that, then start the service.

    Do not start the service from this script: starting Jenkins under LocalSystem
    would violate the least-privilege requirement.
#>
[CmdletBinding()]
param(
    [string]$MsiPath = 'D:\gva\_staging\jenkins.msi',
    [int]$HttpPort = 8080,
    [string]$HttpListenAddress = '127.0.0.1',
    [string]$JenkinsHome = 'D:\gva\workspace\jenkins-home',
    [switch]$StartService
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0
foreach ($n in @('http_proxy','HTTP_PROXY','https_proxy','HTTPS_PROXY')) { Remove-Item -Path ("Env:" + $n) -ErrorAction SilentlyContinue }

$log = 'D:\gva\_staging\install-jenkins.log'
function Log($m) { $l = "[{0}] {1}" -f (Get-Date -Format 'HH:mm:ss'), $m; Write-Output $l; Add-Content -LiteralPath $log -Value $l -Encoding UTF8 }
Set-Content -LiteralPath $log -Value 'jenkins install' -Encoding UTF8

$javaHome = 'D:\gva\tools\jdk'
if (-not (Test-Path (Join-Path $javaHome 'bin\java.exe'))) { throw "Temurin JDK not found at $javaHome" }
Log "JAVA_HOME will be $javaHome"

if (-not (Test-Path $JenkinsHome)) {
    New-Item -ItemType Directory -Path $JenkinsHome -Force | Out-Null
    Log "created JENKINS_HOME: $JenkinsHome"
}

$existing = Get-Service -Name 'Jenkins' -ErrorAction SilentlyContinue
if ($existing) {
    Log "Jenkins service already exists (state=$($existing.Status)); skipping MSI install"
} else {
    if (-not (Test-Path $MsiPath)) { throw "Jenkins MSI not found: $MsiPath" }
    Log "installing from $MsiPath"
    $msiLog = 'D:\gva\_staging\jenkins-msi.log'
    # The MSI looks for Java under HKLM\SOFTWARE\JavaSoft\JDK\{21,25}; Temurin does not
    # register itself there, so JAVA_HOME must be supplied explicitly. Without it the
    # MSI sets JAVA_HOME to "C:\Program Files\" and the service fails to start,
    # which makes the whole install roll back with error 1603 / 1920.
    #
    # Only JAVA_HOME is passed: a property whose value contains a space (e.g.
    # JENKINSDIR="C:\Program Files\Jenkins") makes msiexec fail with 1639.
    $args = @('/i', ('"' + $MsiPath + '"'), '/qn', '/norestart', '/l*v', ('"' + $msiLog + '"'),
              ('JAVA_HOME=' + $javaHome))
    $proc = Start-Process -FilePath (Join-Path $env:SystemRoot 'System32\msiexec.exe') -ArgumentList $args -Wait -PassThru -NoNewWindow
    Log ("msiexec exit=" + $proc.ExitCode)
    if ($proc.ExitCode -ne 0 -and $proc.ExitCode -ne 3010) {
        if (Test-Path $msiLog) { Get-Content $msiLog -Tail 30 | ForEach-Object { Log "    $_" } }
        throw "Jenkins MSI install failed with exit code $($proc.ExitCode)"
    }
    Start-Sleep -Seconds 8
}

$svc = Get-Service -Name 'Jenkins' -ErrorAction SilentlyContinue
if (-not $svc) { throw 'Jenkins service was not created' }

$ci = Get-CimInstance Win32_Service -Filter "Name='Jenkins'"
Log ("service      : " + $ci.Name)
Log ("startMode    : " + $ci.StartMode)
Log ("state        : " + $ci.State)
Log ("pathName     : " + $ci.PathName)
Log ("logon        : " + $ci.StartName)

# ---------------------------------------------------------------- bind to loopback only
Log "== pin Jenkins to ${HttpListenAddress}:${HttpPort} =="
$jenkinsXml = 'C:\Program Files\Jenkins\jenkins.xml'
if (Test-Path $jenkinsXml) {
    Copy-Item $jenkinsXml ($jenkinsXml + '.bak') -Force
    $xml = Get-Content -LiteralPath $jenkinsXml -Raw -Encoding UTF8
    $xml = [regex]::Replace($xml, '--httpPort=\d+', ("--httpPort=" + $HttpPort))
    if ($xml -notmatch '--httpListenAddress=') {
        $xml = [regex]::Replace($xml, '(--httpPort=\d+)', ('$1 --httpListenAddress=' + $HttpListenAddress))
    } else {
        $xml = [regex]::Replace($xml, '--httpListenAddress=[\d\.]+', ('--httpListenAddress=' + $HttpListenAddress))
    }
    [xml]$doc = $xml
    $homeNode = $doc.SelectSingleNode('/service/env[@name="JENKINS_HOME"]')
    if (-not $homeNode) {
        $homeNode = $doc.CreateElement('env')
        $homeNode.SetAttribute('name', 'JENKINS_HOME')
        [void]$doc.service.AppendChild($homeNode)
    }
    $homeNode.SetAttribute('value', $JenkinsHome)
    $doc.service.arguments = [regex]::Replace([string]$doc.service.arguments, '--webroot="[^"]*"', ('--webroot="' + $JenkinsHome + '\war"'))
    $pidNode = $doc.SelectSingleNode('/service/extensions/extension/pidfile')
    if ($pidNode) { $pidNode.InnerText = Join-Path $JenkinsHome 'jenkins.pid' }
    $logNode = $doc.SelectSingleNode('/service/logpath')
    if (-not $logNode) { $logNode = $doc.CreateElement('logpath'); [void]$doc.service.AppendChild($logNode) }
    $logNode.InnerText = $JenkinsHome
    $xml = $doc.OuterXml
    [System.IO.File]::WriteAllText($jenkinsXml, $xml, (New-Object System.Text.UTF8Encoding($false)))
    Log "updated $jenkinsXml (backup at $jenkinsXml.bak)"

    $args = ([regex]::Match($xml, '<arguments>(?<a>.*?)</arguments>', 'Singleline')).Groups['a'].Value.Trim()
    Log ("service arguments: " + $args)
} else {
    Log "WARNING: $jenkinsXml not found; verify the port binding manually"
}

# ---------------------------------------------------------------- ACL for JENKINS_HOME
Log '== grant JENKINS_HOME access =='
$prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
$serviceSid = (New-Object System.Security.Principal.NTAccount($env:COMPUTERNAME, 'svc-jenkins')).Translate([System.Security.Principal.SecurityIdentifier]).Value
& icacls $JenkinsHome /grant ('*' + $serviceSid + ':(OI)(CI)M') /t /c /q 2>&1 | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Jenkins home ACL failed' }
& icacls 'C:\Program Files\Jenkins' /grant ('*' + $serviceSid + ':(OI)(CI)RX') /t /c /q 2>&1 | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Jenkins program ACL failed' }
& icacls $javaHome /grant ('*' + $serviceSid + ':(OI)(CI)RX') /t /c /q 2>&1 | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Java program ACL failed' }
& icacls $JenkinsHome /grant '*S-1-5-32-544:(OI)(CI)F' /t /c /q 2>&1 | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Jenkins administrator ACL failed' }
$ErrorActionPreference = $prev
Log "granted svc-jenkins modify and Administrators full on $JenkinsHome"

# Inspect the persistent uploads junction target without granting content access.
# No inheritance flags and no /T: this ACE applies only to the directory itself.
$uploadsRoot = 'D:\gva\data\uploads'
if (-not (Test-Path -LiteralPath $uploadsRoot)) {
    New-Item -ItemType Directory -Path $uploadsRoot -Force | Out-Null
}
& icacls $uploadsRoot /grant ('*' + $serviceSid + ':(RA,X,RC,S)') | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Uploads root metadata ACL failed' }
Log 'granted svc-jenkins uploads root attributes/traverse only (non-inheriting)'

# ---------------------------------------------------------------- identity reminder
if ($ci.StartName -ieq ($env:COMPUTERNAME + '\svc-jenkins') -or $ci.StartName -ieq '.\svc-jenkins') {
    Log 'RESULT: service runs under the least-privilege account as required'
    if ($StartService) {
        Start-Service -Name 'Jenkins'
        Start-Sleep -Seconds 10
        Log ("service state: " + (Get-Service -Name 'Jenkins').Status)
    }
} else {
    Log ''
    Log 'RESULT: the service logon identity is still ' + $ci.StartName
    Log 'ACTION REQUIRED before starting Jenkins:'
    Log '    D:\gva\scripts\finalize-service-identities.ps1'
    Log 'The service must NOT be started under LocalSystem.'
}

Log 'done'
