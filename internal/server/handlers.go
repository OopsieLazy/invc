package server

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"invc/internal/store"
)

func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/stats", s.stats)
	mux.HandleFunc("GET /api/v1/revision", s.revision)
	mux.HandleFunc("GET /api/v1/metrics", s.metricsHandler)

	mux.HandleFunc("GET /api/v1/items", s.listItems)
	mux.HandleFunc("POST /api/v1/items", s.addItem)
	mux.HandleFunc("POST /api/v1/items/bulk", s.bulkAdd)
	mux.HandleFunc("POST /api/v1/items/merge", s.mergeItems)
	mux.HandleFunc("POST /api/v1/import/legacy", s.importLegacy)
	mux.HandleFunc("GET /api/v1/items/{cid}", s.getItem)
	mux.HandleFunc("PATCH /api/v1/items/{cid}", s.patchItem)
	mux.HandleFunc("DELETE /api/v1/items/{cid}", s.deleteItem)
	mux.HandleFunc("POST /api/v1/items/{cid}/qty", s.adjustQty)
	mux.HandleFunc("GET /api/v1/items/{cid}/locations", s.listLocations)
	mux.HandleFunc("GET /api/v1/fields", s.listFields)
	mux.HandleFunc("PUT /api/v1/fields/{key}", s.putFieldDef)
	mux.HandleFunc("GET /api/v1/items/{cid}/fields", s.listItemFields)
	mux.HandleFunc("PUT /api/v1/items/{cid}/fields/{key}", s.putItemField)
	mux.HandleFunc("DELETE /api/v1/items/{cid}/fields/{key}", s.deleteItemField)
	mux.HandleFunc("GET /api/v1/items/{cid}/tags", s.listTags)
	mux.HandleFunc("POST /api/v1/items/{cid}/tags", s.addTag)
	mux.HandleFunc("DELETE /api/v1/items/{cid}/tags/{tag}", s.removeTag)
	mux.HandleFunc("GET /api/v1/items/{cid}/alternates", s.listAlternates)
	mux.HandleFunc("PUT /api/v1/items/{cid}/alternates/{alt}", s.addAlternate)
	mux.HandleFunc("DELETE /api/v1/items/{cid}/alternates/{alt}", s.removeAlternate)
	mux.HandleFunc("POST /api/v1/items/{cid}/locations/move", s.moveStock)
	mux.HandleFunc("POST /api/v1/items/{cid}/locations/split", s.splitStock)
	mux.HandleFunc("POST /api/v1/items/{cid}/count", s.recordCount)
	mux.HandleFunc("GET /api/v1/items/{cid}/countlog", s.countLogFor)
	mux.HandleFunc("GET /api/v1/photos", s.photoIDs)
	mux.HandleFunc("GET /api/v1/items/{cid}/photo", s.getPhoto)
	mux.HandleFunc("PUT /api/v1/items/{cid}/photo", s.putPhoto)
	mux.HandleFunc("DELETE /api/v1/items/{cid}/photo", s.deletePhoto)
	mux.HandleFunc("GET /api/v1/items/{cid}/attachments", s.listAttachments)
	mux.HandleFunc("POST /api/v1/items/{cid}/attachments", s.addAttachment)
	mux.HandleFunc("GET /api/v1/attachments/{id}", s.getAttachment)
	mux.HandleFunc("DELETE /api/v1/attachments/{id}", s.deleteAttachment)
	mux.HandleFunc("GET /api/v1/countlog", s.countLog)
	mux.HandleFunc("GET /api/v1/bins/next", s.nextBin)

	mux.HandleFunc("GET /api/v1/depts", s.listDepts)
	mux.HandleFunc("PUT /api/v1/depts/{n}", s.putDept)
	mux.HandleFunc("GET /api/v1/sections", s.listSections)
	mux.HandleFunc("PUT /api/v1/sections/{code}", s.putSection)

	mux.HandleFunc("GET /api/v1/projects", s.listProjects)
	mux.HandleFunc("POST /api/v1/projects", s.addProject)
	mux.HandleFunc("GET /api/v1/projects/{pid}", s.getProject)
	mux.HandleFunc("PATCH /api/v1/projects/{pid}", s.patchProject)
	mux.HandleFunc("DELETE /api/v1/projects/{pid}", s.deleteProject)
	mux.HandleFunc("POST /api/v1/projects/{pid}/active", s.activateProject)
	mux.HandleFunc("GET /api/v1/projects/{pid}/bom", s.projectBom)
	mux.HandleFunc("GET /api/v1/projects/{pid}/components", s.projectComponents)
	mux.HandleFunc("GET /api/v1/projects/{pid}/docs", s.listProjectDocs)
	mux.HandleFunc("POST /api/v1/projects/{pid}/docs", s.addProjectDoc)
	mux.HandleFunc("PUT /api/v1/projects/{pid}/components/{child}", s.putProjectComponent)
	mux.HandleFunc("DELETE /api/v1/projects/{pid}/components/{child}", s.deleteProjectComponent)
	mux.HandleFunc("POST /api/v1/projects/{pid}/build", s.buildProject)
	mux.HandleFunc("PUT /api/v1/projects/{pid}/bom/{cid}", s.putBomLine)
	mux.HandleFunc("DELETE /api/v1/projects/{pid}/bom/{cid}", s.deleteBomLine)

	mux.HandleFunc("GET /api/v1/log", s.listLog)
	mux.HandleFunc("POST /api/v1/undo", s.undo)
	mux.HandleFunc("POST /api/v1/redo", s.redo)
	mux.HandleFunc("GET /api/v1/tokens", s.listTokens)
	mux.HandleFunc("POST /api/v1/tokens", s.createToken)
	mux.HandleFunc("DELETE /api/v1/tokens/{id}", s.revokeToken)
	mux.HandleFunc("GET /api/v1/snapshots", s.listSnapshots)
	mux.HandleFunc("POST /api/v1/snapshots", s.createSnapshot)
	mux.HandleFunc("POST /api/v1/snapshots/verify", s.verifySnapshot)
	mux.HandleFunc("POST /api/v1/rollback", s.rollbackUnavailable)
	mux.HandleFunc("GET /api/v1/meta/{key}", s.getMeta)
	mux.HandleFunc("PUT /api/v1/meta/{key}", s.putMeta)

	mux.HandleFunc("GET /api/v1/scan", s.scanLookup)
	mux.HandleFunc("GET /api/v1/reminders", s.listReminders)
	mux.HandleFunc("POST /api/v1/reminders", s.addReminder)
	mux.HandleFunc("POST /api/v1/reminders/{id}/done", s.doneReminder)
	mux.HandleFunc("GET /api/v1/push/key", s.pushKey)
	mux.HandleFunc("POST /api/v1/push/subscribe", s.pushSubscribe)
	mux.HandleFunc("POST /api/v1/push/unsubscribe", s.pushUnsubscribe)
	mux.HandleFunc("POST /api/v1/push/test", s.pushTest)
	mux.HandleFunc("POST /api/v1/command", s.runCommand)
	mux.HandleFunc("POST /api/v1/window/fullscreen", s.windowFullscreen)
	mux.HandleFunc("POST /api/v1/station/quit", s.stationQuit)
	mux.HandleFunc("GET /api/v1/update/status", s.updateStatus)
	mux.HandleFunc("POST /api/v1/update", s.pushUpdate)

	mux.HandleFunc("GET /scan", s.scanPage)
	mux.HandleFunc("GET /phone", s.phonePage)
	mux.HandleFunc("GET /phone/qr.svg", s.phoneQRSVG)
	mux.HandleFunc("GET /api/v1/phone/status", s.phoneModeStatus)
	mux.HandleFunc("POST /api/v1/phone/login", s.phoneLogin)
	mux.HandleFunc("GET /api/v1/phone/host/status", s.phoneHostStatus)
	mux.HandleFunc("POST /api/v1/phone/host/start", s.phoneHostStart)
	mux.HandleFunc("POST /api/v1/phone/host/stop", s.phoneHostStop)
	mux.HandleFunc("POST /api/v1/phone/host/passphrase", s.phoneHostRotate)
	mux.HandleFunc("GET /manifest.webmanifest", s.phoneManifest)
	mux.HandleFunc("GET /sw.js", s.phoneServiceWorker)
	mux.HandleFunc("GET /icons/icon-192.png", s.phoneIcon(192))
	mux.HandleFunc("GET /icons/icon-512.png", s.phoneIcon(512))
	mux.HandleFunc("GET /api/v1/phone/info", s.phoneInfo)
	mux.HandleFunc("GET /app", s.appPage)
	mux.HandleFunc("GET /info", s.infoPage)
	mux.HandleFunc("GET /{$}", s.appPage)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	// One tiny meta lookup verifies the store is readable without computing the
	// full stats aggregate (which scans the inventory/log) on every health poll.
	if _, err := s.St.Meta(r.Context(), "schema_version"); err != nil {
		writeErr(w, http.StatusServiceUnavailable, err)
		return
	}
	body := map[string]any{
		"ok": true, "service": "invc", "version": s.Version, "basePath": s.BasePath,
	}
	if s.UpdateMgr != nil {
		if man, _, err := s.UpdateMgr.Pending(); err == nil && man != nil {
			body["pendingUpdate"] = man.Version
		}
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	st, err := s.St.Stats(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// revision is the tiny polling endpoint browser clients use for near-real-time
// updates. It is O(1) and returns a single monotonic counter.
func (s *Server) revision(w http.ResponseWriter, r *http.Request) {
	rev, err := s.St.Revision(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"revision": rev})
}

func intParam(r *http.Request, key string) (*int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return nil, fmt.Errorf("%s must be a number", key)
	}
	return &n, nil
}

