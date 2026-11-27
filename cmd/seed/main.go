package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/platform/config"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// Seed initializes deterministic local dev tenant, users, pipeline, stages, and sample leads.
func main() {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.DatabaseMigrateURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect db: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	tenantID := uuid.MustParse("01930000-0000-7000-8000-000000000001")
	adminID := uuid.MustParse("01930000-0000-7000-8000-000000000010")
	mgrID := uuid.MustParse("01930000-0000-7000-8000-000000000011")
	rep1ID := uuid.MustParse("01930000-0000-7000-8000-000000000012")
	rep2ID := uuid.MustParse("01930000-0000-7000-8000-000000000013")

	pipelineID := uuid.MustParse("01930000-0000-7000-8000-000000000100")
	stageNew := uuid.MustParse("01930000-0000-7000-8000-000000000101")
	stageContacted := uuid.MustParse("01930000-0000-7000-8000-000000000102")
	stageQualified := uuid.MustParse("01930000-0000-7000-8000-000000000103")
	stageProposal := uuid.MustParse("01930000-0000-7000-8000-000000000104")
	stageWon := uuid.MustParse("01930000-0000-7000-8000-000000000105")
	stageLost := uuid.MustParse("01930000-0000-7000-8000-000000000106")

	err = tx.RunInTenantTx(ctx, pool, tenantID, func(pgtx pgx.Tx) error {
		return seedTenantData(ctx, pgtx, tenantID, adminID, mgrID, rep1ID, rep2ID, pipelineID, stageNew, stageContacted, stageQualified, stageProposal, stageWon, stageLost)
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "seed failed: %v\n", err)
		os.Exit(1)
	}

	if cfg.FirebaseAuthEmulatorHost != "" {
		seedEmulatorUser(ctx, cfg.FirebaseAuthEmulatorHost, cfg.FirebaseProjectID, "demo-admin-uid", "admin@leadpulse.local", "Password123!", "Alex Morgan")
		seedEmulatorUser(ctx, cfg.FirebaseAuthEmulatorHost, cfg.FirebaseProjectID, "demo-mgr-uid", "manager@leadpulse.local", "Password123!", "Jordan Lee")
		seedEmulatorUser(ctx, cfg.FirebaseAuthEmulatorHost, cfg.FirebaseProjectID, "demo-rep1-uid", "rep1@leadpulse.local", "Password123!", "Sam Rivera")
		seedEmulatorUser(ctx, cfg.FirebaseAuthEmulatorHost, cfg.FirebaseProjectID, "demo-rep2-uid", "rep2@leadpulse.local", "Password123!", "Taylor Chen")
	}

	fmt.Println("Seed completed successfully.")
}

