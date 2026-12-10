package statusflow

import (
	"context"
	"errors"
	"github.com/freefsm-project/freefsm/internal/database"
	"io/fs"
	"testing"
)

func TestAtmoLifecycleAndAuditIntegration(t *testing.T) {
	db, company, admin, tech, customer := statusDB(t)
	ctx := context.Background()
	var workflow, operator, job int64
	mustScan(t, db.QueryRow(ctx, `INSERT INTO users(company_id,email,password_hash,name,role) VALUES($1,'operator@atmo.test','x','Оператор','dispatcher') RETURNING id`, company), &operator)
	mustScan(t, db.QueryRow(ctx, `INSERT INTO status_workflows(company_id,name,object_type) VALUES($1,'ATMO','job') RETURNING id`, company), &workflow)
	if _, err := db.Exec(ctx, `SELECT seed_atmo_job_categories($1)`, workflow); err != nil {
		t.Fatal(err)
	}
	ids := map[CategoryKey]int64{}
	for _, key := range PrimaryJobCategories() {
		var id int64
		mustScan(t, db.QueryRow(ctx, `SELECT id FROM statuses WHERE workflow_id=$1 AND category_key=$2 AND is_category_default`, workflow, key), &id)
		ids[key] = id
	}
	mustScan(t, db.QueryRow(ctx, `INSERT INTO jobs(company_id,customer_id,job_type,status_id) VALUES($1,$2,'Диагностика',$3) RETURNING id`, company, customer, ids[JobNew]), &job)
	svc := New(db)
	master := Actor{ID: tech, CompanyID: company, Role: "tech"}
	office := Actor{ID: operator, CompanyID: company, Role: "dispatcher"}
	if err := svc.TransitionJob(ctx, office, job, ids[JobAssigned]); !errors.Is(err, ErrAssignmentRequired) {
		t.Fatalf("assignment required: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO job_assignments(job_id,user_id) VALUES($1,$2)`, job, tech); err != nil {
		t.Fatal(err)
	}
	if err := svc.TransitionJob(ctx, master, job, ids[JobAssigned]); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("master cannot assign: %v", err)
	}
	if err := svc.TransitionJob(ctx, office, job, ids[JobAssigned]); err != nil {
		t.Fatal(err)
	}
	if err := svc.TransitionJob(ctx, master, job, ids[JobCompleted]); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("jump denied: %v", err)
	}
	if err := svc.TransitionJob(ctx, master, job, ids[JobCanceled]); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("master cancellation denied: %v", err)
	}
	for _, key := range []CategoryKey{JobAccepted, JobTravelTime, JobOnSite, JobInProgress, JobCompleted} {
		if err := svc.TransitionJob(ctx, master, job, ids[key]); err != nil {
			t.Fatalf("transition to %s: %v", key, err)
		}
	}
	if err := svc.TransitionJob(ctx, master, job, ids[JobCompleted]); err != nil {
		t.Fatalf("idempotent retry: %v", err)
	}
	if err := svc.TransitionJob(ctx, master, job, ids[JobAccepted]); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("terminal reopen denied: %v", err)
	}
	var logs int
	mustScan(t, db.QueryRow(ctx, `SELECT count(*) FROM activity_logs WHERE object_type='job' AND object_id=$1 AND action='status_transitioned'`, job), &logs)
	if logs != 6 {
		t.Fatalf("audit rows=%d, want six successful transitions only", logs)
	}
	if err := svc.TransitionJob(ctx, Actor{ID: admin, CompanyID: company, Role: "admin"}, job, ids[JobNew]); err != nil {
		t.Fatalf("manager recovery: %v", err)
	}
}

