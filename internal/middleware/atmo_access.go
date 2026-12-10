package middleware

import (
	"net/http"
	"path"
	"strconv"
	"strings"
)

// AtmoAccess is the stage-one product boundary. The legacy admin role remains
// unrestricted; dispatcher and technician roles use closed route allowlists.
// Object-level handlers must still enforce company ownership and assignment.
func AtmoAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := UserFromContext(r.Context())
		if !ok || u == nil || u.ID <= 0 || u.CompanyID <= 0 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if u.Role == "admin" {
			next.ServeHTTP(w, r)
			return
		}
		if u.Role != "dispatcher" && u.Role != "tech" && u.Role != "technician" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		// Do not normalize an ambiguous path into an authorized resource.
		p := strings.TrimSuffix(r.URL.Path, "/")
		if p == "" {
			p = "/"
		}
		if path.Clean(p) != p || strings.Contains(p, "\\") || r.URL.RawPath != "" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if p == "/" && r.Method == http.MethodGet {
			// The legacy dashboard includes finance and time-entry widgets.
			http.Redirect(w, r, "/jobs", http.StatusSeeOther)
			return
		}
		if !atmoRouteAllowed(u.Role, r.Method, p) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func atmoRouteAllowed(role, method, p string) bool {
	if role == "admin" {
		return true
	}
	if role != "dispatcher" && role != "tech" && role != "technician" {
		return false
	}
	if (p == "/change-password" || p == "/preferences") && (method == http.MethodGet || method == http.MethodPost) {
		return true
	}
	if p == "/logout" && method == http.MethodPost {
		return true
	}
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	if parts[0] == "jobs" {
		if method == http.MethodGet {
			if len(parts) == 1 || (len(parts) == 2 && positiveID(parts[1])) {
				return true
			}
			if len(parts) == 3 && positiveID(parts[1]) && (parts[2] == "activity" || parts[2] == "comments") {
				return true
			}
		}
		if len(parts) == 3 && positiveID(parts[1]) && parts[2] == "status" && method == http.MethodPost {
			return true
		}
		if role == "dispatcher" {
			if method == http.MethodGet {
				return (len(parts) == 2 && (parts[1] == "new" || parts[1] == "activity")) ||
					(len(parts) == 3 && positiveID(parts[1]) && parts[2] == "edit")
			}
			if method == http.MethodPost {
				return len(parts) == 1 || (len(parts) == 2 && positiveID(parts[1])) || (len(parts) == 3 && positiveID(parts[1]) && parts[2] == "comments")
			}
		}
		return false
	}
	// Read-only job attachments remain subject to the file's object policy.
	if len(parts) == 2 && parts[0] == "files" && positiveID(parts[1]) && method == http.MethodGet {
		return true
	}
	if role != "dispatcher" {
		return false
	}
	if method == http.MethodGet && (p == "/schedule" || p == "/schedule/activity") {
		return true
	}
	if parts[0] != "customers" {
		return false
	}
	if len(parts) == 1 {
		return method == http.MethodGet || method == http.MethodPost
	}
	if len(parts) == 2 && (parts[1] == "new" || parts[1] == "activity") {
		return method == http.MethodGet
	}
	if !positiveID(parts[1]) {
		return false
	}
	if len(parts) == 2 {
		return method == http.MethodGet || method == http.MethodPost
	}
	if len(parts) == 3 && (parts[2] == "edit" || parts[2] == "activity" || parts[2] == "comments") {
		return method == http.MethodGet || (parts[2] == "comments" && method == http.MethodPost)
	}
	if parts[2] != "contacts" && parts[2] != "locations" {
		return false
	}
	if len(parts) == 3 {
		return method == http.MethodGet || method == http.MethodPost
	}
	if len(parts) == 4 {
		switch parts[3] {
		case "new", "options":
			return method == http.MethodGet
		case "inline":
			return method == http.MethodPost
		default:
			return positiveID(parts[3]) && method == http.MethodPost
		}
	}
	return len(parts) == 5 && positiveID(parts[3]) &&
		((parts[4] == "edit" && method == http.MethodGet) || (parts[4] == "delete" && method == http.MethodPost))
}

func positiveID(value string) bool {
	id, err := strconv.ParseInt(value, 10, 64)
	return err == nil && id > 0
}
