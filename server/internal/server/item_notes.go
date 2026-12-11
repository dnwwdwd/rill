package server

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// REQ-039（2026-11-12）：正文摘录/高亮与个人笔记。
// 笔记属于条目，随条目级联删除；颜色只接受固定枚举，便于前端稳定渲染。

var itemNoteColors = map[string]struct{}{
	"yellow": {}, "green": {}, "blue": {}, "pink": {},
}

type itemNoteInput struct {
	Quote string `json:"quote"`
	Note  string `json:"note"`
	Color string `json:"color"`
}

type itemNotePatch struct {
	Quote *string `json:"quote"`
	Note  *string `json:"note"`
	Color *string `json:"color"`
}

func normalizeNoteColor(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "yellow", true
	}
	_, ok := itemNoteColors[value]
	return value, ok
}

func validateNoteText(quote, note string) *apiError {
	if len([]rune(quote)) > 4000 {
		return badRequest("invalid_note", "摘录不能超过 4000 字")
	}
	if len([]rune(note)) > 20000 {
		return badRequest("invalid_note", "笔记不能超过 20000 字")
	}
	if strings.TrimSpace(quote) == "" && strings.TrimSpace(note) == "" {
		return badRequest("invalid_note", "摘录和笔记至少填写一项")
	}
	return nil
}

func (a *App) handleListItemNotes(w http.ResponseWriter, r *http.Request) error {
	id, err := apiRouteID(r)
	if err != nil {
		return err
	}
	if err := a.ensureItemExists(r.Context(), id); err != nil {
		return err
	}
	notes, err := a.listItemNotes(r.Context(), id)
	if err != nil {
		return internalError(err)
	}
	writeJSON(w, http.StatusOK, notes)
	return nil
}

func (a *App) handleCreateItemNote(w http.ResponseWriter, r *http.Request) error {
	id, err := apiRouteID(r)
	if err != nil {
		return err
	}
	if err := a.ensureItemExists(r.Context(), id); err != nil {
		return err
	}
	var body itemNoteInput
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	quote := strings.TrimSpace(body.Quote)
	note := strings.TrimSpace(body.Note)
	if err := validateNoteText(quote, note); err != nil {
		return err
	}
	color, ok := normalizeNoteColor(body.Color)
	if !ok {
		return badRequest("invalid_note", "高亮颜色无效")
	}
	now := a.now().Format(timeRFC3339)
	result, err := a.db.ExecContext(r.Context(), `
		INSERT INTO item_notes (item_id, quote, note, color, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, quote, note, color, now, now)
	if err != nil {
		return internalError(err)
	}
	noteID, _ := result.LastInsertId()
	created, err := a.getItemNote(r.Context(), id, noteID)
	if err != nil {
		return internalError(err)
	}
	writeJSON(w, http.StatusCreated, created)
	return nil
}

func (a *App) handleUpdateItemNote(w http.ResponseWriter, r *http.Request) error {
	id, err := apiRouteID(r)
	if err != nil {
		return err
	}
	noteID, err := noteRouteID(r)
	if err != nil {
		return err
	}
	current, err := a.getItemNote(r.Context(), id, noteID)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound("note_not_found", "笔记不存在")
	}
	if err != nil {
		return internalError(err)
	}
	var body itemNotePatch
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	quote, note, color := current.Quote, current.Note, current.Color
	if body.Quote != nil {
		quote = strings.TrimSpace(*body.Quote)
	}
	if body.Note != nil {
		note = strings.TrimSpace(*body.Note)
	}
	if body.Color != nil {
		next, ok := normalizeNoteColor(*body.Color)
		if !ok {
			return badRequest("invalid_note", "高亮颜色无效")
		}
		color = next
	}
	if err := validateNoteText(quote, note); err != nil {
		return err
	}
	if _, err := a.db.ExecContext(r.Context(), `
		UPDATE item_notes SET quote = ?, note = ?, color = ?, updated_at = ?
		WHERE id = ? AND item_id = ?`,
		quote, note, color, a.now().Format(timeRFC3339), noteID, id); err != nil {
		return internalError(err)
	}
	updated, err := a.getItemNote(r.Context(), id, noteID)
	if err != nil {
		return internalError(err)
	}
	writeJSON(w, http.StatusOK, updated)
	return nil
}

func (a *App) handleDeleteItemNote(w http.ResponseWriter, r *http.Request) error {
	id, err := apiRouteID(r)
	if err != nil {
		return err
	}
	noteID, err := noteRouteID(r)
	if err != nil {
		return err
	}
	result, err := a.db.ExecContext(r.Context(), `DELETE FROM item_notes WHERE id = ? AND item_id = ?`, noteID, id)
	if err != nil {
		return internalError(err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return notFound("note_not_found", "笔记不存在")
	}
	writeNoContent(w)
	return nil
}

func noteRouteID(r *http.Request) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("note_id")), 10, 64)
	if err != nil || value <= 0 {
		return 0, badRequest("invalid_note", "笔记 ID 无效")
	}
	return value, nil
}

func (a *App) ensureItemExists(ctx context.Context, id int64) error {
	var exists int
	err := a.db.QueryRowContext(ctx, `SELECT 1 FROM items WHERE id = ?`, id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound("item_not_found", "条目不存在")
	}
	if err != nil {
		return internalError(err)
	}
	return nil
}

func (a *App) listItemNotes(ctx context.Context, itemID int64) ([]ItemNote, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT id, item_id, quote, note, color, created_at, updated_at
		FROM item_notes WHERE item_id = ? ORDER BY created_at ASC, id ASC`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notes := make([]ItemNote, 0)
	for rows.Next() {
		var note ItemNote
		if err := rows.Scan(&note.ID, &note.ItemID, &note.Quote, &note.Note, &note.Color, &note.CreatedAt, &note.UpdatedAt); err != nil {
			return nil, err
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

func (a *App) getItemNote(ctx context.Context, itemID, noteID int64) (ItemNote, error) {
	var note ItemNote
	err := a.db.QueryRowContext(ctx, `
		SELECT id, item_id, quote, note, color, created_at, updated_at
		FROM item_notes WHERE id = ? AND item_id = ?`, noteID, itemID).
		Scan(&note.ID, &note.ItemID, &note.Quote, &note.Note, &note.Color, &note.CreatedAt, &note.UpdatedAt)
	return note, err
}

// 笔记中心（REQ-051）：跨条目只读聚合，支持关键词、高亮颜色和订阅源筛选。
// 排序与游标基于 created_at + id，删改单条笔记不会导致已翻页内容错位。
type noteFilter struct {
	color    string
	sourceID *int64
	query    string
	limit    int
	cursor   string
}

type noteCursor struct {
	CreatedAt string `json:"c"`
	ID        int64  `json:"id"`
}

func parseNoteFilter(r *http.Request) (noteFilter, error) {
	filter := noteFilter{limit: 30}
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value <= 0 {
			return filter, badRequest("invalid_limit", "limit 无效")
		}
		filter.limit = value
	}
	if filter.limit > 100 {
		filter.limit = 100
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("source_id")); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return filter, badRequest("invalid_filter", "source_id 无效")
		}
		filter.sourceID = &value
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("color")); raw != "" {
		color, ok := normalizeNoteColor(raw)
		if !ok {
			return filter, badRequest("invalid_note", "高亮颜色无效")
		}
		filter.color = color
	}
	filter.query = strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(filter.query)) > 300 {
		return filter, badRequest("invalid_query", "搜索关键词过长")
	}
	filter.cursor = strings.TrimSpace(r.URL.Query().Get("cursor"))
	return filter, nil
}

