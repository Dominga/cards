package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// Limits on what a client may write, in characters.
const (
	maxBoardName = 100
	maxCardTitle = 255
	maxLabelName = 60
	maxItemText  = 500
)

// doneLimit is how many completed cards a board page receives.
const doneLimit = 100

// boardJSON is a board as the API shows it.
type boardJSON struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Visibility  string       `json:"visibility"`
	CreatedAt   string       `json:"created_at"`
	Members     []publicUser `json:"members"`
}

// listCountJSON is a list in the list of boards, with how many of its cards
// are open for whoever asks.
type listCountJSON struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	OpenCards int    `json:"open_cards"`
}

// boardSummaryJSON is a board in the list of boards, with the lists it holds.
type boardSummaryJSON struct {
	boardJSON
	Lists []listCountJSON `json:"lists"`
}

// listJSON is a list of a board page with its open cards.
type listJSON struct {
	ID    int64      `json:"id"`
	Name  string     `json:"name"`
	Cards []cardJSON `json:"cards"`
}

// boardDetailJSON is the answer of GET /api/v1/boards/{id}: everything the board page shows.
type boardDetailJSON struct {
	Board  boardJSON   `json:"board"`
	Lists  []listJSON  `json:"lists"`
	Labels []labelJSON `json:"labels"`
	// Done holds the newest completed cards, in no particular order of lists.
	Done []cardJSON `json:"done"`
}

// userIndex has every user by id; it fills in the member lists.
type userIndex map[int64]*store.User

// list returns the users with the given ids in that order; a deleted user is skipped.
func (u userIndex) list(ids []int64) []publicUser {
	out := make([]publicUser, 0, len(ids))
	for _, id := range ids {
		if user, ok := u[id]; ok {
			out = append(out, toPublicUser(user))
		}
	}
	return out
}

func (s *Server) userIndex(r *http.Request) (userIndex, error) {
	users, err := s.store.Users(r.Context())
	if err != nil {
		return nil, err
	}
	index := make(userIndex, len(users))
	for _, u := range users {
		index[u.ID] = u
	}
	return index, nil
}

func toBoardJSON(b *store.Board, users userIndex) boardJSON {
	return boardJSON{
		ID:          b.ID,
		Name:        b.Name,
		Description: b.Description,
		Visibility:  b.Visibility,
		CreatedAt:   b.CreatedAt,
		Members:     users.list(b.Members),
	}
}

func toListJSON(l *store.List) listJSON {
	return listJSON{ID: l.ID, Name: l.Name, Cards: []cardJSON{}}
}

func toCardJSON(c *store.Card, users userIndex) cardJSON {
	labels := make([]labelJSON, 0, len(c.Labels))
	for _, l := range c.Labels {
		labels = append(labels, toLabelJSON(&l))
	}
	items := make([]itemJSON, 0, len(c.Checklist))
	for _, it := range c.Checklist {
		items = append(items, toItemJSON(&it))
	}
	files := make([]attachmentJSON, 0, len(c.Attachments))
	for _, a := range c.Attachments {
		files = append(files, toAttachmentJSON(a))
	}
	return cardJSON{
		ID:              c.ID,
		BoardID:         c.BoardID,
		ListID:          c.ListID,
		Title:           c.Title,
		Description:     c.Description,
		Visibility:      c.Visibility,
		StartDate:       c.StartDate,
		StartTime:       c.StartTime,
		DueDate:         c.DueDate,
		DueTime:         c.DueTime,
		Recurrence:      c.Recurrence,
		InReminders:     c.InReminders,
		DoneAt:          c.DoneAt,
		CreatedAt:       c.CreatedAt,
		UpdatedAt:       c.UpdatedAt,
		Version:         c.Version,
		Labels:          labels,
		Members:         users.list(c.Members),
		Checklist:       items,
		ChecklistDone:   c.ChecklistDone,
		ChecklistTotal:  c.ChecklistTotal,
		AttachmentCount: c.AttachmentCount,
		Attachments:     files,
	}
}

// listRefJSON is a list without its cards: the answer of creating or renaming one.
type listRefJSON struct {
	ID      int64  `json:"id"`
	BoardID int64  `json:"board_id"`
	Name    string `json:"name"`
}

// boardChanges is the body of the board endpoints. For POST only name is
// required; for PATCH a nil field stays as it is.
type boardChanges struct {
	Name        *string  `json:"name"`
	Description *string  `json:"description"`
	Visibility  *string  `json:"visibility"`
	MemberIDs   *[]int64 `json:"member_ids"`
}

// visibleBoard answers the board, or writes 404: a board the user may not see
// does not exist for them.
func (s *Server) visibleBoard(w http.ResponseWriter, r *http.Request, id int64) (*store.Board, bool) {
	board, err := s.store.BoardByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	visible, err := s.store.BoardVisible(r.Context(), id, current(r).ID)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	if !visible {
		notFound(w)
		return nil, false
	}
	return board, true
}

