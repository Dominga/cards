package api

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Dominga/cards/internal/recur"
	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// labelJSON is a label of a board.
type labelJSON struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

func toLabelJSON(l *store.Label) labelJSON {
	return labelJSON{ID: l.ID, Name: l.Name, Color: l.Color}
}

// itemJSON is one entry of a checklist.
type itemJSON struct {
	ID      int64  `json:"id"`
	Text    string `json:"text"`
	Checked bool   `json:"checked"`
}

func toItemJSON(i *store.ChecklistItem) itemJSON {
	return itemJSON{ID: i.ID, Text: i.Text, Checked: i.Done()}
}

// cardJSON is a card as the API shows it. Checklist and Attachments are only
// filled in when a single card is asked for.
type cardJSON struct {
	ID          int64  `json:"id"`
	BoardID     int64  `json:"board_id"`
	ListID      int64  `json:"list_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Visibility  string `json:"visibility"`
	StartDate   string `json:"start_date"`
	StartTime   string `json:"start_time"`
	DueDate     string `json:"due_date"`
	DueTime     string `json:"due_time"`
	// Recurrence is the rule the card repeats by, "" when it does not.
	Recurrence string `json:"recurrence"`
	// InReminders keeps the card among the reminders of a calendar client whatever day it has.
	InReminders bool `json:"in_reminders"`
	// DoneAt is set while the card is completed.
	DoneAt    string `json:"done_at,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	// Version grows with every change; a change based on an older one is refused.
	Version         int              `json:"version"`
	Labels          []labelJSON      `json:"labels"`
	Members         []publicUser     `json:"members"`
	Checklist       []itemJSON       `json:"checklist,omitempty"`
	ChecklistDone   int              `json:"checklist_done"`
	ChecklistTotal  int              `json:"checklist_total"`
	AttachmentCount int              `json:"attachment_count"`
	Attachments     []attachmentJSON `json:"attachments,omitempty"`
}

// cardChanges is the body of the card endpoints. For POST only the title is
// required; for PATCH a nil field stays as it is.
type cardChanges struct {
	Title       *string  `json:"title"`
	Description *string  `json:"description"`
	Visibility  *string  `json:"visibility"`
	StartDate   *string  `json:"start_date"`
	StartTime   *string  `json:"start_time"`
	DueDate     *string  `json:"due_date"`
	DueTime     *string  `json:"due_time"`
	Recurrence  *string  `json:"recurrence"`
	InReminders *bool    `json:"in_reminders"`
	LabelIDs    *[]int64 `json:"label_ids"`
	MemberIDs   *[]int64 `json:"member_ids"`
	Version     *int     `json:"version"`
}

// visibleCard answers a card the user may see, or writes 404: a card they may
// not see does not exist for them.
func (s *Server) visibleCard(w http.ResponseWriter, r *http.Request, id int64) (*store.Card, bool) {
	card, err := s.store.CardByID(r.Context(), id, current(r).ID)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return card, true
}

// writeCard answers with one card in its current state.
func (s *Server) writeCard(w http.ResponseWriter, r *http.Request, status int, id int64) {
	card, err := s.store.CardByID(r.Context(), id, current(r).ID)
	// The card was there a moment ago: not finding it now means that the change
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
	web.JSON(w, status, toCardJSON(card, users))
}

// dateProblem says what is wrong with the dates and times of a card, or "".
// A time needs its date, and nothing is due before it starts.
func dateProblem(startDate, startTime, dueDate, dueTime string) string {
	for _, pair := range [][2]string{{startDate, startTime}, {dueDate, dueTime}} {
		if pair[0] != "" {
			if _, err := time.Parse("2006-01-02", pair[0]); err != nil {
				return "The date must be YYYY-MM-DD."
			}
		}
		if pair[1] != "" {
			if _, err := time.Parse("15:04", pair[1]); err != nil {
				return "The time must be HH:MM."
			}
			if pair[0] == "" {
				return "A time needs a date."
			}
		}
	}
	if startDate != "" && dueDate != "" {
		sameDay := dueDate == startDate
		if dueDate < startDate || (sameDay && startTime != "" && dueTime != "" && dueTime < startTime) {
			return "The card cannot be due before it starts."
		}
	}
	return ""
}

