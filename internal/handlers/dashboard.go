package handlers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/freefsm-project/freefsm/internal/middleware"
	"github.com/freefsm-project/freefsm/internal/objectref"
	"github.com/freefsm-project/freefsm/internal/services"
	"github.com/freefsm-project/freefsm/internal/templates"
	"github.com/go-chi/chi/v5"
)

type DashboardHandler struct {
	dashboardSvc     *services.DashboardService
	timeEntrySvc     *services.TimeEntryService
	activitySvc      *services.ActivityService
	activityResolver *services.ActivityResolver
}

func NewDashboardHandler(dashboardSvc *services.DashboardService, timeEntrySvc *services.TimeEntryService, activitySvc *services.ActivityService, resolver *services.ActivityResolver) *DashboardHandler {
	return &DashboardHandler{dashboardSvc: dashboardSvc, timeEntrySvc: timeEntrySvc, activitySvc: activitySvc, activityResolver: resolver}
}

func (h *DashboardHandler) Index(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil || user.ID <= 0 || user.CompanyID <= 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if user.Role != "admin" {
		if user.Role == "dispatcher" || user.Role == "tech" || user.Role == "technician" {
			http.Redirect(w, r, "/jobs", http.StatusSeeOther)
		} else {
			http.Error(w, "Forbidden", http.StatusForbidden)
		}
		return
	}
	loc := middleware.CompanyLocation(r.Context())
	clockWidget := templates.ClockWidgetData{}
	stats := services.DashboardStats{}
	var currentJobs []services.RecentJob
	var actions []templates.DashboardRecentAction
	if user.Role == "admin" {
		var err error
		stats, err = h.dashboardSvc.Stats(r.Context(), user.CompanyID, loc, middleware.CompanyFromContext(r.Context()))
		if err != nil {
			internalServerError(w, r, "load dashboard statistics", err)
			return
		}
		currentJobs, err = h.dashboardSvc.CurrentJobs(r.Context(), user.CompanyID, 8)
		if err != nil {
			internalServerError(w, r, "load current dashboard jobs", err)
			return
		}
		actions, err = h.recentActions(r, user)
		if err != nil {
			internalServerError(w, r, "load recent dashboard activity", err)
			return
		}
	}
	if user != nil {
		editDashboard := r.URL.Query().Get("edit_dashboard") == "1"
		var widgets []services.DashboardWidgetView
		if editDashboard {
			widgets, _ = h.dashboardSvc.EditableWidgets(r.Context(), dashboardUser(user))
		} else {
			widgets, _ = h.dashboardSvc.Widgets(r.Context(), dashboardUser(user))
		}
		activeEntry, err := h.timeEntrySvc.GetActiveByUser(r.Context(), user.ID)
		if err == nil && activeEntry != nil {
			duration := services.TimeEntryDuration(activeEntry.ClockIn, time.Time{})
			clockWidget = templates.ClockWidgetData{
				IsClockedIn: true,
				Duration:    duration,
				ClockInTime: displayDateTime(r.Context(), activeEntry.ClockIn),
			}
		}
		templates.DashboardPage(templates.DashboardData{
			Stats:       stats,
			ClockWidget: clockWidget,
			Widgets:     widgets,
			EditMode:    editDashboard,
			CurrentJobs: currentJobs,
			Activity:    actions,
		}).Render(r.Context(), w)
		return
	}

	templates.DashboardPage(templates.DashboardData{
		Stats:       stats,
		ClockWidget: clockWidget,
	}).Render(r.Context(), w)
}

