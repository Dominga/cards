package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Dominga/cards/internal/recur"
	"github.com/Dominga/cards/internal/zone"
)

// ErrStale is returned when a change is based on a version of the card or the
// event that somebody else has replaced meanwhile.
var ErrStale = errors.New("changed by somebody else meanwhile")

// ErrDone is returned when a done card is asked to move.
var ErrDone = errors.New("the card is done")

// ErrOtherBoard is returned when a card is moved to a list of another board.
var ErrOtherBoard = errors.New("cards do not move between boards")

// Card is a card of a list. Dates are YYYY-MM-DD and times HH:MM; both are
// empty when unset.
type Card struct {
	ID          int64
	BoardID     int64
	ListID      int64
	Title       string
	Description string
	Position    float64
	Visibility  string
	StartDate   string
	StartTime   string
	DueDate     string
	DueTime     string
	Recurrence  string
	// InReminders keeps the card among the reminders of a calendar client
	// whatever day it has, and whatever reminders a user asked to see.
	InReminders bool
	// DoneAt is set while the card is done. PrevListID is the list it was done
	// in, 0 once that list is gone.
	DoneAt     string
	PrevListID int64
	// CreatedBy is 0 once the creating user is gone.
	CreatedBy       int64
	CreatedAt       string
	UpdatedAt       string
	Version         int
	Labels          []Label
	Members         []int64
	Checklist       []ChecklistItem
	ChecklistDone   int
	ChecklistTotal  int
	AttachmentCount int
	// Attachments is only filled in for a single card that was asked for.
	Attachments []*Attachment
}

// Done reports whether the card is completed.
func (c *Card) Done() bool { return c.DoneAt != "" }

// Label is a colored tag of a board.
type Label struct {
	ID       int64
	BoardID  int64
	Name     string
	Color    string
	Position float64
}

// ChecklistItem is one entry of the checklist of a card.
type ChecklistItem struct {
	ID       int64
	CardID   int64
	Text     string
	Position float64
	// DoneAt is empty until the item is ticked.
	DoneAt string
}

// Done reports whether the item is ticked.
func (i *ChecklistItem) Done() bool { return i.DoneAt != "" }

const cardColumns = `c.id, c.board_id, c.list_id, c.title, c.description, c.position, c.visibility,
	COALESCE(c.start_date, ''), COALESCE(c.start_time, ''), COALESCE(c.due_date, ''), COALESCE(c.due_time, ''),
	COALESCE(c.recurrence, ''), c.in_reminders, COALESCE(c.done_at, ''), COALESCE(c.prev_list_id, 0), COALESCE(c.created_by, 0),
	c.created_at, c.updated_at, c.version,
	(SELECT count(*) FROM checklist_items i WHERE i.card_id = c.id),
	(SELECT count(*) FROM checklist_items i WHERE i.card_id = c.id AND i.done_at IS NOT NULL),
	(SELECT count(*) FROM attachments a WHERE a.card_id = c.id)`

// cardVisible is true for the cards a user may see: the board is visible to
// them, and the card is for the family or they are among its members. It takes
// the user id twice.
const cardVisible = `((c.visibility = 'all' OR EXISTS
	(SELECT 1 FROM card_members m WHERE m.card_id = c.id AND m.user_id = ?))
	AND (b.visibility = 'all' OR EXISTS
	(SELECT 1 FROM board_members m WHERE m.board_id = b.id AND m.user_id = ?)))`

const cardFrom = ` FROM cards c JOIN boards b ON b.id = c.board_id`

func scanCard(row interface{ Scan(dest ...any) error }) (*Card, error) {
	var c Card
	err := row.Scan(&c.ID, &c.BoardID, &c.ListID, &c.Title, &c.Description, &c.Position, &c.Visibility,
		&c.StartDate, &c.StartTime, &c.DueDate, &c.DueTime, &c.Recurrence, &c.InReminders, &c.DoneAt, &c.PrevListID,
		&c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.Version, &c.ChecklistTotal, &c.ChecklistDone,
		&c.AttachmentCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan card: %w", err)
	}
	return &c, nil
}

