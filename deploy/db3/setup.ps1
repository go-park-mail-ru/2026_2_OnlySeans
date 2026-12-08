$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '../..')
if ((Test-Path .env.db3) -or (Test-Path .redis-password)) { throw 'Local secrets already exist; preserve them.' }
function New-Secret {
    $bytes = New-Object byte[] 32
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    -join ($bytes | ForEach-Object { $_.ToString('x2') })
}
$owner = New-Secret
$app = New-Secret
$redis = New-Secret
$s3 = New-Secret
$lines = @(
    'DB_USER=db3_owner', "DB_PASSWORD=$owner", 'DB_NAME=onlyseans_db3',
    "DB3_APP_PASSWORD=$app", 'RUSTFS_ACCESS_KEY=db3-storage',
    "RUSTFS_SECRET_KEY=$s3", "REVIEWS_GRPC_TOKEN=$(New-Secret)",
    'S3_PUBLIC_ENDPOINT=http://localhost:28050'
)
[IO.File]::WriteAllText((Join-Path (Get-Location) '.env.db3'), ($lines -join "`n") + "`n")
[IO.File]::WriteAllText((Join-Path (Get-Location) '.redis-password'), $redis + "`n")
New-Item -ItemType Directory -Force deploy/db3/evidence | Out-Null
Write-Output 'Created local ignored secrets. Do not copy their values into recordings.'
