package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Visibility of a board, a card or an event: the whole family, or only the
// users listed as its members.
const (
	VisibilityAll     = "all"
	VisibilityMembers = "members"
)

// Rows of an ordered sequence (boards, lists, cards, checklist items) are
// positionStep apart. Something placed between two neighbours takes the
// midpoint; once the neighbours have come closer than minPositionGap the whole
// sequence is spread out again.
const (
	positionStep   = 65536.0
	minPositionGap = 1.0
)

// ErrNeighbors is returned when the two rows a row should go between are not
// neighbours in their sequence.
var ErrNeighbors = errors.New("the neighbours do not lie one after the other")

// ErrLastMember is returned when a change would leave a private board or card
// without a single member: nobody would ever see it again.
var ErrLastMember = errors.New("a private board or card needs at least one member")

// queryer is either the store or an open transaction.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// sequence is an ordered list of rows: one table, ordered within a group. An
// empty group means the table is one sequence.
type sequence struct {
	table string
	group string
}

var (
	boardSeq     = sequence{table: "boards"}
	listSeq      = sequence{table: "lists", group: "board_id"}
	cardSeq      = sequence{table: "cards", group: "list_id"}
	checklistSeq = sequence{table: "checklist_items", group: "card_id"}
	labelSeq     = sequence{table: "labels", group: "board_id"}
)

// scope is the WHERE clause that limits a sequence to its group, and its
// arguments. what names the column of the group in the clause.
func (q sequence) scope(groupID int64) (string, []any) {
	if q.group == "" {
		return "", nil
	}
	return ` WHERE ` + q.group + ` = ?`, []any{groupID}
}

// order is the ORDER BY clause of a sequence; the id breaks ties.
func (q sequence) order() string { return ` ORDER BY position, id` }

// endPosition returns the position after the last row of the sequence.
func endPosition(ctx context.Context, q queryer, seq sequence, groupID int64) (float64, error) {
	scope, args := seq.scope(groupID)
	var last sql.NullFloat64
	err := q.QueryRowContext(ctx, `SELECT max(position) FROM `+seq.table+scope, args...).Scan(&last)
	if err != nil {
		return 0, fmt.Errorf("read the end of %s: %w", seq.table, err)
	}
	return last.Float64 + positionStep, nil
}

// positionOf returns the position of a row of the sequence. A row of another
// group counts as missing.
func positionOf(ctx context.Context, q queryer, seq sequence, groupID, id int64) (float64, error) {
	where := ` WHERE id = ?`
	args := []any{id}
	if seq.group != "" {
		where = ` WHERE ` + seq.group + ` = ? AND id = ?`
		args = []any{groupID, id}
	}
	var position float64
	err := q.QueryRowContext(ctx, `SELECT position FROM `+seq.table+where, args...).Scan(&position)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("%s %d: %w", seq.table, id, ErrNotFound)
	}
	if err != nil {
		return 0, fmt.Errorf("read the position of %s %d: %w", seq.table, id, err)
	}
	return position, nil
}

