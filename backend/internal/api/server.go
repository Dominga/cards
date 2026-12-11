// Package api is the JSON API under /api/v1.
package api

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/Dominga/cards/internal/auth"
	"github.com/Dominga/cards/internal/caldav"
	"github.com/Dominga/cards/internal/config"
	"github.com/Dominga/cards/internal/files"
	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// Login throttling: failures are counted per user name and client address.
const (
	loginMaxFailures = 10
	loginWindow      = 10 * time.Minute
)

// Server carries the dependencies of the API handlers.
type Server struct {
	store *store.Store
	// files is the directory the uploaded files live in.
	files    files.Dir
	cfg      config.Config
	log      *slog.Logger
	sessions *auth.Sessions
	limiter  *auth.Limiter
	version  string
	// caldav speaks to the Calendar and the Reminders of a phone.
	caldav *caldav.Server
}

// New builds the API on top of the store. The directory of the uploaded files
// must exist.
func New(st *store.Store, cfg config.Config, log *slog.Logger, version string) *Server {
	s := &Server{
		store:    st,
		files:    files.Dir(cfg.FilesDir()),
		cfg:      cfg,
		log:      log,
		sessions: auth.NewSessions(st, cfg.SessionTTL, cfg.IsProduction()),
		limiter:  auth.NewLimiter(loginMaxFailures, loginWindow),
		version:  version,
	}
	s.caldav = caldav.New(st, auth.NewBasic(st, auth.NewLimiter(loginMaxFailures, loginWindow), auth.BasicTTL),
		s.sessions, log, caldav.Config{
			Files:   s.files,
			Morning: cfg.AllDayReminder,
			Base:    cfg.PublicURL,
			Client:  s.clientIP,
		})
	return s
}

// Mount registers every route on the mux.
func (s *Server) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/meta", s.meta)
	mux.HandleFunc("GET /api/v1/setup", s.setupStatus)
	mux.HandleFunc("POST /api/v1/setup/admin", s.setupAdmin)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)

	mux.Handle("POST /api/v1/auth/logout", s.authed(s.logout))
	mux.Handle("GET /api/v1/auth/me", s.authed(s.me))
	mux.Handle("POST /api/v1/auth/password", s.authed(s.changePassword))
	mux.Handle("PATCH /api/v1/auth/preferences", s.authed(s.preferences))

	mux.Handle("GET /api/v1/users", s.authed(s.listUsers))
	mux.Handle("POST /api/v1/users", s.admin(s.createUser))
	mux.Handle("PATCH /api/v1/users/{id}", s.admin(s.updateUser))
	mux.Handle("DELETE /api/v1/users/{id}", s.admin(s.deleteUser))

	mux.Handle("GET /api/v1/boards", s.authed(s.listBoards))
	mux.Handle("POST /api/v1/boards", s.authed(s.createBoard))
	mux.Handle("GET /api/v1/boards/{id}", s.authed(s.getBoard))
	mux.Handle("PATCH /api/v1/boards/{id}", s.authed(s.updateBoard))
	mux.Handle("POST /api/v1/boards/{id}/move", s.authed(s.moveBoard))
	mux.Handle("DELETE /api/v1/boards/{id}", s.authed(s.deleteBoard))
	mux.Handle("POST /api/v1/boards/{id}/lists", s.authed(s.createList))
	mux.Handle("POST /api/v1/boards/{id}/labels", s.authed(s.createLabel))

	mux.Handle("PATCH /api/v1/lists/{id}", s.authed(s.renameList))
	mux.Handle("POST /api/v1/lists/{id}/move", s.authed(s.moveList))
	mux.Handle("DELETE /api/v1/lists/{id}", s.authed(s.deleteList))

	mux.Handle("POST /api/v1/lists/{id}/cards", s.authed(s.createCard))
	mux.Handle("GET /api/v1/cards/{id}", s.authed(s.getCard))
	mux.Handle("PATCH /api/v1/cards/{id}", s.authed(s.updateCard))
	mux.Handle("POST /api/v1/cards/{id}/move", s.authed(s.moveCard))
	mux.Handle("POST /api/v1/cards/{id}/done", s.authed(s.doneCard))
	mux.Handle("POST /api/v1/cards/{id}/reopen", s.authed(s.reopenCard))
	mux.Handle("DELETE /api/v1/cards/{id}", s.authed(s.deleteCard))
	mux.Handle("POST /api/v1/cards/{id}/checklist", s.authed(s.addChecklistItem))
	mux.Handle("POST /api/v1/cards/{id}/attachments", s.authed(s.uploadAttachment))
	mux.Handle("GET /api/v1/attachments/{id}", s.authed(s.downloadAttachment))
	mux.Handle("DELETE /api/v1/attachments/{id}", s.authed(s.deleteAttachment))

	mux.Handle("GET /api/v1/calendar", s.authed(s.calendar))
	mux.Handle("POST /api/v1/events", s.authed(s.createEvent))
	mux.Handle("GET /api/v1/events/{id}", s.authed(s.getEvent))
	mux.Handle("PATCH /api/v1/events/{id}", s.authed(s.updateEvent))
	mux.Handle("DELETE /api/v1/events/{id}", s.authed(s.deleteEvent))

	mux.Handle("PATCH /api/v1/labels/{id}", s.authed(s.updateLabel))
	mux.Handle("DELETE /api/v1/labels/{id}", s.authed(s.deleteLabel))
	mux.Handle("PATCH /api/v1/checklist/{id}", s.authed(s.updateChecklistItem))
	mux.Handle("DELETE /api/v1/checklist/{id}", s.authed(s.deleteChecklistItem))

	s.caldav.Mount(mux)
}

