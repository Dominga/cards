package caldav

import (
	"context"
	"errors"
	"net/http"

	"cards/internal/ics"
	"cards/internal/store"
)

// finiteDepth is the refusal of a PROPFIND that wants the whole tree at once.
const finiteDepth = `<?xml version="1.0" encoding="utf-8"?>` + "\r\n" +
	`<D:error xmlns:D="DAV:"><D:propfind-finite-depth/></D:error>`

// propfind tells what a place is like and what lies in it. With depth 0 the
// answer is about the place itself; with depth 1 also about what lies directly
// in it: the calendars in the home, the objects in a calendar.
func (s *Server) propfind(w http.ResponseWriter, r *http.Request, where *target) {
	user := s.user(w, r, false)
	if user == nil {
		return
	}
	depth := r.Header.Get("Depth")
	if depth == "infinity" {
		// Every object of every calendar at once is more than a calendar client
		// asks for, and more than the server should build for one request.
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(finiteDepth))
		return
	}
	req, err := readRequest(r)
	if err != nil {
		http.Error(w, "The body is not a request for properties.", http.StatusBadRequest)
		return
	}
	answers, err := s.describes(r.Context(), user, where, depth == "1", req)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "There is nothing at this address.", http.StatusNotFound)
			return
		}
		s.fail(w, r, err)
		return
	}
	multistatus(w, answers)
}

// describes answers for a place and, when asked, for what lies directly in it.
func (s *Server) describes(ctx context.Context, user *store.User, where *target, deep bool, req *request) ([]answer, error) {
	if where.uid != "" {
		o, err := s.object(ctx, user, where.set, where.uid)
		if err != nil {
			return nil, err
		}
		return []answer{describe(where.set.path+ics.Resource(o.UID), objectProps(o), req)}, nil
	}
	ctag, err := s.store.SyncSeq(ctx)
	if err != nil {
		return nil, err
	}
	var answers []answer
	switch {
	case where.root:
		// The root holds the home of the calendars and nothing else.
		answers = append(answers, describe("/", principalProps(), req))
		if deep {
			answers = append(answers, describe(Home, principalProps(), req))
		}
	case where.home:
		answers = append(answers, describe(Home, principalProps(), req))
		if deep {
			for _, c := range both {
				answers = append(answers, describe(c.path, collectionProps(c, user, ctag), req))
			}
		}
	default:
		answers = append(answers, describe(where.set.path, collectionProps(where.set, user, ctag), req))
		if deep {
			objects, err := s.objects(ctx, user, where.set)
			if err != nil {
				return nil, err
			}
			for _, o := range objects {
				answers = append(answers, describe(where.set.path+ics.Resource(o.UID), objectProps(o), req))
			}
		}
	}
	return answers, nil
}
