// Package remote implements store.Store against a running invc server.
//
// Remote mode is how another CLI device (a laptop, a Pi at a bench) shares one
// canonical database with the station and the Tailscale phone. There is no local
// replica to drift: every command reads/writes the same server store, so items
// added from the phone are visible on the next command everywhere, and the old
// "auto-pull only when local changed" class of bug cannot occur.
package remote

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"invc/internal/store"
)

// Store talks to the invc HTTP API.
type Store struct {
	BaseURL string
	Token   string
	Client  *http.Client
}

// maxResponseBytes caps how much one API response may pull into memory.
// Individual list pages are limited to 1000 rows by the server; a healthy
// response is far below this ceiling. Tests may lower it temporarily.
var maxResponseBytes int64 = 64 << 20

// New builds a remote store for baseURL (which may include a path prefix).
func New(baseURL, token string) *Store {
	return &Store{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		Client: &http.Client{
			Timeout: 20 * time.Second,
			// Never follow redirects: the token must only go to the configured host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// ShortageError carries the short BOM lines from a refused remote build.
type ShortageError struct {
	Short []store.BomLine
}

func (e *ShortageError) Error() string { return "not enough stock" }
func (e *ShortageError) Unwrap() error { return store.ErrShortStock }

func (s *Store) do(ctx context.Context, method, path string, q url.Values, in, out any) error {
	u := s.BaseURL + "/api/v1/" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.Token != "" {
		req.Header.Set("X-INVC-Token", s.Token)
	}
	if who := store.OperatorFrom(ctx); who != "" {
		req.Header.Set("X-INVC-Operator", who)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("reach server %s: %w", s.BaseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		msg := apiErrorMessage(data)
		if resp.StatusCode == http.StatusNotFound && strings.Contains(strings.ToLower(msg), "not found") {
			return fmt.Errorf("%w: %s", store.ErrNotFound, msg)
		}
		return fmt.Errorf("server: %s (HTTP %d)", msg, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read server response: %w", err)
	}
	if int64(len(data)) > maxResponseBytes {
		return fmt.Errorf("server response too large (over %d bytes)", maxResponseBytes)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("server returned invalid JSON: %w", err)
	}
	return nil
}

func apiErrorMessage(data []byte) string {
	var apiErr struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &apiErr) == nil && apiErr.Error != "" {
		return apiErr.Error
	}
	if msg := strings.TrimSpace(string(data)); msg != "" {
		return msg
	}
	return "unexpected server response"
}

func qFromItemQuery(q store.ItemQuery) url.Values {
	v := url.Values{}
	if q.Search != "" {
		v.Set("q", q.Search)
	}
	if q.Bin != nil {
		v.Set("bin", strconv.Itoa(*q.Bin))
	}
	if q.Dept != nil {
		v.Set("dept", strconv.Itoa(*q.Dept))
	}
	if q.Sec != nil {
		v.Set("sec", strconv.Itoa(*q.Sec))
	}
	if q.LowSet {
		v.Set("low", "1")
	}
	if q.Sort != "" {
		v.Set("sort", q.Sort)
	}
	if q.Desc {
		v.Set("desc", "1")
	}
	if q.Limit != 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	if q.Offset != 0 {
		v.Set("offset", strconv.Itoa(q.Offset))
	}
	if q.Approx {
		v.Set("approx", "1")
	}
	if q.Cursor != "" {
		v.Set("cursor", q.Cursor)
	}
	if q.SkipCount {
		v.Set("count", "0")
	}
	return v
}

func (s *Store) Items(ctx context.Context, q store.ItemQuery) (store.Page[store.Item], error) {
	var out store.Page[store.Item]
	err := s.do(ctx, http.MethodGet, "items", qFromItemQuery(q), nil, &out)
	return out, err
}

func (s *Store) Item(ctx context.Context, cid int64) (store.Item, error) {
	var out store.Item
	err := s.do(ctx, http.MethodGet, "items/"+strconv.FormatInt(cid, 10), nil, nil, &out)
	return out, err
}

func (s *Store) AddItem(ctx context.Context, it store.Item) (store.Item, error) {
	var out store.Item
	err := s.do(ctx, http.MethodPost, "items", nil, it, &out)
	return out, err
}

func (s *Store) BulkAdd(ctx context.Context, items []store.Item, source string) (int, error) {
	var out struct {
		Added int `json:"added"`
	}
	err := s.do(ctx, http.MethodPost, "items/bulk", nil,
		map[string]any{"items": items, "source": source}, &out)
	return out.Added, err
}

func (s *Store) ImportLegacyItems(ctx context.Context, items []store.Item, source string) (int, error) {
	var out struct {
		Added int `json:"added"`
	}
	err := s.do(ctx, http.MethodPost, "import/legacy", nil,
		map[string]any{"items": items, "source": source}, &out)
	return out.Added, err
}

func (s *Store) Attachments(ctx context.Context, cid int64) ([]store.Attachment, error) {
	var out []store.Attachment
	err := s.do(ctx, http.MethodGet, "items/"+strconv.FormatInt(cid, 10)+"/attachments", nil, nil, &out)
	return out, err
}
func (s *Store) Attachment(ctx context.Context, id int64) (store.Attachment, []byte, error) {
	var a store.Attachment
	u := s.BaseURL + "/api/v1/attachments/" + strconv.FormatInt(id, 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return a, nil, err
	}
	if s.Token != "" {
		req.Header.Set("X-INVC-Token", s.Token)
	}
	if who := store.OperatorFrom(ctx); who != "" {
		req.Header.Set("X-INVC-Operator", who)
	}
	res, err := s.Client.Do(req)
	if err != nil {
		return a, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return a, nil, store.ErrNotFound
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(res.Body, 8<<10))
		return a, nil, fmt.Errorf("read attachment: HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(data)))
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, store.MaxAttachmentBytes+1))
	if err != nil {
		return a, nil, err
	}
	if len(data) > store.MaxAttachmentBytes {
		return a, nil, errors.New("attachment is too large")
	}
	a.ID = id
	a.Name = res.Header.Get("X-Invc-Name")
	a.Mime = res.Header.Get("Content-Type")
	a.Bytes = len(data)
	return a, data, nil
}
func (s *Store) AddAttachment(ctx context.Context, cid int64, name, mime string, data []byte) (store.Attachment, error) {
	var out store.Attachment
	err := s.do(ctx, http.MethodPost, "items/"+strconv.FormatInt(cid, 10)+"/attachments", nil,
		map[string]any{"name": name, "mime": mime, "data": base64.StdEncoding.EncodeToString(data)}, &out)
	return out, err
}
func (s *Store) ProjectDocs(ctx context.Context, pid int64) ([]store.Attachment, error) {
	var out []store.Attachment
	err := s.do(ctx, http.MethodGet, "projects/"+strconv.FormatInt(pid, 10)+"/docs", nil, nil, &out)
	return out, err
}

func (s *Store) AddProjectDoc(ctx context.Context, pid int64, name, mime string, data []byte) (store.Attachment, error) {
	var out store.Attachment
	err := s.do(ctx, http.MethodPost, "projects/"+strconv.FormatInt(pid, 10)+"/docs", nil,
		map[string]any{"name": name, "mime": mime, "data": base64.StdEncoding.EncodeToString(data)}, &out)
	return out, err
}

func (s *Store) DeleteAttachment(ctx context.Context, id int64) error {
	return s.do(ctx, http.MethodDelete, "attachments/"+strconv.FormatInt(id, 10), nil, nil, nil)
}

func (s *Store) Reminders(ctx context.Context, includeDone bool) ([]store.Reminder, error) {
	var out []store.Reminder
	v := url.Values{}
	if includeDone {
		v.Set("all", "1")
	}
	err := s.do(ctx, http.MethodGet, "reminders", v, nil, &out)
	return out, err
}
func (s *Store) DueReminders(ctx context.Context, now int64) ([]store.Reminder, error) {
	var out []store.Reminder
	v := url.Values{"due": {strconv.FormatInt(now, 10)}}
	err := s.do(ctx, http.MethodGet, "reminders", v, nil, &out)
	return out, err
}
func (s *Store) AddReminder(ctx context.Context, text string, dueAt int64, cid *int64) (store.Reminder, error) {
	var out store.Reminder
	err := s.do(ctx, http.MethodPost, "reminders", nil, map[string]any{"text": text, "due_at": dueAt, "cid": cid}, &out)
	return out, err
}
func (s *Store) DoneReminder(ctx context.Context, id int64) error {
	return s.do(ctx, http.MethodPost, "reminders/"+strconv.FormatInt(id, 10)+"/done", nil, map[string]any{}, nil)
}
func (s *Store) MarkReminderNotified(ctx context.Context, id int64) error {
	return s.do(ctx, http.MethodPost, "reminders/"+strconv.FormatInt(id, 10)+"/notified", nil, map[string]any{}, nil)
}
func (s *Store) PushSubscriptions(ctx context.Context) ([]store.PushSubscription, error) {
	var out []store.PushSubscription
	err := s.do(ctx, http.MethodGet, "push/subscriptions", nil, nil, &out)
	return out, err
}
func (s *Store) SavePushSubscription(ctx context.Context, sub store.PushSubscription) error {
	return s.do(ctx, http.MethodPost, "push/subscribe", nil, sub, nil)
}
func (s *Store) DeletePushSubscription(ctx context.Context, endpoint string) error {
	return s.do(ctx, http.MethodPost, "push/unsubscribe", nil, map[string]string{"endpoint": endpoint}, nil)
}

func (s *Store) UpdateItem(ctx context.Context, cid int64, patch map[string]any) (store.Item, error) {
	var out store.Item
	err := s.do(ctx, http.MethodPatch, "items/"+strconv.FormatInt(cid, 10), nil, patch, &out)
	return out, err
}

func (s *Store) DeleteItem(ctx context.Context, cid int64) error {
	return s.do(ctx, http.MethodDelete, "items/"+strconv.FormatInt(cid, 10), nil, nil, nil)
}

func (s *Store) AdjustQty(ctx context.Context, cid int64, delta int) (store.Item, error) {
	var out store.Item
	err := s.do(ctx, http.MethodPost, "items/"+strconv.FormatInt(cid, 10)+"/qty", nil,
		map[string]int{"delta": delta}, &out)
	return out, err
}

func (s *Store) Locations(ctx context.Context, cid int64) ([]store.ItemLocation, error) {
	var out []store.ItemLocation
	err := s.do(ctx, http.MethodGet, "items/"+strconv.FormatInt(cid, 10)+"/locations", nil, nil, &out)
	return out, err
}

func (s *Store) MoveStock(ctx context.Context, cid int64, fromBin, toBin, qty int) (store.Item, error) {
	var out store.Item
	err := s.do(ctx, http.MethodPost, "items/"+strconv.FormatInt(cid, 10)+"/locations/move", nil,
		map[string]int{"from_bin": fromBin, "to_bin": toBin, "qty": qty}, &out)
	return out, err
}

func (s *Store) SplitStock(ctx context.Context, cid int64, toBin, qty int) (store.Item, error) {
	var out store.Item
	err := s.do(ctx, http.MethodPost, "items/"+strconv.FormatInt(cid, 10)+"/locations/split", nil,
		map[string]int{"bin": toBin, "qty": qty}, &out)
	return out, err
}

func (s *Store) NextFreeBin(ctx context.Context, dept, sec int) (int, error) {
	var out struct {
		Bin int `json:"bin"`
	}
	v := url.Values{"dept": {strconv.Itoa(dept)}, "sec": {strconv.Itoa(sec)}}
	err := s.do(ctx, http.MethodGet, "bins/next", v, nil, &out)
	return out.Bin, err
}

func (s *Store) Depts(ctx context.Context) ([]store.Dept, error) {
	var out []store.Dept
	err := s.do(ctx, http.MethodGet, "depts", nil, nil, &out)
	return out, err
}

func (s *Store) Sections(ctx context.Context, dept int) ([]store.Section, error) {
	var out []store.Section
	v := url.Values{}
	if dept >= 0 {
		v.Set("dept", strconv.Itoa(dept))
	}
	err := s.do(ctx, http.MethodGet, "sections", v, nil, &out)
	return out, err
}

func (s *Store) SetDept(ctx context.Context, n int, label string) error {
	return s.do(ctx, http.MethodPut, "depts/"+strconv.Itoa(n), nil, map[string]string{"label": label}, nil)
}

func (s *Store) SetSection(ctx context.Context, code, label string) error {
	return s.do(ctx, http.MethodPut, "sections/"+url.PathEscape(code), nil, map[string]string{"label": label}, nil)
}

func (s *Store) Projects(ctx context.Context) ([]store.Project, error) {
	var out []store.Project
	err := s.do(ctx, http.MethodGet, "projects", nil, nil, &out)
	return out, err
}

func (s *Store) Project(ctx context.Context, pid int64) (store.Project, error) {
	var out store.Project
	err := s.do(ctx, http.MethodGet, "projects/"+strconv.FormatInt(pid, 10), nil, nil, &out)
	return out, err
}

func (s *Store) AddProject(ctx context.Context, name string) (store.Project, error) {
	var out store.Project
	err := s.do(ctx, http.MethodPost, "projects", nil, map[string]string{"name": name}, &out)
	return out, err
}

func (s *Store) UpdateProject(ctx context.Context, pid int64, patch map[string]any) (store.Project, error) {
	var out store.Project
	err := s.do(ctx, http.MethodPatch, "projects/"+strconv.FormatInt(pid, 10), nil, patch, &out)
	return out, err
}

func (s *Store) DeleteProject(ctx context.Context, pid int64) error {
	return s.do(ctx, http.MethodDelete, "projects/"+strconv.FormatInt(pid, 10), nil, nil, nil)
}

func (s *Store) SetActiveProject(ctx context.Context, pid int64) error {
	return s.do(ctx, http.MethodPost, "projects/"+strconv.FormatInt(pid, 10)+"/active", nil, nil, nil)
}

func (s *Store) Alternates(ctx context.Context, cid int64) ([]store.Item, error) {
	var out []store.Item
	err := s.do(ctx, http.MethodGet, "items/"+strconv.FormatInt(cid, 10)+"/alternates", nil, nil, &out)
	return out, err
}

func (s *Store) AddAlternate(ctx context.Context, cid, alt int64) error {
	return s.do(ctx, http.MethodPut,
		"items/"+strconv.FormatInt(cid, 10)+"/alternates/"+strconv.FormatInt(alt, 10),
		nil, map[string]any{}, nil)
}

func (s *Store) RemoveAlternate(ctx context.Context, cid, alt int64) error {
	return s.do(ctx, http.MethodDelete,
		"items/"+strconv.FormatInt(cid, 10)+"/alternates/"+strconv.FormatInt(alt, 10),
		nil, nil, nil)
}

func (s *Store) Bom(ctx context.Context, pid int64) ([]store.BomLine, error) {
	var out []store.BomLine
	err := s.do(ctx, http.MethodGet, "projects/"+strconv.FormatInt(pid, 10)+"/bom", nil, nil, &out)
	return out, err
}

func (s *Store) SetBomLine(ctx context.Context, pid, cid int64, need int) error {
	return s.do(ctx, http.MethodPut,
		"projects/"+strconv.FormatInt(pid, 10)+"/bom/"+strconv.FormatInt(cid, 10),
		nil, map[string]int{"need": need}, nil)
}

func (s *Store) RemoveBomLine(ctx context.Context, pid, cid int64) error {
	return s.do(ctx, http.MethodDelete,
		"projects/"+strconv.FormatInt(pid, 10)+"/bom/"+strconv.FormatInt(cid, 10), nil, nil, nil)
}

func (s *Store) Log(ctx context.Context, q store.LogQuery) (store.Page[store.LogEntry], error) {
	var out store.Page[store.LogEntry]
	v := url.Values{}
	if q.Limit != 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	if q.Offset != 0 {
		v.Set("offset", strconv.Itoa(q.Offset))
	}
	if q.Operator != "" {
		v.Set("by", q.Operator)
	}
	if q.CID != nil {
		v.Set("cid", strconv.FormatInt(*q.CID, 10))
	}
	err := s.do(ctx, http.MethodGet, "log", v, nil, &out)
	return out, err
}

func (s *Store) Undo(ctx context.Context) (store.LogEntry, error) {
	var out struct {
		Undone bool           `json:"undone"`
		Entry  store.LogEntry `json:"entry"`
	}
	if err := s.do(ctx, http.MethodPost, "undo", nil, map[string]any{}, &out); err != nil {
		return store.LogEntry{}, err
	}
	if !out.Undone {
		return store.LogEntry{}, store.ErrNotFound
	}
	return out.Entry, nil
}

func (s *Store) Redo(ctx context.Context) (store.LogEntry, error) {
	var out struct {
		Redone bool           `json:"redone"`
		Entry  store.LogEntry `json:"entry"`
	}
	if err := s.do(ctx, http.MethodPost, "redo", nil, map[string]any{}, &out); err != nil {
		return store.LogEntry{}, err
	}
	if !out.Redone {
		return store.LogEntry{}, store.ErrNotFound
	}
	return out.Entry, nil
}

func (s *Store) ProjectComponents(ctx context.Context, pid int64) ([]store.ProjectComponent, error) {
	var out []store.ProjectComponent
	err := s.do(ctx, http.MethodGet, "projects/"+strconv.FormatInt(pid, 10)+"/components", nil, nil, &out)
	return out, err
}
func (s *Store) SetProjectComponent(ctx context.Context, parent, child int64, qty int) error {
	return s.do(ctx, http.MethodPut,
		"projects/"+strconv.FormatInt(parent, 10)+"/components/"+strconv.FormatInt(child, 10),
		nil, map[string]int{"qty": qty}, nil)
}
func (s *Store) RemoveProjectComponent(ctx context.Context, parent, child int64) error {
	return s.do(ctx, http.MethodDelete,
		"projects/"+strconv.FormatInt(parent, 10)+"/components/"+strconv.FormatInt(child, 10),
		nil, nil, nil)
}

func (s *Store) BuildProject(ctx context.Context, pid int64, partial bool) (int, []store.BomLine, error) {
	// Build has a 409 shortage response with the short lines; do it directly so
	// that structured body is not flattened into a generic error.
	u := s.BaseURL + "/api/v1/projects/" + strconv.FormatInt(pid, 10) + "/build"
	data, _ := json.Marshal(map[string]bool{"partial": partial})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.Token != "" {
		req.Header.Set("X-INVC-Token", s.Token)
	}
	if who := store.OperatorFrom(ctx); who != "" {
		req.Header.Set("X-INVC-Operator", who)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("reach server %s: %w", s.BaseURL, err)
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if readErr != nil {
		return 0, nil, fmt.Errorf("read server response: %w", readErr)
	}
	if int64(len(data)) > maxResponseBytes {
		return 0, nil, fmt.Errorf("server response too large (over %d bytes)", maxResponseBytes)
	}
	if resp.StatusCode == http.StatusConflict {
		var body struct {
			Short []store.BomLine `json:"short"`
		}
		if err := json.Unmarshal(data, &body); err == nil {
			return 0, body.Short, &ShortageError{Short: body.Short}
		}
		return 0, nil, store.ErrShortStock
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, nil, fmt.Errorf("server: %s (HTTP %d)", apiErrorMessage(data), resp.StatusCode)
	}
	var out struct {
		Taken int             `json:"taken"`
		Short []store.BomLine `json:"short"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return 0, nil, fmt.Errorf("server returned invalid JSON: %w", err)
	}
	return out.Taken, out.Short, nil
}

func (s *Store) RecordCount(ctx context.Context, cid int64, actual int, scope string) (store.Item, error) {
	var out store.Item
	err := s.do(ctx, http.MethodPost, "items/"+strconv.FormatInt(cid, 10)+"/count", nil,
		map[string]any{"actual": actual, "scope": scope}, &out)
	return out, err
}

func (s *Store) CountLog(ctx context.Context, limit int) ([]store.CountEntry, error) {
	var out []store.CountEntry
	v := url.Values{}
	if limit > 0 {
		v.Set("limit", strconv.Itoa(limit))
	}
	err := s.do(ctx, http.MethodGet, "countlog", v, nil, &out)
	return out, err
}

func (s *Store) CountLogFor(ctx context.Context, cid int64, limit int) ([]store.CountEntry, error) {
	var out []store.CountEntry
	v := url.Values{}
	if limit > 0 {
		v.Set("limit", strconv.Itoa(limit))
	}
	err := s.do(ctx, http.MethodGet, "items/"+strconv.FormatInt(cid, 10)+"/countlog", v, nil, &out)
	return out, err
}

func (s *Store) MergeItems(ctx context.Context, keep, drop int64) error {
	return s.do(ctx, http.MethodPost, "items/merge", nil, map[string]int64{"keep": keep, "drop": drop}, nil)
}

func (s *Store) SetPhoto(ctx context.Context, cid int64, mime string, data []byte) error {
	dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	return s.do(ctx, http.MethodPut, "items/"+strconv.FormatInt(cid, 10)+"/photo", nil,
		map[string]string{"dataUrl": dataURL}, nil)
}

func (s *Store) Photo(ctx context.Context, cid int64) (string, []byte, error) {
	u := s.BaseURL + "/api/v1/items/" + strconv.FormatInt(cid, 10) + "/photo"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Accept", "image/*")
	if s.Token != "" {
		req.Header.Set("X-INVC-Token", s.Token)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("reach server %s: %w", s.BaseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", nil, store.ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return "", nil, fmt.Errorf("server: %s (HTTP %d)", apiErrorMessage(data), resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, store.MaxPhotoBytes+1))
	if err != nil {
		return "", nil, fmt.Errorf("read photo: %w", err)
	}
	if len(data) > store.MaxPhotoBytes {
		return "", nil, fmt.Errorf("server photo is too large (over %d bytes)", store.MaxPhotoBytes)
	}
	mime := resp.Header.Get("Content-Type")
	if i := strings.IndexAny(mime, ";"); i >= 0 {
		mime = mime[:i]
	}
	mime = strings.TrimSpace(mime)
	if mime == "" {
		mime = "image/jpeg"
	}
	return mime, data, nil
}

func (s *Store) DeletePhoto(ctx context.Context, cid int64) error {
	return s.do(ctx, http.MethodDelete, "items/"+strconv.FormatInt(cid, 10)+"/photo", nil, nil, nil)
}

func (s *Store) PhotoIDs(ctx context.Context) ([]int64, error) {
	var out []int64
	err := s.do(ctx, http.MethodGet, "photos", nil, nil, &out)
	return out, err
}

// Backup is deliberately local-only: writing a server-consistent copy must run
// on the machine that owns the SQLite file.
func (s *Store) CustomFields(ctx context.Context) ([]store.CustomField, error) {
	var out []store.CustomField
	err := s.do(ctx, http.MethodGet, "fields", nil, nil, &out)
	return out, err
}

func (s *Store) SetCustomField(ctx context.Context, key, label string) error {
	return s.do(ctx, http.MethodPut, "fields/"+url.PathEscape(key), nil,
		map[string]string{"label": label}, nil)
}

func (s *Store) ItemFields(ctx context.Context, cid int64) ([]store.ItemField, error) {
	var out []store.ItemField
	err := s.do(ctx, http.MethodGet, "items/"+strconv.FormatInt(cid, 10)+"/fields", nil, nil, &out)
	return out, err
}

func (s *Store) SetItemField(ctx context.Context, cid int64, key, value string) error {
	return s.do(ctx, http.MethodPut,
		"items/"+strconv.FormatInt(cid, 10)+"/fields/"+url.PathEscape(key), nil,
		map[string]string{"value": value}, nil)
}

func (s *Store) Tags(ctx context.Context, cid int64) ([]string, error) {
	var out []string
	err := s.do(ctx, http.MethodGet, "items/"+strconv.FormatInt(cid, 10)+"/tags", nil, nil, &out)
	return out, err
}

func (s *Store) AddTag(ctx context.Context, cid int64, tag string) error {
	return s.do(ctx, http.MethodPost, "items/"+strconv.FormatInt(cid, 10)+"/tags", nil,
		map[string]string{"tag": tag}, nil)
}

func (s *Store) RemoveTag(ctx context.Context, cid int64, tag string) error {
	return s.do(ctx, http.MethodDelete,
		"items/"+strconv.FormatInt(cid, 10)+"/tags/"+url.PathEscape(tag), nil, nil, nil)
}

func (s *Store) APITokens(ctx context.Context) ([]store.APIToken, error) {
	var out []store.APIToken
	err := s.do(ctx, http.MethodGet, "tokens", nil, nil, &out)
	return out, err
}

func (s *Store) CreateAPIToken(ctx context.Context, name, role string) (store.APIToken, string, error) {
	var out struct {
		store.APIToken
		Secret string `json:"secret"`
	}
	err := s.do(ctx, http.MethodPost, "tokens", nil,
		map[string]string{"name": name, "role": role}, &out)
	return out.APIToken, out.Secret, err
}

func (s *Store) RevokeAPIToken(ctx context.Context, id int64) error {
	return s.do(ctx, http.MethodDelete, "tokens/"+strconv.FormatInt(id, 10), nil, nil, nil)
}

func (s *Store) AuthenticateToken(ctx context.Context, raw string) (store.APIToken, error) {
	return store.APIToken{}, errors.New("token authentication must run on the station store")
}

func (s *Store) Backup(ctx context.Context, destPath string) error {
	return errors.New("backup must be run on the station holding the database")
}

// Path reports the remote endpoint rather than a local file.
func (s *Store) Path() string { return s.BaseURL }

func (s *Store) Stats(ctx context.Context) (store.Stats, error) {
	var out store.Stats
	err := s.do(ctx, http.MethodGet, "stats", nil, nil, &out)
	return out, err
}

func (s *Store) Revision(ctx context.Context) (int64, error) {
	var out struct {
		Revision int64 `json:"revision"`
	}
	err := s.do(ctx, http.MethodGet, "revision", nil, nil, &out)
	return out.Revision, err
}

func (s *Store) Meta(ctx context.Context, key string) (string, error) {
	var out struct {
		Value string `json:"value"`
	}
	err := s.do(ctx, http.MethodGet, "meta/"+url.PathEscape(key), nil, nil, &out)
	return out.Value, err
}

func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	return s.do(ctx, http.MethodPut, "meta/"+url.PathEscape(key), nil, map[string]string{"value": value}, nil)
}

func (s *Store) Close() error { return nil }

// compile-time proof the remote client implements the same contract as SQLite.
var _ store.Store = (*Store)(nil)
