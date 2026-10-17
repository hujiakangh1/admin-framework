#requires -Version 5.1
<#
    cleanup-releases.ps1 - prune old release directories.

    Safety rules (enforced, not advisory):
      * only paths directly under D:\gva\releases are ever considered
      * the currently active release (the junction target) is never deleted
      * the previous release is never deleted
      * the newest $KeepReleases releases are never deleted
      * a directory that is not a plain directory (reparse point) is skipped

    Deletion uses System.IO.Directory::Delete with recursion because the release
    tree contains deep node_modules-style structures. Every deletion is logged
    with the full path.
#>
[CmdletBinding()]
param(
    [int]$KeepReleases = 8,

    # Optional: the version being deployed right now; always protected.
    [string]$CurrentVersion = '',

    [switch]$DryRun
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2.0

. (Join-Path $PSScriptRoot 'common.ps1')

$releasesRoot = (Resolve-Path -LiteralPath $script:GvaReleases).Path.TrimEnd('\')

$activeTarget  = Get-CurrentReleaseTarget
$activeVersion = Get-ReleaseVersionFromTarget -TargetPath $activeTarget
if ($CurrentVersion) { $activeVersion = $CurrentVersion }

$all = @(Get-ChildItem -LiteralPath $releasesRoot -Directory -Force |
         Where-Object { $_.Name -notlike '.*' } |
         Sort-Object LastWriteTime -Descending)

Write-Step ("releases present: {0}; keep={1}; protected current='{2}'" -f $all.Count, $KeepReleases, $activeVersion)
if ($all.Count -eq 0) { exit 0 }

$protected = New-Object System.Collections.Generic.HashSet[string]
foreach ($v in @($activeVersion, $all[0].Name)) {
    if ($v) { [void]$protected.Add($v) }
}
if ($all.Count -ge 2) { [void]$protected.Add($all[1].Name) }   # previous release

$keepCount = [Math]::Max($KeepReleases, 3)
for ($i = 0; $i -lt [Math]::Min($keepCount, $all.Count); $i++) { [void]$protected.Add($all[$i].Name) }

$deleted = 0
foreach ($dir in $all) {
    if ($protected.Contains($dir.Name)) {
        Write-Step ("keep    " + $dir.Name)
        continue
    }

    # hard guard: the path must live directly under D:\gva\releases
    $full = $dir.FullName
    if (-not $full.ToLowerInvariant().StartsWith(($releasesRoot.ToLowerInvariant() + '\'))) {
        Write-Warn2 "skip (outside releases root): $full"
        continue
    }
    if ($dir.Attributes -band [IO.FileAttributes]::ReparsePoint) {
        Write-Warn2 "skip (reparse point, not a real release): $full"
        continue
    }
    if ($activeTarget -and $full.TrimEnd('\').ToLowerInvariant() -eq $activeTarget.TrimEnd('\').ToLowerInvariant()) {
        Write-Warn2 "skip (active release): $full"
        continue
    }

    if ($DryRun) {
        Write-Step ("would delete " + $full)
    } else {
        # Each release contains <release>\server\uploads as a junction into
        # D:\gva\data\uploads. Remove the junction FIRST: a recursive delete must
        # never be given the chance to follow it into the persistent data directory.
        $uploadsLink = Join-Path (Join-Path $full 'server') 'uploads'
        if (Test-Path -LiteralPath $uploadsLink) {
            $li = Get-Item -LiteralPath $uploadsLink -Force
            if ($li.LinkType -eq 'Junction') {
                & cmd /c rmdir "$uploadsLink" | Out-Null
                if ($LASTEXITCODE -ne 0) {
                    Write-Warn2 "could not remove uploads junction in $full; skipping this release"
                    continue
                }
                Write-Step ("    removed junction " + $uploadsLink)
            }
        }
        Write-Step ("delete  " + $full)
        [System.IO.Directory]::Delete($full, $true)
    }
    $deleted++
}

$verb = 'removed'
if ($DryRun) { $verb = 'would be removed' }
Write-Step ("cleanup complete: {0} release(s) {1}" -f $deleted, $verb)
Write-Output ('GVA_CLEANUP_RESULT ' + (@{ deleted = $deleted; dryRun = [bool]$DryRun; protected = @($protected) } | ConvertTo-Json -Compress))
exit 0