func seedTenantData(
	ctx context.Context,
	pgtx db.DBTX,
	tenantID, adminID, mgrID, rep1ID, rep2ID, pipelineID, stageNew, stageContacted, stageQualified, stageProposal, stageWon, stageLost uuid.UUID,
) error {
	_, err := pgtx.Exec(ctx, `
		INSERT INTO tenants (id, name, plan, region) VALUES ($1, 'Acme Revenue Corp', 'enterprise', 'us-east-1')
		ON CONFLICT (id) DO NOTHING
	`, tenantID)
	if err != nil {
		return err
	}

	users := []struct {
		id       uuid.UUID
		uid      string
		email    string
		fullName string
		role     string
	}{
		{adminID, "demo-admin-uid", "admin@leadpulse.local", "Alex Morgan", "admin"},
		{mgrID, "demo-mgr-uid", "manager@leadpulse.local", "Jordan Lee", "manager"},
		{rep1ID, "demo-rep1-uid", "rep1@leadpulse.local", "Sam Rivera", "rep"},
		{rep2ID, "demo-rep2-uid", "rep2@leadpulse.local", "Taylor Chen", "rep"},
	}
	if extraAdmin := os.Getenv("SEED_ADMIN_EMAIL"); extraAdmin != "" {
		for _, rawEmail := range strings.Split(extraAdmin, ",") {
			em := strings.ToLower(strings.TrimSpace(rawEmail))
			if em == "" {
				continue
			}
			users = append(users, struct {
				id       uuid.UUID
				uid      string
				email    string
				fullName string
				role     string
			}{
				id:       uuid.NewSHA1(uuid.NameSpaceURL, []byte("admin:"+em)),
				uid:      "invited:" + em,
				email:    em,
				fullName: "Invited Admin",
				role:     "admin",
			})
		}
	}
	for _, u := range users {
		_, err := pgtx.Exec(ctx, `
			INSERT INTO users (id, tenant_id, firebase_uid, email, full_name, role, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, true)
			ON CONFLICT (id) DO NOTHING
		`, u.id, tenantID, u.uid, u.email, u.fullName, u.role)
		if err != nil {
			return err
		}
	}

	_, err = pgtx.Exec(ctx, `
		INSERT INTO pipelines (id, tenant_id, name, is_default) VALUES ($1, $2, 'Default Sales Pipeline', true)
		ON CONFLICT (id) DO NOTHING
	`, pipelineID, tenantID)
	if err != nil {
		return err
	}

	stages := []struct {
		id     uuid.UUID
		name   string
		pos    int32
		isWon  bool
		isLost bool
	}{
		{stageNew, "New", 1, false, false},
		{stageContacted, "Contacted", 2, false, false},
		{stageQualified, "Qualified", 3, false, false},
		{stageProposal, "Proposal", 4, false, false},
		{stageWon, "Won", 5, true, false},
		{stageLost, "Lost", 6, false, true},
	}
	for _, st := range stages {
		_, err := pgtx.Exec(ctx, `
			INSERT INTO stages (id, tenant_id, pipeline_id, name, position, is_won, is_lost)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (id) DO NOTHING
		`, st.id, tenantID, pipelineID, st.name, st.pos, st.isWon, st.isLost)
		if err != nil {
			return err
		}
	}

	q := db.New(pgtx)

	// Seed Enterprise Fortune-500 sample accounts.
	accNvidia := uuid.MustParse("01930000-0000-7000-8000-000000003001")
	accMsft := uuid.MustParse("01930000-0000-7000-8000-000000003002")
	accGoogle := uuid.MustParse("01930000-0000-7000-8000-000000003003")
	accMeta := uuid.MustParse("01930000-0000-7000-8000-000000003004")
	sampleAccounts := []struct {
		id       uuid.UUID
		name     string
		domain   string
		industry string
		size     string
		arr      int64
		tier     string
		ter      string
	}{
		{accNvidia, "NVIDIA Corporation", "nvidia.com", "Semiconductors & AI Compute", "10,000+", 850000, "strategic", "NA-West"},
		{accMsft, "Microsoft Azure AI", "microsoft.com", "Cloud & Enterprise AI", "10,000+", 620000, "strategic", "NA-West"},
		{accGoogle, "Google Cloud Platform", "google.com", "Hyperscale Cloud", "10,000+", 540000, "strategic", "NA-West"},
		{accMeta, "Meta Platforms", "meta.com", "Consumer & AI Infrastructure", "10,000+", 410000, "enterprise", "Global"},
	}
	for _, a := range sampleAccounts {
		_, _ = pgtx.Exec(ctx, `
			INSERT INTO accounts (id, tenant_id, name, domain, industry, size_band, arr_usd, tier, territory, owner_id, health_score)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 92)
			ON CONFLICT (id) DO NOTHING
		`, a.id, tenantID, a.name, a.domain, a.industry, a.size, a.arr, a.tier, a.ter, rep1ID)
	}

	sampleLeads := []struct {
		id       uuid.UUID
		account  *uuid.UUID
		owner    uuid.UUID
		stage    uuid.UUID
		first    string
		last     string
		email    string
		phone    string
		company  string
		title    string
		dealUSD  int64
		priority string
		source   string
	}{
		{uuid.MustParse("01930000-0000-7000-8000-000000001001"), &accNvidia, rep1ID, stageProposal, "Maya", "Patel", "maya.patel@nvidia.com", "+14155550101", "NVIDIA Corporation", "VP Infrastructure Engineering", 420000, "critical", "web_form"},
		{uuid.MustParse("01930000-0000-7000-8000-000000001002"), &accMsft, rep1ID, stageQualified, "Liam", "O'Connor", "liam.oconnor@microsoft.com", "+14155550102", "Microsoft Azure AI", "Director of Revenue Ops", 285000, "high", "referral"},
		{uuid.MustParse("01930000-0000-7000-8000-000000001003"), &accGoogle, rep2ID, stageContacted, "Priya", "Nair", "priya.nair@google.com", "+14155550103", "Google Cloud Platform", "Staff Cloud Architect", 310000, "critical", "web_form"},
		{uuid.MustParse("01930000-0000-7000-8000-000000001004"), &accMeta, rep2ID, stageNew, "Marcus", "Vance", "mvance@meta.com", "+14155550104", "Meta Platforms", "Head of AI Partnerships", 195000, "high", "outbound"},
	}
	for _, l := range sampleLeads {
		var accPG pgtype.UUID
		if l.account != nil {
			accPG = pgtype.UUID{Bytes: *l.account, Valid: true}
		}
		_, err := pgtx.Exec(ctx, `
			INSERT INTO leads (id, tenant_id, account_id, owner_id, pipeline_id, stage_id, first_name, last_name, email, phone, company, job_title, deal_value_usd, priority, territory, source, status, sla_due_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, 'NA-West', $15, 'open', now() + interval '15 minutes')
			ON CONFLICT (id) DO NOTHING
		`, l.id, tenantID, accPG, l.owner, pipelineID, l.stage, l.first, l.last, l.email, l.phone, l.company, l.title, l.dealUSD, l.priority, l.source)
		if err != nil {
			return err
		}
		_ = q
	}

	// Default enterprise routing rule
	_, _ = pgtx.Exec(ctx, `
		INSERT INTO routing_rules (id, tenant_id, name, condition_field, condition_op, condition_value, target_strategy, sla_minutes, priority, is_active)
		VALUES ($1, $2, 'Strategic Deals >= $100k Fast-Track SLA', 'deal_value_usd', 'gte', '100000', 'round_robin', 5, 1, true)
		ON CONFLICT (id) DO NOTHING
	`, uuid.MustParse("01930000-0000-7000-8000-000000004001"), tenantID)

	_, _ = pgtx.Exec(ctx, `
		INSERT INTO tasks (id, tenant_id, lead_id, assignee_id, title, due_at, created_by)
		VALUES ($1, $2, $3, $4, 'Initial discovery call', now() + interval '30 minutes', $4)
		ON CONFLICT (id) DO NOTHING
	`, uuid.MustParse("01930000-0000-7000-8000-000000002001"), tenantID, uuid.MustParse("01930000-0000-7000-8000-000000001001"), pgtype.UUID{Bytes: rep1ID, Valid: true})
	return nil
}

func seedEmulatorUser(ctx context.Context, host, projectID, localID, email, password, displayName string) {
	url := fmt.Sprintf("http://%s/identitytoolkit.googleapis.com/v1/projects/%s/accounts", host, projectID)
	body, _ := json.Marshal(map[string]any{
		"localId":     localID,
		"email":       email,
		"password":    password,
		"displayName": displayName,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer owner")
	resp, err := http.DefaultClient.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}