// authed wraps a handler that needs a signed-in user.
func (s *Server) authed(h http.HandlerFunc) http.Handler { return s.sessions.Require(h) }

// admin wraps a handler that only administrators may call.
func (s *Server) admin(h http.HandlerFunc) http.Handler {
	return s.sessions.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !auth.SessionFrom(r.Context()).User.IsAdmin {
			web.Error(w, http.StatusForbidden, "forbidden", "Administrator rights are required.")
			return
		}
		h(w, r)
	}))
}

// publicUser is a user as the API shows it: never the password hash.
type publicUser struct {
	ID             int64  `json:"id"`
	Username       string `json:"username"`
	DisplayName    string `json:"display_name"`
	IsAdmin        bool   `json:"is_admin"`
	Locale         string `json:"locale"`
	RemindersScope string `json:"reminders_scope"`
	// TimeZone is the zone of the account, empty until the user picks one.
	TimeZone string `json:"time_zone"`
	Disabled bool   `json:"disabled"`
}

func toPublicUser(u *store.User) publicUser {
	return publicUser{
		ID:             u.ID,
		Username:       u.Username,
		DisplayName:    u.DisplayName,
		IsAdmin:        u.IsAdmin,
		Locale:         u.Locale,
		RemindersScope: u.RemindersScope,
		TimeZone:       u.TimeZone,
		Disabled:       !u.Active(),
	}
}

type sessionResponse struct {
	User publicUser `json:"user"`
	CSRF string     `json:"csrf"`
}

// current returns the user of the request.
func current(r *http.Request) *store.User { return auth.SessionFrom(r.Context()).User }

// clientIP returns the address a request came from. Behind nginx the real
// address travels in X-Real-IP; it is trusted only in production, where the
// server is not reachable directly.
func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.IsProduction() {
		if ip := r.Header.Get("X-Real-IP"); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// fail turns a storage error into an error response. Only errors.Is decides:
// unexpected errors are logged and answered as 500 without details.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		web.Error(w, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, store.ErrConflict):
		web.Error(w, http.StatusConflict, "conflict", "It already exists.")
	case errors.Is(err, store.ErrSetupDone):
		web.Error(w, http.StatusNotFound, "not_found", "Not found.")
	default:
		// A client that closed the connection, as a page reload does, cancels the
		// request. That is its doing, not a failure of the server.
		if r.Context().Err() != nil {
			s.log.Debug("client closed the request", "method", r.Method, "path", r.URL.Path)
			web.Error(w, web.StatusClientClosed, "canceled", "The client closed the request.")
			return
		}
		s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		web.Error(w, http.StatusInternalServerError, "internal", "Internal server error.")
	}
}

// badRequest answers 400 for a body that does not parse.
func badRequest(w http.ResponseWriter, err error) {
	web.Error(w, http.StatusBadRequest, "validation", "Invalid request: "+err.Error())
}

// meta answers GET /api/v1/meta: what the app needs before anything else.
type metaResponse struct {
	App                string      `json:"app"`
	Version            string      `json:"version"`
	User               *publicUser `json:"user"`
	CSRF               string      `json:"csrf,omitempty"`
	SetupRequired      bool        `json:"setup_required"`
	CalDAVURL          string      `json:"caldav_url,omitempty"`
	MaxAttachmentBytes int64       `json:"max_attachment_bytes"`
	AllDayReminder     string      `json:"allday_reminder"`
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	sess, _, err := s.sessions.Load(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	setupRequired, err := s.store.SetupRequired(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}

	resp := metaResponse{
		App:                "cards",
		Version:            s.version,
		SetupRequired:      setupRequired,
		MaxAttachmentBytes: s.cfg.MaxAttachmentBytes,
		AllDayReminder:     s.cfg.AllDayReminder,
	}
	if sess != nil {
		user := toPublicUser(sess.User)
		resp.User = &user
		resp.CSRF = sess.CSRF
		if s.cfg.PublicURL != "" {
			resp.CalDAVURL = s.cfg.PublicURL + "/caldav/"
		}
	}
	web.JSON(w, http.StatusOK, resp)
}
