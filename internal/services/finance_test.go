package services

import (
	"errors"
	"testing"
)

func TestFinanceAmountUsesExactMinorUnits(t *testing.T) {
	cases:=[]struct{input string;want int64;valid bool}{
		{"0,01",1,true},{"123.4",12340,true},{"100",10000,true},{"999999999999.99",99999999999999,true},
		{"",0,false},{"-1",0,false},{"1.001",0,false},{"1e3",0,false},{".25",0,false},{"92233720368547758.08",0,false},
	}
	for _,tc:=range cases{t.Run(tc.input,func(t *testing.T){got,err:=parseFinanceAmount(tc.input);if tc.valid&&(err!=nil||got!=tc.want){t.Fatalf("got %d, %v; want %d",got,err,tc.want)};if !tc.valid&&err==nil{t.Fatalf("parseFinanceAmount(%q) accepted",tc.input)}})}
}

func TestFinanceAuthorizationFailsClosed(t *testing.T){
	for _,actor:=range []FinanceActor{{},{ID:1,CompanyID:2,Role:"dispatcher"},{ID:1,CompanyID:2,Role:"tech"},{ID:1,CompanyID:0,Role:"admin"},{ID:0,CompanyID:2,Role:"admin"}}{if !errors.Is(authorizeFinance(actor),ErrFinanceForbidden){t.Errorf("authorizeFinance(%+v) was allowed",actor)}}
	if err:=authorizeFinance(FinanceActor{ID:1,CompanyID:2,Role:"admin"});err!=nil{t.Fatalf("admin denied: %v",err)}
}

func TestFinanceExpenseCategoriesAreClosed(t *testing.T){
	for _,category:=range []string{ExpenseMaterials,ExpenseMasterPayout,ExpenseTransport,ExpenseAdvertising,ExpenseTools,ExpenseOther}{if !validExpenseCategory(category){t.Errorf("category %q rejected",category)}}
	for _,category:=range []string{"", "rent", "receipt", "master-payout", "__proto__"}{if validExpenseCategory(category){t.Errorf("unknown category %q accepted",category)}}
}
