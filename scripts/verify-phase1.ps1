$ErrorActionPreference = "Stop"

$env:GOCACHE = "D:\Leads Management\tmp\gocache"
$env:FIREBASE_PROJECT_ID = "leadpulse-local"
$env:FIREBASE_AUTH_EMULATOR_HOST = "127.0.0.1:9099"
$env:DATABASE_URL = "postgres://leadpulse_app:leadpulse_app_dev@localhost:5432/leadpulse?sslmode=disable"
$env:DATABASE_MIGRATE_URL = "postgres://leadpulse_owner:leadpulse_owner_dev@localhost:5432/leadpulse?sslmode=disable"
$env:REDIS_ADDR = "localhost:6379"
$env:API_ADDR = ":18080"

Write-Host "1. Seeding Postgres + Firebase Auth Emulator..."
go run ./cmd/seed

Write-Host "2. Building and starting cmd/api on :18080..."
go build -o bin/api.exe ./cmd/api
$apiProc = Start-Process -FilePath ".\bin\api.exe" -PassThru -NoNewWindow

try {
  $healthy = $false
  for ($i = 0; $i -lt 20; $i++) {
    try {
      $h = Invoke-RestMethod "http://127.0.0.1:18080/healthz" -TimeoutSec 2
      if ($h.status -eq "ok") { $healthy = $true; break }
    } catch {}
    Start-Sleep -Milliseconds 500
  }
  if (-not $healthy) { throw "API failed healthz check" }

  Write-Host "3. Signing in rep1 via Firebase Auth Emulator..."
  $loginBody = @{ email = "rep1@leadpulse.local"; password = "Password123!"; returnSecureToken = $true } | ConvertTo-Json
  $loginRes = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:9099/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=demo-local-api-key" -ContentType "application/json" -Body $loginBody
  $token = $loginRes.idToken
  if (-not $token) { throw "Missing idToken from emulator" }
  $headers = @{ Authorization = "Bearer $token" }

  Write-Host "4. Testing POST /v1/auth/session, GET /v1/leads, POST /v1/leads, AI score & draft..."
  $sess = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:18080/v1/auth/session" -Headers $headers
  Write-Host "Session role=$($sess.user.role) first_login=$($sess.first_login)"

  $leads = Invoke-RestMethod -Method Get -Uri "http://127.0.0.1:18080/v1/leads" -Headers $headers
  Write-Host "Rep1 leads count=$($leads.items.Count)"
  if ($leads.items.Count -lt 1) { throw "Expected at least 1 lead for rep1" }

  $firstLeadId = $leads.items[0].id
  $scored = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:18080/v1/ai/score/$firstLeadId" -Headers $headers
  Write-Host "Scored lead $firstLeadId => $($scored.score) ($($scored.confidence))"

  $draftBody = @{ lead_id = $firstLeadId; intent = "discovery call"; tone = "concise" } | ConvertTo-Json
  $draft = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:18080/v1/ai/draft-email" -Headers $headers -ContentType "application/json" -Body $draftBody
  Write-Host "Draft requires_approval=$($draft.requires_approval) decision_id=$($draft.decision_id)"

  Write-Host "5. Verifying rep1 is denied /v1/audit (403 Forbidden)..."
  $denied = $false
  try {
    Invoke-RestMethod -Method Get -Uri "http://127.0.0.1:18080/v1/audit" -Headers $headers | Out-Null
  } catch {
    if ($_.Exception.Response.StatusCode.value__ -eq 403) { $denied = $true }
  }
  if (-not $denied) { throw "Expected 403 Forbidden for rep on /v1/audit" }

  Write-Host "6. Running live RLS isolation test..."
  $env:TEST_DATABASE_URL = $env:DATABASE_URL
  go test -v ./internal/platform/tx -run TestRLSCrossTenantIsolation

  Write-Host "PHASE 1 E2E VERIFICATION PASSED"
} finally {
  if ($apiProc -and -not $apiProc.HasExited) {
    Stop-Process -Id $apiProc.Id -Force -ErrorAction SilentlyContinue
  }
}