// cardPatch checks the asked changes against the card they apply to and
// returns them as the store takes them. For a new card pass one that only has
// its board and the defaults. A private card keeps at least one member: the
// user making it private is its first one, and the last one cannot leave.
func (s *Server) cardPatch(w http.ResponseWriter, r *http.Request, card *store.Card, req cardChanges) (store.CardChanges, bool) {
	var ch store.CardChanges
	next := *card

	if req.Title != nil {
		title, ok := cleanText(w, *req.Title, maxCardTitle, "title")
		if !ok {
			return ch, false
		}
		next.Title, ch.Title = title, &title
	}
	if req.Description != nil {
		next.Description, ch.Description = strings.TrimSpace(*req.Description), req.Description
	}
	if req.Visibility != nil {
		visibility, ok := visibilityOf(*req.Visibility)
		if !ok {
			web.Error(w, http.StatusBadRequest, "validation", "Unknown visibility.")
			return ch, false
		}
		next.Visibility, ch.Visibility = visibility, &visibility
	}

	// Dates and times are checked on the card as it will be.
	fields := []struct {
		asked *string
		next  *string
		into  **string
	}{
		{req.StartDate, &next.StartDate, &ch.StartDate},
		{req.StartTime, &next.StartTime, &ch.StartTime},
		{req.DueDate, &next.DueDate, &ch.DueDate},
		{req.DueTime, &next.DueTime, &ch.DueTime},
	}
	for _, f := range fields {
		if f.asked == nil {
			continue
		}
		value := strings.TrimSpace(*f.asked)
		*f.next, *f.into = value, &value
	}
	if problem := dateProblem(next.StartDate, next.StartTime, next.DueDate, next.DueTime); problem != "" {
		web.Error(w, http.StatusBadRequest, "validation", problem)
		return ch, false
	}
	if req.Recurrence != nil {
		rule, err := recur.Canonical(strings.TrimSpace(*req.Recurrence))
		if err != nil {
			web.Error(w, http.StatusBadRequest, "validation", "The repeat rule is not understood.")
			return ch, false
		}
		next.Recurrence, ch.Recurrence = rule, &rule
	}
	if req.InReminders != nil {
		next.InReminders, ch.InReminders = *req.InReminders, req.InReminders
	}
	// The days of a repeating card count from a day it has.
	if next.Recurrence != "" && next.StartDate == "" && next.DueDate == "" {
		web.Error(w, http.StatusBadRequest, "needs_date", "A repeating card needs a date.")
		return ch, false
	}

	// Labels are the ones of the board the card lies on.
	if req.LabelIDs != nil {
		labels, err := s.store.Labels(r.Context(), next.BoardID)
		if err != nil {
			s.fail(w, r, err)
			return ch, false
		}
		known := make(map[int64]bool, len(labels))
		for _, l := range labels {
			known[l.ID] = true
		}
		ids := make([]int64, 0, len(*req.LabelIDs))
		for _, id := range *req.LabelIDs {
			if !known[id] {
				web.Error(w, http.StatusBadRequest, "validation", "A label does not belong to this board.")
				return ch, false
			}
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		ch.Labels = &ids
	}

	members := card.Members
	if req.MemberIDs != nil {
		var ok bool
		if members, ok = s.activeMemberIDs(w, r, *req.MemberIDs); !ok {
			return ch, false
		}
		ch.Members = &members
	}
	if next.Visibility == store.VisibilityMembers && len(members) == 0 {
		if req.MemberIDs != nil {
			web.Error(w, http.StatusConflict, "last_member", "A private card needs at least one member.")
			return ch, false
		}
		members = []int64{current(r).ID}
		ch.Members = &members
	}

	ch.Version = req.Version
	return ch, true
}

// createCard adds a card at the end of a list. Whoever makes it private is
// among its members.
func (s *Server) createCard(w http.ResponseWriter, r *http.Request) {
	listID, ok := pathID(w, r)
	if !ok {
		return
	}
	list, ok := s.visibleList(w, r, listID)
	if !ok {
		return
	}
	var req cardChanges
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if req.Title == nil {
		web.Error(w, http.StatusBadRequest, "validation", "The title is required.")
		return
	}

	me := current(r).ID
	ch, ok := s.cardPatch(w, r, &store.Card{BoardID: list.BoardID, Visibility: store.VisibilityAll}, req)
	if !ok {
		return
	}
	members := derefSlice(ch.Members)
	if deref(ch.Visibility) == store.VisibilityMembers && !slices.Contains(members, me) {
		members = append([]int64{me}, members...)
	}
	card := &store.Card{
		BoardID:     list.BoardID,
		ListID:      list.ID,
		Title:       *ch.Title,
		Description: deref(ch.Description),
		Visibility:  store.VisibilityAll,
		StartDate:   deref(ch.StartDate),
		StartTime:   deref(ch.StartTime),
		DueDate:     deref(ch.DueDate),
		DueTime:     deref(ch.DueTime),
		Recurrence:  deref(ch.Recurrence),
		InReminders: ch.InReminders != nil && *ch.InReminders,
		CreatedBy:   me,
	}
	if ch.Visibility != nil {
		card.Visibility = *ch.Visibility
	}
	if err := s.store.CreateCard(r.Context(), card, derefSlice(ch.Labels), members); err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeCard(w, r, http.StatusCreated, card.ID)
}

// derefSlice reads a pointer that may be nil as an empty list.
func derefSlice(p *[]int64) []int64 {
	if p == nil {
		return nil
	}
	return *p
}

// getCard answers GET /api/v1/cards/{id}.
func (s *Server) getCard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleCard(w, r, id); !ok {
		return
	}
	s.writeCard(w, r, http.StatusOK, id)
}

