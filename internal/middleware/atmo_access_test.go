package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAtmoAccessRoleRoutes(t *testing.T) {
	tests := []struct {
		method, path     string
		operator, master bool
	}{
		{"GET", "/jobs", true, true},
		{"GET", "/jobs/42", true, true},
		{"GET", "/jobs/42/activity", true, true},
		{"GET", "/jobs/42/comments", true, true},
		{"POST", "/jobs/42/status", true, true},
		{"GET", "/jobs/new", true, false},
		{"POST", "/jobs", true, false},
		{"GET", "/jobs/42/edit", true, false},
		{"POST", "/jobs/42", true, false},
		{"GET", "/jobs/activity", true, false},
		{"POST", "/jobs/42/delete", false, false},
		{"POST", "/jobs/42/restore", false, false},
		{"POST", "/jobs/42/clock-in", false, false},
		{"POST", "/jobs/42/clock-out", false, false},
		{"POST", "/jobs/42/subtasks/0/toggle", false, false},
		{"POST", "/jobs/42/create-invoice", false, false},
		{"POST", "/jobs/42/invoices", false, false},
		{"POST", "/jobs/42/create-estimate", false, false},
		{"POST", "/jobs/42/comments", true, false},
		{"POST", "/jobs/42/comments/1/delete", false, false},
		{"POST", "/jobs/42/create-next-occurrence", false, false},
		{"GET", "/customers", true, false},
		{"GET", "/customers/new", true, false},
		{"POST", "/customers", true, false},
		{"GET", "/customers/42", true, false},
		{"GET", "/customers/42/edit", true, false},
		{"POST", "/customers/42", true, false},
		{"GET", "/customers/42/contacts", true, false},
		{"GET", "/customers/42/contacts/new", true, false},
		{"GET", "/customers/42/contacts/options", true, false},
		{"POST", "/customers/42/contacts", true, false},
		{"POST", "/customers/42/contacts/inline", true, false},
		{"GET", "/customers/42/contacts/3/edit", true, false},
		{"POST", "/customers/42/contacts/3", true, false},
		{"POST", "/customers/42/contacts/3/delete", true, false},
		{"GET", "/customers/42/locations", true, false},
		{"GET", "/customers/42/locations/options", true, false},
		{"POST", "/customers/42/locations/inline", true, false},
		{"POST", "/customers/42/locations/3", true, false},
		{"POST", "/customers/42/locations/3/delete", true, false},
		{"GET", "/customers/42/projects/options", false, false},
		{"GET", "/customers/42/assets/options", false, false},
		{"GET", "/customers/42/create-invoice", false, false},
		{"POST", "/customers/42/credit/refunds", false, false},
		{"POST", "/customers/42/delete", false, false},
		{"GET", "/schedule", true, false},
		{"GET", "/schedule/activity", true, false},
		{"POST", "/schedule/dispatch", false, false},
		{"POST", "/schedule/calendar/move", false, false},
		{"GET", "/files/7", true, true},
		{"POST", "/files", false, false},
		{"POST", "/files/7/rename", false, false},
		{"POST", "/files/7/delete", false, false},
		{"GET", "/search?q=Secret", false, false},
		{"GET", "/activity?type=invoice", false, false},
		{"GET", "/items", false, false},
		{"POST", "/items/inline", false, false},
		{"GET", "/assets/1", false, false},
		{"GET", "/projects/1", false, false},
		{"GET", "/invoices/1", false, false},
		{"GET", "/invoices/1/pdf", false, false},
		{"GET", "/estimates/1", false, false},
		{"GET", "/time-entries", false, false},
		{"POST", "/time-entries/clock-out", false, false},
		{"GET", "/settings", false, false},
		{"GET", "/setup/company", false, false},
		{"GET", "/settings/invoice-logo", false, false},
		{"GET", "/users/1", false, false},
		{"GET", "/tags", false, false},
		{"GET", "/dashboard/widgets/new", false, false},
		{"POST", "/dashboard/widgets/reset", false, false},
		{"GET", "/preferences", true, true},
		{"POST", "/preferences", true, true},
		{"GET", "/change-password", true, true},
		{"POST", "/logout", true, true},
		{"DELETE", "/jobs/42", false, false},
		{"POST", "/jobs/42/status/extra", false, false},
		{"GET", "/jobs/42/../invoices", false, false},
		{"GET", "/jobs//42", false, false},
		{"GET", "/jobs/%34%32", false, false},
	}
	for _, role := range []string{"admin", "dispatcher", "tech", "technician", "unknown"} {
		for _, tt := range tests {
			t.Run(role+" "+tt.method+" "+tt.path, func(t *testing.T) {
				want := role == "admin" || role == "dispatcher" && tt.operator || (role == "tech" || role == "technician") && tt.master
				called := false
				h := AtmoAccess(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called = true; w.WriteHeader(http.StatusNoContent) }))
				r := httptest.NewRequest(tt.method, tt.path, nil)
				r = r.WithContext(context.WithValue(r.Context(), UserKey, &UserInfo{ID: 7, CompanyID: 12, Role: role}))
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if called != want || (!want && w.Code != http.StatusForbidden) {
					t.Fatalf("called=%v status=%d, want allowed=%v", called, w.Code, want)
				}
			})
		}
	}
}

func TestAtmoAccessRestrictedRootRedirect(t *testing.T) {
	for _, role := range []string{"dispatcher", "tech", "technician"} {
		t.Run(role, func(t *testing.T) {
			h := AtmoAccess(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("dashboard executed") }))
			r := httptest.NewRequest(http.MethodGet, "/?edit_dashboard=1", nil)
			r = r.WithContext(context.WithValue(r.Context(), UserKey, &UserInfo{ID: 7, CompanyID: 12, Role: role}))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/jobs" {
				t.Fatalf("response=%d location=%q", w.Code, w.Header().Get("Location"))
			}
		})
	}
}

func TestAtmoAccessMissingIdentityFailsClosed(t *testing.T) {
	for _, u := range []*UserInfo{nil, {}, {ID: 7, Role: "admin"}, {ID: 7, CompanyID: -1, Role: "admin"}} {
		h := AtmoAccess(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("handler executed") }))
		r := httptest.NewRequest(http.MethodGet, "/jobs", nil)
		r = r.WithContext(context.WithValue(r.Context(), UserKey, u))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d, want 401", w.Code)
		}
	}
}
