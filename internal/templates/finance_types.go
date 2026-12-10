package templates

type FinancePageData struct {
	PeriodKey, PeriodLabel, PeriodStart, PeriodEnd, Today, Flash string
	Receipts, Expenses, MoneyResult, Outstanding                 string
	ReceiptsCents, ExpensesCents, LargestCategoryCents           int64
	FlowPoints                                                   []FinanceFlowPoint
	HasChartData                                                 bool
	Operations                                                   []FinanceOperationRow
	CategoryRows                                                 []FinanceCategoryRow
	ExpenseRows                                                  []FinanceExpenseRow
	ReceiptRows                                                  []FinanceReceiptRow
	PayoutRows                                                   []FinancePayoutRow
	Users                                                        []FinanceUserRow
	Jobs                                                         []FinanceJobRow
}
type FinanceFlowPoint struct {
	Label, Income, Expense string
	IncomeCents, ExpenseCents int64
}
type FinanceOperationRow struct {
	SortDate, Date, Kind, Details, Method, Amount string
}
type FinanceCategoryRow struct {
	Label, Amount string
	AmountCents   int64
}
type FinanceExpenseRow struct{ Category, Amount, Date, Comment, Responsible, Payee, Job string }
type FinanceReceiptRow struct{ Date, Invoice, Customer, Method, Amount string }
type FinancePayoutRow struct{ Payee, Amount string }
type FinanceUserRow struct {
	ID   int64
	Name string
	Role string
}
type FinanceJobRow struct {
	ID    int64
	Title string
}

func financeChartWidth(value, maximum int64) int {
	if value <= 0 || maximum <= 0 {
		return 0
	}
	width := int(float64(value) * 100 / float64(maximum))
	if width < 4 {
		return 4
	}
	if width > 100 {
		return 100
	}
	return width
}
