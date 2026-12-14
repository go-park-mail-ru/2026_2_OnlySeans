param(
    [string]$BaseUrl = 'http://localhost:28039',
    [string]$FixturePath = (Join-Path $env:TEMP 'onlyseans-profile-privacy-e2e/latest-fixture.json')
)

$ErrorActionPreference = 'Stop'
if (-not ([Uri]$BaseUrl).IsLoopback) { throw 'Use an isolated local test stack, not a working server.' }
$fixture = Get-Content -Raw -LiteralPath $FixturePath | ConvertFrom-Json
if ($fixture.base.TrimEnd('/') -ne $BaseUrl.TrimEnd('/')) { throw 'Fixture origin does not match BaseUrl.' }
$testDir = Join-Path $env:TEMP ('onlyseans-privacy-curl-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $testDir | Out-Null
$ownerJar = Join-Path $testDir 'owner.cookies'
$viewerJar = Join-Path $testDir 'viewer.cookies'
$script:requestCount = 0
$script:assertionCount = 0

function Assert-Check([bool]$Condition, [string]$Message) {
    if (-not $Condition) { throw $Message }
    $script:assertionCount++
    Write-Host ('PASS ' + $Message)
}

function Invoke-CurlCheck {
    param([string]$Path, [string]$Method = 'GET', [string]$Jar, $Body = $null,
          [int]$Expected = 200, [string]$Origin = $BaseUrl)
    $script:requestCount++
    $prefix = Join-Path $testDir ([string]$script:requestCount)
    $arguments = @('--silent', '--show-error', '--max-time', '20', '--request', $Method,
        '--url', ($BaseUrl.TrimEnd('/') + '/api' + $Path), '--header', ('Origin: ' + $Origin),
        '--dump-header', ($prefix + '.headers'), '--output', ($prefix + '.body'), '--write-out', '%{http_code}')
    if ($Jar) {
        if (Test-Path -LiteralPath $Jar) { $arguments += @('--cookie', $Jar) }
        $arguments += @('--cookie-jar', $Jar)
    }
    if ($null -ne $Body) {
        [IO.File]::WriteAllText(($prefix + '.request'), ($Body | ConvertTo-Json -Compress -Depth 10), [Text.UTF8Encoding]::new($false))
        $arguments += @('--header', 'Content-Type: application/json', '--data-binary', ('@' + $prefix + '.request'))
    }
    $actual = & curl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw ('curl transport failure: ' + $Method + ' ' + $Path) }
    if ([int]$actual -ne $Expected) { throw ('HTTP mismatch: {0} {1}, expected {2}, actual {3}' -f $Method, $Path, $Expected, $actual) }
    Write-Host ('PASS {0} {1}: expected {2}, actual {3}' -f $Method, $Path, $Expected, $actual)
    $raw = [IO.File]::ReadAllText($prefix + '.body')
    $headers = [IO.File]::ReadAllText($prefix + '.headers')
    $data = $null
    if ($raw -and $headers -match '(?im)^Content-Type: application/json') { $data = $raw | ConvertFrom-Json }
    return [pscustomobject]@{ Data = $data; Raw = $raw; Headers = $headers; Status = [int]$actual }
}

function Assert-ProfileIdentity($Result) {
    $unexpected = @($Result.Data.PSObject.Properties.Name | Where-Object { $_ -notin @('id', 'username', 'avatar_filename', 'is_private') })
    Assert-Check ($unexpected.Count -eq 0) 'Visitor identity contains only explicitly allowed fields'
    Assert-Check ($Result.Headers -match '(?im)^Cache-Control:.*no-store') 'Profile response disables storage in HTTP caches'
    Assert-Check ($Result.Headers -match '(?im)^Vary:.*Cookie') 'Profile response varies by session cookie'
}

