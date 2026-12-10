package services_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/freefsm-project/freefsm/internal/database"
	"github.com/freefsm-project/freefsm/internal/services"
	"github.com/freefsm-project/freefsm/internal/settlement"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestFinanceExpenseAndDashboardIntegration(t *testing.T) {
	dsn := os.Getenv("FREEFSM_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set FREEFSM_TEST_DATABASE_URL to run PostgreSQL finance tests")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("finance_test_%d", time.Now().UnixNano())
	safe := pgx.Identifier{schema}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+safe); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(ctx, "DROP SCHEMA "+safe+" CASCADE") })
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	db, err := database.Connect(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(ctx, database.MigrationFS()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	companyA := createFinanceCompany(t, ctx, db.Pool, "alpha")
	companyB := createFinanceCompany(t, ctx, db.Pool, "beta")
	adminA := createFinanceUser(t, ctx, db.Pool, companyA, "finance-a@example.test", "admin")
	masterA := createFinanceUser(t, ctx, db.Pool, companyA, "master-a@example.test", "tech")
	adminB := createFinanceUser(t, ctx, db.Pool, companyB, "finance-b@example.test", "admin")
	var customerA, jobA, invoiceA, jobB int64
	if err = db.Pool.QueryRow(ctx, `INSERT INTO customers(company_id,display_name) VALUES($1,'Client A') RETURNING id`, companyA).Scan(&customerA); err != nil {
		t.Fatal(err)
	}
	if err = db.Pool.QueryRow(ctx, `INSERT INTO jobs(company_id,customer_id,job_type) VALUES($1,$2,'Repair') RETURNING id`, companyA, customerA).Scan(&jobA); err != nil {
		t.Fatal(err)
	}
	var customerB int64
	if err = db.Pool.QueryRow(ctx, `INSERT INTO customers(company_id,display_name) VALUES($1,'Client B') RETURNING id`, companyB).Scan(&customerB); err != nil {
		t.Fatal(err)
	}
	if err = db.Pool.QueryRow(ctx, `INSERT INTO jobs(company_id,customer_id,job_type) VALUES($1,$2,'Foreign repair') RETURNING id`, companyB, customerB).Scan(&jobB); err != nil {
		t.Fatal(err)
	}
	var invoiceWorkflow int64
	if err = db.Pool.QueryRow(ctx, `INSERT INTO status_workflows(company_id,name,object_type) VALUES($1,'Finance test invoices','invoice') RETURNING id`, companyA).Scan(&invoiceWorkflow); err != nil {
		t.Fatal(err)
	}
	statusTx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer statusTx.Rollback(ctx)
	var sentID int64
	for _, status := range []struct{ name, category string }{{"Черновик", "draft"}, {"Выставлен", "invoiced"}, {"Отправлен", "sent"}, {"Частично оплачен", "partially_paid"}, {"Оплачен", "paid"}, {"Аннулирован", "void"}} {
		var id int64
		if err = statusTx.QueryRow(ctx, `INSERT INTO statuses(company_id,workflow_id,name,category_key,category_order,is_category_default) VALUES($1,$2,$3,$4,1,true) RETURNING id`, companyA, invoiceWorkflow, status.name, "invoice:"+status.category).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if status.category == "sent" {
			sentID = id
		}
	}
	if err = statusTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = db.Pool.QueryRow(ctx, `INSERT INTO invoices(company_id,customer_id,job_id,status_id,invoice_number,title,invoice_date,due_date,line_items,tax_rate) VALUES($1,$2,$3,$4,1,'Computer repair',CURRENT_DATE,CURRENT_DATE,'[{"title":"Service","unit_price":100,"quantity":1}]','0') RETURNING id`, companyA, customerA, jobA, sentID).Scan(&invoiceA); err != nil {
		t.Fatal(err)
	}
	paymentSvc := settlement.New(db.Pool)
	today := time.Now().UTC().Format("2006-01-02")
	if _, err = paymentSvc.RecordPayment(ctx, settlement.Actor{ID: adminA, CompanyID: companyA, Role: "admin"}, settlement.RecordPaymentRequest{Operation: settlement.Operation{Key: "finance-test-payment"}, InvoiceID: invoiceA, AmountCents: 4000, Method: settlement.Cash, ReceivedDate: settlement.Date(today)}); err != nil {
		t.Fatalf("record existing payment: %v", err)
	}
	if _, err = paymentSvc.RecordPayment(ctx, settlement.Actor{ID: adminA, CompanyID: companyA, Role: "admin"}, settlement.RecordPaymentRequest{Operation: settlement.Operation{Key: "finance-test-overpayment"}, InvoiceID: invoiceA, AmountCents: 7000, Method: settlement.Cash, ReceivedDate: settlement.Date(today)}); err != nil {
		t.Fatalf("record overpayment: %v", err)
	}
	if _, err = paymentSvc.RefundCredit(ctx, settlement.Actor{ID: adminA, CompanyID: companyA, Role: "admin"}, settlement.RefundCreditRequest{Operation: settlement.Operation{Key: "finance-test-refund"}, CustomerID: customerA, AmountCents: 500, Method: settlement.Cash, EffectiveDate: settlement.Date(today), Reason: "Test refund"}); err != nil {
		t.Fatalf("refund credit: %v", err)
	}
	finance := services.NewFinanceService(db.Pool)
	actor := services.FinanceActor{ID: adminA, CompanyID: companyA, Role: "admin"}
	for _, req := range []services.CreateFinanceExpense{
		{Category: services.ExpenseMaterials, Amount: "10,00", PaidOn: today, Comment: "Cable", ResponsibleID: adminA, JobID: jobA},
		{Category: services.ExpenseMasterPayout, Amount: "5.00", PaidOn: today, Comment: "Visit payout", ResponsibleID: adminA, PayeeID: masterA, JobID: jobA},
	} {
		if _, err = finance.CreateExpense(ctx, actor, req); err != nil {
			t.Fatalf("create expense: %v", err)
		}
	}
	if _, err = finance.CreateExpense(ctx, services.FinanceActor{ID: adminB, CompanyID: companyB, Role: "admin"}, services.CreateFinanceExpense{Category: services.ExpenseOther, Amount: "1", PaidOn: today, ResponsibleID: adminA}); !errors.Is(err, services.ErrFinanceNotFound) {
		t.Fatalf("foreign responsible user accepted: %v", err)
	}
	if _, err = finance.CreateExpense(ctx, actor, services.CreateFinanceExpense{Category: services.ExpenseOther, Amount: "1", PaidOn: today, ResponsibleID: adminA, JobID: jobB}); !errors.Is(err, services.ErrFinanceNotFound) {
		t.Fatalf("foreign job accepted: %v", err)
	}
	if _, err = finance.CreateExpense(ctx, services.FinanceActor{ID: adminA, CompanyID: companyA, Role: "dispatcher"}, services.CreateFinanceExpense{Category: services.ExpenseOther, Amount: "1", PaidOn: today, ResponsibleID: adminA}); !errors.Is(err, services.ErrFinanceForbidden) {
		t.Fatalf("dispatcher finance write error=%v", err)
	}
	period, err := finance.PeriodBounds(ctx, actor, "day")
	if err != nil {
		t.Fatal(err)
	}
	overview, err := finance.Overview(ctx, actor, period)
	if err != nil {
		t.Fatal(err)
	}
	if overview.ReceiptsCents != 10500 || overview.ExpensesCents != 1500 || overview.MoneyResultCents != 9000 || overview.OutstandingCents != 0 {
		t.Fatalf("unexpected overview: %+v", overview)
	}
	if len(overview.DailyFlow) != 1 || overview.DailyFlow[0].ReceiptsCents != 10500 || overview.DailyFlow[0].ExpensesCents != 1500 {
		t.Fatalf("daily chart projection does not match actual aggregates: %+v", overview.DailyFlow)
	}
	if len(overview.Receipts) != 2 || overview.Receipts[0].JobID != jobA || overview.Receipts[1].JobID != jobA {
		t.Fatalf("payments not linked to source order: %+v", overview.Receipts)
	}
	if len(overview.Refunds) != 1 || overview.Refunds[0].AmountCents != 500 || overview.Refunds[0].Reason != "Test refund" {
		t.Fatalf("unexpected refund operation rows: %+v", overview.Refunds)
	}
	if len(overview.Payouts) != 1 || overview.Payouts[0].PayeeID != masterA || overview.Payouts[0].AmountCents != 500 {
		t.Fatalf("unexpected payout breakdown: %+v", overview.Payouts)
	}
	var expenseAudit int
	if err = db.Pool.QueryRow(ctx, `SELECT count(*) FROM activity_logs WHERE company_id=$1 AND actor_id=$2 AND action='finance_expense_recorded'`, companyA, adminA).Scan(&expenseAudit); err != nil || expenseAudit != 2 {
		t.Fatalf("expense audit count=%d err=%v", expenseAudit, err)
	}
	var expenseID int64
	if err = db.Pool.QueryRow(ctx, `SELECT id FROM finance_expenses WHERE company_id=$1 ORDER BY id LIMIT 1`, companyA).Scan(&expenseID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Pool.Exec(ctx, `UPDATE finance_expenses SET comment='tampered' WHERE id=$1`, expenseID); err == nil {
		t.Fatal("append-only expense was mutable")
	}
	if _, err = finance.Overview(ctx, services.FinanceActor{ID: adminA, CompanyID: companyB, Role: "admin"}, period); !errors.Is(err, services.ErrFinanceForbidden) {
		t.Fatalf("persisted company mismatch accepted: %v", err)
	}
	foreignOverview, err := finance.Overview(ctx, services.FinanceActor{ID: adminB, CompanyID: companyB, Role: "admin"}, period)
	if err != nil {
		t.Fatal(err)
	}
	if foreignOverview.ReceiptsCents != 0 || foreignOverview.ExpensesCents != 0 || foreignOverview.OutstandingCents != 0 {
		t.Fatalf("cross-tenant totals leaked: %+v", foreignOverview)
	}
	if len(foreignOverview.DailyFlow) != 1 || foreignOverview.DailyFlow[0].ReceiptsCents != 0 || foreignOverview.DailyFlow[0].ExpensesCents != 0 {
		t.Fatalf("cross-tenant chart data leaked: %+v", foreignOverview.DailyFlow)
	}
	week, err := finance.PeriodBounds(ctx, actor, "week")
	if err != nil {
		t.Fatal(err)
	}
	if days := int(week.End.Sub(week.Start).Hours() / 24); days != 7 {
		t.Fatalf("week span=%d days", days)
	}
	month, err := finance.PeriodBounds(ctx, actor, "month")
	if err != nil {
		t.Fatal(err)
	}
	if month.Start.Day() != 1 || month.End.Day() != 1 || month.Start.Month() == month.End.Month() {
		t.Fatalf("month boundaries wrong: %+v", month)
	}
	if _, err = db.Pool.Exec(ctx, `UPDATE users SET role='dispatcher' WHERE id=$1`, adminA); err != nil {
		t.Fatal(err)
	}
	if _, err = finance.PeriodBounds(ctx, actor, "day"); !errors.Is(err, services.ErrFinanceForbidden) {
		t.Fatalf("stale admin role accepted: %v", err)
	}
}

func createFinanceCompany(t *testing.T, ctx context.Context, p *pgxpool.Pool, slug string) int64 {
	t.Helper()
	var id int64
	if err := p.QueryRow(ctx, `INSERT INTO companies(name,slug) VALUES($1,$2) RETURNING id`, slug, slug).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `INSERT INTO company_settings(company_id,business_name,timezone) VALUES($1,$2,'UTC')`, id, slug); err != nil {
		t.Fatal(err)
	}
	return id
}
func createFinanceUser(t *testing.T, ctx context.Context, p *pgxpool.Pool, company int64, email, role string) int64 {
	t.Helper()
	var id int64
	if err := p.QueryRow(ctx, `INSERT INTO users(company_id,email,password_hash,name,role) VALUES($1,$2,'x',$2,$3) RETURNING id`, company, email, role).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
