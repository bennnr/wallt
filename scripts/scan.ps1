param(
  [switch]$SkipBuild,
  [switch]$FailOnFindings
)

$ErrorActionPreference = "Continue"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$reportDir = Join-Path $root "docs\reports"
New-Item -ItemType Directory -Force -Path $reportDir | Out-Null

if (-not $SkipBuild) {
  Write-Host "Building images..." -ForegroundColor Cyan
  docker compose build api web bot
  if ($LASTEXITCODE -ne 0) { throw "docker compose build failed" }
}

$images = @("wallt-api:local", "wallt-web:local", "wallt-bot:local")
$images += @("wallt-cloudflared:local")
$images += @("alpine:3.22")
$failed = $false

foreach ($image in $images) {
  $safe = ($image -replace "[:/]", "-")
  $json = Join-Path $reportDir "trivy-$safe.json"
  $table = Join-Path $reportDir "trivy-$safe.txt"
  Write-Host "Scanning $image ..." -ForegroundColor Cyan

  docker run --rm `
    -v "/var/run/docker.sock:/var/run/docker.sock:ro" `
    -v "${reportDir}:/reports" `
    aquasec/trivy:latest image `
    --severity HIGH,CRITICAL `
    --no-progress `
    --format json `
    --output "/reports/trivy-$safe.json" `
    --exit-code 0 `
    $image | Out-Null

  $tableOutput = docker run --rm `
    -v "/var/run/docker.sock:/var/run/docker.sock:ro" `
    aquasec/trivy:latest image `
    --severity HIGH,CRITICAL `
    --no-progress `
    --format table `
    --exit-code 1 `
    $image 2>&1
  $tableOutput | Tee-Object -FilePath $table
  if ($LASTEXITCODE -ne 0) { $failed = $true }
}

Write-Host "Scanning source dependencies and secrets..." -ForegroundColor Cyan
docker run --rm `
  -v "${root}:/work:ro" `
  aquasec/trivy:latest fs `
  --scanners vuln,secret,misconfig `
  --severity HIGH,CRITICAL `
  --no-progress `
  --skip-dirs /work/web/node_modules `
  --skip-dirs /work/web/dist `
  --skip-dirs /work/.git `
  --skip-dirs /work/.tmp `
  --skip-files /work/list `
  --skip-files /work/.env `
  --skip-files /work/.env.example `
  --exit-code 1 `
  /work 2>&1 | Tee-Object -FilePath (Join-Path $reportDir "trivy-fs.txt")

if ($LASTEXITCODE -ne 0) { $failed = $true }

if ($FailOnFindings -and $failed) {
  Write-Error "HIGH/CRITICAL findings remain. Review docs/reports and docs/SECURITY.md."
  exit 1
}

Write-Host "Scan complete. Reports: docs\reports" -ForegroundColor Green