func pathInt(r *http.Request, key string) (int64, error) {
	n, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", key)
	}
	return n, nil
}

func (s *Server) listItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	iq := store.ItemQuery{
		Search: q.Get("q"), Sort: q.Get("sort"), Desc: q.Get("desc") == "1",
		LowSet: q.Get("low") == "1", Approx: q.Get("approx") == "1",
		Cursor: q.Get("cursor"),
	}
	if iq.Cursor != "" && (iq.Desc || iq.Approx || (iq.Sort != "" && iq.Sort != "bin")) {
		writeErr(w, http.StatusBadRequest, errors.New("cursor paging needs the default shelf order (sort=bin, no desc/approx)"))
		return
	}
	if q.Get("count") == "0" {
		iq.SkipCount = true
	}
	for _, p := range []struct {
		key string
		dst **int
	}{{"bin", &iq.Bin}, {"dept", &iq.Dept}, {"sec", &iq.Sec}} {
		v, err := intParam(r, p.key)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		*p.dst = v
	}
	if v, err := intParam(r, "limit"); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	} else if v != nil {
		iq.Limit = *v
	}
	if v, err := intParam(r, "offset"); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	} else if v != nil {
		iq.Offset = *v
	}
	page, err := s.St.Items(r.Context(), iq)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) getItem(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	it, err := s.St.Item(r.Context(), cid)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) addItem(w http.ResponseWriter, r *http.Request) {
	var it store.Item
	if err := readJSON(w, r, &it, 64<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(it.Name) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	if it.Bin < 0 || it.Bin > 9999 {
		writeErr(w, http.StatusBadRequest, errors.New("bin must be a 4-digit number"))
		return
	}
	out, err := s.St.AddItem(r.Context(), it)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) bulkAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source string       `json:"source"`
		Items  []store.Item `json:"items"`
	}
	if err := readJSON(w, r, &body, 64<<20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	for i, it := range body.Items {
		if strings.TrimSpace(it.Name) == "" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("row %d has no name", i+1))
			return
		}
		if it.Bin < 0 || it.Bin > 9999 {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("row %d has bin %d", i+1, it.Bin))
			return
		}
	}
	n, err := s.St.BulkAdd(r.Context(), body.Items, body.Source)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int{"added": n})
}

