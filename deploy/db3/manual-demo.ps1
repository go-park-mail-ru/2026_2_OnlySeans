param([ValidateSet('Prepare', 'Record', 'Play')][string]$Mode = 'Prepare')
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '../..')
$composeOptions = @('compose', '--env-file', '.env.db3', '-p', 'onlyseans-db3', '-f', 'docker-compose.yaml', '-f', 'deploy/db3/compose.yaml')
function Run-Compose {
    & docker @composeOptions @args
    if ($LASTEXITCODE -ne 0) { throw 'Docker Compose command failed.' }
}
& docker info --format '{{.ServerVersion}}'
if ($LASTEXITCODE -ne 0) { throw 'Start Docker Desktop and wait for Engine running, then retry.' }
if (-not (Test-Path -LiteralPath '.env.db3')) { throw 'The local .env.db3 is missing. Run deploy/db3/setup.ps1 first.' }
Run-Compose config --quiet
switch ($Mode) {
    'Prepare' {
        Run-Compose --profile dev up -d
        Run-Compose build tools
        $ready = $false
        for ($attempt=0; $attempt -lt 60; $attempt++) {
            try {
                foreach ($path in @('/api/search/films?q=matrix&limit=5', '/api/search/persons?q=matrix&limit=5')) {
                    $response = Invoke-WebRequest -UseBasicParsing -Uri ('http://127.0.0.1:18080' + $path) -TimeoutSec 6
                    if ($response.StatusCode -ne 200) { throw 'Search endpoint is not ready.' }
                }
                $ready = $true
                break
            } catch { Start-Sleep -Seconds 2 }
        }
        if (-not $ready) { throw 'The search API did not become ready. Send this terminal output for review.' }
        Run-Compose run --rm -T tools -c 'command -v sqlmap && command -v asciinema && bash -n /work/manual-record.sh && bash -n /work/sqlmap.sh'
        Write-Output 'READY. Start screen recording, then run manual-demo.ps1 Record.'
    }
    'Record' {
        if ([Console]::IsInputRedirected) { throw 'Use an interactive PowerShell terminal.' }
        Run-Compose run --rm tools /work/manual-record.sh
        Get-ChildItem -LiteralPath (Join-Path $PSScriptRoot 'evidence') -Filter 'sqlmap-manual-*.cast' | Sort-Object LastWriteTime -Descending | Select-Object -First 1 FullName, Length
    }
    'Play' {
        $recording = Get-ChildItem -LiteralPath (Join-Path $PSScriptRoot 'evidence') -Filter 'sqlmap-manual-*.cast' | Sort-Object LastWriteTime -Descending | Select-Object -First 1
        if (-not $recording) { throw 'No manual recording exists yet.' }
        Run-Compose run --rm --entrypoint asciinema tools play -s 0.5 ('/evidence/' + $recording.Name)
    }
}
