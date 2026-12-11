package caldav

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Dominga/cards/internal/ics"
	"github.com/Dominga/cards/internal/store"
)

// calendarType is the content type of every object.
const calendarType = "text/calendar; charset=utf-8"

// serve sends an object as the server keeps it.
func (s *Server) serve(w http.ResponseWriter, r *http.Request, where *target) {
	user := s.user(w, r, false)
	if user == nil {
		return
	}
	o, err := s.object(r.Context(), user, where.set, where.uid)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "There is nothing at this address.", http.StatusNotFound)
			return
		}
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", calendarType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("ETag", o.ETag())
	if holds(r, o.ETag()) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Length", strconv.Itoa(len(o.Data)))
		return
	}
	_, _ = w.Write(o.Data)
}

// put takes back the one change a client may make to the board: whether a task
// is done. Anything else a client changes in its copy of a task is not taken.
// The client is answered with success and the object as the server keeps it,
// without an etag, so that it reads the object again instead of keeping its own.
func (s *Server) put(w http.ResponseWriter, r *http.Request, where *target) {
	if !where.set.writable {
		s.refuse(w, r)
		return
	}
	user := s.user(w, r, true)
	if user == nil {
		return
	}
	body, err := readBody(r)
	if err != nil {
		http.Error(w, "The change was not saved: the object is too large.", http.StatusForbidden)
		return
	}
	task, err := ics.ReadTask(body)
	if err != nil || task.UID != where.uid {
		http.Error(w, "This calendar does not take this change.", http.StatusForbidden)
		return
	}
	card, err := s.store.CardByID(r.Context(), where.id, user.ID)
	if err != nil {
		// A client cannot make a task here, so one that is not there is refused.
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "There is no such task in this calendar.", http.StatusForbidden)
			return
		}
		s.fail(w, r, err)
		return
	}
	o := cardObject(where.set, card, s.style(user))
	if o == nil {
		http.Error(w, "There is no such task in this calendar.", http.StatusForbidden)
		return
	}
	if holds(r, o.ETag()) || !keeps(r, o.ETag()) {
		// The client asks to change what it saw, and that is not what is here.
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}
	if task.Says && task.Done != card.Done() {
		s.complete(w, r, card, task.Done, user)
		return
	}
	w.Header().Set("Content-Type", calendarType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(o.Data)
}

// complete marks a card done, or opens it back, as the board does. The client
// gets the etag of what the server made of the card.
func (s *Server) complete(w http.ResponseWriter, r *http.Request, card *store.Card, done bool, user *store.User) {
	stored, err := s.store.SetCardDone(r.Context(), card.ID, done, user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(stored) > 0 {
		if err := s.files.Remove(stored...); err != nil {
			s.log.Warn("could not remove the files of a dropped card", "err", err)
		}
	}
	card, err = s.store.CardByID(r.Context(), card.ID, user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if o := cardObject(tasks, card, s.style(user)); o != nil {
		w.Header().Set("ETag", o.ETag())
	}
	w.WriteHeader(http.StatusNoContent)
}

// holds tells whether the client already has the object: it names the etag in
// If-None-Match, as a request that asks whether its copy is still good.
func holds(r *http.Request, etag string) bool {
	for _, list := range r.Header.Values("If-None-Match") {
		for _, tag := range strings.Split(list, ",") {
			if tag == "*" || strings.TrimPrefix(strings.TrimSpace(tag), "W/") == etag {
				return true
			}
		}
	}
	return false
}

// keeps tells whether the client changes what it saw: the etag it names in
// If-Match is the one the object has.
func keeps(r *http.Request, etag string) bool {
	lists := r.Header.Values("If-Match")
	if len(lists) == 0 {
		return true
	}
	for _, list := range lists {
		for _, tag := range strings.Split(list, ",") {
			if tag == "*" || strings.TrimSpace(tag) == etag {
				return true
			}
		}
	}
	return false
}