func (s *Server) importLegacy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source string       `json:"source"`
		Items  []store.Item `json:"items"`
	}
	if err := readJSON(w, r, &body, 64<<20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	n, err := s.St.ImportLegacyItems(r.Context(), body.Items, body.Source)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int{"added": n})
}

func (s *Server) mergeItems(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Keep int64 `json:"keep"`
		Drop int64 `json:"drop"`
	}
	if err := readJSON(w, r, &body, 64<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.MergeItems(r.Context(), body.Keep, body.Drop); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) patchItem(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var patch map[string]any
	if err := readJSON(w, r, &patch, 64<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	for _, k := range []string{"bin", "qty", "min", "cost_cents"} {
		if f, ok := patch[k].(float64); ok {
			patch[k] = int(f)
		}
	}
	out, err := s.St.UpdateItem(r.Context(), cid, patch)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteItem(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.DeleteItem(r.Context(), cid); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adjustQty(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Delta int `json:"delta"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Delta == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("delta must be non-zero"))
		return
	}
	out, err := s.St.AdjustQty(r.Context(), cid, body.Delta)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) recordCount(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Actual int    `json:"actual"`
		Scope  string `json:"scope"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := s.St.RecordCount(r.Context(), cid, body.Actual, body.Scope)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) countLog(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if v, err := intParam(r, "limit"); err == nil && v != nil {
		limit = *v
	}
	rows, err := s.St.CountLog(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *Server) countLogFor(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	limit := 20
	if v, err := intParam(r, "limit"); err == nil && v != nil {
		limit = *v
	}
	rows, err := s.St.CountLogFor(r.Context(), cid, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *Server) photoIDs(w http.ResponseWriter, r *http.Request) {
	ids, err := s.St.PhotoIDs(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, ids)
}

func (s *Server) getPhoto(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	mime, data, err := s.St.Photo(r.Context(), cid)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) putPhoto(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		DataURL string `json:"dataUrl"`
	}
	if err := readJSON(w, r, &body, 12<<20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	mime, data, err := decodeDataURL(body.DataURL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.SetPhoto(r.Context(), cid, mime, data); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cid": cid, "mime": mime, "bytes": len(data)})
}

func (s *Server) deletePhoto(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.DeletePhoto(r.Context(), cid); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// decodeDataURL splits "data:image/jpeg;base64,...." into mime and raw bytes.
func decodeDataURL(s string) (string, []byte, error) {
	if !strings.HasPrefix(s, "data:") {
		return "", nil, errors.New("expected a data: URL")
	}
	comma := strings.IndexByte(s, ',')
	if comma < 0 {
		return "", nil, errors.New("malformed data: URL")
	}
	meta := s[len("data:"):comma]
	if !strings.HasSuffix(meta, ";base64") {
		return "", nil, errors.New("only base64 data: URLs are accepted")
	}
	mime := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(meta, ";base64")))
	if !store.ValidPhotoMime(mime) {
		return "", nil, fmt.Errorf("unsupported photo type %q (use jpeg, png, webp or gif)", mime)
	}
	if len(s)-comma-1 > store.MaxPhotoBytes*2 {
		return "", nil, fmt.Errorf("photo is too large (max %d bytes)", store.MaxPhotoBytes)
	}
	data, err := base64.StdEncoding.DecodeString(s[comma+1:])
	if err != nil {
		return "", nil, fmt.Errorf("photo is not valid base64: %w", err)
	}
	if len(data) > store.MaxPhotoBytes {
		return "", nil, fmt.Errorf("photo is too large (%d bytes; max %d)", len(data), store.MaxPhotoBytes)
	}
	return mime, data, nil
}

func (s *Server) nextBin(w http.ResponseWriter, r *http.Request) {
	dept, err := intParam(r, "dept")
	if err != nil || dept == nil {
		writeErr(w, http.StatusBadRequest, errors.New("dept is required"))
		return
	}
	sec, err := intParam(r, "sec")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	d := 0
	if sec != nil {
		d = *sec
	}
	bin, err := s.St.NextFreeBin(r.Context(), *dept, d)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"bin": bin})
}

func (s *Server) listDepts(w http.ResponseWriter, r *http.Request) {
	d, err := s.St.Depts(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) putDept(w http.ResponseWriter, r *http.Request) {
	n, err := pathInt(r, "n")
	if err != nil || n < 0 || n > 9 {
		writeErr(w, http.StatusBadRequest, errors.New("department must be 0-9"))
		return
	}
	var body struct {
		Label string `json:"label"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.SetDept(r.Context(), int(n), body.Label); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"n": n, "label": body.Label})
}

func (s *Server) listSections(w http.ResponseWriter, r *http.Request) {
	dept := -1
	if v, err := intParam(r, "dept"); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	} else if v != nil {
		dept = *v
	}
	secs, err := s.St.Sections(r.Context(), dept)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, secs)
}

func (s *Server) putSection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Label string `json:"label"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.SetSection(r.Context(), r.PathValue("code"), body.Label); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"code": r.PathValue("code"), "label": body.Label})
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	p, err := s.St.Projects(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	p, err := s.St.Project(r.Context(), pid)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) addProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("a project needs a name"))
		return
	}
	p, err := s.St.AddProject(r.Context(), strings.TrimSpace(body.Name))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) patchProject(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var patch map[string]any
	if err := readJSON(w, r, &patch, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	p, err := s.St.UpdateProject(r.Context(), pid, patch)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.DeleteProject(r.Context(), pid); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) activateProject(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.SetActiveProject(r.Context(), pid); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"active": pid})
}

