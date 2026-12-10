package templates

import (
	"fmt"
	"strings"

	"github.com/freefsm-project/freefsm/internal/services"
)

// JobCustomerInfo contains only the customer information needed to arrange a visit.
type JobCustomerInfo struct {
	ID      int64  `json:"id"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
}

func atmoJobFormTitle(id int64) string {
	if id == 0 {
		return "Новый заказ"
	}
	return "Редактирование заказа"
}

// SimpleJobCostEditable deliberately excludes catalog, tax, quantity and adjusted
// lines. A single amount must never flatten an existing detailed order.
func SimpleJobCostEditable(items []services.LineItem) bool {
	if len(items) == 0 {
		return true
	}
	if len(items) != 1 {
		return false
	}
	item := items[0]
	return item.ItemID == 0 && item.Quantity == 1 && !item.Taxable &&
		(item.TaxRate == "" || item.TaxRate == "0") && item.Discount == 0 && item.Surcharge == 0
}

func JobCost(items []services.LineItem) string {
	var total services.Money
	for _, item := range items {
		amount, err := services.LineAmount(item)
		if err != nil {
			return "Не определена"
		}
		total, err = total.Add(amount)
		if err != nil {
			return "Не определена"
		}
	}
	return total.Format()
}

func atmoJobCostDisplay(items []services.LineItem) string { return JobCost(items) + " ₽" }

func atmoJobLineAmount(item services.LineItem) string {
	amount, err := services.LineAmount(item)
	if err != nil {
		return "Не определена"
	}
	return amount.Format() + " ₽"
}

func atmoJobTechnicians(assignments []services.JobAssignment) string {
	parts := make([]string, 0, len(assignments))
	for _, assignment := range assignments {
		name := strings.TrimSpace(assignment.Name)
		if name == "" && assignment.UserID > 0 {
			name = fmt.Sprintf("Мастер №%d", assignment.UserID)
		}
		if name != "" {
			parts = append(parts, name)
		}
	}
	if len(parts) == 0 {
		return "Не назначен"
	}
	return strings.Join(parts, ", ")
}

func atmoJobAssignmentID(assignments []services.JobAssignment) int64 {
	if len(assignments) == 1 {
		return assignments[0].UserID
	}
	return 0
}

func atmoJobExistingAssignmentMissing(assignments []services.JobAssignment, users []SelectOption) bool {
	id := atmoJobAssignmentID(assignments)
	if id <= 0 {
		return false
	}
	for _, user := range users {
		if user.Value == id {
			return false
		}
	}
	return true
}

func atmoJobValue(value string) string {
	if strings.TrimSpace(value) == "" {
		return "Не указано"
	}
	return value
}

func atmoJobProblem(p JobDetail) string {
	if p.Subtitle != "" && p.Notes != "" {
		return p.Subtitle + "\n" + p.Notes
	}
	if p.Notes != "" {
		return p.Notes
	}
	return atmoJobValue(p.Subtitle)
}
