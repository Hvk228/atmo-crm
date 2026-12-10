package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrFinanceForbidden = errors.New("finance access forbidden")
	ErrInvalidExpense   = errors.New("invalid finance expense")
	ErrFinanceNotFound  = errors.New("finance object not found")
)

const (
	ExpenseMaterials    = "materials"
	ExpenseMasterPayout = "master_payout"
	ExpenseTransport    = "transport"
	ExpenseAdvertising  = "advertising"
	ExpenseTools        = "tools_equipment"
	ExpenseOther        = "other"
)

type FinanceActor struct {
	ID, CompanyID int64
	Role          string
}
type FinanceService struct {
	db  *pgxpool.Pool
	now func() time.Time
}

func NewFinanceService(db *pgxpool.Pool) *FinanceService {
	return &FinanceService{db: db, now: time.Now}
}

type FinancePeriod struct{ Start, End time.Time } // [Start, End)
type FinanceOverview struct {
	Period                                                           FinancePeriod
	ReceiptsCents, ExpensesCents, MoneyResultCents, OutstandingCents int64
	Categories                                                       []FinanceCategoryTotal
	DailyFlow                                                        []FinanceDailyFlow
	Payouts                                                          []FinancePayoutTotal
	Expenses                                                         []FinanceExpense
	Receipts                                                         []FinanceReceipt
	Refunds                                                          []FinanceRefund
}
type FinanceDailyFlow struct {
	Date                         time.Time
	ReceiptsCents, ExpensesCents int64
}
type FinanceCategoryTotal struct {
	Category    string
	AmountCents int64
}
type FinancePayoutTotal struct {
	PayeeID     int64
	PayeeName   string
	AmountCents int64
}
type FinanceExpense struct {
	ID, JobID, ResponsibleID, PayeeID                               int64
	Category, Comment, PaidOn, ResponsibleName, PayeeName, JobTitle string
	AmountCents                                                     int64
}
type FinanceReceipt struct {
	ID, InvoiceID, JobID                                  int64
	PaymentID, Method, Customer, InvoiceTitle, ReceivedOn string
	AmountCents                                           int64
}
type FinanceRefund struct {
	ID, Method, Customer, EffectiveOn, Reason string
	AmountCents                              int64
}
type FinanceUserOption struct {
	ID         int64
	Name, Role string
}
type FinanceJobOption struct {
	ID    int64
	Title string
}

type CreateFinanceExpense struct {
	Category, Amount, PaidOn, Comment string
	ResponsibleID, PayeeID, JobID     int64
}

