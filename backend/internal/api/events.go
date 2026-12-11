package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

const (
	maxEventTitle    = 200
	maxEventNotes    = 5000
	maxEventLocation = 200
	// A reminder can be set up to a week ahead.
	maxReminderMinutes = 7 * 24 * 60
)

// eventJSON is an event as the API shows it. For an all-day event start_at and
// end_at are dates (YYYY-MM-DD) and end_at is its last day; otherwise they are
// instants in UTC.
type eventJSON struct {
	ID              int64        `json:"id"`
	Title           string       `json:"title"`
	Notes           string       `json:"notes"`
	Location        string       `json:"location"`
	StartAt         string       `json:"start_at"`
	EndAt           string       `json:"end_at"`
	AllDay          bool         `json:"all_day"`
	Color           string       `json:"color"`
	ReminderMinutes *int         `json:"reminder_minutes"`
	Visibility      string       `json:"visibility"`
	Members         []publicUser `json:"members"`
	CreatedAt       string       `json:"created_at"`
	UpdatedAt       string       `json:"updated_at"`
	Version         int          `json:"version"`
}

func toEventJSON(e *store.Event, users userIndex) eventJSON {
	return eventJSON{
		ID:              e.ID,
		Title:           e.Title,
		Notes:           e.Notes,
		Location:        e.Location,
		StartAt:         e.StartAt,
		EndAt:           e.EndAt,
		AllDay:          e.AllDay,
		Color:           e.Color,
		ReminderMinutes: e.ReminderMinutes,
		Visibility:      e.Visibility,
		Members:         users.list(e.Members),
		CreatedAt:       e.CreatedAt,
		UpdatedAt:       e.UpdatedAt,
		Version:         e.Version,
	}
}

// eventChanges is the body of the event endpoints. For POST the title, the
// start and the end are required; for PATCH a nil field stays as it is.
type eventChanges struct {
	Title      *string  `json:"title"`
	Notes      *string  `json:"notes"`
	Location   *string  `json:"location"`
	StartAt    *string  `json:"start_at"`
	EndAt      *string  `json:"end_at"`
	AllDay     *bool    `json:"all_day"`
	Color      *string  `json:"color"`
	Visibility *string  `json:"visibility"`
	MemberIDs  *[]int64 `json:"member_ids"`
	Version    *int     `json:"version"`
	// Reminder stands apart: a field left out changes nothing, null takes the reminder off.
	Reminder reminderField `json:"reminder_minutes"`
}

// reminderField is the reminder of eventChanges. Given is false when the
// request left the field out; Value is nil for null.
type reminderField struct {
	Given bool
	Value *int
}

// UnmarshalJSON tells a field left out from one set to null.
func (r *reminderField) UnmarshalJSON(body []byte) error {
	r.Given = true
	r.Value = nil
	if string(body) == "null" {
		return nil
	}
	var minutes int
	if err := json.Unmarshal(body, &minutes); err != nil {
		return err
	}
	r.Value = &minutes
	return nil
}

// visibleEvent answers an event the user may see, or writes 404: an event they
// may not see does not exist for them.
func (s *Server) visibleEvent(w http.ResponseWriter, r *http.Request, id int64) (*store.Event, bool) {
	event, err := s.store.EventByID(r.Context(), id, current(r).ID)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return event, true
}

// writeEvent answers with one event in its current state.
func (s *Server) writeEvent(w http.ResponseWriter, r *http.Request, status int, id int64) {
	event, err := s.store.EventByID(r.Context(), id, current(r).ID)
	// The event was there a moment ago: not finding it now means that the change
	// cut the user off from it, for example by leaving its last member list.
	// There is nothing left to show them.
	if errors.Is(err, store.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	users, err := s.userIndex(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, status, toEventJSON(event, users))
}

// limitedText trims a text and refuses one that is too long.
func limitedText(w http.ResponseWriter, text string, max int, what string) (string, bool) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > max {
		web.Error(w, http.StatusBadRequest, "validation", "The "+what+" is too long.")
		return "", false
	}
	return text, true
}

// eventTime normalizes the start or the end of an event: an all-day event keeps
// its date, an event with a time is stored as an instant in UTC.
func eventTime(allDay bool, value string) (string, error) {
	if allDay {
		if _, err := time.Parse("2006-01-02", value); err != nil {
			return "", errors.New("An all-day event takes dates, YYYY-MM-DD.")
		}
		return value, nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", errors.New("The event takes its times as RFC 3339, with a zone.")
	}
	return store.FormatTime(t), nil
}

