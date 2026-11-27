$ErrorActionPreference = "Stop"

$env:GOCACHE = "D:\Leads Management\tmp\gocache"
$env:FIREBASE_PROJECT_ID = "leadpulse-local"
$env:FIREBASE_AUTH_EMULATOR_HOST = "127.0.0.1:9099"
$env:DATABASE_URL = "postgres://leadpulse_app:leadpulse_app_dev@localhost:5432/leadpulse?sslmode=disable"
$env:DATABASE_MIGRATE_URL = "postgres://leadpulse_owner:leadpulse_owner_dev@localhost:5432/leadpulse?sslmode=disable"
$env:REDIS_ADDR = "localhost:6379"
$env:API_ADDR = ":18080"
$env:INGEST_ADDR = ":18081"

Write-Host "1. Seeding Postgres + Firebase Auth Emulator..."
go run ./cmd/seed

Write-Host "2. Building api, ingest, and worker binaries..."
go build -o bin/api.exe ./cmd/api
go build -o bin/ingest.exe ./cmd/ingest
go build -o bin/worker.exe ./cmd/worker

$apiProc = Start-Process -FilePath ".\bin\api.exe" -PassThru -NoNewWindow
$ingProc = Start-Process -FilePath ".\bin\ingest.exe" -PassThru -NoNewWindow
$wrkProc = Start-Process -FilePath ".\bin\worker.exe" -PassThru -NoNewWindow

try {
  foreach ($port in @(18080, 18081)) {
    $ok = $false
    for ($i = 0; $i -lt 20; $i++) {
      try {
        $h = Invoke-RestMethod "http://127.0.0.1:$port/healthz" -TimeoutSec 2
        if ($h.status -eq "ok") { $ok = $true; break }
      } catch {}
      Start-Sleep -Milliseconds 500
    }
    if (-not $ok) { throw "Service on :$port failed healthz" }
  }

  $repLogin = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:9099/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=demo-local-api-key" -ContentType "application/json" -Body (@{ email = "rep1@leadpulse.local"; password = "Password123!"; returnSecureToken = $true } | ConvertTo-Json)
  $repHeaders = @{ Authorization = "Bearer $($repLogin.idToken)" }

  $admLogin = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:9099/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=demo-local-api-key" -ContentType "application/json" -Body (@{ email = "admin@leadpulse.local"; password = "Password123!"; returnSecureToken = $true } | ConvertTo-Json)
  $admHeaders = @{ Authorization = "Bearer $($admLogin.idToken)" }

  Write-Host "3. Testing cmd/ingest -> Redis Stream -> cmd/worker -> Postgres..."
  $evId = [guid]::NewGuid().ToString()
  $sessId = [guid]::NewGuid().ToString()
  $leadId = "01930000-0000-7000-8000-000000001001"
  $batchBody = @{
    events = @(
      @{
        event_id = $evId
        type = "lead.heartbeat"
        ts_client = (Get-Date).ToUniversalTime().ToString("o")
        session_id = $sessId
        entity = @{ type = "lead"; id = $leadId }
        props = @{ active = $true; interval_ms = 15000 }
      }
    )
  } | ConvertTo-Json -Depth 5

  $ingRes = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:18081/v1/events" -Headers $repHeaders -ContentType "application/json" -Body $batchBody
  if ($ingRes.accepted -ne 1) { throw "Expected accepted=1 from ingest" }

  $persisted = $false
  for ($i = 0; $i -lt 15; $i++) {
    Start-Sleep -Milliseconds 500
    $myData = Invoke-RestMethod -Method Get -Uri "http://127.0.0.1:18080/v1/privacy/my-tracking-data" -Headers $repHeaders
    if ($myData.daily_summary.Count -gt 0 -and $myData.daily_summary[0].active_ms -ge 15000) {
      $persisted = $true
      Write-Host "Worker persisted heartbeat active_ms=$($myData.daily_summary[0].active_ms)"
      break
    }
  }
  if (-not $persisted) { throw "Worker did not persist tracking heartbeat in time" }

  Write-Host "4. Testing AI next-action, analytics funnel, speed-to-lead, and audited rep activity..."
  $nba = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:18080/v1/ai/next-action/$leadId" -Headers $repHeaders
  Write-Host "Next action=$($nba.action) propensity=$($nba.propensity) policy=$($nba.policy_version)"

  $funnel = Invoke-RestMethod -Method Get -Uri "http://127.0.0.1:18080/v1/analytics/funnel" -Headers $admHeaders
  Write-Host "Funnel stages=$($funnel.stages.Count)"

  $speed = Invoke-RestMethod -Method Get -Uri "http://127.0.0.1:18080/v1/analytics/speed-to-lead" -Headers $admHeaders
  Write-Host "Speed-to-lead sample_size=$($speed.sample_size)"

  $repAct = Invoke-RestMethod -Method Get -Uri "http://127.0.0.1:18080/v1/analytics/reps/01930000-0000-7000-8000-000000000012/activity" -Headers $admHeaders
  if (-not $repAct.audited) { throw "Expected audited=true on rep activity view" }

  $audit = Invoke-RestMethod -Method Get -Uri "http://127.0.0.1:18080/v1/audit" -Headers $admHeaders
  $foundAudit = $audit.items | Where-Object { $_.action -eq "tracking.rep_activity_viewed" }
  if (-not $foundAudit) { throw "Expected tracking.rep_activity_viewed in audit_logs" }

  Write-Host "5. Testing webhooks, API keys, and lead privacy erasure (on fresh lead)..."
  $tmpLead = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:18080/v1/leads" -Headers $admHeaders -ContentType "application/json" -Body (@{ first_name = "Erase"; last_name = "Test"; email = "erase@example.com" } | ConvertTo-Json)
  $erased = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:18080/v1/privacy/leads/$($tmpLead.id)/erase" -Headers $admHeaders -ContentType "application/json" -Body "{}"
  if ($erased.status -ne "completed") { throw "Expected erasure status completed" }

  $keyRes = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:18080/v1/api-keys" -Headers $admHeaders -ContentType "application/json" -Body (@{ name = "CI Test Key" } | ConvertTo-Json)
  if (-not $keyRes.api_key.StartsWith("lp_live_")) { throw "Expected lp_live_ prefix" }

  $whRes = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:18080/v1/webhooks" -Headers $admHeaders -ContentType "application/json" -Body (@{ url = "https://example.com/hook"; events = @("lead.created") } | ConvertTo-Json)
  if (-not $whRes.secret.StartsWith("whsec_")) { throw "Expected whsec_ prefix" }

  Write-Host "FULL PHASE 2-4 E2E VERIFICATION PASSED"
} finally {
  foreach ($proc in @($apiProc, $ingProc, $wrkProc)) {
    if ($proc -and -not $proc.HasExited) {
      Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
    }
  }
}