func (h *DashboardHandler) recentActions(r *http.Request, user *middleware.UserInfo) ([]templates.DashboardRecentAction, error) {
	page, err := h.activitySvc.List(r.Context(), services.ActivityListRequest{CompanyID: user.CompanyID, Scope: services.TenantActivityScope{IncludeAdminOnly: true}, Page: services.ActivityPageRequest{Limit: 8}})
	if err != nil {
		return nil, err
	}
	resolved, err := h.activityResolver.Resolve(r.Context(), user.CompanyID, services.ActivityViewer{ID: user.ID, Role: user.Role}, page.Entries)
	if err != nil {
		return nil, err
	}
	loc := middleware.CompanyLocation(r.Context())
	out := make([]templates.DashboardRecentAction, 0, len(page.Entries))
	for _, e := range page.Entries {
		var meta templates.ActivityMetadata
		_ = json.Unmarshal([]byte(e.Metadata), &meta)
		actor := meta.ActorName
		if actor == "" {
			actor = resolved.ActorNames[e.ActorID]
		}
		if actor == "" {
			actor = "Администратор"
		}
		target := resolved.Targets[e.Target]
		name := meta.EntityName
		if name == "" {
			name = target.DisplayName
		}
		if name == "" {
			name = e.HistoricalTarget
		}
		out = append(out, templates.DashboardRecentAction{ActorName: actor, Summary: dashboardActionText(e.Action), EntityName: name, EntityURL: target.URL, CreatedAt: e.CreatedAt.In(loc).Format("02.01.2006 15:04")})
	}
	return out, nil
}
func dashboardActionText(action string) string {
	switch action {
	case "created":
		return "создал(а)"
	case "updated":
		return "изменил(а)"
	case "deleted":
		return "удалил(а)"
	case "status_changed":
		return "изменил(а) статус"
	case "scheduled":
		return "запланировал(а)"
	case "rescheduled":
		return "перенёс(ла)"
	case "dispatched":
		return "назначил(а)"
	case "comment_added":
		return "добавил(а) комментарий"
	case "file_uploaded":
		return "загрузил(а) файл"
	case "payment_recorded":
		return "зарегистрировал(а) оплату"
	case "converted":
		return "преобразовал(а)"
	default:
		return "выполнил(а) действие"
	}
}

func (h *DashboardHandler) NewWidget(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	widgets, err := h.dashboardSvc.AvailableWidgets(r.Context(), dashboardUser(user))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	templates.DashboardAddWidgetPage(templates.DashboardAddWidgetData{Widgets: widgets}).Render(r.Context(), w)
}

func (h *DashboardHandler) AddWidget(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.dashboardSvc.AddWidget(r.Context(), dashboardUser(user), r.FormValue("widget_type")); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?edit_dashboard=1", http.StatusSeeOther)
}

func (h *DashboardHandler) RemoveWidget(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid widget", http.StatusBadRequest)
		return
	}
	if err := h.dashboardSvc.RemoveWidget(r.Context(), dashboardUser(user), id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?edit_dashboard=1", http.StatusSeeOther)
}

func (h *DashboardHandler) ReorderWidget(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id, err := strconv.ParseInt(r.FormValue("widget_id"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid widget", http.StatusBadRequest)
		return
	}
	if err := h.dashboardSvc.ReorderWidget(r.Context(), dashboardUser(user), id, r.FormValue("direction")); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?edit_dashboard=1", http.StatusSeeOther)
}

func (h *DashboardHandler) ResetWidgets(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err := h.dashboardSvc.ResetWidgets(r.Context(), dashboardUser(user)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?flash="+url.QueryEscape("Dashboard reset"), http.StatusSeeOther)
}

func (h *DashboardHandler) SaveCompanyDefaultWidgets(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if user.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if err := h.dashboardSvc.SaveCompanyDefaultWidgets(r.Context(), dashboardUser(user)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?edit_dashboard=1&flash="+url.QueryEscape("Company dashboard default saved"), http.StatusSeeOther)
}

func dashboardUser(user *middleware.UserInfo) services.DashboardUser {
	return services.DashboardUser{ID: user.ID, Role: user.Role, CompanyID: user.CompanyID}
}

func handleLogout(w http.ResponseWriter, r *http.Request, sessions *services.SessionService, activitySvc *services.ActivityService) {
	u, _ := middleware.UserFromContext(r.Context())
	if u != nil && activitySvc != nil {
		activitySvc.Record(r.Context(), u.CompanyID, u.ID, "logged_out", objectref.New(objectref.TypeUser, u.ID), map[string]interface{}{
			"entity_name": u.Name,
			"actor_name":  u.Name,
		})
	}
	cookie, err := r.Cookie("session")
	if err == nil {
		sessions.Delete(r.Context(), cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: "session", Value: "", Path: "/", MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
