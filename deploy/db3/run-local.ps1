param([ValidateSet('build', 'checks', 'metrics', 'bonus')][string]$From = 'build')
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '../..')
$evidenceDir = Join-Path $PSScriptRoot 'evidence'
New-Item -ItemType Directory -Force $evidenceDir | Out-Null
$statusFile = Join-Path $evidenceDir 'run-status.json'
$composeOptions = @('compose', '--env-file', '.env.db3', '-p', 'onlyseans-db3', '-f', 'docker-compose.yaml', '-f', 'deploy/db3/compose.yaml')
function Set-RunStatus([string]$step, [string]$state) {
    @{step=$step; state=$state; time=(Get-Date).ToString('o')} | ConvertTo-Json | Set-Content -LiteralPath $statusFile -Encoding utf8
}
function Run-Compose {
    & docker @composeOptions @args
    if ($LASTEXITCODE -ne 0) { throw 'Docker Compose command failed; inspect run.log' }
}
$step = 'preflight'
$loadJob = $null
Start-Transcript -Path (Join-Path $evidenceDir 'run.log') -Force | Out-Null
try {
    Set-RunStatus $step 'running'
    & docker info --format '{{.ServerVersion}}'
    if ($LASTEXITCODE -ne 0) { throw 'Docker Engine is unavailable in this terminal' }
    Run-Compose config --quiet
    if ($From -eq 'build') {
        $step = 'application-build-and-start'; Set-RunStatus $step 'running'
        Run-Compose --profile dev up -d --build
        $step = 'tools-build'; Set-RunStatus $step 'running'
        Run-Compose build tools
    }
    if ($From -in @('build', 'checks')) {
        $step = 'wait-for-api'; Set-RunStatus $step 'running'
        $ready = $false
        for ($attempt=0; $attempt -lt 60; $attempt++) {
            try {
                foreach ($path in @('/api/films?limit=2', '/api/persons?limit=2', '/api/films/1/reviews?limit=2')) {
                    $response = Invoke-WebRequest -UseBasicParsing -Uri ("http://127.0.0.1:18080" + $path) -TimeoutSec 6
                    if ($response.StatusCode -ne 200) { throw 'Public API route is not ready' }
                }
                $ready=$true
                break
            } catch { Start-Sleep -Seconds 2 }
        }
        if (-not $ready) { throw 'Application did not become ready' }
        $step = 'apply-runtime-role'; Set-RunStatus $step 'running'
        Run-Compose run --rm -T tools /work/apply-role.sh
        $step = 'database-and-api-checks'; Set-RunStatus $step 'running'
        Run-Compose run --rm -T tools /work/verify.sh
        $step = 'pgbadger'; Set-RunStatus $step 'running'
        Run-Compose run --rm -T tools /work/report.sh
    }
    if ($From -ne 'bonus') {
        $step = 'metrics-under-load'; Set-RunStatus $step 'running'
        $loadJob = Start-Job -ScriptBlock {
            $ErrorActionPreference='Stop'
            for ($i=0; $i -lt 300; $i++) {
                $null = Invoke-WebRequest -UseBasicParsing -Uri 'http://127.0.0.1:18080/api/films?limit=2' -TimeoutSec 6
                Start-Sleep -Milliseconds 50
            }
        }
        for ($sample=1; $sample -le 3; $sample++) {
            $snapshot = & docker stats --no-stream --format '{{json .}}' onlyseans-db3-api-gateway-1 onlyseans-db3-auth-1 onlyseans-db3-user-1 onlyseans-db3-persons-1 onlyseans-db3-catalog-1 onlyseans-db3-reviews-1 db3-postgres 2>&1
            $statsExit = $LASTEXITCODE
            $snapshot | Set-Content -LiteralPath (Join-Path $evidenceDir "container-stats-$sample.json") -Encoding utf8
            if ($statsExit -ne 0) { throw "Docker stats failed: $snapshot" }
            Start-Sleep -Seconds 5
        }
        $httpQuery = [uri]::EscapeDataString('sum(rate(HTTP_requests_total{job="backend"}[1m]))')
        $rpcQuery = [uri]::EscapeDataString('sum by(job,method)(rate(grpc_requests_total[1m]))')
        Invoke-RestMethod "http://127.0.0.1:19090/api/v1/query?query=$httpQuery" | ConvertTo-Json -Depth 20 | Set-Content -LiteralPath (Join-Path $evidenceDir 'http-rps.json') -Encoding utf8
        Invoke-RestMethod "http://127.0.0.1:19090/api/v1/query?query=$rpcQuery" | ConvertTo-Json -Depth 20 | Set-Content -LiteralPath (Join-Path $evidenceDir 'rpc-rps.json') -Encoding utf8
        Wait-Job $loadJob | Out-Null
        Receive-Job $loadJob -ErrorAction Stop | Out-Null
        if ($loadJob.State -ne 'Completed') { throw 'Application load failed' }
    }
    $step = 'sqlmap-and-local-recording'; Set-RunStatus $step 'running'
    Run-Compose run --rm -T tools /work/record.sh
    Set-RunStatus 'completed-unpublished' 'passed'
    Write-Output 'Checks complete. Review evidence, files and commit texts. No upload/push was performed.'
} catch {
    Set-RunStatus $step 'failed'
    Write-Error $_
} finally {
    if ($loadJob) { Stop-Job $loadJob -ErrorAction SilentlyContinue; Remove-Job $loadJob -Force -ErrorAction SilentlyContinue }
    Stop-Transcript | Out-Null
}
