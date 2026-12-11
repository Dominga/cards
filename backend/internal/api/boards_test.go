package api

import (
	"net/http"
	"strconv"
	"testing"
)

// member is a second signed-in user: the one who may or may not see something.
type member struct {
	t      *testing.T
	env    *env
	client *http.Client
	csrf   string
	id     int64
}

func (m *member) call(method, path string, body any) reply {
	res := doRequest(m.t, m.client, method, m.env.srv.URL+path, body, m.csrf)
	if res.csrf != "" {
		m.csrf = res.csrf
	}
	return res.reply
}

// addMember creates a user and signs a second client in as them.
func (e *env) addMember(username, displayName string) *member {
	e.t.Helper()
	e.call("POST", "/api/v1/users", map[string]any{
		"username": username, "display_name": displayName, "password": mashaPass,
	}).want(e, http.StatusCreated)
	return e.signInAs(username)
}

// signInAs signs a second client in as a user who exists already.
func (e *env) signInAs(username string) *member {
	e.t.Helper()
	m := &member{t: e.t, env: e, client: newJarClient(), id: e.userID(username)}
	m.call("POST", "/api/v1/auth/login", map[string]any{"username": username, "password": mashaPass}).
		want(e, http.StatusOK)
	return m
}

// idOf reads the id in an answer.
func idOf(body map[string]any) int64 { return int64(body["id"].(float64)) }

// boardPath is the address of a board.
func boardPath(id int64) string { return "/api/v1/boards/" + strconv.FormatInt(id, 10) }

// listPath is the address of a list.
func listPath(id int64) string { return "/api/v1/lists/" + strconv.FormatInt(id, 10) }

// cardPath is the address of a card.
func cardPath(id int64) string { return "/api/v1/cards/" + strconv.FormatInt(id, 10) }

// makeBoard creates a board with a list for every name given.
func (e *env) makeBoard(name string, lists ...string) int64 {
	e.t.Helper()
	board := idOf(e.call("POST", "/api/v1/boards", map[string]any{"name": name}).want(e, http.StatusCreated))
	for _, title := range lists {
		e.call("POST", boardPath(board)+"/lists", map[string]any{"name": title}).want(e, http.StatusCreated)
	}
	return board
}

// addCard creates a card in a list.
func (e *env) addCard(listID int64, title string) int64 {
	e.t.Helper()
	return idOf(e.call("POST", listPath(listID)+"/cards", map[string]any{"title": title}).want(e, http.StatusCreated))
}

// detail reads the board page.
func (e *env) detail(board int64) map[string]any {
	e.t.Helper()
	return e.call("GET", boardPath(board), nil).want(e, http.StatusOK)
}

// listAt returns the i-th list of a board page.
func listAt(body map[string]any, i int) map[string]any {
	return body["lists"].([]any)[i].(map[string]any)
}

// idsOf reads the "id" of every object of a list in an answer.
func idsOf(list any) []int64 {
	items, _ := list.([]any)
	out := make([]int64, 0, len(items))
	for _, item := range items {
		out = append(out, idOf(item.(map[string]any)))
	}
	return out
}

// boardNames reads the names of the boards in GET /boards.
func boardNames(body map[string]any) []string {
	boards, _ := body["boards"].([]any)
	out := make([]string, 0, len(boards))
	for _, b := range boards {
		out = append(out, b.(map[string]any)["name"].(string))
	}
	return out
}

