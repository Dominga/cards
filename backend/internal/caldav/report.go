package caldav

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Dominga/cards/internal/ics"
	"github.com/Dominga/cards/internal/store"
)

// unsupportedReport is the refusal of a REPORT the server does not speak.
const unsupportedReport = `<?xml version="1.0" encoding="utf-8"?>` + "\r\n" +
	`<D:error xmlns:D="DAV:"><D:supported-report/></D:error>`

// errNoReport names a report the server does not have.
var errNoReport = errors.New("the report is not supported")

// report answers a query about the objects of a calendar. calendar-query takes
// the objects of a span of time; calendar-multiget takes the objects it names
// by their addresses. A client compares the ctag of a calendar with what it
// saw last, asks for the etags of a span, and then for the bodies of those
// that are new to it.
func (s *Server) report(w http.ResponseWriter, r *http.Request, where *target) {
	user := s.user(w, r, false)
	if user == nil {
		return
	}
	if where.set == nil {
		http.Error(w, "This is not a calendar.", http.StatusForbidden)
		return
	}
	data, err := readBody(r)
	if err != nil {
		http.Error(w, "The body of the request is too large.", http.StatusForbidden)
		return
	}
	root, err := readXML(data)
	if err != nil || root.get("prop") == nil {
		http.Error(w, "The body is not a report.", http.StatusBadRequest)
		return
	}
	req := ask(root)
	req.brief = askedBriefly(r)
	answers, err := s.reported(r.Context(), user, where.set, root, req)
	if err != nil {
		switch {
		case errors.Is(err, errNoReport):
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(unsupportedReport))
		case errors.Is(err, store.ErrNotFound):
			http.Error(w, "There is nothing at this address.", http.StatusNotFound)
		default:
			s.fail(w, r, err)
		}
		return
	}
	multistatus(w, answers, req.brief)
}

// reported runs the report of the body on one calendar.
func (s *Server) reported(ctx context.Context, user *store.User, c *collection, root *element, req *request) ([]answer, error) {
	switch root.name {
	case "calendar-query":
		objects, err := s.objects(ctx, user, c)
		if err != nil {
			return nil, err
		}
		f := readFilter(root)
		var answers []answer
		for _, o := range objects {
			if f.matches(o) {
				answers = append(answers, describe(c.path+ics.Resource(o.UID), objectProps(o), req))
			}
		}
		return answers, nil
	case "calendar-multiget":
		var answers []answer
		for _, h := range root.all("href") {
			a, err := s.named(ctx, user, c, strings.TrimSpace(h.text), req)
			if err != nil {
				return nil, err
			}
			answers = append(answers, a)
		}
		return answers, nil
	}
	return nil, errNoReport
}

// named answers for the object a client asked for by its address, or 404 when
// there is none: that is how a client learns that an object is gone.
func (s *Server) named(ctx context.Context, user *store.User, c *collection, href string, req *request) (answer, error) {
	gone := answer{href: href, status: http.StatusNotFound}
	where, ok := resolve(pathOf(href))
	if !ok || where.set != c || where.uid == "" {
		return gone, nil
	}
	o, err := s.object(ctx, user, c, where.uid)
	if errors.Is(err, store.ErrNotFound) {
		return gone, nil
	}
	if err != nil {
		return answer{}, err
	}
	return describe(c.path+ics.Resource(o.UID), objectProps(o), req), nil
}
