package templates

import (
	"context"
	"github.com/freefsm-project/freefsm/internal/middleware"
	"strings"
	"testing"
)

func TestAtmoJobCardRoleProjection(t *testing.T) {
	for _, role := range []string{"admin", "dispatcher", "tech", "technician"} {
		t.Run(role, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), middleware.UserKey, &middleware.UserInfo{ID: 1, CompanyID: 7, Role: role})
			var out strings.Builder
			if err := JobShow(JobDetail{ID: 41, Customer: "Иван Иванов", CustomerPhone: "+7 900 000-00-00", LocationAddress: "Москва, Ленина 1", JobType: "Диагностика", Subtitle: "Не включается", TechNotes: "Позвонить заранее"}).Render(ctx, &out); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			for _, want := range []string{"ATMO CRM", `lang="ru"`, "Иван Иванов", "+7 900 000-00-00", "Москва, Ленина 1", "Диагностика", "Не включается", "Позвонить заранее", "Стоимость заказа", "Назначенный мастер"} {
				if !strings.Contains(html, want) {
					t.Errorf("missing required card field %q", want)
				}
			}
			if role != "admin" {
				for _, forbidden := range []string{"/jobs/41/create-invoice", "/jobs/41/create-next-occurrence", "/jobs/41/delete", "/settings", "/invoices"} {
					if strings.Contains(html, forbidden) {
						t.Errorf("non-manager exposed action %q", forbidden)
					}
				}
			}
			if role == "tech" || role == "technician" {
				for _, forbidden := range []string{"/jobs/41/edit", "href=\"/customers", "/projects", "/assets", "href=\"/schedule\""} {
					if strings.Contains(html, forbidden) {
						t.Errorf("master exposed unrelated UI %q", forbidden)
					}
				}
				if !strings.Contains(html, "comments?read_only=1") {
					t.Fatal("master comments must be read-only")
				}
			}
		})
	}
}