func (s *Server) projectBom(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	lines, err := s.St.Bom(r.Context(), pid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, lines)
}

func (s *Server) putBomLine(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Need int `json:"need"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.SetBomLine(r.Context(), pid, cid, body.Need); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	lines, err := s.St.Bom(r.Context(), pid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, lines)
}

func (s *Server) deleteBomLine(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.RemoveBomLine(r.Context(), pid, cid); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) buildProject(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Partial bool `json:"partial"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	taken, short, err := s.St.BuildProject(r.Context(), pid, body.Partial)
	if store.ErrShort(err) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "not enough stock", "short": short})
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"taken": taken, "short": short})
}

func (s *Server) listLog(w http.ResponseWriter, r *http.Request) {
	limit, offset := 20, 0
	if v, err := intParam(r, "limit"); err == nil && v != nil {
		limit = *v
	}
	if v, err := intParam(r, "offset"); err == nil && v != nil {
		offset = *v
	}
	q := store.LogQuery{Limit: limit, Offset: offset, Operator: r.URL.Query().Get("by")}
	if v, err := intParam(r, "cid"); err == nil && v != nil {
		cid := int64(*v)
		q.CID = &cid
	}
	page, err := s.St.Log(r.Context(), q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request) {
	e, err := s.St.Undo(r.Context())
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"undone": false, "reason": "nothing left to undo"})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"undone": true, "entry": e})
}