func TestAtmoStatusActorAndAssignmentGuardsIntegration(t *testing.T) {
	db, company, admin, tech, customer := statusDB(t)
	ctx := context.Background()
	var wf, job, assigned, accepted, rejected, canceled, completed, operator int64
	mustScan(t, db.QueryRow(ctx, `INSERT INTO status_workflows(company_id,name,object_type) VALUES($1,'ATMO','job') RETURNING id`, company), &wf)
	if _, err := db.Exec(ctx, `SELECT seed_atmo_job_categories($1)`, wf); err != nil {
		t.Fatal(err)
	}
	for key, dst := range map[string]*int64{"job:assigned": &assigned, "job:accepted": &accepted, "job:rejected": &rejected, "job:canceled": &canceled, "job:completed": &completed} {
		mustScan(t, db.QueryRow(ctx, `SELECT id FROM statuses WHERE workflow_id=$1 AND category_key=$2`, wf, key), dst)
	}
	mustScan(t, db.QueryRow(ctx, `INSERT INTO users(company_id,email,password_hash,name,role) VALUES($1,'op@atmo.test','x','Оператор','dispatcher') RETURNING id`, company), &operator)
	mustScan(t, db.QueryRow(ctx, `INSERT INTO jobs(company_id,customer_id,job_type,status_id) VALUES($1,$2,'Ремонт',$3) RETURNING id`, company, customer, assigned), &job)
	svc := New(db)
	master := Actor{ID: tech, CompanyID: company, Role: "tech"}
	if err := svc.TransitionJob(ctx, master, job, accepted); !errors.Is(err, ErrForbidden) {
		t.Fatalf("unassigned: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO job_assignments(job_id,user_id) VALUES($1,$2)`, job, tech); err != nil {
		t.Fatal(err)
	}
	if err := svc.TransitionJob(ctx, Actor{ID: tech, CompanyID: company, Role: "admin"}, job, completed); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("claimed admin role elevated persisted master: %v", err)
	}
	for _, actor := range []Actor{{ID: tech, CompanyID: company + 999, Role: "tech"}, {ID: admin + 999, CompanyID: company, Role: "admin"}} {
		if err := svc.TransitionJob(ctx, actor, job, accepted); !errors.Is(err, ErrForbidden) {
			t.Fatalf("spoofed/foreign/missing actor: %v", err)
		}
	}
	if _, err := db.Exec(ctx, `UPDATE users SET is_active=false WHERE id=$1`, tech); err != nil {
		t.Fatal(err)
	}
	if err := svc.TransitionJob(ctx, master, job, accepted); !errors.Is(err, ErrForbidden) {
		t.Fatalf("disabled master: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE users SET is_active=true WHERE id=$1`, tech); err != nil {
		t.Fatal(err)
	}
	if err := svc.TransitionJob(ctx, master, job, rejected); err != nil {
		t.Fatalf("master rejection: %v", err)
	}
	if err := svc.TransitionJob(ctx, Actor{ID: operator, CompanyID: company, Role: "dispatcher"}, job, canceled); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("rejected terminal: %v", err)
	}
	var count int
	mustScan(t, db.QueryRow(ctx, `SELECT count(*) FROM activity_logs WHERE object_type='job' AND object_id=$1 AND action='status_transitioned'`, job), &count)
	if count != 1 {
		t.Fatalf("failed guards wrote audit: %d", count)
	}
}

func TestAtmoMigrationPreservesHistoricalIDsAndCustomLabelsIntegration(t *testing.T) {
	db, company, _, _, customer := statusDB(t)
	ctx := context.Background()
	var wf, pending, newID, job int64
	mustScan(t, db.QueryRow(ctx, `INSERT INTO status_workflows(company_id,name,object_type) VALUES($1,'Legacy workflow','job') RETURNING id`, company), &wf)
	if _, err := db.Exec(ctx, `SELECT seed_atmo_job_categories($1)`, wf); err != nil {
		t.Fatal(err)
	}
	mustScan(t, db.QueryRow(ctx, `SELECT id FROM statuses WHERE workflow_id=$1 AND category_key='job:pending'`, wf), &pending)
	mustScan(t, db.QueryRow(ctx, `SELECT id FROM statuses WHERE workflow_id=$1 AND category_key='job:new'`, wf), &newID)
	if _, err := db.Exec(ctx, `UPDATE statuses SET name='Custom waiting name' WHERE id=$1`, pending); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE statuses SET name='New' WHERE id=$1`, newID); err != nil {
		t.Fatal(err)
	}
	mustScan(t, db.QueryRow(ctx, `INSERT INTO jobs(company_id,customer_id,job_type,status_id,notes,assignments,line_items) VALUES($1,$2,'Legacy',$3,'keep me','[{"name":"Former master"}]','[{"title":"Old item","quantity":2,"unit_price":10}]') RETURNING id`, company, customer, pending), &job)
	migration, err := fs.ReadFile(database.MigrationFS(), "055_atmo_job_lifecycle.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	var statusID int64
	var custom, newLabel, notes, assignments, items string
	mustScan(t, db.QueryRow(ctx, `SELECT status_id,notes,assignments::text,line_items::text FROM jobs WHERE id=$1`, job), &statusID, &notes, &assignments, &items)
	mustScan(t, db.QueryRow(ctx, `SELECT name FROM statuses WHERE id=$1`, pending), &custom)
	mustScan(t, db.QueryRow(ctx, `SELECT name FROM statuses WHERE id=$1`, newID), &newLabel)
	if statusID != pending || custom != "Custom waiting name" || newLabel != "Новый" || notes != "keep me" || assignments == "[]" || items == "[]" {
		t.Fatalf("migration changed historical data: %d %q %q %q %s %s", statusID, custom, newLabel, notes, assignments, items)
	}
	var count int
	mustScan(t, db.QueryRow(ctx, `SELECT count(DISTINCT category_key) FROM statuses WHERE workflow_id=$1`, wf), &count)
	if count != 10 {
		t.Fatalf("categories=%d, want nine primary and one legacy", count)
	}
}
