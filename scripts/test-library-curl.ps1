param([string]$BaseUrl = 'http://localhost:28039')
$ErrorActionPreference = 'Stop'
if (-not ([Uri]$BaseUrl).IsLoopback) { throw 'Local test stack required' }
$taskDir = Join-Path $env:TEMP ('library-curl-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $taskDir | Out-Null
$script:count = 0
function Call-Api($Path, $Jar, $Method = 'GET', $Body = $null, $Expected = 200) {
    $script:count++
    $output = Join-Path $taskDir 'response.json'
    $arguments = @('-sS', '--max-time', '20', '-X', $Method, '-H', ('Origin: ' + $BaseUrl), '-b', $Jar, '-c', $Jar, '-o', $output, '-w', '%{http_code}', ($BaseUrl + '/api' + $Path))
    if ($null -ne $Body) {
        $inputFile = Join-Path $taskDir 'request.json'
        [IO.File]::WriteAllText($inputFile, ($Body | ConvertTo-Json -Compress), [Text.UTF8Encoding]::new($false))
        $arguments += @('-H', 'Content-Type: application/json', '--data-binary', ('@' + $inputFile))
    }
    $status = & curl.exe @arguments
    if ($LASTEXITCODE -ne 0 -or [int]$status -ne $Expected) { throw "$Method $Path expected $Expected actual $status" }
    Write-Host "PASS $Method $Path HTTP $status"
    return Get-Content -Raw -LiteralPath $output | ConvertFrom-Json
}
$jars = @((Join-Path $taskDir 'owner.cookies'), (Join-Path $taskDir 'viewer.cookies'))
foreach ($jar in $jars) {
    $suffix = [Guid]::NewGuid().ToString('N').Substring(0,12)
    $null = Call-Api '/register' $jar 'POST' @{email="library-$suffix@example.test"; username="library_$suffix"; password='LibraryTest123!'} 201
}
foreach ($list in @('watchlater', 'watched')) {
    $null = Call-Api "/me/library/lists/$list/9" $jars[0] 'PUT' @{saved=$true}
    $library = Call-Api '/me/library' $jars[0]
    if (9 -notin $library.$list) { throw "$list was not persisted" }
    $other = Call-Api '/me/library' $jars[1]
    if (9 -in $other.$list) { throw 'Account isolation failed' }
    $null = Call-Api "/me/library/lists/$list/9" $jars[0] 'PUT' @{saved=$false}
    $library = Call-Api '/me/library' $jars[0]
    if (9 -in $library.$list) { throw "$list was not removed" }
}
foreach ($jar in $jars) { $null = Call-Api '/logout' $jar 'POST' $null 204 }
Write-Host "PASS $script:count real curl requests: save, reload, remove, two-account isolation"