func (s *Server) redo(w http.ResponseWriter, r *http.Request) {
	e, err := s.St.Redo(r.Context())
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"redone": false, "reason": "nothing left to redo"})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"redone": true, "entry": e})
}

func (s *Server) getMeta(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.Meta(r.Context(), r.PathValue("key"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": r.PathValue("key"), "value": v})
}

func (s *Server) putMeta(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Value string `json:"value"`
	}
	if err := readJSON(w, r, &body, 64<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.SetMeta(r.Context(), r.PathValue("key"), body.Value); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": r.PathValue("key"), "value": body.Value})
}

func (s *Server) windowFullscreen(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Fullscreen *bool `json:"fullscreen"`
	}
	if err := readJSON(w, r, &body, 1<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Fullscreen == nil {
		writeErr(w, http.StatusBadRequest, errors.New("fullscreen is required"))
		return
	}
	control := s.getWindowControl()
	if control == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("this station has no dedicated window to control (press F11 in the browser)"))
		return
	}
	if err := control(*body.Fullscreen); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "fullscreen": *body.Fullscreen})
}

func (s *Server) stationQuit(w http.ResponseWriter, r *http.Request) {
	quit := s.getQuit()
	if quit == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("this station cannot quit itself (stop the server from its terminal)"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	// Let the response reach the page before the window/server shut down.
	time.AfterFunc(80*time.Millisecond, func() { _ = quit() })
}

func (s *Server) infoPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "invc %s — inventory command server\n", s.Version)
	fmt.Fprintf(w, "base path: %s\n", orRoot(s.BasePath))
	fmt.Fprintln(w, "routes: /api/v1/health  /api/v1/scan?code=...  /scan")
	fmt.Fprintln(w, "the terminal is the interface: run `invc help` on the command line.")
}

func orRoot(p string) string {
	if p == "" {
		return "/"
	}
	return p
}
