package caldav

import (
	"context"
	"net/http"

	"github.com/Dominga/cards/internal/store"
)

// proppatch answers a change to the properties of a calendar or of its home.
//
// One thing is taken: the place of a list among the lists of the user, which
// a phone gives a list of reminders as soon as it sees the list. Every other
// property is refused on its own, as a protected one, which a client takes as
// final. Nothing of it changes what the calendar holds.
func (s *Server) proppatch(w http.ResponseWriter, r *http.Request, where *target) {
	user := s.user(w, r, true)
	if user == nil {
		return
	}
	data, err := readBody(r)
	if err != nil {
		http.Error(w, "The body of the request is too large.", http.StatusForbidden)
		return
	}
	root, err := readXML(data)
	if err != nil || root.name != "propertyupdate" {
		http.Error(w, "The body is not a change of properties.", http.StatusBadRequest)
		return
	}
	taken, refused, err := s.changed(r.Context(), user, where, root)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	multistatus(w, []answer{{href: r.URL.Path, found: taken, refused: refused}}, false)
}

// changed carries out a propertyupdate as far as it may be taken, and tells
// the properties that were taken and those that were not.
func (s *Server) changed(ctx context.Context, user *store.User, where *target, root *element) (taken, refused []property, err error) {
	for _, kind := range []string{"set", "remove"} {
		for _, update := range root.all(kind) {
			prop := update.get("prop")
			if prop == nil {
				continue
			}
			for _, p := range prop.children {
				change := property{name: p.name, space: p.space}
				if !mayKeep(where, kind, p) {
					refused = append(refused, change)
					continue
				}
				if kind == "set" {
					err = s.store.SetCalendarSetting(ctx, user.ID, where.set.path, p.name, p.text)
				} else {
					err = s.store.DeleteCalendarSetting(ctx, user.ID, where.set.path, p.name)
				}
				if err != nil {
					return nil, nil, err
				}
				taken = append(taken, change)
			}
		}
	}
	byName(taken)
	byName(refused)
	return taken, refused, nil
}

// mayKeep tells whether a propertyupdate may be taken: only a place of a
// list, on the calendar itself and not on one of its objects, asked for in
// the namespace of Apple, and short enough to be a place.
func mayKeep(where *target, kind string, p *element) bool {
	if where.set == nil || where.uid != "" || kept[p.name] != p.space || len(p.children) > 0 || len(p.attrs) > 0 {
		return false
	}
	return kind == "remove" || (p.text != "" && len(p.text) <= longest)
}