// eventPatch checks the asked changes against the event they apply to and
// returns them as the store takes them, together with the event as it will be.
// For a new event pass one that only has the default visibility. A private
// event keeps at least one member: the user making it private is its first one,
// and the last one cannot leave.
func (s *Server) eventPatch(w http.ResponseWriter, r *http.Request, event *store.Event, req eventChanges, creating bool) (store.EventChanges, *store.Event, bool) {
	var ch store.EventChanges
	next := *event

	if req.Title != nil {
		title, ok := cleanText(w, *req.Title, maxEventTitle, "title")
		if !ok {
			return ch, nil, false
		}
		next.Title, ch.Title = title, &title
	}
	if creating && next.Title == "" {
		web.Error(w, http.StatusBadRequest, "validation", "The title is required.")
		return ch, nil, false
	}
	for _, field := range []struct {
		asked *string
		next  *string
		into  **string
		max   int
		what  string
	}{
		{req.Notes, &next.Notes, &ch.Notes, maxEventNotes, "notes"},
		{req.Location, &next.Location, &ch.Location, maxEventLocation, "location"},
	} {
		if field.asked == nil {
			continue
		}
		text, ok := limitedText(w, *field.asked, field.max, field.what)
		if !ok {
			return ch, nil, false
		}
		*field.next, *field.into = text, &text
	}
	if req.AllDay != nil {
		next.AllDay, ch.AllDay = *req.AllDay, req.AllDay
	}
	if creating && (req.StartAt == nil || req.EndAt == nil) {
		web.Error(w, http.StatusBadRequest, "validation", "The start and the end are required.")
		return ch, nil, false
	}
	// Both times are read again when the event changes between an all-day one
	// and one with a time: each form has its own.
	times := []struct {
		asked *string
		next  *string
		into  **string
	}{{req.StartAt, &next.StartAt, &ch.StartAt}, {req.EndAt, &next.EndAt, &ch.EndAt}}
	for i := range times {
		field := &times[i]
		if field.asked == nil && ch.AllDay == nil {
			continue
		}
		if field.asked != nil {
			*field.next = strings.TrimSpace(*field.asked)
		}
		value, err := eventTime(next.AllDay, *field.next)
		if err != nil {
			web.Error(w, http.StatusBadRequest, "validation", err.Error())
			return ch, nil, false
		}
		*field.next, *field.into = value, &value
	}
	if next.AllDay {
		if next.EndAt < next.StartAt {
			web.Error(w, http.StatusBadRequest, "validation", "The event cannot end before it starts.")
			return ch, nil, false
		}
	} else if next.EndAt <= next.StartAt {
		web.Error(w, http.StatusBadRequest, "validation", "The event has to end after it starts.")
		return ch, nil, false
	}
	if req.Color != nil {
		color := strings.ToLower(strings.TrimSpace(*req.Color))
		if color != "" && !hexColor.MatchString(color) {
			web.Error(w, http.StatusBadRequest, "validation", "The color must be #RRGGBB or empty.")
			return ch, nil, false
		}
		next.Color, ch.Color = color, &color
	}
	if req.Reminder.Given {
		ch.ReminderSet = true
		ch.Reminder = req.Reminder.Value
		if ch.Reminder != nil && (*ch.Reminder < 0 || *ch.Reminder > maxReminderMinutes) {
			web.Error(w, http.StatusBadRequest, "validation", "The reminder is set from 0 minutes to a week ahead.")
			return ch, nil, false
		}
	}
	if req.Visibility != nil {
		visibility, ok := visibilityOf(*req.Visibility)
		if !ok {
			web.Error(w, http.StatusBadRequest, "validation", "Unknown visibility.")
			return ch, nil, false
		}
		next.Visibility, ch.Visibility = visibility, &visibility
	}

	members := event.Members
	if req.MemberIDs != nil {
		var ok bool
		if members, ok = s.activeMemberIDs(w, r, *req.MemberIDs); !ok {
			return ch, nil, false
		}
		ch.Members = &members
	}
	if next.Visibility == store.VisibilityMembers && len(members) == 0 {
		if req.MemberIDs != nil {
			web.Error(w, http.StatusConflict, "last_member", "A private event needs at least one member.")
			return ch, nil, false
		}
		members = []int64{current(r).ID}
		ch.Members = &members
	}

	ch.Version = req.Version
	return ch, &next, true
}

