package cli

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"invc/internal/store"
)

// cmdAttach manages multiple datasheets/files per item:
//
//	attach <C-ID>                 list attachments
//	attach <C-ID> <file>          add an attachment (max 8 MiB allowlisted type)
//	attach <C-ID> rm <id>         remove attachment (undo restores bytes)
func (a *App) cmdAttach(args []string) error {
	if len(args) < 1 || len(args) > 3 {
		return errors.New("usage: attach <C-ID> [file | rm <attachment-id>]")
	}
	it, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	if len(args) == 1 {
		list, err := a.St.Attachments(a.ctx(), it.CID)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			a.printf("%s has no attachments — add: attach %s file.pdf\n", cidStr(it.CID), cidStr(it.CID))
			return nil
		}
		for _, at := range list {
			a.printf("#%-4d %-28s %-24s %d bytes\n", at.ID, at.Name, at.Mime, at.Bytes)
		}
		return nil
	}
	if strings.EqualFold(args[1], "rm") || strings.EqualFold(args[1], "remove") || strings.EqualFold(args[1], "del") {
		if len(args) != 3 {
			return errors.New("usage: attach <C-ID> rm <attachment-id>")
		}
		id, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil || id <= 0 {
			return fmt.Errorf("attachment id must be positive, got %q", args[2])
		}
		if err := a.St.DeleteAttachment(a.ctx(), id); err != nil {
			return err
		}
		a.printf("attachment %d removed from %s — undo restores it\n", id, cidStr(it.CID))
		return nil
	}
	if len(args) != 2 {
		return errors.New("usage: attach <C-ID> [file | rm <attachment-id>]")
	}
	name, mimeType, data, err := readAttachmentFile(args[1])
	if err != nil {
		return err
	}
	at, err := a.St.AddAttachment(a.ctx(), it.CID, name, mimeType, data)
	if err != nil {
		return err
	}
	a.printf("attachment #%d %s (%s, %d bytes) added to %s — undo to remove\n",
		at.ID, at.Name, at.Mime, at.Bytes, cidStr(it.CID))
	return nil
}

// readAttachmentFile applies the same size/type/active-content checks for both
// item attachments and project docs.
func readAttachmentFile(path string) (name, mimeType string, data []byte, err error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", "", nil, err
	}
	if fi.IsDir() {
		return "", "", nil, fmt.Errorf("%s is a directory, not a file", path)
	}
	if fi.Size() > store.MaxAttachmentBytes {
		return "", "", nil, fmt.Errorf("attachment %s is too large (%d bytes; max %d)", path, fi.Size(), store.MaxAttachmentBytes)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		return "", "", nil, err
	}
	if len(data) == 0 {
		return "", "", nil, fmt.Errorf("%s is empty", path)
	}
	mimeType = http.DetectContentType(data)
	if i := strings.IndexByte(mimeType, ';'); i >= 0 {
		mimeType = mimeType[:i]
	}
	sniff := mimeType
	if !store.AttachmentAllowedMime(mimeType) {
		if sniff == "text/html" || strings.Contains(sniff, "svg") || strings.Contains(sniff, "javascript") || strings.Contains(sniff, "xml") {
			return "", "", nil, fmt.Errorf("unsupported active attachment type %q", sniff)
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".pdf":
			mimeType = "application/pdf"
		case ".txt", ".md", ".log":
			mimeType = "text/plain"
		case ".csv":
			mimeType = "text/csv"
		case ".json":
			mimeType = "application/json"
		case ".zip":
			mimeType = "application/zip"
		}
	}
	if !store.AttachmentAllowedMime(mimeType) {
		mimeType = "application/octet-stream"
	}
	return filepath.Base(path), mimeType, data, nil
}