// withCardExtras loads the labels and the members of the cards into them.
func (s *Store) withCardExtras(ctx context.Context, cards []*Card) error {
	ids := make([]int64, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
		c.Labels = []Label{}
	}
	if len(cards) == 0 {
		return nil
	}

	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `SELECT cl.card_id, l.id, l.board_id, l.name, l.color FROM card_labels cl
		JOIN labels l ON l.id = cl.label_id WHERE cl.card_id IN (`+placeholders(len(ids))+`)
		ORDER BY l.position, l.id`, args...)
	if err != nil {
		return fmt.Errorf("read card labels: %w", err)
	}
	byID := make(map[int64]*Card, len(cards))
	for _, c := range cards {
		byID[c.ID] = c
	}
	for rows.Next() {
		var cardID int64
		var l Label
		if err := rows.Scan(&cardID, &l.ID, &l.BoardID, &l.Name, &l.Color); err != nil {
			rows.Close()
			return err
		}
		byID[cardID].Labels = append(byID[cardID].Labels, l)
	}
	err = rows.Err()
	// One connection: the cursor is closed before anything else is asked.
	rows.Close()
	if err != nil {
		return err
	}

	members, err := memberIDs(ctx, s.db, "card_members", "card_id", ids)
	if err != nil {
		return err
	}
	for _, c := range cards {
		c.Members = members[c.ID]
	}
	return nil
}

// CardsOfBoard returns the open cards of the board the user may see, grouped
// by list in the order of the lists and of the cards.
func (s *Store) CardsOfBoard(ctx context.Context, boardID, userID int64) ([]*Card, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardColumns+cardFrom+`
		WHERE c.board_id = ? AND c.done_at IS NULL AND `+cardVisible+`
		ORDER BY c.list_id, c.position, c.id`, boardID, userID, userID)
	if err != nil {
		return nil, fmt.Errorf("list cards: %w", err)
	}
	var cards []*Card
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		cards = append(cards, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.withCardExtras(ctx, cards); err != nil {
		return nil, err
	}
	return cards, nil
}

// The first and the last day of a card: from the day it starts to the day it
// is due, or the other one when only one of them is set.
const (
	cardFirstDay = `COALESCE(NULLIF(COALESCE(c.start_date, ''), ''), COALESCE(c.due_date, ''))`
	cardLastDay  = `COALESCE(NULLIF(COALESCE(c.due_date, ''), ''), COALESCE(c.start_date, ''))`
)

// DatedCards returns the open cards the user may see that run through the days
// fromDate to toDate, both inclusive: from the day a card starts to the day it
// is due. They come by the day they start, the earliest first.
func (s *Store) DatedCards(ctx context.Context, userID int64, fromDate, toDate string) ([]*Card, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardColumns+cardFrom+`
		WHERE c.done_at IS NULL AND `+cardFirstDay+` != '' AND `+cardFirstDay+` <= ? AND `+cardLastDay+` >= ?
			AND `+cardVisible+`
		ORDER BY `+cardFirstDay+`, c.due_time, c.id`,
		toDate, fromDate, userID, userID)
	if err != nil {
		return nil, fmt.Errorf("list dated cards: %w", err)
	}
	var cards []*Card
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		cards = append(cards, c)
	}
	// One connection: the cursor is closed before anything else is asked.
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.withCardExtras(ctx, cards); err != nil {
		return nil, err
	}
	return cards, nil
}

// aTask is what makes a card a task for a calendar client: a day it is due
// by, among the reminders the user asked to see, or the word that it stands
// among them whatever day it has. It takes the scope and the user id once.
const aTask = `(c.in_reminders != 0 OR (COALESCE(c.due_date, '') != '' AND
	(? = '` + ScopeAll + `' OR EXISTS (SELECT 1 FROM card_members m WHERE m.card_id = c.id AND m.user_id = ?))))`

// TaskCards returns the cards that are tasks for a calendar client, of those
// the user may see: the open ones, and those completed no earlier than
// doneSince, so that a client can show them completed for a while. A card with
// a due day is one by the scope of the user: all, or only the cards they are a
// member of. A card that stands among the reminders is one for everybody.
func (s *Store) TaskCards(ctx context.Context, userID int64, scope, doneSince string) ([]*Card, error) {
	// A card without a day to be due stands after the ones that have one.
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardColumns+cardFrom+`
		WHERE (c.done_at IS NULL OR c.done_at >= ?) AND `+aTask+`
			AND `+cardVisible+`
		ORDER BY COALESCE(c.due_date, '') = '', c.due_date, c.due_time, c.id`,
		doneSince, scope, userID, userID, userID)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	var cards []*Card
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		cards = append(cards, c)
	}
	// One connection: the cursor is closed before anything else is asked.
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.withCardExtras(ctx, cards); err != nil {
		return nil, err
	}
	return cards, nil
}