// createEvent adds an event. Whoever makes it private is among its members.
func (s *Server) createEvent(w http.ResponseWriter, r *http.Request) {
	var req eventChanges
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}

	me := current(r).ID
	ch, next, ok := s.eventPatch(w, r, &store.Event{Visibility: store.VisibilityAll}, req, true)
	if !ok {
		return
	}
	members := derefSlice(ch.Members)
	if next.Visibility == store.VisibilityMembers && !slices.Contains(members, me) {
		members = append([]int64{me}, members...)
	}
	event := &store.Event{
		Title:      next.Title,
		Notes:      next.Notes,
		Location:   next.Location,
		StartAt:    next.StartAt,
		EndAt:      next.EndAt,
		AllDay:     next.AllDay,
		Color:      next.Color,
		Visibility: next.Visibility,
		CreatedBy:  me,
	}
	if ch.ReminderSet {
		event.ReminderMinutes = ch.Reminder
	}
	if err := s.store.CreateEvent(r.Context(), event, members); err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeEvent(w, r, http.StatusCreated, event.ID)
}

// getEvent answers GET /api/v1/events/{id}.
func (s *Server) getEvent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleEvent(w, r, id); !ok {
		return
	}
	s.writeEvent(w, r, http.StatusOK, id)
}

// updateEvent changes an event. A change that names the version it is based on
// is refused with 409 when the event has moved on meanwhile.
func (s *Server) updateEvent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	event, ok := s.visibleEvent(w, r, id)
	if !ok {
		return
	}
	var req eventChanges
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	ch, _, ok := s.eventPatch(w, r, event, req, false)
	if !ok {
		return
	}
	if err := s.store.UpdateEvent(r.Context(), id, ch); err != nil {
		if errors.Is(err, store.ErrStale) {
			web.Error(w, http.StatusConflict, "stale", "The event was changed by somebody else. Look at it again.")
			return
		}
		s.fail(w, r, err)
		return
	}
	s.writeEvent(w, r, http.StatusOK, id)
}

// deleteEvent removes an event.
func (s *Server) deleteEvent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleEvent(w, r, id); !ok {
		return
	}
	if err := s.store.DeleteEvent(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// calendarJSON is the answer of GET /api/v1/calendar: what the calendar shows
// over a span of days.
type calendarJSON struct {
	Events []eventJSON `json:"events"`
	// Cards are the open, dated cards that run through those days: the second
	// layer of the calendar.
	Cards []cardJSON `json:"cards"`
}

// calendar answers GET /api/v1/calendar. from_date and to_date are the days the
// calendar shows, both inclusive; from and to are the instants at which that
// span begins and ends in the zone of the one asking, to being exclusive.
func (s *Server) calendar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	fromDate, toDate := q.Get("from_date"), q.Get("to_date")
	for _, date := range []string{fromDate, toDate} {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			web.Error(w, http.StatusBadRequest, "validation", "from_date and to_date must be YYYY-MM-DD.")
			return
		}
	}
	if toDate < fromDate {
		web.Error(w, http.StatusBadRequest, "validation", "to_date cannot be before from_date.")
		return
	}
	var from, to time.Time
	for _, bound := range []struct {
		value string
		into  *time.Time
	}{{q.Get("from"), &from}, {q.Get("to"), &to}} {
		parsed, err := time.Parse(time.RFC3339, bound.value)
		if err != nil {
			web.Error(w, http.StatusBadRequest, "validation", "from and to must be RFC 3339 instants.")
			return
		}
		*bound.into = parsed
	}
	if !to.After(from) {
		web.Error(w, http.StatusBadRequest, "validation", "to has to be after from.")
		return
	}

	userID := current(r).ID
	events, err := s.store.Events(r.Context(), userID, store.FormatTime(from), store.FormatTime(to), fromDate, toDate)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cards, err := s.store.DatedCards(r.Context(), userID, fromDate, toDate)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	users, err := s.userIndex(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := calendarJSON{Events: []eventJSON{}, Cards: []cardJSON{}}
	for _, e := range events {
		out.Events = append(out.Events, toEventJSON(e, users))
	}
	for _, c := range cards {
		out.Cards = append(out.Cards, toCardJSON(c, users))
	}
	web.JSON(w, http.StatusOK, out)
}
