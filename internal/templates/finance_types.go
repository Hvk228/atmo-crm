package templates

type FinancePageData struct {
	PeriodKey, PeriodLabel, PeriodStart, PeriodEnd, Today, Flash string
	Receipts, Expenses, MoneyResult, Outstanding                 string
	CategoryRows                                                 []FinanceCategoryRow
	ExpenseRows                                                  []FinanceExpenseRow
	ReceiptRows                                                  []FinanceReceiptRow
	PayoutRows                                                   []FinancePayoutRow
	Users                                                        []FinanceUserRow
	Jobs                                                         []FinanceJobRow
}
type FinanceCategoryRow struct{ Label, Amount string }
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
