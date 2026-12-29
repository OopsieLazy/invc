package cli

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"invc/internal/store"
)

// cmdPhoto attaches, inspects or removes the stored component image for an item.
// Images live in SQLite keyed by permanent CID; browser uploads downscale first.
func (a *App) cmdPhoto(args []string) error {
	if len(args) < 1 || len(args) > 2 {
		return errors.New("usage: photo <C-ID> [file | rm]")
	}
	it, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	if len(args) == 1 {
		mime, data, err := a.St.Photo(a.ctx(), it.CID)
		if errors.Is(err, store.ErrNotFound) {
			a.printf("%s has no photo — attach: photo %s <file>\n", cidStr(it.CID), cidStr(it.CID))
			return nil
		}
		if err != nil {
			return err
		}
		a.printf("%s %s  photo %s  %d bytes\n", cidStr(it.CID), it.Name, mime, len(data))
		return nil
	}
	arg := strings.ToLower(strings.TrimSpace(args[1]))
	if arg == "rm" || arg == "remove" || arg == "del" || arg == "-" {
		if err := a.St.DeletePhoto(a.ctx(), it.CID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				a.printf("%s has no photo\n", cidStr(it.CID))
				return nil
			}
			return err
		}
		a.printf("photo removed from %s %s — undo restores it\n", cidStr(it.CID), it.Name)
		return nil
	}
	data, mime, err := readPhotoFile(args[1])
	if err != nil {
		return err
	}
	if err := a.St.SetPhoto(a.ctx(), it.CID, mime, data); err != nil {
		return err
	}
	a.printf("photo attached to %s %s (%s, %d bytes) — undo to revert\n",
		cidStr(it.CID), it.Name, mime, len(data))
	return nil
}

func readPhotoFile(path string) ([]byte, string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, "", err
	}
	if fi.IsDir() {
		return nil, "", fmt.Errorf("%s is a directory, not an image", path)
	}
	if fi.Size() > store.MaxPhotoBytes {
		return nil, "", fmt.Errorf("photo %s is too large (%d bytes; max %d)", path, fi.Size(), store.MaxPhotoBytes)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	if len(data) == 0 {
		return nil, "", fmt.Errorf("photo %s is empty", path)
	}
	mime := http.DetectContentType(data)
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	if !store.ValidPhotoMime(mime) {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".jpg", ".jpeg":
			mime = "image/jpeg"
		case ".png":
			mime = "image/png"
		case ".gif":
			mime = "image/gif"
		case ".webp":
			mime = "image/webp"
		}
	}
	if !store.ValidPhotoMime(mime) {
		return nil, "", fmt.Errorf("unsupported photo type %q (use jpeg, png, webp or gif)", mime)
	}
	return data, mime, nil
}