// DoneCardsOfBoard returns the newest done cards of the board the user may see.
func (s *Store) DoneCardsOfBoard(ctx context.Context, boardID, userID int64, limit int) ([]*Card, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardColumns+cardFrom+`
		WHERE c.board_id = ? AND c.done_at IS NOT NULL AND `+cardVisible+`
		ORDER BY c.done_at DESC, c.id DESC LIMIT ?`, boardID, userID, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list done cards: %w", err)
	}
	var cards []*Card
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		cards = append(cards, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.withCardExtras(ctx, cards); err != nil {
		return nil, err
	}
	return cards, nil
}

// CardByID returns a card with its checklist and files, or ErrNotFound when
// there is no such card for the user.
func (s *Store) CardByID(ctx context.Context, id, userID int64) (*Card, error) {
	c, err := scanCard(s.db.QueryRowContext(ctx, `SELECT `+cardColumns+cardFrom+`
		WHERE c.id = ? AND `+cardVisible, id, userID, userID))
	if err != nil {
		return nil, err
	}
	if err := s.withCardExtras(ctx, []*Card{c}); err != nil {
		return nil, err
	}
	if c.Checklist, err = s.Checklist(ctx, c.ID); err != nil {
		return nil, err
	}
	if c.Attachments, err = s.Attachments(ctx, c.ID); err != nil {
		return nil, err
	}
	return c, nil
}

