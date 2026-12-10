package handlers

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/freefsm-project/freefsm/internal/middleware"
	"github.com/freefsm-project/freefsm/internal/services"
	"github.com/freefsm-project/freefsm/internal/templates"
)

type FinanceHandler struct{ service *services.FinanceService }

func NewFinanceHandler(service *services.FinanceService) *FinanceHandler {
	return &FinanceHandler{service: service}
}

func (h *FinanceHandler) actor(r *http.Request) services.FinanceActor {
	u, _ := middleware.UserFromContext(r.Context())
	if u == nil {
		return services.FinanceActor{}
	}
	return services.FinanceActor{ID: u.ID, CompanyID: u.CompanyID, Role: u.Role}
}
func (h *FinanceHandler) Index(w http.ResponseWriter, r *http.Request) {
	actor := h.actor(r)
	periodKey := r.URL.Query().Get("period")
	if periodKey == "" {
		periodKey = "month"
	}
	period, err := h.service.PeriodBounds(r.Context(), actor, periodKey)
	if err != nil {
		http.Error(w, "Некорректный период отчёта", http.StatusBadRequest)
		return
	}
	overview, err := h.service.Overview(r.Context(), actor, period)
	if err != nil {
		log.Printf("finance overview failed: %v", err)
		http.Error(w, "Не удалось загрузить финансовые данные", http.StatusInternalServerError)
		return
	}
	users, jobs, err := h.service.Options(r.Context(), actor)
	if err != nil {
		log.Printf("finance options failed: %v", err)
		http.Error(w, "Не удалось загрузить форму финансовой операции", http.StatusInternalServerError)
		return
	}
	loc := period.Start.Location()
	today := time.Now().In(loc).Format("2006-01-02")
	endLabel := period.End.AddDate(0, 0, -1).Format("02.01.2006")
	data := templates.FinancePageData{PeriodKey: periodKey, PeriodLabel: period.Start.Format("02.01.2006") + " — " + endLabel, PeriodStart: period.Start.Format("2006-01-02"), PeriodEnd: period.End.Format("2006-01-02"), Today: today, Flash: r.URL.Query().Get("flash"), Receipts: services.FormatFinanceAmount(overview.ReceiptsCents), Expenses: services.FormatFinanceAmount(overview.ExpensesCents), MoneyResult: services.FormatFinanceAmount(overview.MoneyResultCents), Outstanding: services.FormatFinanceAmount(overview.OutstandingCents), ReceiptsCents: overview.ReceiptsCents, ExpensesCents: overview.ExpensesCents, HasChartData: len(overview.Receipts) > 0 || len(overview.Expenses) > 0}
	for _, x := range overview.DailyFlow {
		if x.ReceiptsCents != 0 || x.ExpensesCents != 0 {
			data.HasChartData = true
		}
		data.FlowPoints = append(data.FlowPoints, templates.FinanceFlowPoint{Label: x.Date.Format("02.01"), Income: services.FormatFinanceAmount(x.ReceiptsCents), Expense: services.FormatFinanceAmount(x.ExpensesCents), IncomeCents: x.ReceiptsCents, ExpenseCents: x.ExpensesCents})
	}
	for _, x := range overview.Categories {
		data.CategoryRows = append(data.CategoryRows, templates.FinanceCategoryRow{Label: financeCategoryLabel(x.Category), Amount: services.FormatFinanceAmount(x.AmountCents), AmountCents: x.AmountCents})
		if x.AmountCents > data.LargestCategoryCents {
			data.LargestCategoryCents = x.AmountCents
		}
	}
	for _, x := range overview.Payouts {
		data.PayoutRows = append(data.PayoutRows, templates.FinancePayoutRow{Payee: x.PayeeName, Amount: services.FormatFinanceAmount(x.AmountCents)})
	}
	for _, x := range overview.Expenses {
		job := "—"
		if x.JobID > 0 {
			job = fmt.Sprintf("#%d · %s", x.JobID, x.JobTitle)
		}
		category := financeCategoryLabel(x.Category)
		data.ExpenseRows = append(data.ExpenseRows, templates.FinanceExpenseRow{Category: category, Amount: services.FormatFinanceAmount(x.AmountCents), Date: financeDisplayDate(x.PaidOn), Comment: x.Comment, Responsible: x.ResponsibleName, Payee: x.PayeeName, Job: job})
		details := job
		if strings.TrimSpace(x.Comment) != "" {
			details += " · " + strings.TrimSpace(x.Comment)
		}
		method := "Ответственный: " + x.ResponsibleName
		if x.PayeeName != "" {
			method += " · Мастер: " + x.PayeeName
		}
		data.Operations = append(data.Operations, templates.FinanceOperationRow{SortDate: x.PaidOn, Date: financeDisplayDate(x.PaidOn), Kind: "Расход · " + category, Details: details, Method: method, Amount: services.FormatFinanceAmount(-x.AmountCents)})
	}
	for _, x := range overview.Receipts {
		invoice := fmt.Sprintf("Счёт №%d", x.InvoiceID)
		if x.JobID > 0 {
			invoice = fmt.Sprintf("Заказ №%d · %s", x.JobID, invoice)
		}
		if x.InvoiceTitle != "" {
			invoice += " · " + x.InvoiceTitle
		}
		method := financePaymentMethod(x.Method)
		details := invoice + " / " + x.Customer
		amount := services.FormatFinanceAmount(x.AmountCents)
		data.ReceiptRows = append(data.ReceiptRows, templates.FinanceReceiptRow{Date: financeDisplayDate(x.ReceivedOn), Invoice: details, Method: method, Amount: amount})
		data.Operations = append(data.Operations, templates.FinanceOperationRow{SortDate: x.ReceivedOn, Date: financeDisplayDate(x.ReceivedOn), Kind: "Поступление", Details: details, Method: method, Amount: amount})
	}
	for _, x := range overview.Refunds {
		details := x.Customer
		if strings.TrimSpace(x.Reason) != "" {
			details += " · " + strings.TrimSpace(x.Reason)
		}
		data.Operations = append(data.Operations, templates.FinanceOperationRow{SortDate: x.EffectiveOn, Date: financeDisplayDate(x.EffectiveOn), Kind: "Возврат клиенту", Details: details, Method: financePaymentMethod(x.Method), Amount: services.FormatFinanceAmount(-x.AmountCents)})
	}
	sort.SliceStable(data.Operations, func(i, j int) bool { return data.Operations[i].SortDate > data.Operations[j].SortDate })
	for _, x := range users {
		data.Users = append(data.Users, templates.FinanceUserRow{ID: x.ID, Name: x.Name, Role: x.Role})
	}
	for _, x := range jobs {
		data.Jobs = append(data.Jobs, templates.FinanceJobRow{ID: x.ID, Title: x.Title})
	}
	if err := templates.FinancePage(data).Render(r.Context(), w); err != nil {
		log.Printf("render finance page: %v", err)
	}
}