// spreadOut gives every row of the sequence a fresh position with full gaps.
func spreadOut(ctx context.Context, tx *sql.Tx, seq sequence, groupID int64) error {
	scope, args := seq.scope(groupID)
	rows, err := tx.QueryContext(ctx, `SELECT id FROM `+seq.table+scope+seq.order(), args...)
	if err != nil {
		return fmt.Errorf("read %s to renumber: %w", seq.table, err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	// One connection: nothing else is asked before the cursor is closed.
	rows.Close()
	if err != nil {
		return err
	}

	for i, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE `+seq.table+` SET position = ? WHERE id = ?`, positionStep*float64(i+1), id); err != nil {
			return fmt.Errorf("renumber %s: %w", seq.table, err)
		}
	}
	return nil
}

// ErrForeign is returned when a row asked for as a neighbour is not an open
// row of the sequence.
var ErrForeign = errors.New("a neighbour is not part of this sequence")

// place returns the position for the row id in its sequence. The row goes after
// the row beforeID and before the row afterID; both zero appends to the end,
// and one zero means "right next to" the other. When both are given they must
// be the neighbours of the row once it is left out. The id of the row itself
// counts as zero.
func place(ctx context.Context, tx *sql.Tx, seq sequence, groupID, id, beforeID, afterID int64) (float64, error) {
	scope, args := seq.scope(groupID)
	rows, err := tx.QueryContext(ctx, `SELECT id, position FROM `+seq.table+scope+seq.order(), args...)
	if err != nil {
		return 0, fmt.Errorf("read %s to place a row: %w", seq.table, err)
	}
	type seqRow struct {
		id       int64
		position float64
	}
	var others []seqRow
	for rows.Next() {
		var r seqRow
		if err := rows.Scan(&r.id, &r.position); err != nil {
			rows.Close()
			return 0, err
		}
		if r.id != id {
			others = append(others, r)
		}
	}
	// One connection: the cursor is closed before anything else is asked.
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	if beforeID == id {
		beforeID = 0
	}
	if afterID == id {
		afterID = 0
	}

	// at finds a neighbour among the other rows.
	at := func(rowID int64) (int, error) {
		for i := range others {
			if others[i].id == rowID {
				return i, nil
			}
		}
		return 0, fmt.Errorf("%w: %s %d", ErrForeign, seq.table, rowID)
	}
	// before and after are the places around the row: -1 is the open start,
	// len(others) the open end.
	var before, after int
	switch {
	case beforeID == 0 && afterID == 0:
		if len(others) == 0 {
			return positionStep, nil
		}
		return others[len(others)-1].position + positionStep, nil
	case beforeID == 0:
		if after, err = at(afterID); err != nil {
			return 0, err
		}
		before = after - 1
	case afterID == 0:
		if before, err = at(beforeID); err != nil {
			return 0, err
		}
		after = before + 1
	default:
		if before, err = at(beforeID); err != nil {
			return 0, err
		}
		if after, err = at(afterID); err != nil {
			return 0, err
		}
		if before+1 != after {
			return 0, ErrNeighbors
		}
	}
	if len(others) == 0 {
		return positionStep, nil
	}
	if before < 0 {
		return others[0].position - positionStep, nil
	}
	if after == len(others) {
		return others[len(others)-1].position + positionStep, nil
	}

	low, high := others[before].position, others[after].position
	if high-low < minPositionGap {
		// No room left between the two: spread the sequence out and start over.
		if err := spreadOut(ctx, tx, seq, groupID); err != nil {
			return 0, err
		}
		return place(ctx, tx, seq, groupID, id, beforeID, afterID)
	}
	return (low + high) / 2, nil
}

// placeholders returns "?,?,?" for the n arguments of a list.
func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// memberIDs returns the user ids of each object of a member list, keyed by
// object id. table is board_members, card_members or event_members.
func memberIDs(ctx context.Context, q queryer, table, column string, ids []int64) (map[int64][]int64, error) {
	out := make(map[int64][]int64, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := q.QueryContext(ctx, `SELECT `+column+`, user_id FROM `+table+`
		WHERE `+column+` IN (`+placeholders(len(ids))+`) ORDER BY user_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var object, user int64
		if err := rows.Scan(&object, &user); err != nil {
			return nil, err
		}
		out[object] = append(out[object], user)
	}
	return out, rows.Err()
}

// setMembers replaces the member list of an object.
func setMembers(ctx context.Context, tx *sql.Tx, table, column string, objectID int64, userIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE `+column+` = ?`, objectID); err != nil {
		return fmt.Errorf("clear %s: %w", table, err)
	}
	for _, userID := range userIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO `+table+` (`+column+`, user_id) VALUES (?, ?)`, objectID, userID); err != nil {
			return fmt.Errorf("write %s: %w", table, err)
		}
	}
	return nil
}

// nullableID turns 0 into NULL for a reference that may be empty.
func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// Board is a kanban board. Members only matters for a private board, where it
// says who may see it.
type Board struct {
	ID          int64
	Name        string
	Description string
	Visibility  string
	Position    float64
	// CreatedBy is 0 once the creating user is gone.
	CreatedBy int64
	CreatedAt string
	Members   []int64
}

const boardColumns = `b.id, b.name, b.description, b.visibility, b.position,
	COALESCE(b.created_by, 0), b.created_at`

// boardVisible is true for the boards a user may see. It takes the user id.
const boardVisible = `(b.visibility = 'all' OR EXISTS
	(SELECT 1 FROM board_members m WHERE m.board_id = b.id AND m.user_id = ?))`

func scanBoard(row interface{ Scan(dest ...any) error }) (*Board, error) {
	var b Board
	err := row.Scan(&b.ID, &b.Name, &b.Description, &b.Visibility, &b.Position, &b.CreatedBy, &b.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan board: %w", err)
	}
	return &b, nil
}