$ownerId = [long]$fixture.owner.id
$viewerId = [long]$fixture.viewer.id
$profile = '/users/' + $ownerId + '/profile'
$sections = @('reviews', 'ratings', 'favorites', 'watched', 'watch-later')
$totals = @{}
$originalOwnerPrivacy = $null
$originalViewerPrivacy = $null

try {
    $null = Invoke-CurlCheck '/login' -Method POST -Jar $ownerJar -Body @{ email = $fixture.owner.email; password = $fixture.password }
    $null = Invoke-CurlCheck '/login' -Method POST -Jar $viewerJar -Body @{ email = $fixture.viewer.email; password = $fixture.password }
    $owner = Invoke-CurlCheck '/authorised' -Jar $ownerJar
    $viewer = Invoke-CurlCheck '/authorised' -Jar $viewerJar
    Assert-Check ($owner.Data.user.id -eq $ownerId -and $viewer.Data.user.id -eq $viewerId) 'Cookie jars authenticate two different intended accounts'
    $originalOwnerPrivacy = (Invoke-CurlCheck '/me/profile/privacy' -Jar $ownerJar).Data.is_private
    $originalViewerPrivacy = (Invoke-CurlCheck '/me/profile/privacy' -Jar $viewerJar).Data.is_private
    $null = Invoke-CurlCheck '/me/profile/privacy' -Method PUT -Jar $ownerJar -Body @{ is_private = $false }
    $identity = Invoke-CurlCheck $profile -Jar $viewerJar
    Assert-ProfileIdentity $identity
    Assert-Check (-not $identity.Data.is_private) 'Visitor sees the public profile state'
    $ratings = (Invoke-CurlCheck ($profile + '/ratings?limit=100') -Jar $ownerJar).Data.entries
    $ownerScores = @{}
    foreach ($entry in $ratings) { $ownerScores[[string]$entry.film.id] = $entry.film.score }
    foreach ($section in $sections) {
        $first = Invoke-CurlCheck ($profile + '/' + $section + '?limit=1&offset=0') -Jar $viewerJar
        $second = Invoke-CurlCheck ($profile + '/' + $section + '?limit=1&offset=1') -Jar $viewerJar
        Assert-Check ($first.Data.total -ge 2 -and $first.Data.entries.Count -eq 1 -and $second.Data.entries.Count -eq 1) ($section + ': actual populated data and page limits')
        Assert-Check ($first.Data.entries[0].film.id -ne $second.Data.entries[0].film.id) ($section + ': pagination does not repeat films')
        Assert-Check ($first.Data.entries[0].film.score -eq $ownerScores[[string]$first.Data.entries[0].film.id]) ($section + ': film score belongs to the profile owner')
        Assert-Check ($first.Raw -notmatch '"(?:email|password|password_hash|role|session_id|push_subscriptions)"\s*:') ($section + ': no personal or service fields')
        Assert-Check ($first.Headers -match '(?im)^Cache-Control:.*no-store') ($section + ': HTTP cache disabled')
        $totals[$section] = $first.Data.total
    }
    $null = Invoke-CurlCheck '/me/profile/privacy' -Method PUT -Jar $ownerJar -Body @{ is_private = $true }
    $identity = Invoke-CurlCheck $profile -Jar $viewerJar
    Assert-ProfileIdentity $identity
    Assert-Check ([bool]$identity.Data.is_private) 'Visitor sees the closed profile state without section contents or counters'
    foreach ($section in $sections) {
        $denied = Invoke-CurlCheck ($profile + '/' + $section + '?viewer_id=' + $ownerId) -Jar $viewerJar -Expected 403
        Assert-Check ($denied.Data.PSObject.Properties.Name.Count -eq 1 -and $null -ne $denied.Data.error) ($section + ': closed response contains only an error')
        $own = Invoke-CurlCheck ($profile + '/' + $section) -Jar $ownerJar
        Assert-Check ($own.Data.total -eq $totals[$section]) ($section + ': owner retains all data while private')
    }
    $own = Invoke-CurlCheck '/me/profile' -Jar $ownerJar
    Assert-Check ($own.Data.user.id -eq $ownerId -and $null -ne $own.Data.user.email) 'Own profile retains owner-only fields'
    $null = Invoke-CurlCheck $profile -Expected 401
    $null = Invoke-CurlCheck ($profile + '/reviews') -Expected 401
    $null = Invoke-CurlCheck '/me/profile/privacy' -Method PUT -Body @{ is_private = $false } -Expected 401
    $null = Invoke-CurlCheck '/users/9223372036854775807/profile' -Jar $viewerJar -Expected 404
    $null = Invoke-CurlCheck '/users/invalid/profile' -Jar $viewerJar -Expected 400
    $null = Invoke-CurlCheck ($profile + '/ratings?limit=101') -Jar $ownerJar -Expected 400
    $null = Invoke-CurlCheck ($profile + '/ratings?offset=-1') -Jar $ownerJar -Expected 400
    $null = Invoke-CurlCheck ($profile + '/email') -Jar $ownerJar -Expected 400
    $null = Invoke-CurlCheck '/me/profile/privacy' -Method PUT -Jar $ownerJar -Body @{ is_private = $false } -Origin 'https://untrusted.example' -Expected 403
    $null = Invoke-CurlCheck ('/me/profile/privacy?owner_id=' + $ownerId) -Method PUT -Jar $viewerJar -Body @{ is_private = $false; viewer_id = $ownerId; owner_id = $ownerId }
    Assert-Check ([bool](Invoke-CurlCheck '/me/profile/privacy' -Jar $ownerJar).Data.is_private) 'Browser-supplied owner/viewer IDs do not change another account privacy'
    $null = Invoke-CurlCheck ('/users/' + $ownerId + '/library/lists/favorite/' + $fixture.film) -Method PUT -Jar $viewerJar -Body @{ saved = $false } -Expected 404
    $published = Invoke-CurlCheck ('/films/' + $fixture.film + '/reviews?limit=100')
    Assert-Check (@($published.Data.reviews | Where-Object author_id -eq $ownerId).Count -gt 0) 'Published film reviews remain visible after profile closure'
    $null = Invoke-CurlCheck '/logout' -Method POST -Jar $ownerJar -Expected 204
    $null = Invoke-CurlCheck '/login' -Method POST -Jar $ownerJar -Body @{ email = $fixture.owner.email; password = $fixture.password }
    Assert-Check ([bool](Invoke-CurlCheck '/me/profile/privacy' -Jar $ownerJar).Data.is_private) 'Privacy setting survives logout and login'
    $null = Invoke-CurlCheck '/me/profile/privacy' -Method PUT -Jar $ownerJar -Body @{ is_private = $false }
    foreach ($section in $sections) {
        $opened = Invoke-CurlCheck ($profile + '/' + $section) -Jar $viewerJar
        Assert-Check ($opened.Data.total -eq $totals[$section]) ($section + ': visitor access restored after reopening')
    }
}
finally {
    if ($null -ne $originalOwnerPrivacy) { $null = Invoke-CurlCheck '/me/profile/privacy' -Method PUT -Jar $ownerJar -Body @{ is_private = [bool]$originalOwnerPrivacy } }
    if ($null -ne $originalViewerPrivacy) { $null = Invoke-CurlCheck '/me/profile/privacy' -Method PUT -Jar $viewerJar -Body @{ is_private = [bool]$originalViewerPrivacy } }
    foreach ($jar in @($ownerJar, $viewerJar)) {
        if (Test-Path -LiteralPath $jar) { $null = Invoke-CurlCheck '/logout' -Method POST -Jar $jar -Expected 204 }
    }
}

Write-Host ('PASS: {0} real curl.exe requests; {1} content/header assertions; initial settings restored; test sessions logged out.' -f $script:requestCount, $script:assertionCount)