func encodeNoteCursor(cursor noteCursor) string {
	data, _ := json.Marshal(cursor)
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeNoteCursor(value string) (*noteCursor, error) {
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	var cursor noteCursor
	if err := json.Unmarshal(data, &cursor); err != nil {
		return nil, err
	}
	if cursor.ID <= 0 || cursor.CreatedAt == "" {
		return nil, errors.New("invalid cursor")
	}
	return &cursor, nil
}

func (a *App) handleListNotes(w http.ResponseWriter, r *http.Request) error {
	filter, err := parseNoteFilter(r)
	if err != nil {
		return err
	}
	page, err := a.queryNotes(r.Context(), filter)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

func (a *App) queryNotes(ctx context.Context, filter noteFilter) (NotePage, error) {
	where := []string{"i.hidden = 0"}
	args := make([]any, 0, 8)
	if filter.sourceID != nil {
		where = append(where, "i.source_id = ?")
		args = append(args, *filter.sourceID)
	}
	if filter.color != "" {
		where = append(where, "n.color = ?")
		args = append(args, filter.color)
	}
	if filter.query != "" {
		where = append(where, `(instr(lower(n.quote), lower(?)) > 0
			OR instr(lower(n.note), lower(?)) > 0
			OR instr(lower(i.title), lower(?)) > 0
			OR instr(lower(s.name), lower(?)) > 0)`)
		args = append(args, filter.query, filter.query, filter.query, filter.query)
	}
	var cursor *noteCursor
	if filter.cursor != "" {
		parsed, err := decodeNoteCursor(filter.cursor)
		if err != nil {
			return NotePage{}, badRequest("invalid_cursor", "分页游标无效")
		}
		cursor = parsed
	}
	if cursor != nil {
		where = append(where, "(n.created_at < ? OR (n.created_at = ? AND n.id < ?))")
		args = append(args, cursor.CreatedAt, cursor.CreatedAt, cursor.ID)
	}
	query := `
		SELECT n.id, n.item_id, n.quote, n.note, n.color, n.created_at, n.updated_at,
		       i.title, i.url, i.published_at, i.fetched_at, i.read_at,
		       s.id, s.name, s.kind
		FROM item_notes n
		JOIN items i ON i.id = n.item_id
		JOIN sources s ON s.id = i.source_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY n.created_at DESC, n.id DESC
		LIMIT ?`
	args = append(args, filter.limit+1)
	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return NotePage{}, internalError(err)
	}
	defer rows.Close()
	notes := make([]NoteEntry, 0, filter.limit)
	cursors := make([]noteCursor, 0, filter.limit)
	for rows.Next() {
		var entry NoteEntry
		var itemURL, published, readAt sql.NullString
		if err := rows.Scan(
			&entry.ID, &entry.ItemID, &entry.Quote, &entry.Note, &entry.Color,
			&entry.CreatedAt, &entry.UpdatedAt,
			&entry.ItemTitle, &itemURL, &published, &entry.ItemFetchedAt, &readAt,
			&entry.SourceID, &entry.SourceName, &entry.SourceKind,
		); err != nil {
			return NotePage{}, internalError(err)
		}
		entry.ItemURL = nullStringPtr(itemURL)
		entry.ItemPublishedAt = nullStringPtr(published)
		entry.ItemReadAt = nullStringPtr(readAt)
		notes = append(notes, entry)
		cursors = append(cursors, noteCursor{CreatedAt: entry.CreatedAt, ID: entry.ID})
	}
	if err := rows.Err(); err != nil {
		return NotePage{}, internalError(err)
	}
	var next *string
	if len(notes) > filter.limit {
		notes = notes[:filter.limit]
		value := encodeNoteCursor(cursors[filter.limit-1])
		next = &value
	}
	return NotePage{Notes: notes, NextCursor: next}, nil
}
