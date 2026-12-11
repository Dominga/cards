// Package caldav speaks CalDAV to a calendar application, as the Calendar and
// the Reminders of an iPhone: it shows the events and the dated cards of a
// family and takes back one thing only, whether a task is completed.
package caldav

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/Dominga/cards/internal/auth"
	"github.com/Dominga/cards/internal/files"
	"github.com/Dominga/cards/internal/ics"
	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// Paths: the home of the calendars, and the two collections in it.
const (
	Home       = "/caldav/"
	EventsPath = Home + "events/"
	TasksPath  = Home + "tasks/"
)

// capabilities go into the DAV header of every answer.
const capabilities = "1, 2, calendar-access"

// Config is what the endpoint needs to know about the server it runs on.
type Config struct {
	// Files is where the uploaded files live: a card opened back may take its
	// copies away, and their files go with them.
	Files files.Dir
	// Morning is the wall-clock time a task with a day and no time rings at, HH:MM.
	Morning string
	// Base is the public address of the app, "" when the server does not know
	// it. A link to a card is made from it.
	Base string
	// Client tells the address a request came from; the failures of a client
	// are counted apart from those of the others.
	Client func(*http.Request) string
}

// Server carries what the CalDAV endpoint needs.
type Server struct {
	store    *store.Store
	basic    *auth.Basic
	sessions *auth.Sessions
	files    files.Dir
	log      *slog.Logger
	morning  string
	base     string
	client   func(*http.Request) string
}

// New builds the endpoint.
func New(st *store.Store, basic *auth.Basic, sessions *auth.Sessions, log *slog.Logger, cfg Config) *Server {
	return &Server{
		store: st, basic: basic, sessions: sessions, files: cfg.Files, log: log,
		morning: cfg.Morning, base: cfg.Base, client: cfg.Client,
	}
}

// Mount registers the endpoint on the mux.
//
// A calendar application starts at the root of the site: it asks the root for
// the principal and follows from there. The SPA is served by nginx at the root
// in production, which hands the WebDAV methods to this server.
func (s *Server) Mount(mux *http.ServeMux) {
	// The root alone takes OPTIONS and PROPFIND: a pattern for every path
	// under it would clash with the well-known address, which takes every method.
	mux.HandleFunc("OPTIONS /{$}", s.options)
	mux.HandleFunc("PROPFIND /{$}", s.propfindRoot)
	mux.HandleFunc("/.well-known/caldav", s.wellKnown)
	mux.HandleFunc("/caldav", s.wellKnown)
	mux.HandleFunc("/caldav/", s.route)
}

// target is what a request is about: the root of the site, the home of the
// calendars, a collection, or one object of a collection.
type target struct {
	root bool
	home bool
	// set is the collection, also for one of its objects.
	set *collection
	// uid names an object of the collection; empty for the collection itself.
	// id is the number of the event or the card behind it.
	uid string
	id  int64
}

// resolve tells what a path names.
func resolve(path string) (*target, bool) {
	switch path {
	case "/":
		return &target{root: true}, true
	case Home:
		return &target{home: true}, true
	}
	for _, c := range both {
		if path == c.path {
			return &target{set: c}, true
		}
		if !strings.HasPrefix(path, c.path) {
			continue
		}
		name := strings.TrimPrefix(path, c.path)
		if !strings.HasSuffix(name, ics.Extension) {
			return nil, false
		}
		uid := strings.TrimSuffix(name, ics.Extension)
		_, id, err := ics.SplitUID(uid)
		if err != nil {
			return nil, false
		}
		return &target{set: c, uid: uid, id: id}, true
	}
	return nil, false
}

// allowed lists the methods that make sense at a place.
func (t *target) allowed() []string {
	switch {
	case t.root:
		return []string{"OPTIONS", "PROPFIND"}
	case t.home:
		return []string{"OPTIONS", "GET", "HEAD", "PROPFIND", "REPORT"}
	case t.uid != "":
		if t.set.writable {
			return []string{"OPTIONS", "GET", "HEAD", "PROPFIND", "PUT"}
		}
		return []string{"OPTIONS", "GET", "HEAD", "PROPFIND"}
	}
	return []string{"OPTIONS", "GET", "HEAD", "PROPFIND", "PROPPATCH", "REPORT"}
}