// updateCard changes a card. A change that names the version it is based on
// is refused with 409 when the card has moved on meanwhile.
func (s *Server) updateCard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	card, ok := s.visibleCard(w, r, id)
	if !ok {
		return
	}
	var req cardChanges
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	ch, ok := s.cardPatch(w, r, card, req)
	if !ok {
		return
	}
	if err := s.store.UpdateCard(r.Context(), card.ID, ch); err != nil {
		if errors.Is(err, store.ErrStale) {
			web.Error(w, http.StatusConflict, "stale", "The card was changed by somebody else. Look at it again.")
			return
		}
		s.fail(w, r, err)
		return
	}
	s.writeCard(w, r, http.StatusOK, card.ID)
}

// moveCard places an open card of a board into a list of the same board,
// after the card before_id and before the card after_id.
func (s *Server) moveCard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	card, ok := s.visibleCard(w, r, id)
	if !ok {
		return
	}
	var req struct {
		ListID   int64 `json:"list_id"`
		BeforeID int64 `json:"before_id"`
		AfterID  int64 `json:"after_id"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	list, ok := s.visibleList(w, r, req.ListID)
	if !ok {
		return
	}
	if list.BoardID != card.BoardID {
		web.Error(w, http.StatusBadRequest, "validation", "The list is on another board.")
		return
	}

	// The store checks that the neighbours are open cards of the list and places
	// the card between them.
	if err := s.store.MoveCard(r.Context(), card.ID, list.ID, req.BeforeID, req.AfterID); err != nil {
		switch {
		case errors.Is(err, store.ErrDone):
			web.Error(w, http.StatusConflict, "conflict", "A completed card does not move.")
		case errors.Is(err, store.ErrNeighbors), errors.Is(err, store.ErrForeign):
			web.Error(w, http.StatusBadRequest, "validation", "The neighbours are not cards of this list lying one after the other.")
		default:
			s.fail(w, r, err)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// doneCard completes a card.
func (s *Server) doneCard(w http.ResponseWriter, r *http.Request) {
	s.setDone(w, r, true)
}

// reopenCard sends a completed card back to the list it was done in.
func (s *Server) reopenCard(w http.ResponseWriter, r *http.Request) {
	s.setDone(w, r, false)
}

func (s *Server) setDone(w http.ResponseWriter, r *http.Request, done bool) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleCard(w, r, id); !ok {
		return
	}
	// A repeating card that comes back takes its copy away, files included.
	removed, err := s.store.SetCardDone(r.Context(), id, done, current(r).ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.removeFiles(removed...)
	s.writeCard(w, r, http.StatusOK, id)
}

// deleteCard removes a card with everything on it.
func (s *Server) deleteCard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleCard(w, r, id); !ok {
		return
	}
	files, err := s.store.DeleteCard(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.removeFiles(files...)
	w.WriteHeader(http.StatusNoContent)
}

// hexColor is the only form a label color takes.
var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// createLabel adds a label to a board. The name may be empty: a label can be
// just a color.
func (s *Server) createLabel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	board, ok := s.visibleBoard(w, r, id)
	if !ok {
		return
	}
	var req struct {
		Name  *string `json:"name"`
		Color *string `json:"color"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	label := &store.Label{BoardID: board.ID}
	if !s.readLabel(w, req.Name, req.Color, label) {
		return
	}
	if err := s.store.CreateLabel(r.Context(), label); err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, toLabelJSON(label))
}

