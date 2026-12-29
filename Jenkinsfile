// =============================================================================
//  GVA production pipeline  (Windows Server 2016, no Docker)
//
//  Trigger : GitHub SCM poll every 5 minutes on the release branch (master).
//            A polled build uses ACTION=deploy, so merging to master releases to
//            production. The Gitee mirror does not trigger releases.
//  Agent   : the local Jenkins controller (single node, no remote agents)
//
//  Stage order mirrors the agreed deployment plan:
//    1 Checkout                       5 Package Artifact
//    2 Backend Dependency and Test    6 Production Deployment
//    3 Frontend Dependency/Lint/Build 7 Health Check
//    4 Backend Build                  8 Rollback (failure path)
//                                     9 Notification and Audit
//
//  Deployment logic lives in scripts/*.ps1 so that it is auditable, testable and
//  runnable by hand during an incident. This file only orchestrates.
//
//  SECRETS: only ever referenced through withCredentials. Nothing sensitive is
//  echoed, written to an archive, or placed on a command line.
// =============================================================================

pipeline {
    agent any

    options {
        // one deployment at a time in this environment
        disableConcurrentBuilds()
        buildDiscarder(logRotator(numToKeepStr: '30', daysToKeepStr: '90'))
        timestamps()
        skipDefaultCheckout(true)
        // fail fast rather than silently timing out
        timeout(time: 60, unit: 'MINUTES')
    }

    parameters {
        choice(name: 'ACTION', choices: ['deploy', 'build-only', 'rollback'],
               description: 'deploy = build and promote; build-only = build and package, no production change; rollback = restore a previous release')
        string(name: 'TARGET_VERSION', defaultValue: '',
               description: 'Required for ACTION=rollback: specify the exact release version to restore')
    }

    environment {
        GVA_ROOT      = 'D:\\gva'
        GVA_STAGE     = "${WORKSPACE}\\artifacts"
        GVA_BUILD     = 'D:\\gva\\workspace\\build'
        GO_BIN        = 'D:\\gva\\tools\\go\\bin'
        PNPM_BIN      = 'D:\\gva\\tools\\pnpm'
        GIT_BIN       = 'C:\\Program Files\\Git\\cmd'
        PATH = "D:\\gva\\tools\\go\\bin;D:\\gva\\tools\\pnpm;C:\\Program Files\\nodejs;C:\\Program Files\\Git\\cmd;${env.PATH}"
        GOPROXY       = 'https://goproxy.cn,direct'
        GOFLAGS       = '-mod=mod'
        GOMODCACHE    = 'D:\\gva\\workspace\\.gomodcache'
        GOCACHE       = 'D:\\gva\\workspace\\.gocache'
        PNPM_STORE    = 'D:\\gva\\workspace\\.pnpm-store'
        GVA_CONFIG    = 'D:\\gva\\data\\config\\config.production.yaml'
        GVA_SMTP_HOST = 'mailer.runtoglobal.com'
        GVA_SMTP_PORT = '465'
        GVA_SMTP_SSL = 'true'
        GVA_SMTP_FROM = 'jackhu@runto-hq.com'
        GVA_NOTIFY_TO = 'jackhu@runto-hq.com'
    }

    triggers { pollSCM('H/5 * * * *') }

    stages {

        // ------------------------------------------------------------------ 1
        stage('Checkout') {
            steps {
                script {
                    def scmVars = checkout(scm)
                    env.GIT_COMMIT_FULL = scmVars.GIT_COMMIT
                    env.GIT_SHORT       = scmVars.GIT_COMMIT.take(8)
                    env.GIT_BRANCH_NAME = (scmVars.GIT_BRANCH ?: env.BRANCH_NAME ?: 'master').replaceFirst('^origin/', '')
                    env.RELEASE_VERSION = powershell(
                        script: "[DateTime]::UtcNow.ToString('yyyyMMdd-HHmmss')",
                        returnStdout: true, label: 'release timestamp'
                    ).trim() + "-${env.BUILD_NUMBER}-${env.GIT_SHORT}"
                    echo "branch=${env.GIT_BRANCH_NAME} commit=${env.GIT_COMMIT_FULL} release=${env.RELEASE_VERSION}"
                }
                // Verify the checkout is clean: nothing in the pipeline may mutate the work tree.
                powershell label: 'Verify clean work tree', script: '''
                    $dirty = & "$env:GIT_BIN\\git.exe" -C . status --porcelain -- . ':(exclude)artifacts/'
                    if ($dirty) {
                        Write-Output "work tree is dirty after checkout:"
                        $dirty | ForEach-Object { Write-Output "  $_" }
                        exit 1
                    }
                    Write-Output "work tree clean"
                '''
            }
        }

        // ------------------------------------------------------------------ 2
        stage('Backend Dependency and Test') {
            when { expression { params.ACTION != 'rollback' } }
            steps {
                powershell label: 'Go dependency download and unit tests', script: '''
                    $ErrorActionPreference = 'Stop'
                    $env:PATH = "$env:GO_BIN;$env:GIT_BIN;$env:PATH"

                    # The repository does not track go.sum, and the pipeline is not
                    # allowed to modify the checked-out work tree. The backend is
                    # therefore compiled from a private copy of server/ so that the
                    # generated go.sum stays a build-side artefact.
                    $buildServer = Join-Path $env:GVA_BUILD 'server'
                    if (Test-Path $buildServer) {
                        Remove-Item -LiteralPath $buildServer -Recurse -Force
                    }
                    New-Item -ItemType Directory -Path $env:GVA_BUILD -Force | Out-Null
                    $rc = Start-Process robocopy -ArgumentList @(
                        (Join-Path $env:WORKSPACE 'server'), $buildServer,
                        '/E', '/COPY:DAT', '/R:2', '/W:2', '/NFL', '/NDL', '/NJH', '/NJS', '/NP'
                    ) -Wait -PassThru -NoNewWindow
                    if ($rc.ExitCode -ge 8) { throw "robocopy of server/ failed: $($rc.ExitCode)" }

                    Push-Location $buildServer
                    try {
                        Write-Output "go version: $(& go version)"
                        Write-Output '--- go mod download ---'
                        & go mod download
                        if ($LASTEXITCODE -ne 0) { throw "go mod download failed: $LASTEXITCODE" }

                        # The gate is `go test ./...` with an explicit, auditable exclusion
                        # list (deploy/ci/test-exclusions.txt). Excluding packages one by one
                        # keeps the gate meaningful instead of disabling it wholesale.
                        $exclusions = @()
                        $exclusionFile = Join-Path $env:WORKSPACE 'deploy/ci/test-exclusions.txt'
                        if (Test-Path $exclusionFile) {
                            $exclusions = Get-Content -LiteralPath $exclusionFile |
                                Where-Object { $_ -and $_ -notmatch '^\\s*#' } |
                                ForEach-Object { ($_ -split '#')[0].Trim() } |
                                Where-Object { $_ }
                        }

                        $allPackages = @(& go list ./...)
                        if ($LASTEXITCODE -ne 0) { throw "go list failed: $LASTEXITCODE" }

                        $testPackages = @($allPackages | Where-Object { $exclusions -notcontains $_ })

                        Write-Output ("packages total={0} tested={1} excluded={2}" -f $allPackages.Count, $testPackages.Count, ($allPackages.Count - $testPackages.Count))
                        if ($exclusions.Count -gt 0) {
                            Write-Output '--- EXCLUDED FROM THE TEST GATE ---'
                            Get-Content -LiteralPath $exclusionFile |
                                Where-Object { $_ -and $_ -notmatch '^\\s*#' } |
                                ForEach-Object { Write-Output ("    " + $_.Trim()) }
                            $today = Get-Date
                            Get-Content -LiteralPath $exclusionFile |
                                Where-Object { $_ -match 'review-by\\s+(\\d{4}-\\d{2}-\\d{2})' } |
                                ForEach-Object {
                                    $due = [datetime]::Parse($Matches[1])
                                    if ($due -lt $today) { Write-Output ("    OVERDUE review-by $($Matches[1]): " + $_.Trim()) }
                                }
                        }

                        Write-Output '--- go test ---'
                        if ($testPackages.Count -gt 0) {
                            & go test $testPackages
                            if ($LASTEXITCODE -ne 0) { throw "go test failed: $LASTEXITCODE" }
                        } else {
                            throw 'every package is excluded from the test gate; refusing to report success'
                        }

                        Write-Output '--- production upload routing startup smoke ---'
                        & go test ./initialize -run '^TestProductionUploadStartupSmoke$' -count=1
                        if ($LASTEXITCODE -ne 0) { throw "production upload startup smoke failed: $LASTEXITCODE" }
                    } finally {
                        Pop-Location
                    }
                    Write-Output 'backend dependency and test stage OK'
                '''
            }
        }

        // ------------------------------------------------------------------ 3
        stage('Frontend Dependency, Lint and Build') {
            when { expression { params.ACTION != 'rollback' } }
            steps {
                powershell label: 'pnpm install, lint, typecheck, build', script: '''
                    $ErrorActionPreference = 'Stop'
                    $pnpm = Join-Path $env:PNPM_BIN 'pnpm.exe'
                    $web  = Join-Path $env:WORKSPACE 'web'

                    Push-Location $web
                    try {
                        Write-Output "node: $(& node --version)"
                        Write-Output "pnpm: $(& $pnpm --version)"

                        Write-Output '--- pnpm install --frozen-lockfile ---'
                        & $pnpm install --frozen-lockfile --store-dir $env:PNPM_STORE --reporter=append-only
                        if ($LASTEXITCODE -ne 0) { throw "pnpm install failed: $LASTEXITCODE" }

                        Write-Output '--- pnpm run lint ---'
                        & $pnpm run lint
                        if ($LASTEXITCODE -ne 0) { throw "pnpm run lint failed: $LASTEXITCODE" }

                        Write-Output '--- pnpm run typecheck ---'
                        & $pnpm run typecheck
                        if ($LASTEXITCODE -ne 0) { throw "pnpm run typecheck failed: $LASTEXITCODE" }

                        Write-Output '--- pnpm run build ---'
                        & $pnpm run build
                        if ($LASTEXITCODE -ne 0) { throw "pnpm run build failed: $LASTEXITCODE" }

                        if (-not (Test-Path (Join-Path $web 'dist\\index.html'))) {
                            throw 'frontend build produced no dist/index.html'
                        }
                    } finally {
                        Pop-Location
                    }
                    Write-Output 'frontend stage OK'
                '''
            }
        }

        // ------------------------------------------------------------------ 4
        stage('Backend Build') {
            when { expression { params.ACTION != 'rollback' } }
            steps {
                powershell label: 'Build Windows amd64 backend', script: '''
                    $ErrorActionPreference = 'Stop'
                    $env:PATH = "$env:GO_BIN;$env:GIT_BIN;$env:PATH"

                    $buildServer = Join-Path $env:GVA_BUILD 'server'
                    $outDir      = Join-Path $env:GVA_BUILD 'bin'
                    New-Item -ItemType Directory -Path $outDir -Force | Out-Null
                    $exe = Join-Path $outDir 'gva-server.exe'

                    $ldflags = "-s -w -X main.version=$env:RELEASE_VERSION -X main.gitCommit=$env:GIT_COMMIT_FULL"
                    Push-Location $buildServer
                    try {
                        Write-Output '--- go build ---'
                        & go build -trimpath -ldflags $ldflags -o $exe .
                        if ($LASTEXITCODE -ne 0) { throw "go build failed: $LASTEXITCODE" }
                    } finally {
                        Pop-Location
                    }
                    if (-not (Test-Path $exe)) { throw 'go build produced no executable' }
                    Write-Output ("built {0:N0} bytes" -f (Get-Item $exe).Length)
                '''
            }
        }

        // ------------------------------------------------------------------ 5
        stage('Package Artifact') {
            when { expression { params.ACTION != 'rollback' } }
            steps {
                powershell label: 'Assemble immutable release package', script: '''
                    $ErrorActionPreference = 'Stop'
                    $release = Join-Path $env:GVA_STAGE $env:RELEASE_VERSION
                    if (Test-Path $release) { Remove-Item -LiteralPath $release -Recurse -Force }
                    New-Item -ItemType Directory -Path $release -Force | Out-Null

                    # server/gva-server.exe
                    $srvOut = Join-Path $release 'server'
                    New-Item -ItemType Directory -Path $srvOut -Force | Out-Null
                    Copy-Item (Join-Path $env:GVA_BUILD 'bin\\gva-server.exe') (Join-Path $srvOut 'gva-server.exe') -Force

                    # server/resource/** (required at runtime)
                    $resSrc = Join-Path $env:WORKSPACE 'server\\resource'
                    if (-not (Test-Path $resSrc)) { throw 'server/resource is missing from the repository' }
                    $rc = Start-Process robocopy -ArgumentList @(
                        $resSrc, (Join-Path $srvOut 'resource'),
                        '/E', '/COPY:DAT', '/R:2', '/W:2', '/NFL', '/NDL', '/NJH', '/NJS', '/NP'
                    ) -Wait -PassThru -NoNewWindow
                    if ($rc.ExitCode -ge 8) { throw "robocopy of server/resource failed: $($rc.ExitCode)" }

                    # web/** from the production build, plus the IIS site config
                    $webOut = Join-Path $release 'web'
                    $rc = Start-Process robocopy -ArgumentList @(
                        (Join-Path $env:WORKSPACE 'web\\dist'), $webOut,
                        '/E', '/COPY:DAT', '/R:2', '/W:2', '/NFL', '/NDL', '/NJH', '/NJS', '/NP'
                    ) -Wait -PassThru -NoNewWindow
                    if ($rc.ExitCode -ge 8) { throw "robocopy of web/dist failed: $($rc.ExitCode)" }

                    $webConfig = Join-Path $env:WORKSPACE 'deploy\\iis\\web.config'
                    if (-not (Test-Path $webConfig)) { throw 'deploy/iis/web.config is missing from the repository' }
                    Copy-Item $webConfig (Join-Path $webOut 'web.config') -Force

                    # build-info.json
                    $goVer   = (& go version) -replace '^go version ',''
                    $nodeVer = (& node --version)
                    $pnpmVer = (& (Join-Path $env:PNPM_BIN 'pnpm.exe') --version)
                    $info = [ordered]@{
                        version     = $env:RELEASE_VERSION
                        gitCommit   = $env:GIT_COMMIT_FULL
                        gitBranch   = $env:GIT_BRANCH_NAME
                        buildNumber = $env:BUILD_NUMBER
                        buildUrl    = $env:BUILD_URL
                        builtAt     = (Get-Date -Format 'o')
                        builder     = $env:NODE_NAME
                        goVersion   = $goVer
                        nodeVersion = $nodeVer
                        pnpmVersion = $pnpmVer
                    }
                    ($info | ConvertTo-Json -Depth 4) | Set-Content -LiteralPath (Join-Path $release 'build-info.json') -Encoding UTF8

                    # Guard: no secret may end up in the artefact.
                    $forbidden = @('config.production.yaml','config.yaml','*.cnf','*.pem','*.key','id_rsa','id_ed25519')
                    foreach ($pat in $forbidden) {
                        $hit = Get-ChildItem -LiteralPath $release -Recurse -Force -Filter $pat -ErrorAction SilentlyContinue
                        if ($hit) { throw "release package contains a forbidden file: $($hit[0].FullName)" }
                    }
                    $nm = Get-ChildItem -LiteralPath $release -Recurse -Force -Directory -Filter 'node_modules' -ErrorAction SilentlyContinue
                    if ($nm) { throw 'release package contains node_modules' }
                    $gitDir = Get-ChildItem -LiteralPath $release -Recurse -Force -Directory -Filter '.git' -ErrorAction SilentlyContinue
                    if ($gitDir) { throw 'release package contains a .git directory' }

                    Write-Output "release package assembled at $release"
                    Get-ChildItem -LiteralPath $release -Recurse -File | Measure-Object -Property Length -Sum |
                        ForEach-Object { Write-Output ("package: {0} files, {1:N1} MB" -f $_.Count, ($_.Sum / 1MB)) }
                '''
                archiveArtifacts artifacts: "artifacts/${RELEASE_VERSION}/**", allowEmptyArchive: false, fingerprint: true
            }
        }

        // ------------------------------------------------------------------ 6
        stage('Production Deployment') {
            when { expression { params.ACTION == 'deploy' } }
            steps {
                powershell label: 'Promote release to production', script: '''
                    $ErrorActionPreference = 'Stop'
                    $stage = Join-Path $env:GVA_STAGE $env:RELEASE_VERSION

                    # Remember where we came from so the failure path can undo this.
                    $marker = Join-Path $env:GVA_STAGE (".rollback-marker-" + $env:BUILD_NUMBER + ".json")
                    $cur = 'D:\\gva\\app\\current'
                    $prev = $null
                    if (Test-Path $cur) {
                        $item = Get-Item -LiteralPath $cur -Force
                        if ($item.LinkType -eq 'Junction') { $prev = Split-Path -Leaf ([string]$item.Target).TrimEnd('\\') }
                    }
                    @{ previous = $prev; target = $env:RELEASE_VERSION } | ConvertTo-Json |
                        Set-Content -LiteralPath $marker -Encoding UTF8

                    # Database backup, release staging, service stop, junction switch,
                    # service start. Health verification is its own pipeline stage.
                    & 'D:\\gva\\scripts\\deploy.ps1' `
                        -ReleaseVersion $env:RELEASE_VERSION `
                        -ArtifactDir $stage `
                        -BuildNumber $env:BUILD_NUMBER `
                        -GitCommit $env:GIT_COMMIT_FULL `
                        -GitBranch $env:GIT_BRANCH_NAME `
                        -TriggeredBy "jenkins:${env.BUILD_URL}" `
                        -SkipHealthCheck
                    if ($LASTEXITCODE -ne 0) { throw "deploy.ps1 failed with exit code $LASTEXITCODE" }
                '''
            }
        }

        // ------------------------------------------------------------------ 7
        stage('Health Check') {
            when { expression { params.ACTION == 'deploy' } }
            steps {
                powershell label: 'Layered production health check', script: '''
                    $ErrorActionPreference = 'Stop'
                    & 'D:\\gva\\scripts\\health-check.ps1' `
                        -ConfigPath $env:GVA_CONFIG `
                        -ExpectedVersion $env:RELEASE_VERSION `
                        -PublicHostName 'go.antcycle.co'
                    if ($LASTEXITCODE -ne 0) { throw "health check failed with exit code $LASTEXITCODE" }
                '''
            }
        }

        // ------------------------------------------------------------------ 8
        stage('Rollback') {
            when { expression { params.ACTION == 'rollback' } }
            steps {
                powershell label: 'Restore a previous release', script: '''
                    $ErrorActionPreference = 'Stop'
                    $rb = 'D:\\gva\\scripts\\rollback.ps1'
                    if ([string]::IsNullOrWhiteSpace($env:TARGET_VERSION)) {
                        throw 'TARGET_VERSION is required for rollback; directory timestamps are not deployment history'
                    } else {
                        & $rb -TargetVersion $env:TARGET_VERSION -ConfigPath $env:GVA_CONFIG -TriggeredBy "jenkins:${env.BUILD_URL}" -Reason 'manual rollback'
                    }
                    if ($LASTEXITCODE -ne 0) { throw "rollback.ps1 failed with exit code $LASTEXITCODE" }
                '''
            }
        }
    }

    post {
        // Automatic rollback: only when a deployment actually switched the release
        // and a later stage failed.
        failure {
            script {
                if (params.ACTION == 'deploy') {
                    powershell label: 'Automatic rollback after failed deployment', script: '''
                        $marker = Join-Path $env:GVA_STAGE (".rollback-marker-" + $env:BUILD_NUMBER + ".json")
                        if (-not (Test-Path $marker)) {
                            Write-Output 'no rollback marker: the deployment never switched the release, nothing to undo'
                            exit 0
                        }
                        $m = Get-Content -LiteralPath $marker -Raw | ConvertFrom-Json
                        if ($m.target -ne $env:RELEASE_VERSION) { throw 'Rollback marker does not belong to this build' }
                        $currentLink = Get-Item 'D:\\gva\\app\\current' -Force -ErrorAction SilentlyContinue
                        if ($currentLink -and (Split-Path -Leaf ([string]$currentLink.Target).TrimEnd('\\')) -eq $m.previous) {
                            Write-Output 'Production is already on the previous release; no rollback needed'
                            exit 0
                        }
                        if (-not $m.previous) {
                            Write-Output 'no previous release recorded: manual action required'
                            exit 0
                        }
                        Write-Output "rolling back to $($m.previous)"
                        & 'D:\\gva\\scripts\\rollback.ps1' `
                            -TargetVersion $m.previous `
                            -ConfigPath $env:GVA_CONFIG `
                            -TriggeredBy "jenkins:${env.BUILD_URL}" `
                            -Reason "automatic rollback after failed deployment of $($m.target)"
                        if ($LASTEXITCODE -ne 0) { Write-Output "AUTOMATIC ROLLBACK FAILED - manual intervention required" }
                    '''
                }
            }
        }

        // ------------------------------------------------------------------ 9
        always {
            script {
                env.BUILD_RESULT = currentBuild.currentResult
                env.OPERATION_VERSION = (params.ACTION == 'rollback') ? params.TARGET_VERSION : env.RELEASE_VERSION
                withCredentials([usernamePassword(credentialsId: 'gva-smtp', usernameVariable: 'GVA_SMTP_USER', passwordVariable: 'GVA_SMTP_PASSWORD')]) {
                    powershell label: 'Email notification', script: '''
                        $status = if ($env:BUILD_RESULT -eq 'SUCCESS') { 'success' } else { 'failure' }
                        if ($env:ACTION -eq 'rollback' -and $status -eq 'success') { $status = 'rollback' }
                        & 'D:\\gva\\scripts\\notify.ps1' -Status $status -ReleaseVersion $env:OPERATION_VERSION -GitCommit $env:GIT_COMMIT_FULL -BuildNumber $env:BUILD_NUMBER -BuildUrl $env:BUILD_URL -ExtraDetail ("action=" + $env:ACTION + "; requested target=" + $env:TARGET_VERSION + "; pipeline execution=" + $env:RELEASE_VERSION)
                    '''
                }
            }
            powershell label: 'Audit record', script: '''
                $activeInfo = Get-Content 'D:\\gva\\app\\current\\build-info.json' -Raw | ConvertFrom-Json
                $record = [ordered]@{
                    buildUrl       = $env:BUILD_URL
                    buildNumber    = $env:BUILD_NUMBER
                    releaseVersion = $env:OPERATION_VERSION
                    pipelineExecution = $env:RELEASE_VERSION
                    requestedTarget = $env:TARGET_VERSION
                    currentRelease = $activeInfo.version
                    currentGitCommit = $activeInfo.gitCommit
                    gitCommit      = $env:GIT_COMMIT_FULL
                    gitBranch      = $env:GIT_BRANCH_NAME
                    action         = $env:ACTION
                    result         = $env:BUILD_RESULT
                    triggeredBy    = $env:BUILD_CAUSE
                    finishedAt     = (Get-Date -Format 'o')
                }
                $dir = 'D:\\gva\\artifacts\\records'
                if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Path $dir -Force | Out-Null }
                $file = Join-Path $dir ("build-" + $env:BUILD_NUMBER + ".json")
                ($record | ConvertTo-Json -Depth 4) | Set-Content -LiteralPath $file -Encoding UTF8
                Write-Output "audit record: $file"
            '''
            echo "Pipeline finished: ${currentBuild.currentResult} (action ${params.ACTION}, target ${env.OPERATION_VERSION}; execution ${env.RELEASE_VERSION})"
        }
    }
}