// route answers everything under the home of the calendars.
func (s *Server) route(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("DAV", capabilities)
	defer s.notBroken(w, r)

	where, ok := resolve(r.URL.Path)
	if !ok {
		// Nothing can be made at a place that is not there; reading it finds nothing.
		if web.Reads(r) {
			if s.user(w, r, false) != nil {
				http.Error(w, "There is nothing at this address.", http.StatusNotFound)
			}
			return
		}
		s.refuse(w, r)
		return
	}
	w.Header().Set("Allow", strings.Join(where.allowed(), ", "))
	// A change of properties is taken or refused one property at a time, in
	// the shape a client reads as final.
	if r.Method == "PROPPATCH" {
		s.proppatch(w, r, where)
		return
	}
	switch {
	case where.uid != "":
		switch r.Method {
		case http.MethodOptions:
			w.WriteHeader(http.StatusOK)
		case http.MethodGet, http.MethodHead:
			s.serve(w, r, where)
		case "PROPFIND":
			s.propfind(w, r, where)
		case http.MethodPut:
			s.put(w, r, where)
		default:
			s.refuse(w, r)
		}
	case where.set != nil:
		switch r.Method {
		case http.MethodOptions:
			w.WriteHeader(http.StatusOK)
		case "PROPFIND":
			s.propfind(w, r, where)
		case "REPORT":
			s.report(w, r, where)
		case http.MethodGet, http.MethodHead:
			s.explain(w, r, where.set)
		default:
			s.refuse(w, r)
		}
	default:
		switch r.Method {
		case http.MethodOptions:
			w.WriteHeader(http.StatusOK)
		case "PROPFIND":
			s.propfind(w, r, where)
		case http.MethodGet, http.MethodHead:
			s.explain(w, r, nil)
		default:
			s.refuse(w, r)
		}
	}
}

// propfindRoot answers the first request of a client, which knows nothing but
// the address of the site.
func (s *Server) propfindRoot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("DAV", capabilities)
	w.Header().Set("Allow", "OPTIONS, PROPFIND")
	defer s.notBroken(w, r)
	s.propfind(w, r, &target{root: true})
}

// wellKnown sends a client from the well-known address to the home of the
// calendars. 308 keeps the method, which is not always GET.
func (s *Server) wellKnown(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("DAV", capabilities)
	if r.Method == http.MethodOptions {
		w.Header().Set("Allow", "OPTIONS, PROPFIND")
		w.WriteHeader(http.StatusOK)
		return
	}
	w.Header().Set("Location", Home)
	w.WriteHeader(http.StatusPermanentRedirect)
}

// options names what the server speaks. It is asked before anything else and
// needs no user.
func (s *Server) options(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("DAV", capabilities)
	w.Header().Set("Allow", "OPTIONS, PROPFIND")
	w.WriteHeader(http.StatusOK)
}

// explain answers a browser that opened the address of the calendars.
func (s *Server) explain(w http.ResponseWriter, r *http.Request, c *collection) {
	user := s.user(w, r, false)
	if user == nil {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if user.Locale == "en" {
		fmt.Fprintln(w, "This address is for a calendar application, such as the Calendar of an iPhone. Add it there as a CalDAV account with the name and the password of your account.")
		if c != nil {
			fmt.Fprintf(w, "The calendar of events: %s  The reminders of the cards: %s\n", EventsPath, TasksPath)
		}
		return
	}
	fmt.Fprintln(w, "Этот адрес — для календарного приложения, например Календаря на iPhone. Добавьте его туда как учётную запись CalDAV с именем и паролем своего аккаунта.")
	if c != nil {
		fmt.Fprintf(w, "Календарь с событиями: %s  Напоминания из карточек: %s\n", EventsPath, TasksPath)
	}
}

// refuse answers a request that would change more than a client may.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request) {
	if s.user(w, r, true) == nil {
		return
	}
	http.Error(w, "This calendar does not take this change.", http.StatusForbidden)
}

// user answers the user a request is for, or nil after writing the answer.
// Reading accepts the session of a browser too, so that the address of the
// calendars can be opened from the app. A change wants the name and the
// password, as a client sends them with every request.
func (s *Server) user(w http.ResponseWriter, r *http.Request, write bool) *store.User {
	if _, _, ok := r.BasicAuth(); !ok && !write {
		if sess, _, err := s.sessions.Load(r); err == nil && sess != nil {
			return sess.User
		}
	}
	return s.basic.User(w, r, "caldav|"+s.client(r))
}

// notBroken keeps a failure of the server from reaching a calendar client as a
// 500: on a write the client would show a change as saved that never happened.
func (s *Server) notBroken(w http.ResponseWriter, r *http.Request) {
	if v := recover(); v != nil {
		if v == http.ErrAbortHandler {
			panic(v)
		}
		s.log.Error("panic serving a CalDAV request", "method", r.Method, "path", r.URL.Path,
			"panic", v, "stack", string(debug.Stack()))
		s.fail(w, r, nil)
	}
}

// fail answers a request the server could not carry out. A client that could
// not read tries again later on its own; a client whose change was not taken
// must be told so, and anything but an error would tell it the opposite.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil {
		web.Error(w, web.StatusClientClosed, "canceled", "The client closed the request.")
		return
	}
	if err != nil {
		s.log.Error("CalDAV request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	}
	web.Unavailable(w, r)
}