// withMembers loads the member lists of the boards into them.
func (s *Store) withBoardMembers(ctx context.Context, boards []*Board) error {
	ids := make([]int64, len(boards))
	for i, b := range boards {
		ids[i] = b.ID
	}
	members, err := memberIDs(ctx, s.db, "board_members", "board_id", ids)
	if err != nil {
		return err
	}
	for _, b := range boards {
		b.Members = members[b.ID]
	}
	return nil
}

// Boards returns the boards the user may see, in their order.
func (s *Store) Boards(ctx context.Context, userID int64) ([]*Board, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+boardColumns+` FROM boards b
		WHERE `+boardVisible+` ORDER BY b.position, b.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list boards: %w", err)
	}
	var boards []*Board
	// One connection: the cursor is closed before anything else is asked.
	for rows.Next() {
		b, err := scanBoard(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		boards = append(boards, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.withBoardMembers(ctx, boards); err != nil {
		return nil, err
	}
	return boards, nil
}

// ListCount is a list of a board with the number of its cards that are open
// and that the user may see.
type ListCount struct {
	ID        int64
	Name      string
	OpenCards int
}

// ListCounts returns the lists of each of the boards, in their order, with how
// many of their cards are open for the user: the cards of the family, and their
// own among the cards of members. A board without lists has no entry. The
// boards are the ones the user may see, or their cards would count for them.
func (s *Store) ListCounts(ctx context.Context, userID int64, boardIDs []int64) (map[int64][]ListCount, error) {
	out := make(map[int64][]ListCount, len(boardIDs))
	if len(boardIDs) == 0 {
		return out, nil
	}
	// The question mark of the count comes first in the text, before the ones of the boards.
	args := make([]any, 0, len(boardIDs)+1)
	args = append(args, userID)
	for _, id := range boardIDs {
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT l.id, l.board_id, l.name,
		(SELECT count(*) FROM cards c WHERE c.list_id = l.id AND c.done_at IS NULL
			AND (c.visibility = 'all' OR EXISTS
				(SELECT 1 FROM card_members m WHERE m.card_id = c.id AND m.user_id = ?)))
		FROM lists l WHERE l.board_id IN (`+placeholders(len(boardIDs))+`)
		ORDER BY l.board_id, l.position, l.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("count list cards: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var list ListCount
		var board int64
		if err := rows.Scan(&list.ID, &board, &list.Name, &list.OpenCards); err != nil {
			return nil, err
		}
		out[board] = append(out[board], list)
	}
	return out, rows.Err()
}

// BoardByID returns a board whoever asks: the caller checks the right to see it.
func (s *Store) BoardByID(ctx context.Context, id int64) (*Board, error) {
	b, err := scanBoard(s.db.QueryRowContext(ctx, `SELECT `+boardColumns+` FROM boards b WHERE b.id = ?`, id))
	if err != nil {
		return nil, err
	}
	if err := s.withBoardMembers(ctx, []*Board{b}); err != nil {
		return nil, err
	}
	return b, nil
}

// BoardVisible reports whether the user may see the board.
func (s *Store) BoardVisible(ctx context.Context, id, userID int64) (bool, error) {
	var visible bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM boards b WHERE b.id = ? AND `+boardVisible+`)`,
		id, userID).Scan(&visible)
	if err != nil {
		return false, fmt.Errorf("check board %d: %w", id, err)
	}
	return visible, nil
}