func financeDisplayDate(value string) string {
	d, err := time.Parse("2006-01-02", value)
	if err != nil {
		return value
	}
	return d.Format("02.01.2006")
}

func (h *FinanceHandler) CreateExpense(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Некорректная форма", http.StatusBadRequest)
		return
	}
	parseID := func(key string) (int64, error) {
		v := strings.TrimSpace(r.FormValue(key))
		if v == "" || v == "0" {
			return 0, nil
		}
		n, e := strconv.ParseInt(v, 10, 64)
		if e != nil || n < 0 {
			return 0, services.ErrInvalidExpense
		}
		return n, nil
	}
	responsible, err := parseID("responsible_id")
	if err != nil {
		http.Error(w, "Выбран некорректный ответственный сотрудник", http.StatusBadRequest)
		return
	}
	payee, err := parseID("payee_id")
	if err != nil {
		http.Error(w, "Выбран некорректный получатель выплаты", http.StatusBadRequest)
		return
	}
	job, err := parseID("job_id")
	if err != nil {
		http.Error(w, "Выбран некорректный заказ", http.StatusBadRequest)
		return
	}
	_, err = h.service.CreateExpense(r.Context(), h.actor(r), services.CreateFinanceExpense{Category: r.FormValue("category"), Amount: r.FormValue("amount"), PaidOn: r.FormValue("paid_on"), Comment: r.FormValue("comment"), ResponsibleID: responsible, PayeeID: payee, JobID: job})
	if err != nil {
		if errors.Is(err, services.ErrFinanceForbidden) {
			http.Error(w, "Доступ запрещён", http.StatusForbidden)
			return
		}
		if errors.Is(err, services.ErrInvalidExpense) || errors.Is(err, services.ErrFinanceNotFound) {
			http.Error(w, "Проверьте данные расхода, сотрудника и заказа", http.StatusBadRequest)
			return
		}
		log.Printf("record finance expense: %v", err)
		http.Error(w, "Не удалось записать расход", http.StatusInternalServerError)
		return
	}
	period := r.URL.Query().Get("period")
	if period != "day" && period != "week" && period != "month" {
		period = "month"
	}
	http.Redirect(w, r, "/finance?period="+url.QueryEscape(period)+"&flash="+url.QueryEscape("Расход записан"), http.StatusSeeOther)
}

func financeCategoryLabel(category string) string {
	switch category {
	case services.ExpenseMaterials:
		return "Материалы и комплектующие"
	case services.ExpenseMasterPayout:
		return "Выплаты мастерам"
	case services.ExpenseTransport:
		return "Транспорт"
	case services.ExpenseAdvertising:
		return "Реклама"
	case services.ExpenseTools:
		return "Инструменты и оборудование"
	default:
		return "Прочее"
	}
}
func financePaymentMethod(method string) string {
	switch method {
	case "cash":
		return "Наличные"
	case "check":
		return "Чек"
	case "credit_card":
		return "Карта"
	case "transfer":
		return "Перевод"
	default:
		return "Другое"
	}
}