func (s *FinanceService) PeriodBounds(ctx context.Context, actor FinanceActor, key string) (FinancePeriod, error) {
	if err := s.authorize(ctx, actor); err != nil {
		return FinancePeriod{}, err
	}
	var timezone string
	if err := s.db.QueryRow(ctx, `SELECT timezone FROM company_settings WHERE company_id=$1`, actor.CompanyID).Scan(&timezone); err != nil {
		return FinancePeriod{}, err
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return FinancePeriod{}, err
	}
	now := s.now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	var end time.Time
	switch key {
	case "day":
		end = start.AddDate(0, 0, 1)
	case "week":
		weekday := int(start.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		start = start.AddDate(0, 0, -(weekday - 1))
		end = start.AddDate(0, 0, 7)
	case "month":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		end = start.AddDate(0, 1, 0)
	default:
		return FinancePeriod{}, ErrInvalidExpense
	}
	return FinancePeriod{Start: start, End: end}, nil
}

func (s *FinanceService) Options(ctx context.Context, actor FinanceActor) ([]FinanceUserOption, []FinanceJobOption, error) {
	if err := s.authorize(ctx, actor); err != nil {
		return nil, nil, err
	}
	users := make([]FinanceUserOption, 0)
	rows, err := s.db.Query(ctx, `SELECT id,name,role FROM users WHERE company_id=$1 AND is_active ORDER BY name,id`, actor.CompanyID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x FinanceUserOption
		if err = rows.Scan(&x.ID, &x.Name, &x.Role); err != nil {
			return nil, nil, err
		}
		users = append(users, x)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	jobs := make([]FinanceJobOption, 0)
	jrows, err := s.db.Query(ctx, `SELECT id,job_type FROM jobs WHERE company_id=$1 ORDER BY created_at DESC,id DESC LIMIT 500`, actor.CompanyID)
	if err != nil {
		return nil, nil, err
	}
	defer jrows.Close()
	for jrows.Next() {
		var x FinanceJobOption
		if err = jrows.Scan(&x.ID, &x.Title); err != nil {
			return nil, nil, err
		}
		jobs = append(jobs, x)
	}
	return users, jobs, jrows.Err()
}

func (s *FinanceService) CreateExpense(ctx context.Context, actor FinanceActor, req CreateFinanceExpense) (int64, error) {
	if err := s.authorize(ctx, actor); err != nil {
		return 0, err
	}
	amount, err := parseFinanceAmount(req.Amount)
	if err != nil || amount <= 0 {
		return 0, ErrInvalidExpense
	}
	if !validExpenseCategory(req.Category) || req.ResponsibleID <= 0 {
		return 0, ErrInvalidExpense
	}
	paidOn, err := time.Parse("2006-01-02", strings.TrimSpace(req.PaidOn))
	if err != nil {
		return 0, ErrInvalidExpense
	}
	if len(strings.TrimSpace(req.Comment)) > 4000 {
		return 0, ErrInvalidExpense
	}
	if req.Category == ExpenseMasterPayout {
		if req.PayeeID <= 0 {
			return 0, ErrInvalidExpense
		}
	} else if req.PayeeID != 0 {
		return 0, ErrInvalidExpense
	}
	if req.JobID < 0 {
		return 0, ErrInvalidExpense
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var timezone string
	if err = tx.QueryRow(ctx, `SELECT timezone FROM company_settings WHERE company_id=$1`, actor.CompanyID).Scan(&timezone); err != nil {
		return 0, err
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return 0, fmt.Errorf("company timezone: %w", err)
	}
	// Compare calendar dates in the configured company time zone.
	if paidOn.Format("2006-01-02") > s.now().In(loc).Format("2006-01-02") {
		return 0, ErrInvalidExpense
	}
	var responsibleRole string
	if err = tx.QueryRow(ctx, `SELECT role FROM users WHERE id=$1 AND company_id=$2 AND is_active`, req.ResponsibleID, actor.CompanyID).Scan(&responsibleRole); err != nil {
		return 0, ErrFinanceNotFound
	}
	if req.Category == ExpenseMasterPayout {
		var role string
		if err = tx.QueryRow(ctx, `SELECT role FROM users WHERE id=$1 AND company_id=$2 AND is_active`, req.PayeeID, actor.CompanyID).Scan(&role); err != nil {
			return 0, ErrFinanceNotFound
		}
		if role != "tech" && role != "technician" {
			return 0, ErrInvalidExpense
		}
	}
	var job *int64
	if req.JobID > 0 {
		var found int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE id=$1 AND company_id=$2`, req.JobID, actor.CompanyID).Scan(&found); err != nil {
			return 0, err
		}
		if found != 1 {
			return 0, ErrFinanceNotFound
		}
		job = &req.JobID
	}
	var payee *int64
	if req.PayeeID > 0 {
		payee = &req.PayeeID
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO finance_expenses(company_id,category,amount_cents,paid_on,comment,responsible_user_id,payee_user_id,job_id,created_by_user_id)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, actor.CompanyID, req.Category, amount, paidOn, strings.TrimSpace(req.Comment), req.ResponsibleID, payee, job, actor.ID).Scan(&id)
	if err != nil {
		return 0, err
	}
	metadata, _ := json.Marshal(map[string]any{"category": req.Category, "amount_cents": amount, "paid_on": req.PaidOn, "job_id": job, "payee_user_id": payee})
	_, err = tx.Exec(ctx, `INSERT INTO activity_logs(company_id,actor_id,action,object_type,object_id,metadata) VALUES($1,$2,'finance_expense_recorded','finance_expense',$3,$4::jsonb)`, actor.CompanyID, actor.ID, id, string(metadata))
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *FinanceService) Overview(ctx context.Context, actor FinanceActor, period FinancePeriod) (FinanceOverview, error) {
	out := FinanceOverview{Period: period, Categories: []FinanceCategoryTotal{}, Payouts: []FinancePayoutTotal{}, Expenses: []FinanceExpense{}, Receipts: []FinanceReceipt{}, Refunds: []FinanceRefund{}}
	if err := s.authorize(ctx, actor); err != nil {
		return out, err
	}
	if period.Start.IsZero() || period.End.IsZero() || !period.Start.Before(period.End) {
		return out, ErrInvalidExpense
	}
	start, end := period.Start.Format("2006-01-02"), period.End.Format("2006-01-02")
	if err := s.db.QueryRow(ctx, `SELECT coalesce(sum(p.amount_cents),0) - coalesce((SELECT sum(f.amount_cents) FROM credit_refunds f WHERE f.company_id=$1 AND f.effective_date >= $2::date AND f.effective_date < $3::date
	AND NOT EXISTS(SELECT 1 FROM settlement_reversals r WHERE r.operation_type='credit_refund' AND r.operation_id=f.id)),0) FROM invoice_payments p JOIN invoices i ON i.id=p.invoice_id AND i.company_id=p.company_id
WHERE p.company_id=$1 AND p.received_date >= $2::date AND p.received_date < $3::date AND i.conversion_hidden_at IS NULL
AND NOT EXISTS(SELECT 1 FROM settlement_reversals r WHERE r.operation_type='payment' AND r.operation_id=p.id)`, actor.CompanyID, start, end).Scan(&out.ReceiptsCents); err != nil {
		return out, err
	}
	if err := s.db.QueryRow(ctx, `SELECT coalesce(sum(amount_cents),0) FROM finance_expenses WHERE company_id=$1 AND paid_on >= $2::date AND paid_on < $3::date`, actor.CompanyID, start, end).Scan(&out.ExpensesCents); err != nil {
		return out, err
	}
	out.MoneyResultCents = out.ReceiptsCents - out.ExpensesCents
	rows, err := s.db.Query(ctx, `SELECT category,sum(amount_cents) FROM finance_expenses WHERE company_id=$1 AND paid_on >= $2::date AND paid_on < $3::date GROUP BY category ORDER BY category`, actor.CompanyID, start, end)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var x FinanceCategoryTotal
		if err = rows.Scan(&x.Category, &x.AmountCents); err != nil {
			rows.Close()
			return out, err
		}
		out.Categories = append(out.Categories, x)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	// Additive chart projection; never used for overview totals or reconciliation.
	rows, err = s.db.Query(ctx, `WITH days AS (
		SELECT series_date::date AS flow_date
		FROM generate_series($2::date, ($3::date - 1), interval '1 day') AS series(series_date)
	), receipts AS (
		SELECT p.received_date AS flow_date, sum(p.amount_cents) AS amount
		FROM invoice_payments p
		JOIN invoices i ON i.id=p.invoice_id AND i.company_id=p.company_id
		WHERE p.company_id=$1 AND p.received_date >= $2::date AND p.received_date < $3::date
			AND i.conversion_hidden_at IS NULL
			AND NOT EXISTS(SELECT 1 FROM settlement_reversals x WHERE x.operation_type='payment' AND x.operation_id=p.id)
		GROUP BY p.received_date
	), refunds AS (
		SELECT f.effective_date AS flow_date, sum(f.amount_cents) AS amount
		FROM credit_refunds f
		WHERE f.company_id=$1 AND f.effective_date >= $2::date AND f.effective_date < $3::date
			AND NOT EXISTS(SELECT 1 FROM settlement_reversals x WHERE x.operation_type='credit_refund' AND x.operation_id=f.id)
		GROUP BY f.effective_date
	), expenses AS (
		SELECT e.paid_on AS flow_date, sum(e.amount_cents) AS amount
		FROM finance_expenses e
		WHERE e.company_id=$1 AND e.paid_on >= $2::date AND e.paid_on < $3::date
		GROUP BY e.paid_on
	)
	SELECT days.flow_date, coalesce(receipts.amount,0)-coalesce(refunds.amount,0), coalesce(expenses.amount,0)
	FROM days
	LEFT JOIN receipts USING(flow_date)
	LEFT JOIN refunds USING(flow_date)
	LEFT JOIN expenses USING(flow_date)
	ORDER BY days.flow_date`, actor.CompanyID, start, end)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var x FinanceDailyFlow
		if err = rows.Scan(&x.Date, &x.ReceiptsCents, &x.ExpensesCents); err != nil {
			rows.Close()
			return out, err
		}
		out.DailyFlow = append(out.DailyFlow, x)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	rows, err = s.db.Query(ctx, `SELECT e.payee_user_id,coalesce(u.name,'Сотрудник #' ||e.payee_user_id::text),sum(e.amount_cents)
FROM finance_expenses e LEFT JOIN users u ON u.id=e.payee_user_id AND u.company_id=e.company_id
WHERE e.company_id=$1 AND e.category='master_payout' AND e.paid_on >= $2::date AND e.paid_on < $3::date
GROUP BY e.payee_user_id,u.name ORDER BY sum(e.amount_cents) DESC,coalesce(u.name,'')`, actor.CompanyID, start, end)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var x FinancePayoutTotal
		if err = rows.Scan(&x.PayeeID, &x.PayeeName, &x.AmountCents); err != nil {
			rows.Close()
			return out, err
		}
		out.Payouts = append(out.Payouts, x)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	rows, err = s.db.Query(ctx, `SELECT e.id,e.category,e.amount_cents,e.paid_on,e.comment,e.responsible_user_id,ru.name,coalesce(e.payee_user_id,0),coalesce(pu.name,''),coalesce(e.job_id,0),coalesce(j.job_type,'')
FROM finance_expenses e JOIN users ru ON ru.id=e.responsible_user_id AND ru.company_id=e.company_id
LEFT JOIN users pu ON pu.id=e.payee_user_id AND pu.company_id=e.company_id LEFT JOIN jobs j ON j.id=e.job_id AND j.company_id=e.company_id
WHERE e.company_id=$1 AND e.paid_on >= $2::date AND e.paid_on < $3::date ORDER BY e.paid_on DESC,e.id DESC LIMIT 100`, actor.CompanyID, start, end)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var x FinanceExpense
		var d time.Time
		if err = rows.Scan(&x.ID, &x.Category, &x.AmountCents, &d, &x.Comment, &x.ResponsibleID, &x.ResponsibleName, &x.PayeeID, &x.PayeeName, &x.JobID, &x.JobTitle); err != nil {
			rows.Close()
			return out, err
		}
		x.PaidOn = d.Format("2006-01-02")
		out.Expenses = append(out.Expenses, x)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	rows, err = s.db.Query(ctx, `SELECT p.id::text,p.invoice_id,coalesce(i.job_id,0),p.amount_cents,p.method,p.received_date,coalesce(c.display_name,''),coalesce(i.title,'')
FROM invoice_payments p JOIN invoices i ON i.id=p.invoice_id AND i.company_id=p.company_id JOIN customers c ON c.id=p.customer_id AND c.company_id=p.company_id
WHERE p.company_id=$1 AND p.received_date >= $2::date AND p.received_date < $3::date AND i.conversion_hidden_at IS NULL
AND NOT EXISTS(SELECT 1 FROM settlement_reversals r WHERE r.operation_type='payment' AND r.operation_id=p.id) ORDER BY p.received_date DESC,p.id DESC LIMIT 100`, actor.CompanyID, start, end)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var x FinanceReceipt
		var d time.Time
		if err = rows.Scan(&x.PaymentID, &x.InvoiceID, &x.JobID, &x.AmountCents, &x.Method, &d, &x.Customer, &x.InvoiceTitle); err != nil {
			rows.Close()
			return out, err
		}
		x.ReceivedOn = d.Format("2006-01-02")
		out.Receipts = append(out.Receipts, x)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	rows, err = s.db.Query(ctx, `SELECT f.id::text,f.amount_cents,f.method,f.effective_date,coalesce(c.display_name,''),f.reason
	FROM credit_refunds f JOIN customers c ON c.id=f.customer_id AND c.company_id=f.company_id
	WHERE f.company_id=$1 AND f.effective_date >= $2::date AND f.effective_date < $3::date
	AND NOT EXISTS(SELECT 1 FROM settlement_reversals r WHERE r.operation_type='credit_refund' AND r.operation_id=f.id)
	ORDER BY f.effective_date DESC,f.id DESC LIMIT 100`, actor.CompanyID, start, end)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var x FinanceRefund
		var d time.Time
		if err = rows.Scan(&x.ID, &x.AmountCents, &x.Method, &d, &x.Customer, &x.Reason); err != nil {
			rows.Close()
			return out, err
		}
		x.EffectiveOn = d.Format("2006-01-02")
		out.Refunds = append(out.Refunds, x)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	out.OutstandingCents, err = s.customerDebt(ctx, actor.CompanyID)
	return out, err
}

func (s *FinanceService) customerDebt(ctx context.Context, companyID int64) (int64, error) {
	rows, err := s.db.Query(ctx, `SELECT i.id,i.line_items::text,i.tax_rate::text,coalesce(settled.paid_cents,0)
FROM invoices i LEFT JOIN statuses st ON st.id=i.status_id
LEFT JOIN LATERAL (SELECT coalesce((SELECT sum(a.amount_cents) FROM payment_invoice_allocations a JOIN invoice_payments p ON p.id=a.payment_id WHERE a.invoice_id=i.id AND p.company_id=i.company_id AND NOT EXISTS(SELECT 1 FROM settlement_reversals r WHERE r.operation_type='payment' AND r.operation_id=p.id)),0)
+coalesce((SELECT sum(a.amount_cents) FROM credit_applications a WHERE a.invoice_id=i.id AND a.company_id=i.company_id AND NOT EXISTS(SELECT 1 FROM settlement_reversals r WHERE r.operation_type='credit_application' AND r.operation_id=a.id)),0) AS paid_cents) settled ON true
WHERE i.company_id=$1 AND i.deleted_at IS NULL AND i.conversion_hidden_at IS NULL AND lower(coalesce(st.name,'')) NOT IN ('draft','черновик','void','аннулирован')`, companyID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var total int64
	for rows.Next() {
		var id, paid int64
		var encoded, tax string
		if err = rows.Scan(&id, &encoded, &tax, &paid); err != nil {
			return 0, err
		}
		var items []LineItem
		if err = json.Unmarshal([]byte(encoded), &items); err != nil {
			return 0, fmt.Errorf("invoice %d items: %w", id, err)
		}
		totals, calcErr := CalculateTotals(items, tax)
		if calcErr != nil {
			return 0, fmt.Errorf("invoice %d totals: %w", id, calcErr)
		}
		due := totals.Total.MinorUnits() - paid
		if due > 0 {
			if total > math.MaxInt64-due {
				return 0, fmt.Errorf("outstanding balance overflow")
			}
			total += due
		}
	}
	return total, rows.Err()
}

func authorizeFinance(actor FinanceActor) error {
	if actor.ID <= 0 || actor.CompanyID <= 0 || actor.Role != "admin" {
		return ErrFinanceForbidden
	}
	return nil
}
func (s *FinanceService) authorize(ctx context.Context, actor FinanceActor) error {
	if err := authorizeFinance(actor); err != nil {
		return err
	}
	var role string
	err := s.db.QueryRow(ctx, `SELECT role FROM users WHERE id=$1 AND company_id=$2 AND is_active`, actor.ID, actor.CompanyID).Scan(&role)
	if err != nil || role != "admin" || actor.Role != role {
		return ErrFinanceForbidden
	}
	return nil
}

func validExpenseCategory(c string) bool {
	switch c {
	case ExpenseMaterials, ExpenseMasterPayout, ExpenseTransport, ExpenseAdvertising, ExpenseTools, ExpenseOther:
		return true
	}
	return false
}

var amountPattern = regexp.MustCompile(`^[0-9]{1,12}([.,][0-9]{1,2})?$`)

func parseFinanceAmount(v string) (int64, error) {
	v = strings.TrimSpace(v)
	if !amountPattern.MatchString(v) {
		return 0, ErrInvalidExpense
	}
	v = strings.ReplaceAll(v, ",", ".")
	parts := strings.SplitN(v, ".", 2)
	major, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || major > (math.MaxInt64/100) {
		return 0, ErrInvalidExpense
	}
	minor := int64(0)
	if len(parts) == 2 {
		frac := parts[1]
		if len(frac) == 1 {
			frac += "0"
		}
		minor, err = strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return 0, ErrInvalidExpense
		}
	}
	if major > (math.MaxInt64-minor)/100 {
		return 0, ErrInvalidExpense
	}
	return major*100 + minor, nil
}
func FormatFinanceAmount(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "−"
		cents = -cents
	}
	return fmt.Sprintf("%s%d,%02d ₽", sign, cents/100, cents%100)
}
