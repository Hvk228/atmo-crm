package handlers

import (
	"context"
	"github.com/freefsm-project/freefsm/internal/ent"
	"github.com/freefsm-project/freefsm/internal/middleware"
	"github.com/freefsm-project/freefsm/internal/services"
	"github.com/freefsm-project/freefsm/internal/statusflow"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestAtmoSimplifiedEditPreservesOmittedLegacyFields(t *testing.T) {
	called := false
	h := &JobHandler{getJobForCompany: func(context.Context, int64, int64) (*ent.Job, error) {
		return &ent.Job{ID: 41, LineItems: `[{"title":"Legacy","quantity":2,"unit_price":100}]`, CustomFields: `{"keep":"yes"}`}, nil
	}, updateJob: func(_ context.Context, company, id int64, p services.JobUpdateParams) (*ent.Job, error) {
		called = true
		if company != 7 || id != 41 {
			t.Fatal("mutation crossed identity boundary")
		}
		if p.ProjectID != nil || p.AssetID != nil || p.Visits != nil || p.Subtasks != nil || p.CustomFields != nil || p.LineItems != nil || p.Assignments != nil || p.BillingType != nil {
			t.Fatalf("omitted legacy values rewritten: %+v", p)
		}
		return &ent.Job{ID: id, JobType: *p.JobType}, nil
	}}
	form := url.Values{"customer_id": {"12"}, "job_type": {"Диагностика"}, "subtitle": {"Не включается"}, "tech_notes": {"Позвонить заранее"}}
	rr := httptest.NewRecorder()
	jobMutationTestRouter(h).ServeHTTP(rr, authenticatedJobRequest(http.MethodPost, "/jobs/41", withJobMarkers(form, "edit", "41")))
	if rr.Code != http.StatusSeeOther || !called {
		t.Fatalf("edit status=%d body=%q", rr.Code, rr.Body.String())
	}
}

func TestAtmoMasterCannotCreateOrEditJobEvenWithoutRouteGate(t *testing.T) {
	for _, path := range []string{"/jobs", "/jobs/41"} {
		t.Run(path, func(t *testing.T) {
			called := false
			h := &JobHandler{createJob: func(context.Context, int64, services.JobCreateParams) (*ent.Job, error) {
				called = true
				return nil, nil
			}, updateJob: func(context.Context, int64, int64, services.JobUpdateParams) (*ent.Job, error) {
				called = true
				return nil, nil
			}}
			req := authenticatedJobRequest(http.MethodPost, path, withJobMarkers(validJobForm(), "edit", "41"))
			req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, &middleware.UserInfo{ID: 5, CompanyID: 7, Role: "tech"}))
			rr := httptest.NewRecorder()
			jobMutationTestRouter(h).ServeHTTP(rr, req)
			if rr.Code != http.StatusForbidden || called {
				t.Fatalf("master mutation status=%d called=%v", rr.Code, called)
			}
		})
	}
}

func TestAtmoStatusHandlerPassesVerifiedRoleAndStopsUnassignedMaster(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		t.Run(map[bool]string{false: "unassigned", true: "assigned"}[allowed], func(t *testing.T) {
			called := false
			statusID := int64(9)
			h := &JobHandler{canChangeJobStatus: func(_ context.Context, id int64, role string, job int64) bool {
				return allowed && id == 5 && role == "tech" && job == 41
			}, getJobForCompany: func(context.Context, int64, int64) (*ent.Job, error) {
				return &ent.Job{ID: 41, StatusID: &statusID}, nil
			}, transitionJob: func(_ context.Context, a statusflow.Actor, job, target int64) error {
				called = true
				if a.ID != 5 || a.CompanyID != 7 || a.Role != "tech" || job != 41 || target != 9 {
					t.Fatalf("wrong status actor/payload: %+v %d %d", a, job, target)
				}
				return nil
			}}
			router := chi.NewRouter()
			router.Post("/jobs/{id}/status", h.UpdateStatus)
			req := authenticatedJobRequest(http.MethodPost, "/jobs/41/status", url.Values{"status_id": {"9"}})
			req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, &middleware.UserInfo{ID: 5, CompanyID: 7, Role: "tech"}))
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			want := http.StatusForbidden
			if allowed {
				want = http.StatusSeeOther
			}
			if rr.Code != want || called != allowed {
				t.Fatalf("status=%d called=%v body=%q", rr.Code, called, rr.Body.String())
			}
		})
	}
}
