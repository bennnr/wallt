param(
  [string]$BaseUrl = "http://localhost:8088"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$backupDir = Join-Path $root "backups"
New-Item -ItemType Directory -Force -Path $backupDir | Out-Null

function Read-DotEnv([string]$path) {
  $map = @{}
  foreach ($line in Get-Content -LiteralPath $path) {
    $trim = $line.Trim()
    if (-not $trim -or $trim.StartsWith("#")) { continue }
    $idx = $trim.IndexOf("=")
    if ($idx -lt 1) { continue }
    $map[$trim.Substring(0, $idx).Trim()] = $trim.Substring($idx + 1).Trim()
  }
  return $map
}

$envMap = Read-DotEnv (Join-Path $root ".env")
$session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$loginBody = @{ email = $envMap["ADMIN_EMAIL"]; password = $envMap["ADMIN_PASSWORD"] } | ConvertTo-Json -Compress
Invoke-RestMethod -Uri "$BaseUrl/api/auth/login" -Method Post -ContentType "application/json" `
  -Body $loginBody -WebSession $session -TimeoutSec 30 | Out-Null

$stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$out = Join-Path $backupDir "wallt-$stamp.db"
Invoke-WebRequest -Uri "$BaseUrl/api/backup" -WebSession $session -OutFile $out -TimeoutSec 120
$size = (Get-Item -LiteralPath $out).Length
if ($size -lt 4096) { throw "backup looks empty: $out" }
Write-Host "Backup written: $out ($size bytes)" -ForegroundColor Green

Get-ChildItem -LiteralPath $backupDir -Filter "wallt-*.db" |
  Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-14) } |
  Remove-Item -Force