// CreateCard stores a new card at the end of its list with its labels and members.
func (s *Store) CreateCard(ctx context.Context, c *Card, labelIDs, memberIDs []int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	position, err := endPosition(ctx, tx, cardSeq, c.ListID)
	if err != nil {
		return err
	}
	now := Now()
	res, err := tx.ExecContext(ctx, `INSERT INTO cards
		(board_id, list_id, title, description, position, visibility, start_date, start_time, due_date, due_time,
			recurrence, in_reminders, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.BoardID, c.ListID, c.Title, c.Description, position, c.Visibility,
		nullableText(c.StartDate), nullableText(c.StartTime), nullableText(c.DueDate), nullableText(c.DueTime),
		nullableText(c.Recurrence), c.InReminders, nullableID(c.CreatedBy), now, now)
	if err != nil {
		return fmt.Errorf("create card: %w", err)
	}
	if c.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	if err := setLabels(ctx, tx, c.ID, labelIDs); err != nil {
		return err
	}
	if err := setMembers(ctx, tx, "card_members", "card_id", c.ID, memberIDs); err != nil {
		return err
	}
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	c.Position = position
	c.CreatedAt, c.UpdatedAt, c.Version = now, now, 1
	return tx.Commit()
}

// nullableText turns "" into NULL for an optional column.
func nullableText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// setLabels replaces the labels of a card.
func setLabels(ctx context.Context, tx *sql.Tx, cardID int64, labelIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM card_labels WHERE card_id = ?`, cardID); err != nil {
		return fmt.Errorf("clear card labels: %w", err)
	}
	for _, labelID := range labelIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO card_labels (card_id, label_id) VALUES (?, ?)`, cardID, labelID); err != nil {
			return fmt.Errorf("write card labels: %w", err)
		}
	}
	return nil
}

// CardChanges is what an update changes on a card. A nil pointer leaves the
// field as it is; Version, when given, must be the version the change is based on.
type CardChanges struct {
	Title       *string
	Description *string
	Visibility  *string
	StartDate   *string
	StartTime   *string
	DueDate     *string
	DueTime     *string
	// Recurrence is the rule the card repeats by, "" for none.
	Recurrence *string
	// InReminders keeps the card among the reminders of a calendar client
	// whatever day it has.
	InReminders *bool
	// Labels and Members replace the whole list when given.
	Labels  *[]int64
	Members *[]int64
	Version *int
}

// UpdateCard changes a card and bumps its version.
func (s *Store) UpdateCard(ctx context.Context, id int64, ch CardChanges) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	err = tx.QueryRowContext(ctx, `SELECT version FROM cards WHERE id = ?`, id).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("card %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("read card %d: %w", id, err)
	}
	if ch.Version != nil && *ch.Version != version {
		return ErrStale
	}

	var sets []string
	var args []any
	set := func(column string, value *string) {
		if value != nil {
			sets = append(sets, column+` = NULLIF(?, '')`)
			args = append(args, *value)
		}
	}
	set("title", ch.Title)
	set("description", ch.Description)
	set("visibility", ch.Visibility)
	set("start_date", ch.StartDate)
	set("start_time", ch.StartTime)
	set("due_date", ch.DueDate)
	set("due_time", ch.DueTime)
	set("recurrence", ch.Recurrence)
	if ch.InReminders != nil {
		sets = append(sets, `in_reminders = ?`)
		args = append(args, *ch.InReminders)
	}
	if len(sets) > 0 {
		sets = append(sets, `updated_at = ?`, `version = version + 1`)
		args = append(args, Now(), id)
		if _, err := tx.ExecContext(ctx, `UPDATE cards SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
			return fmt.Errorf("update card: %w", err)
		}
	}
	if ch.Labels != nil {
		if err := setLabels(ctx, tx, id, *ch.Labels); err != nil {
			return err
		}
	}
	if ch.Members != nil {
		if err := setMembers(ctx, tx, "card_members", "card_id", id, *ch.Members); err != nil {
			return err
		}
	}
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// MoveCard places an open card into the list listID, after the card beforeID
// and before the card afterID; zero means an open end.
func (s *Store) MoveCard(ctx context.Context, id, listID, beforeID, afterID int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var boardID int64
	var done sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT board_id, done_at FROM cards WHERE id = ?`, id).Scan(&boardID, &done)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("card %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("read card %d: %w", id, err)
	}
	if done.Valid {
		return ErrDone
	}

	// Cards stay on their board: the lists are what they move between.
	var listBoard int64
	err = tx.QueryRowContext(ctx, `SELECT board_id FROM lists WHERE id = ?`, listID).Scan(&listBoard)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("list %d: %w", listID, ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("read list %d: %w", listID, err)
	}
	if listBoard != boardID {
		return ErrOtherBoard
	}

	position, err := place(ctx, tx, cardSeq, listID, id, beforeID, afterID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE cards SET list_id = ?, position = ?, updated_at = ?, version = version + 1
		WHERE id = ?`, listID, position, Now(), id); err != nil {
		return fmt.Errorf("move card: %w", err)
	}
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// SetCardDone completes a card or, with done false, sends it back to the list
// it was done in, at the place it had there. A card that is already in the
// asked state is left alone.
//
// A repeating card that is completed gets a copy for the next time it is due,
// at the end of the same list; by is credited with it. When the card is sent
// back, that copy goes away again, unless it was completed in the meantime.
// The names of the files that went away with a copy are returned.
func (s *Store) SetCardDone(ctx context.Context, id int64, done bool, by int64) ([]string, error) {
	tx, err := s.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// A completed card keeps its list and its place. prev_list_id notes the
	// list for whoever reads the data.
	query := `UPDATE cards SET done_at = NULL, prev_list_id = NULL, updated_at = ?, version = version + 1
		WHERE id = ? AND done_at IS NOT NULL`
	args := []any{Now(), id}
	if done {
		now := Now()
		query = `UPDATE cards SET done_at = ?, prev_list_id = list_id, updated_at = ?, version = version + 1
			WHERE id = ? AND done_at IS NULL`
		args = []any{now, now, id}
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("change the state of card %d: %w", id, err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if changed == 0 {
		// Either the card is in the asked state already, or there is no such card.
		var exists bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM cards WHERE id = ?)`, id).Scan(&exists)
		if err == nil && !exists {
			return nil, fmt.Errorf("card %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return nil, fmt.Errorf("read card %d: %w", id, err)
		}
		return nil, nil
	}
	var removed []string
	if done {
		if err := repeatCard(ctx, tx, id, by); err != nil {
			return nil, err
		}
	} else if removed, err = dropCopies(ctx, tx, id); err != nil {
		return nil, err
	}
	if err := TouchSync(ctx, tx); err != nil {
		return nil, err
	}
	return removed, tx.Commit()
}

// clock is what tells the store the time; a test sets it.
var clock = time.Now

// zoneOf is the zone of the account that acts, inside the transaction that
// reads the account; the clock of the server when the account has none, or
// when its zone is not one the server knows.
func zoneOf(ctx context.Context, tx *sql.Tx, userID int64) *time.Location {
	var name string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone FROM users WHERE id = ?`, userID).Scan(&name); err != nil {
		return time.Local
	}
	loc, err := zone.Load(name)
	if err != nil || loc == nil {
		return time.Local
	}
	return loc
}

// repeatCard makes, for a completed card that repeats, the card for the next
// time it is due. The copy lies at the end of the same list with its days
// moved on; the completed card stays where it is as history.
func repeatCard(ctx context.Context, tx *sql.Tx, id, by int64) error {
	var c Card
	err := tx.QueryRowContext(ctx, `SELECT board_id, list_id, title, description, visibility,
		COALESCE(start_date, ''), COALESCE(start_time, ''), COALESCE(due_date, ''), COALESCE(due_time, ''),
		COALESCE(recurrence, ''), in_reminders FROM cards WHERE id = ?`, id).
		Scan(&c.BoardID, &c.ListID, &c.Title, &c.Description, &c.Visibility,
			&c.StartDate, &c.StartTime, &c.DueDate, &c.DueTime, &c.Recurrence, &c.InReminders)
	if err != nil {
		return fmt.Errorf("read card %d: %w", id, err)
	}

	if c.Recurrence == "" {
		return nil
	}

	// The days count from the day the card was due, or started. A card
	// completed later than that jumps over the times that were missed.
	from := c.DueDate
	if from == "" {
		from = c.StartDate
	}
	anchor, err := recur.ParseDay(from)
	if err != nil {
		// Without a day to count from there is no next time.
		return nil
	}
	// Today is counted where the user is: in the zone of the account, or by the
	// clock of the server while the account has none.
	base := anchor
	if today, err := recur.ParseDay(clock().In(zoneOf(ctx, tx, by)).Format(recur.DayLayout)); err == nil && today.After(base) {
		base = today
	}
	next, ok := recur.Next(c.Recurrence, anchor, base)
	if !ok {
		return nil
	}
	shift := int(next.Sub(anchor).Hours() / 24)
	moved := func(day string) any {
		if day == "" {
			return nil
		}
		return recur.AddDays(day, shift)
	}

	position, err := endPosition(ctx, tx, cardSeq, c.ListID)
	if err != nil {
		return err
	}
	now := Now()
	res, err := tx.ExecContext(ctx, `INSERT INTO cards
		(board_id, list_id, title, description, position, visibility, start_date, start_time, due_date, due_time,
			recurrence, in_reminders, source_id, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.BoardID, c.ListID, c.Title, c.Description, position, c.Visibility,
		moved(c.StartDate), nullableText(c.StartTime), moved(c.DueDate), nullableText(c.DueTime),
		c.Recurrence, c.InReminders, id, nullableID(by), now, now)
	if err != nil {
		return fmt.Errorf("repeat card: %w", err)
	}
	nextID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	// The copy carries what was on the card. The checklist starts afresh:
	// what was ticked is not carried over.
	for _, query := range []string{
		`INSERT INTO card_labels (card_id, label_id) SELECT ?, label_id FROM card_labels WHERE card_id = ?`,
		`INSERT INTO card_members (card_id, user_id) SELECT ?, user_id FROM card_members WHERE card_id = ?`,
		`INSERT INTO checklist_items (card_id, text, position) SELECT ?, text, position FROM checklist_items WHERE card_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, query, nextID, id); err != nil {
			return fmt.Errorf("copy onto the next card: %w", err)
		}
	}
	return nil
}

// dropCopies removes the cards that were made for the next times from the card
// sourceID, as long as they are not completed, and lists their stored files.
func dropCopies(ctx context.Context, tx *sql.Tx, sourceID int64) ([]string, error) {
	files, err := storedFiles(ctx, tx, `SELECT stored_name FROM attachments WHERE card_id IN
		(SELECT id FROM cards WHERE source_id = ? AND done_at IS NULL)`, sourceID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cards WHERE source_id = ? AND done_at IS NULL`, sourceID); err != nil {
		return nil, fmt.Errorf("remove the copies of card %d: %w", sourceID, err)
	}
	return files, nil
}

// DeleteCard removes a card with everything on it and returns the names of
// the files that were stored for it.
func (s *Store) DeleteCard(ctx context.Context, id int64) ([]string, error) {
	tx, err := s.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	files, err := storedFiles(ctx, tx, `SELECT stored_name FROM attachments WHERE card_id = ?`, id)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM cards WHERE id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("delete card: %w", err)
	}
	if err := touched(res, "card", id); err != nil {
		return nil, err
	}
	if err := TouchSync(ctx, tx); err != nil {
		return nil, err
	}
	return files, tx.Commit()
}