// CreateBoard stores a new board at the end of the list, with its members.
func (s *Store) CreateBoard(ctx context.Context, b *Board, members []int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	position, err := endPosition(ctx, tx, boardSeq, 0)
	if err != nil {
		return err
	}
	b.CreatedAt = Now()
	res, err := tx.ExecContext(ctx, `INSERT INTO boards (name, description, visibility, position, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, b.Name, b.Description, b.Visibility, position, nullableID(b.CreatedBy), b.CreatedAt)
	if err != nil {
		return fmt.Errorf("create board: %w", err)
	}
	if b.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	b.Position = position
	if err := setMembers(ctx, tx, "board_members", "board_id", b.ID, members); err != nil {
		return err
	}
	b.Members = members
	return tx.Commit()
}

// UpdateBoard saves the name, the description and the visibility of a board.
func (s *Store) UpdateBoard(ctx context.Context, b *Board) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `UPDATE boards SET name = ?, description = ?, visibility = ? WHERE id = ?`,
		b.Name, b.Description, b.Visibility, b.ID)
	if err != nil {
		return fmt.Errorf("update board: %w", err)
	}
	if err := touched(res, "board", b.ID); err != nil {
		return err
	}
	// Who sees which cards depends on the visibility of the board.
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// SetBoardMembers replaces the member list of a board.
func (s *Store) SetBoardMembers(ctx context.Context, boardID int64, userIDs []int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := setMembers(ctx, tx, "board_members", "board_id", boardID, userIDs); err != nil {
		return err
	}
	// Who sees which cards depends on the members of the board.
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// MoveBoard places a board after the board beforeID and before the board
// afterID; zero means an open end.
func (s *Store) MoveBoard(ctx context.Context, id, beforeID, afterID int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := positionOf(ctx, tx, boardSeq, 0, id); err != nil {
		return err
	}
	position, err := place(ctx, tx, boardSeq, 0, id, beforeID, afterID)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE boards SET position = ? WHERE id = ?`, position, id)
	if err != nil {
		return fmt.Errorf("move board: %w", err)
	}
	if err := touched(res, "board", id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteBoard removes a board together with its lists and cards, and returns
// the names of the files that were stored on its cards.
func (s *Store) DeleteBoard(ctx context.Context, id int64) ([]string, error) {
	tx, err := s.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	files, err := storedFiles(ctx, tx, `SELECT stored_name FROM attachments WHERE card_id IN
		(SELECT id FROM cards WHERE board_id = ?)`, id)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM boards WHERE id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("delete board: %w", err)
	}
	if err := touched(res, "board", id); err != nil {
		return nil, err
	}
	if err := TouchSync(ctx, tx); err != nil {
		return nil, err
	}
	return files, tx.Commit()
}

// List is a column of a board.
type List struct {
	ID       int64
	BoardID  int64
	Name     string
	Position float64
}

const listColumns = `id, board_id, name, position`

func scanList(row interface{ Scan(dest ...any) error }) (*List, error) {
	var l List
	err := row.Scan(&l.ID, &l.BoardID, &l.Name, &l.Position)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan list: %w", err)
	}
	return &l, nil
}

// Lists returns the lists of a board in their order.
func (s *Store) Lists(ctx context.Context, boardID int64) ([]*List, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+listColumns+` FROM lists WHERE board_id = ?`+listSeq.order(), boardID)
	if err != nil {
		return nil, fmt.Errorf("list lists: %w", err)
	}
	defer rows.Close()

	var lists []*List
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			return nil, err
		}
		lists = append(lists, l)
	}
	return lists, rows.Err()
}

// ListByID returns a list whoever asks: the caller checks the right to see
// its board.
func (s *Store) ListByID(ctx context.Context, id int64) (*List, error) {
	return scanList(s.db.QueryRowContext(ctx, `SELECT `+listColumns+` FROM lists WHERE id = ?`, id))
}

// CreateList stores a new list at the end of the board.
func (s *Store) CreateList(ctx context.Context, l *List) error {
	position, err := endPosition(ctx, s.db, listSeq, l.BoardID)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO lists (board_id, name, position, created_at) VALUES (?, ?, ?, ?)`,
		l.BoardID, l.Name, position, Now())
	if err != nil {
		return fmt.Errorf("create list: %w", err)
	}
	if l.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	l.Position = position
	return nil
}

// RenameList gives a list a new name.
func (s *Store) RenameList(ctx context.Context, id int64, name string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE lists SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return fmt.Errorf("rename list: %w", err)
	}
	return touched(res, "list", id)
}

// MoveList places a list of the board after the list beforeID and before the
// list afterID; zero means an open end.
func (s *Store) MoveList(ctx context.Context, boardID, id, beforeID, afterID int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	position, err := place(ctx, tx, listSeq, boardID, id, beforeID, afterID)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE lists SET position = ? WHERE id = ?`, position, id)
	if err != nil {
		return fmt.Errorf("move list: %w", err)
	}
	if err := touched(res, "list", id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteList removes a list together with its cards, and returns the names
// of the files that were stored on them.
func (s *Store) DeleteList(ctx context.Context, id int64) ([]string, error) {
	tx, err := s.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	files, err := storedFiles(ctx, tx, `SELECT stored_name FROM attachments WHERE card_id IN
		(SELECT id FROM cards WHERE list_id = ?)`, id)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM lists WHERE id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("delete list: %w", err)
	}
	if err := touched(res, "list", id); err != nil {
		return nil, err
	}
	// The dated cards of the list disappear from the calendars.
	if err := TouchSync(ctx, tx); err != nil {
		return nil, err
	}
	return files, tx.Commit()
}