// readLabel takes the asked name and color onto the label. A nil color is
// fine only when the label has one already.
func (s *Server) readLabel(w http.ResponseWriter, name, color *string, label *store.Label) bool {
	if name != nil {
		text := strings.TrimSpace(*name)
		if utf8.RuneCountInString(text) > maxLabelName {
			web.Error(w, http.StatusBadRequest, "validation", "The label name is too long.")
			return false
		}
		label.Name = text
	}
	if color != nil {
		text := strings.ToLower(strings.TrimSpace(*color))
		if !hexColor.MatchString(text) {
			web.Error(w, http.StatusBadRequest, "validation", "The color must be #RRGGBB.")
			return false
		}
		label.Color = text
	}
	if label.Color == "" {
		web.Error(w, http.StatusBadRequest, "validation", "The color is required.")
		return false
	}
	return true
}

// visibleLabel answers a label of a board the user may see, or writes 404.
func (s *Server) visibleLabel(w http.ResponseWriter, r *http.Request, id int64) (*store.Label, bool) {
	label, err := s.store.LabelByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	if _, ok := s.visibleBoard(w, r, label.BoardID); !ok {
		return nil, false
	}
	return label, true
}

// updateLabel renames or recolors a label.
func (s *Server) updateLabel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	label, ok := s.visibleLabel(w, r, id)
	if !ok {
		return
	}
	var req struct {
		Name  *string `json:"name"`
		Color *string `json:"color"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if !s.readLabel(w, req.Name, req.Color, label) {
		return
	}
	if err := s.store.UpdateLabel(r.Context(), label); err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, toLabelJSON(label))
}

// deleteLabel removes a label from its board and from every card.
func (s *Server) deleteLabel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	label, ok := s.visibleLabel(w, r, id)
	if !ok {
		return
	}
	if err := s.store.DeleteLabel(r.Context(), label.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// addChecklistItem appends an item to the checklist of a card.
func (s *Server) addChecklistItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleCard(w, r, id); !ok {
		return
	}
	var req struct {
		Text *string `json:"text"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if req.Text == nil {
		web.Error(w, http.StatusBadRequest, "validation", "The text is required.")
		return
	}
	text, ok := cleanText(w, *req.Text, maxItemText, "text")
	if !ok {
		return
	}
	item, err := s.store.AddChecklistItem(r.Context(), id, text)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, toItemJSON(item))
}

// visibleItem answers a checklist item of a card the user may see, or writes 404.
func (s *Server) visibleItem(w http.ResponseWriter, r *http.Request, id int64) (*store.ChecklistItem, bool) {
	item, err := s.store.ChecklistItemByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	if _, ok := s.visibleCard(w, r, item.CardID); !ok {
		return nil, false
	}
	return item, true
}

// updateChecklistItem changes the text of an item and ticks or unticks it.
func (s *Server) updateChecklistItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleItem(w, r, id); !ok {
		return
	}
	var req struct {
		Text    *string `json:"text"`
		Checked *bool   `json:"checked"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if req.Text != nil {
		text, ok := cleanText(w, *req.Text, maxItemText, "text")
		if !ok {
			return
		}
		req.Text = &text
	}
	item, err := s.store.UpdateChecklistItem(r.Context(), id, req.Text, req.Checked)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, toItemJSON(item))
}

// deleteChecklistItem removes an item.
func (s *Server) deleteChecklistItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleItem(w, r, id); !ok {
		return
	}
	if err := s.store.DeleteChecklistItem(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