// visibleList answers a list whose board the user may see, or writes 404.
func (s *Server) visibleList(w http.ResponseWriter, r *http.Request, id int64) (*store.List, bool) {
	list, err := s.store.ListByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	if _, ok := s.visibleBoard(w, r, list.BoardID); !ok {
		return nil, false
	}
	return list, true
}

// notFound answers that the addressed thing is not there.
func notFound(w http.ResponseWriter) {
	web.Error(w, http.StatusNotFound, "not_found", "Not found.")
}

// cleanText trims a text and makes sure it is there and not too long. what
// names the field in the error message.
func cleanText(w http.ResponseWriter, text string, max int, what string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		web.Error(w, http.StatusBadRequest, "validation", "The "+what+" is required.")
		return "", false
	}
	return limitedText(w, text, max, what)
}

// visibilityOf maps an absent visibility to "all" and reports an unknown one.
func visibilityOf(v string) (string, bool) {
	switch v {
	case "", store.VisibilityAll:
		return store.VisibilityAll, true
	case store.VisibilityMembers:
		return store.VisibilityMembers, true
	}
	return "", false
}

// activeMemberIDs checks that every id is of an active user and drops repeats.
func (s *Server) activeMemberIDs(w http.ResponseWriter, r *http.Request, ids []int64) ([]int64, bool) {
	users, err := s.store.Users(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	active := make(map[int64]bool, len(users))
	for _, u := range users {
		active[u.ID] = u.Active()
	}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !active[id] {
			web.Error(w, http.StatusBadRequest, "validation", "Unknown user among the members.")
			return nil, false
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, true
}

// listBoards answers GET /api/v1/boards: each board with the lists it holds and
// how many of their cards are open for whoever asks.
func (s *Server) listBoards(w http.ResponseWriter, r *http.Request) {
	boards, err := s.store.Boards(r.Context(), current(r).ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	users, err := s.userIndex(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ids := make([]int64, len(boards))
	for i, b := range boards {
		ids[i] = b.ID
	}
	counts, err := s.store.ListCounts(r.Context(), current(r).ID, ids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]boardSummaryJSON, 0, len(boards))
	for _, b := range boards {
		board := boardSummaryJSON{boardJSON: toBoardJSON(b, users), Lists: []listCountJSON{}}
		for _, l := range counts[b.ID] {
			board.Lists = append(board.Lists, listCountJSON{ID: l.ID, Name: l.Name, OpenCards: l.OpenCards})
		}
		out = append(out, board)
	}
	web.JSON(w, http.StatusOK, struct {
		Boards []boardSummaryJSON `json:"boards"`
	}{out})
}

// createBoard adds a board. Whoever makes it private is its first member.
func (s *Server) createBoard(w http.ResponseWriter, r *http.Request) {
	var req boardChanges
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if req.Name == nil {
		web.Error(w, http.StatusBadRequest, "validation", "The name is required.")
		return
	}
	name, ok := cleanText(w, *req.Name, maxBoardName, "name")
	if !ok {
		return
	}
	visibility, ok := visibilityOf(deref(req.Visibility))
	if !ok {
		web.Error(w, http.StatusBadRequest, "validation", "Unknown visibility.")
		return
	}
	var given []int64
	if req.MemberIDs != nil {
		given = *req.MemberIDs
	}
	members, ok := s.activeMemberIDs(w, r, given)
	if !ok {
		return
	}

	me := current(r).ID
	board := &store.Board{Name: name, Description: strings.TrimSpace(deref(req.Description)), Visibility: visibility, CreatedBy: me}
	if visibility == store.VisibilityMembers && !slices.Contains(members, me) {
		members = append([]int64{me}, members...)
	}
	if err := s.store.CreateBoard(r.Context(), board, members); err != nil {
		s.fail(w, r, err)
		return
	}
	users, err := s.userIndex(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, toBoardJSON(board, users))
}

// deref reads a pointer that may be nil as an empty value.
func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// getBoard answers GET /api/v1/boards/{id} with the lists, their cards, the
// labels and the newest completed cards.
func (s *Server) getBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	board, ok := s.visibleBoard(w, r, id)
	if !ok {
		return
	}
	ctx := r.Context()
	me := current(r).ID
	lists, err := s.store.Lists(ctx, board.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cards, err := s.store.CardsOfBoard(ctx, board.ID, me)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	done, err := s.store.DoneCardsOfBoard(ctx, board.ID, me, doneLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	labels, err := s.store.Labels(ctx, board.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	users, err := s.userIndex(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	byList := make(map[int64][]cardJSON, len(lists))
	for _, c := range cards {
		byList[c.ListID] = append(byList[c.ListID], toCardJSON(c, users))
	}
	out := boardDetailJSON{
		Board:  toBoardJSON(board, users),
		Lists:  make([]listJSON, 0, len(lists)),
		Labels: make([]labelJSON, 0, len(labels)),
		Done:   make([]cardJSON, 0, len(done)),
	}
	for _, l := range lists {
		lj := toListJSON(l)
		lj.Cards = byList[l.ID]
		if lj.Cards == nil {
			lj.Cards = []cardJSON{}
		}
		out.Lists = append(out.Lists, lj)
	}
	for _, l := range labels {
		out.Labels = append(out.Labels, toLabelJSON(l))
	}
	for _, c := range done {
		out.Done = append(out.Done, toCardJSON(c, users))
	}
	web.JSON(w, http.StatusOK, out)
}

// updateBoard changes the name, the description, the visibility and the
// members of a board. A private board keeps at least one member: the user
// making it private is its first one, and the last one cannot leave.
func (s *Server) updateBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	board, ok := s.visibleBoard(w, r, id)
	if !ok {
		return
	}
	var req boardChanges
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}

	if req.Name != nil {
		name, ok := cleanText(w, *req.Name, maxBoardName, "name")
		if !ok {
			return
		}
		board.Name = name
	}
	if req.Description != nil {
		board.Description = strings.TrimSpace(*req.Description)
	}
	visibility := board.Visibility
	if req.Visibility != nil {
		visibility, ok = visibilityOf(*req.Visibility)
		if !ok {
			web.Error(w, http.StatusBadRequest, "validation", "Unknown visibility.")
			return
		}
	}
	members := board.Members
	if req.MemberIDs != nil {
		if members, ok = s.activeMemberIDs(w, r, *req.MemberIDs); !ok {
			return
		}
	}
	me := current(r).ID
	if visibility == store.VisibilityMembers && len(members) == 0 {
		if req.MemberIDs != nil {
			web.Error(w, http.StatusConflict, "last_member", "A private board needs at least one member.")
			return
		}
		// Made private without naming anybody: the user who did it is the member.
		members = []int64{me}
	}

	board.Visibility = visibility
	if err := s.store.UpdateBoard(r.Context(), board); err != nil {
		s.fail(w, r, err)
		return
	}
	if !slices.Equal(members, board.Members) {
		if err := s.store.SetBoardMembers(r.Context(), board.ID, members); err != nil {
			s.fail(w, r, err)
			return
		}
		board.Members = members
	}
	users, err := s.userIndex(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, toBoardJSON(board, users))
}

// moveBoard places a board between two of its neighbours.
func (s *Server) moveBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleBoard(w, r, id); !ok {
		return
	}
	var req moveRequest
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if err := s.store.MoveBoard(r.Context(), id, req.BeforeID, req.AfterID); err != nil {
		s.moveFailed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// moveRequest is the body of the move endpoints: the row goes after before_id
// and before after_id; zero means an open end.
type moveRequest struct {
	BeforeID int64 `json:"before_id"`
	AfterID  int64 `json:"after_id"`
}

// moveFailed answers a failed move.
func (s *Server) moveFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		notFound(w)
	case errors.Is(err, store.ErrNeighbors):
		web.Error(w, http.StatusBadRequest, "validation", "The neighbours do not lie one after the other.")
	case errors.Is(err, store.ErrForeign):
		web.Error(w, http.StatusBadRequest, "validation", "A neighbour is not part of this sequence.")
	default:
		s.fail(w, r, err)
	}
}

// deleteBoard removes a board with its lists and cards.
func (s *Server) deleteBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.visibleBoard(w, r, id); !ok {
		return
	}
	files, err := s.store.DeleteBoard(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.removeFiles(files...)
	w.WriteHeader(http.StatusNoContent)
}

// createList adds a list at the end of a board.
func (s *Server) createList(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	board, ok := s.visibleBoard(w, r, id)
	if !ok {
		return
	}
	var req struct {
		Name *string `json:"name"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if req.Name == nil {
		web.Error(w, http.StatusBadRequest, "validation", "The name is required.")
		return
	}
	name, ok := cleanText(w, *req.Name, maxBoardName, "name")
	if !ok {
		return
	}
	list := &store.List{BoardID: board.ID, Name: name}
	if err := s.store.CreateList(r.Context(), list); err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, listRefJSON{ID: list.ID, BoardID: list.BoardID, Name: list.Name})
}

// renameList gives a list a new name.
func (s *Server) renameList(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	list, ok := s.visibleList(w, r, id)
	if !ok {
		return
	}
	var req struct {
		Name *string `json:"name"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if req.Name == nil {
		web.Error(w, http.StatusBadRequest, "validation", "The name is required.")
		return
	}
	name, ok := cleanText(w, *req.Name, maxBoardName, "name")
	if !ok {
		return
	}
	if err := s.store.RenameList(r.Context(), list.ID, name); err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, listRefJSON{ID: list.ID, BoardID: list.BoardID, Name: name})
}

// moveList places a list of a board between two other lists of the board.
func (s *Server) moveList(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	list, ok := s.visibleList(w, r, id)
	if !ok {
		return
	}
	var req moveRequest
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	// The store checks that the neighbours are lists of the same board.
	if err := s.store.MoveList(r.Context(), list.BoardID, list.ID, req.BeforeID, req.AfterID); err != nil {
		s.moveFailed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteList removes a list together with its cards.
func (s *Server) deleteList(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	list, ok := s.visibleList(w, r, id)
	if !ok {
		return
	}
	files, err := s.store.DeleteList(r.Context(), list.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.removeFiles(files...)
	w.WriteHeader(http.StatusNoContent)
}
