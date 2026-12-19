param(
  [Parameter(Mandatory = $true)][string]$BackupFile
)

$ErrorActionPreference = "Stop"
if (-not (Test-Path -LiteralPath $BackupFile)) { throw "Backup not found: $BackupFile" }
$root = Split-Path -Parent $PSScriptRoot
$backup = (Resolve-Path -LiteralPath $BackupFile).Path
$backupDir = Split-Path -Parent $backup
$backupName = Split-Path -Leaf $backup

Write-Host "Stopping api and bot..." -ForegroundColor Cyan
docker compose -f (Join-Path $root "docker-compose.yml") stop api bot

Write-Host "Restoring $backupName ..." -ForegroundColor Cyan
docker run --rm `
  -v wallt_wallt-data:/data `
  -v "${backupDir}:/backups:ro" `
  alpine:3.20 `
  sh -c "apk add --no-cache sqlite >/dev/null && sqlite3 /backups/$backupName \".restore '/data/wallt.db'\""

if ($LASTEXITCODE -ne 0) { throw "restore failed" }

Write-Host "Starting api and bot..." -ForegroundColor Cyan
docker compose -f (Join-Path $root "docker-compose.yml") start api bot
Write-Host "Restore complete." -ForegroundColor Green
