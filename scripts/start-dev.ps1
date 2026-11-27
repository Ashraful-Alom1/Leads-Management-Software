param(
  [string]$AdminEmails = $env:SEED_ADMIN_EMAIL
)

$ErrorActionPreference = "Stop"
$env:PATH += ";C:\Users\Ashraful Alom\AppData\Local\Programs\DockerDesktop\resources\bin;C:\Users\Ashraful Alom\go\bin"
$env:GOCACHE = "D:\Leads Management\tmp\gocache"

if (-not $AdminEmails) {
  $AdminEmails = "ashrafulalom12042002@gmail.com"
}

Write-Host "[1/5] Starting PostgreSQL & Redis via Docker Compose..." -ForegroundColor Cyan
docker compose up -d
if ($LASTEXITCODE -ne 0) {
  throw "Docker Desktop daemon is not running. Please open Docker Desktop first, then re-run scripts/start-dev.ps1."
}

Write-Host "[2/5] Waiting for PostgreSQL health..." -ForegroundColor Cyan
for ($i = 0; $i -lt 30; $i++) {
  docker exec leadpulse-postgres pg_isready -U leadpulse_owner -d leadpulse 2>$null | Out-Null
  if ($LASTEXITCODE -eq 0) { break }
  Start-Sleep -Seconds 1
}

Write-Host "[3/5] Applying Goose database migrations (00001..00007)..." -ForegroundColor Cyan
goose.exe -dir db/migrations postgres "postgres://leadpulse_owner:leadpulse_owner_dev@localhost:5432/leadpulse?sslmode=disable" up

Write-Host "[4/5] Seeding Enterprise tenant & provisioning admin(s): $AdminEmails" -ForegroundColor Cyan
$env:SEED_ADMIN_EMAIL = $AdminEmails
go run ./cmd/seed

Write-Host "[5/5] Launching API (:8080), Ingest (:8081), Worker, and Next.js (:3000) in separate terminals..." -ForegroundColor Green
Start-Process powershell -ArgumentList "-NoExit", "-Command", "cd '$PWD'; `$env:GOCACHE='D:\Leads Management\tmp\gocache'; go run ./cmd/api"
Start-Process powershell -ArgumentList "-NoExit", "-Command", "cd '$PWD'; `$env:GOCACHE='D:\Leads Management\tmp\gocache'; go run ./cmd/ingest"
Start-Process powershell -ArgumentList "-NoExit", "-Command", "cd '$PWD'; `$env:GOCACHE='D:\Leads Management\tmp\gocache'; go run ./cmd/worker"
Start-Process powershell -ArgumentList "-NoExit", "-Command", "cd '$PWD\web'; npm run dev"

Write-Host "LeadPulse started! Open http://localhost:3000" -ForegroundColor Green