func equalInts(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// The list of boards tells what each board holds: its lists in their order,
// with how many of their cards are open for whoever asks. A finished card
// counts for nobody, and a private one for its members alone.
func TestBoardListTellsWhatBoardsHold(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")

	home := e.makeBoard("Home", "Todo", "Doing")
	e.makeBoard("Empty")
	todo := idOf(listAt(e.detail(home), 0))
	doing := idOf(listAt(e.detail(home), 1))

	e.addCard(todo, "open for everybody")
	// Whoever makes a card private is among its members.
	masha.call("POST", listPath(todo)+"/cards", map[string]any{"title": "a gift", "visibility": "members"}).want(e, http.StatusCreated)
	finished := e.addCard(doing, "finished")
	e.call("POST", cardPath(finished)+"/done", nil).want(e, http.StatusOK)

	// listCounts reads "name:open cards" of every list of the i-th board.
	listCounts := func(body map[string]any, i int) []string {
		t.Helper()
		board := body["boards"].([]any)[i].(map[string]any)
		lists, _ := board["lists"].([]any)
		out := make([]string, 0, len(lists))
		for _, l := range lists {
			list := l.(map[string]any)
			open := int64(list["open_cards"].(float64))
			out = append(out, list["name"].(string)+":"+strconv.FormatInt(open, 10))
		}
		return out
	}

	// The admin is not among the members of the private card.
	body := e.call("GET", "/api/v1/boards", nil).want(e, http.StatusOK)
	if got := listCounts(body, 0); !equalStrings(got, []string{"Todo:1", "Doing:0"}) {
		t.Errorf("lists of Home for the admin = %v", got)
	}
	if got := listCounts(body, 1); len(got) != 0 {
		t.Errorf("lists of a board without lists = %v", got)
	}

	// Masha is: the card is open for her.
	body = masha.call("GET", "/api/v1/boards", nil).want(e, http.StatusOK)
	if got := listCounts(body, 0); !equalStrings(got, []string{"Todo:2", "Doing:0"}) {
		t.Errorf("lists of Home for masha = %v", got)
	}
}

// A family board is there for everybody; a private one only for its members.
// Whoever makes it private is its first member, and the last one cannot leave.
func TestBoardVisibility(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")

	family := idOf(e.call("POST", "/api/v1/boards", map[string]any{"name": "Home"}).want(e, http.StatusCreated))
	private := idOf(e.call("POST", "/api/v1/boards", map[string]any{
		"name": "Surprise", "visibility": "members",
	}).want(e, http.StatusCreated))

	// The maker is the first member of a private board.
	body := e.call("GET", boardPath(private), nil).want(e, http.StatusOK)
	if members := idsOf(body["board"].(map[string]any)["members"]); !equalInts(members, []int64{e.userID(adminName)}) {
		t.Errorf("members of a new private board = %v", members)
	}

	// Somebody who is not a member does not get to see it, change it or delete it.
	if got := boardNames(masha.call("GET", "/api/v1/boards", nil).want(e, http.StatusOK)); len(got) != 1 || got[0] != "Home" {
		t.Errorf("masha sees %v", got)
	}
	masha.call("GET", boardPath(private), nil).want(e, http.StatusNotFound)
	masha.call("PATCH", boardPath(private), map[string]any{"name": "Mine"}).want(e, http.StatusNotFound)
	masha.call("DELETE", boardPath(private), nil).want(e, http.StatusNotFound)

	// Once added, a member sees it and may change it like everybody else.
	e.call("PATCH", boardPath(private), map[string]any{
		"member_ids": []int64{e.userID(adminName), masha.id},
	}).want(e, http.StatusOK)
	masha.call("PATCH", boardPath(private), map[string]any{"name": "Party"}).want(e, http.StatusOK)
	if got := boardNames(masha.call("GET", "/api/v1/boards", nil).want(e, http.StatusOK)); len(got) != 2 {
		t.Errorf("masha sees %v", got)
	}

	// A private board keeps at least one member.
	body = masha.call("PATCH", boardPath(private), map[string]any{"member_ids": []int64{}}).want(e, http.StatusConflict)
	if body["error"] != "last_member" {
		t.Errorf("removing the last member: %v", body)
	}

	// Making a board private without naming members keeps the maker in.
	body = e.call("PATCH", boardPath(family), map[string]any{"visibility": "members"}).want(e, http.StatusOK)
	if members := idsOf(body["members"]); !equalInts(members, []int64{e.userID(adminName)}) {
		t.Errorf("members after making the board private = %v", members)
	}
}

// userID returns the id of a user by name.
func (e *env) userID(username string) int64 {
	e.t.Helper()
	body := e.call("GET", "/api/v1/users", nil).want(e, http.StatusOK)
	id, err := strconv.ParseInt(userID(body, username), 10, 64)
	if err != nil {
		e.t.Fatalf("no user %s", username)
	}
	return id
}

// A private card on a family board is only for its members. Everything a user
// may see, they may change.
func TestCardVisibility(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")

	board := e.makeBoard("Home", "To do")
	list := idOf(listAt(e.detail(board), 0))
	open := e.addCard(list, "Buy milk")
	secret := idOf(e.call("POST", listPath(list)+"/cards", map[string]any{
		"title": "Present for masha", "visibility": "members",
	}).want(e, http.StatusCreated))

	// Masha sees the open card but not the private one.
	cards := idsOf(listAt(masha.call("GET", boardPath(board), nil).want(e, http.StatusOK), 0)["cards"])
	if !equalInts(cards, []int64{open}) {
		t.Errorf("masha sees the cards %v", cards)
	}
	masha.call("GET", cardPath(secret), nil).want(e, http.StatusNotFound)
	masha.call("PATCH", cardPath(secret), map[string]any{"title": "Spoiled"}).want(e, http.StatusNotFound)
	masha.call("DELETE", cardPath(secret), nil).want(e, http.StatusNotFound)

	// As a member she sees it and may edit it.
	e.call("PATCH", cardPath(secret), map[string]any{"member_ids": []int64{e.userID(adminName), masha.id}}).
		want(e, http.StatusOK)
	body := masha.call("PATCH", cardPath(secret), map[string]any{"title": "A pony"}).want(e, http.StatusOK)
	if body["title"] != "A pony" || len(idsOf(body["members"])) != 2 {
		t.Errorf("edited card = %v", body)
	}

	// A member may leave; whoever then cuts themselves off gets no card back to look at.
	e.call("PATCH", cardPath(secret), map[string]any{"member_ids": []int64{e.userID(adminName), masha.id}}).
		want(e, http.StatusOK)
	e.call("PATCH", cardPath(secret), map[string]any{"member_ids": []int64{masha.id}}).want(e, http.StatusNoContent)
	e.call("GET", cardPath(secret), nil).want(e, http.StatusNotFound)

	// The last member of a private card cannot leave.
	body = masha.call("PATCH", cardPath(secret), map[string]any{"member_ids": []int64{}}).want(e, http.StatusConflict)
	if body["error"] != "last_member" {
		t.Errorf("removing the last member: %v", body)
	}

	// Made private without naming members: whoever did it is the member.
	body = e.call("PATCH", cardPath(open), map[string]any{"visibility": "members"}).want(e, http.StatusOK)
	if members := idsOf(body["members"]); !equalInts(members, []int64{e.userID(adminName)}) {
		t.Errorf("members after making the card private = %v", members)
	}
}

// orderOf returns the cards of one list of a board page.
func orderOf(body map[string]any, list int64) []int64 {
	for _, l := range body["lists"].([]any) {
		l := l.(map[string]any)
		if idOf(l) == list {
			return idsOf(l["cards"])
		}
	}
	return nil
}

// Cards move between the lists of their board and within a list; lists and
// boards change their order the same way.
func TestMoves(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	board := e.makeBoard("Home", "A", "B")
	listA, listB := idOf(listAt(e.detail(board), 0)), idOf(listAt(e.detail(board), 1))
	a1, a2, a3, a4, a5 := e.addCard(listA, "a1"), e.addCard(listA, "a2"), e.addCard(listA, "a3"),
		e.addCard(listA, "a4"), e.addCard(listA, "a5")
	foreignList := idOf(listAt(e.detail(e.makeBoard("Other", "C")), 0))

	move := func(card int64, status int, body map[string]any) map[string]any {
		t.Helper()
		return e.call("POST", cardPath(card)+"/move", body).want(e, status)
	}
	// A starts as [a1, a2, a3, a4, a5]; a5 never moves.
	steps := []struct {
		card int64
		body map[string]any
		a, b []int64
	}{
		// Between two cards of the same list.
		{a3, map[string]any{"list_id": listA, "before_id": a1, "after_id": a2}, []int64{a1, a3, a2, a4, a5}, nil},
		// Into an empty list.
		{a2, map[string]any{"list_id": listB}, []int64{a1, a3, a4, a5}, []int64{a2}},
		// After a card.
		{a1, map[string]any{"list_id": listB, "before_id": a2}, []int64{a3, a4, a5}, []int64{a2, a1}},
		// Before a card.
		{a1, map[string]any{"list_id": listB, "after_id": a2}, []int64{a3, a4, a5}, []int64{a1, a2}},
		// Before the first card.
		{a4, map[string]any{"list_id": listB, "after_id": a1}, []int64{a3, a5}, []int64{a4, a1, a2}},
		// After the last one.
		{a4, map[string]any{"list_id": listB, "before_id": a2}, []int64{a3, a5}, []int64{a1, a2, a4}},
	}
	for _, step := range steps {
		move(step.card, http.StatusNoContent, step.body)
		detail := e.detail(board)
		if got := orderOf(detail, listA); !equalInts(got, step.a) {
			t.Errorf("list A after %v = %v, want %v", step.body, got, step.a)
		}
		if step.b != nil {
			if got := orderOf(detail, listB); !equalInts(got, step.b) {
				t.Errorf("list B after %v = %v, want %v", step.body, got, step.b)
			}
		}
	}

	// Neighbours in the wrong order, a neighbour from another list and a list
	// of another board are refused, and nothing moves.
	move(a3, http.StatusBadRequest, map[string]any{"list_id": listB, "before_id": a2, "after_id": a1})
	move(a3, http.StatusBadRequest, map[string]any{"list_id": listB, "after_id": a5})
	move(a3, http.StatusBadRequest, map[string]any{"list_id": foreignList})
	detail := e.detail(board)
	if got := orderOf(detail, listA); !equalInts(got, []int64{a3, a5}) {
		t.Errorf("list A after refused moves = %v", got)
	}
	if got := orderOf(detail, listB); !equalInts(got, []int64{a1, a2, a4}) {
		t.Errorf("list B after refused moves = %v", got)
	}

	// Inserting between the same two cards again and again never runs out of room.
	board = e.makeBoard("Tight", "T")
	list := idOf(listAt(e.detail(board), 0))
	t1, t2 := e.addCard(list, "t1"), e.addCard(list, "t2")
	for i := 0; i < 60; i++ {
		shuttle := e.addCard(list, "shuttle")
		move(shuttle, http.StatusNoContent, map[string]any{"list_id": list, "before_id": t1, "after_id": t2})
		if got := orderOf(e.detail(board), list); got[1] != shuttle || got[0] != t1 || got[2] != t2 {
			t.Fatalf("round %d: order = %v", i, got)
		}
		e.call("DELETE", cardPath(shuttle), nil).want(e, http.StatusNoContent)
	}

	// Lists change their order the same way.
	board = e.makeBoard("Lists", "A", "B")
	l := e.detail(board)["lists"].([]any)
	first, second := idOf(l[0].(map[string]any)), idOf(l[1].(map[string]any))
	third := idOf(e.call("POST", boardPath(board)+"/lists", map[string]any{"name": "C"}).want(e, http.StatusCreated))
	e.call("POST", listPath(third)+"/move", map[string]any{"after_id": first}).want(e, http.StatusNoContent)
	if got := idsOf(e.detail(board)["lists"]); !equalInts(got, []int64{third, first, second}) {
		t.Errorf("lists = %v", got)
	}
	e.call("POST", listPath(second)+"/move", map[string]any{"before_id": first}).want(e, http.StatusNoContent)
	if got := idsOf(e.detail(board)["lists"]); !equalInts(got, []int64{third, first, second}) {
		t.Errorf("lists = %v", got)
	}
	e.call("POST", listPath(second)+"/move", map[string]any{"before_id": foreignList}).want(e, http.StatusBadRequest)
	// Two lists that are not neighbours cannot name the place.
	e.call("POST", listPath(second)+"/move", map[string]any{"before_id": first, "after_id": third}).want(e, http.StatusBadRequest)
	// A list takes its cards with it.
	card := e.addCard(second, "goes with the list")
	e.call("DELETE", listPath(second), nil).want(e, http.StatusNoContent)
	e.call("GET", cardPath(card), nil).want(e, http.StatusNotFound)

	// So do boards. board is "Lists", the board of the lists above.
	listsBoard := board
	one := e.makeBoard("One")
	two := e.makeBoard("Two")
	boards := func() []string {
		return boardNames(e.call("GET", "/api/v1/boards", nil).want(e, http.StatusOK))
	}
	moveBoard := func(id int64, status int, body map[string]any) {
		e.call("POST", boardPath(id)+"/move", body).want(e, status)
	}

	// The boards are [Home, Other, Tight, Lists, One, Two] now.
	// Before another board.
	moveBoard(two, http.StatusNoContent, map[string]any{"after_id": listsBoard})
	if got := boards(); !equalStrings(got, []string{"Home", "Other", "Tight", "Two", "Lists", "One"}) {
		t.Errorf("boards = %v", got)
	}
	// To the end.
	moveBoard(listsBoard, http.StatusNoContent, map[string]any{})
	if got := boards(); !equalStrings(got, []string{"Home", "Other", "Tight", "Two", "One", "Lists"}) {
		t.Errorf("boards = %v", got)
	}
	// Right after another board.
	moveBoard(two, http.StatusNoContent, map[string]any{"before_id": listsBoard})
	if got := boards(); !equalStrings(got, []string{"Home", "Other", "Tight", "One", "Lists", "Two"}) {
		t.Errorf("boards = %v", got)
	}
	moveBoard(one, http.StatusBadRequest, map[string]any{"before_id": two, "after_id": listsBoard})
	moveBoard(one, http.StatusBadRequest, map[string]any{"after_id": 999999})
}

// equalStrings compares two lists of words.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A completed card leaves the board and comes back to its list when reopened.
func TestDoneAndReopen(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	board := e.makeBoard("Home", "A", "B")
	listB := idOf(listAt(e.detail(board), 1))
	card := e.addCard(listB, "Task")

	done := e.call("POST", cardPath(card)+"/done", nil).want(e, http.StatusOK)
	if done["done_at"] == "" || int64(done["list_id"].(float64)) != listB || done["version"].(float64) != 2 {
		t.Errorf("done card = %v", done)
	}
	detail := e.detail(board)
	if cards := orderOf(detail, listB); len(cards) != 0 {
		t.Errorf("the list still shows the completed card: %v", cards)
	}
	if finished := idsOf(detail["done"]); !equalInts(finished, []int64{card}) {
		t.Errorf("completed cards = %v", finished)
	}

	// Completing it again changes nothing, and a completed card does not move.
	e.call("POST", cardPath(card)+"/done", nil).want(e, http.StatusOK)
	body := e.call("POST", cardPath(card)+"/move", map[string]any{"list_id": listB}).want(e, http.StatusConflict)
	if body["error"] != "conflict" {
		t.Errorf("moving a completed card: %v", body)
	}

	reopened := e.call("POST", cardPath(card)+"/reopen", nil).want(e, http.StatusOK)
	if _, still := reopened["done_at"]; still || int64(reopened["list_id"].(float64)) != listB {
		t.Errorf("reopened card = %v", reopened)
	}
	if cards := orderOf(e.detail(board), listB); !equalInts(cards, []int64{card}) {
		t.Errorf("the list after reopening = %v", cards)
	}
	if finished := idsOf(e.detail(board)["done"]); len(finished) != 0 {
		t.Errorf("completed cards after reopening = %v", finished)
	}
	e.call("POST", cardPath(card)+"/reopen", nil).want(e, http.StatusOK)

	// What the user chose to keep private stays theirs: completing keeps the members.
	private := idOf(e.call("POST", listPath(listB)+"/cards", map[string]any{
		"title": "Secret", "visibility": "members",
	}).want(e, http.StatusCreated))
	e.call("POST", cardPath(private)+"/done", nil).want(e, http.StatusOK)
	e.call("DELETE", boardPath(board), nil).want(e, http.StatusNoContent)
	e.call("GET", cardPath(private), nil).want(e, http.StatusNotFound)
}

// Labels belong to a board; a checklist belongs to a card.
func TestLabelsAndChecklist(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")
	board := e.makeBoard("Home", "To do")
	list := idOf(listAt(e.detail(board), 0))
	card := e.addCard(list, "Renew the passports")

	body := e.call("POST", boardPath(board)+"/labels", map[string]any{"name": "Bills", "color": "not-a-color"}).
		want(e, http.StatusBadRequest)
	if body["error"] != "validation" {
		t.Errorf("a bad color: %v", body)
	}
	label := idOf(e.call("POST", boardPath(board)+"/labels", map[string]any{"name": "Bills", "color": "#AABB00"}).
		want(e, http.StatusCreated))
	foreign := idOf(e.call("POST", boardPath(e.makeBoard("Other"))+"/labels", map[string]any{"color": "#112233"}).
		want(e, http.StatusCreated))

	// Only labels of the board can go on the card.
	e.call("PATCH", cardPath(card), map[string]any{"label_ids": []int64{foreign}}).want(e, http.StatusBadRequest)
	body = e.call("PATCH", cardPath(card), map[string]any{"label_ids": []int64{label, label}}).want(e, http.StatusOK)
	if labels := idsOf(body["labels"]); !equalInts(labels, []int64{label}) {
		t.Errorf("labels of the card = %v", labels)
	}

	// Renaming a label shows on every card; deleting it takes it off them.
	renamed := e.call("PATCH", "/api/v1/labels/"+strconv.FormatInt(label, 10), map[string]any{"name": "Documents"}).
		want(e, http.StatusOK)
	if renamed["name"] != "Documents" || renamed["color"] != "#aabb00" {
		t.Errorf("renamed label = %v", renamed)
	}
	if labels := idsOf(listAt(e.detail(board), 0)["cards"].([]any)[0].(map[string]any)["labels"]); !equalInts(labels, []int64{label}) {
		t.Errorf("labels on the board page = %v", labels)
	}
	e.call("DELETE", "/api/v1/labels/"+strconv.FormatInt(label, 10), nil).want(e, http.StatusNoContent)
	body = e.call("GET", cardPath(card), nil).want(e, http.StatusOK)
	if labels := idsOf(body["labels"]); len(labels) != 0 {
		t.Errorf("labels after deleting the label = %v", labels)
	}

	// The checklist: add, tick, rename, remove.
	e.call("POST", cardPath(card)+"/checklist", map[string]any{"text": "  "}).want(e, http.StatusBadRequest)
	photo := idOf(e.call("POST", cardPath(card)+"/checklist", map[string]any{"text": "Photos"}).want(e, http.StatusCreated))
	form := idOf(e.call("POST", cardPath(card)+"/checklist", map[string]any{"text": "Fill in the form"}).
		want(e, http.StatusCreated))
	itemPath := func(id int64) string { return "/api/v1/checklist/" + strconv.FormatInt(id, 10) }
	body = e.call("PATCH", itemPath(photo), map[string]any{"checked": true}).want(e, http.StatusOK)
	if body["checked"] != true {
		t.Errorf("ticked item = %v", body)
	}
	e.call("PATCH", itemPath(form), map[string]any{"text": "Fill in the form online"}).want(e, http.StatusOK)
	body = e.call("GET", cardPath(card), nil).want(e, http.StatusOK)
	if body["checklist_done"].(float64) != 1 || body["checklist_total"].(float64) != 2 {
		t.Errorf("checklist counts = %v", body)
	}
	items := body["checklist"].([]any)
	if len(items) != 2 || items[1].(map[string]any)["text"] != "Fill in the form online" {
		t.Errorf("checklist = %v", items)
	}
	e.call("DELETE", itemPath(photo), nil).want(e, http.StatusNoContent)
	body = e.call("GET", cardPath(card), nil).want(e, http.StatusOK)
	if body["checklist_done"].(float64) != 0 || body["checklist_total"].(float64) != 1 {
		t.Errorf("checklist counts = %v", body)
	}

	// The checklist of a private card is the business of its members only.
	private := idOf(e.call("POST", listPath(list)+"/cards", map[string]any{
		"title": "Secret", "visibility": "members",
	}).want(e, http.StatusCreated))
	item := idOf(e.call("POST", cardPath(private)+"/checklist", map[string]any{"text": "Quietly"}).want(e, http.StatusCreated))
	masha.call("POST", cardPath(private)+"/checklist", map[string]any{"text": "Hmm"}).want(e, http.StatusNotFound)
	masha.call("PATCH", itemPath(item), map[string]any{"checked": true}).want(e, http.StatusNotFound)
}

// Two people editing one card: the second change based on an old version is
// refused instead of silently overwriting the first.
func TestStaleVersion(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	board := e.makeBoard("Home", "To do")
	card := e.addCard(idOf(listAt(e.detail(board), 0)), "Task")

	body := e.call("PATCH", cardPath(card), map[string]any{"title": "First", "version": 1}).want(e, http.StatusOK)
	if body["version"].(float64) != 2 {
		t.Errorf("version after the first change = %v", body["version"])
	}
	body = e.call("PATCH", cardPath(card), map[string]any{"title": "Second", "version": 1}).want(e, http.StatusConflict)
	if body["error"] != "stale" {
		t.Errorf("a change based on an old version: %v", body)
	}
	body = e.call("PATCH", cardPath(card), map[string]any{"title": "Third", "version": 2}).want(e, http.StatusOK)
	if body["title"] != "Third" {
		t.Errorf("title = %q", body["title"])
	}
	// Without a version the last change wins, as it always did.
	e.call("PATCH", cardPath(card), map[string]any{"title": "Fourth"}).want(e, http.StatusOK)
}

// Bad input is refused with 400 and changes nothing.
func TestBoardValidation(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	e.addMember(mashaName, "Маша")
	board := e.makeBoard("Home", "To do")
	list := idOf(listAt(e.detail(board), 0))

	for name, step := range map[string]struct {
		method, path string
		body         map[string]any
	}{
		"board without a name":   {"POST", "/api/v1/boards", map[string]any{"name": "  "}},
		"unknown visibility":     {"POST", "/api/v1/boards", map[string]any{"name": "X", "visibility": "secret"}},
		"unknown member":         {"POST", "/api/v1/boards", map[string]any{"name": "X", "member_ids": []int64{999}}},
		"list without a name":    {"POST", boardPath(board) + "/lists", map[string]any{"name": ""}},
		"card without a title":   {"POST", listPath(list) + "/cards", map[string]any{"title": ""}},
		"time without a date":    {"POST", listPath(list) + "/cards", map[string]any{"title": "T", "due_time": "10:00"}},
		"a date of another form": {"POST", listPath(list) + "/cards", map[string]any{"title": "T", "due_date": "10.12.2026"}},
		"due before it starts": {"POST", listPath(list) + "/cards", map[string]any{
			"title": "T", "start_date": "2026-12-12", "due_date": "2026-12-11"}},
		"a list that is not of this board as a neighbour": {"POST", listPath(list) + "/move", map[string]any{"before_id": -1}},
		"no body at all": {"POST", listPath(list) + "/cards", nil},
	} {
		body := e.call(step.method, step.path, step.body).want(e, http.StatusBadRequest)
		if body["error"] != "validation" {
			t.Errorf("%s: error = %v", name, body["error"])
		}
	}
	if cards := idsOf(listAt(e.detail(board), 0)["cards"]); len(cards) != 0 {
		t.Errorf("refused requests created cards: %v", cards)
	}

	// Dates in order go through, and a time without a date is dropped on update.
	card := idOf(e.call("POST", listPath(list)+"/cards", map[string]any{
		"title": "Trip", "start_date": "2026-12-10", "start_time": "09:30", "due_date": "2026-12-12",
	}).want(e, http.StatusCreated))
	body := e.call("PATCH", cardPath(card), map[string]any{"start_date": ""}).want(e, http.StatusBadRequest)
	if body["error"] != "validation" {
		t.Errorf("dropping the date under a time: %v", body)
	}
	body = e.call("PATCH", cardPath(card), map[string]any{"start_date": "", "start_time": ""}).want(e, http.StatusOK)
	if body["start_date"] != "" || body["due_date"] != "2026-12-12" {
		t.Errorf("card = %v", body)
	}
}

// A user who was the only member of private boards and cards goes away: what
// only they could see must not vanish for the whole family.
func TestDeletingUserOpensWhatOnlyTheySaw(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")
	e.call("POST", "/api/v1/users", map[string]any{
		"username": "root", "display_name": "Root", "password": mashaPass, "is_admin": true,
	}).want(e, http.StatusCreated)
	root := e.signInAs("root")

	diary := idOf(root.call("POST", "/api/v1/boards", map[string]any{
		"name": "Diary", "visibility": "members",
	}).want(e, http.StatusCreated))
	home := e.makeBoard("Home", "To do")
	secret := idOf(root.call("POST", listPath(idOf(listAt(e.detail(home), 0)))+"/cards", map[string]any{
		"title": "Present for masha", "visibility": "members",
	}).want(e, http.StatusCreated))

	// Until then, masha sees none of it.
	masha.call("GET", boardPath(diary), nil).want(e, http.StatusNotFound)
	masha.call("GET", cardPath(secret), nil).want(e, http.StatusNotFound)

	e.call("DELETE", "/api/v1/users/"+strconv.FormatInt(root.id, 10), nil).want(e, http.StatusNoContent)

	board := masha.call("GET", boardPath(diary), nil).want(e, http.StatusOK)
	if board["board"].(map[string]any)["visibility"] != "all" {
		t.Errorf("the board of the deleted user = %v", board["board"])
	}
	card := masha.call("GET", cardPath(secret), nil).want(e, http.StatusOK)
	if card["visibility"] != "all" {
		t.Errorf("the card of the deleted user = %v", card)
	}
}
