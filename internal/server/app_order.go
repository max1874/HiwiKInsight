package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/RedHiwiK/HiwiKInsight/internal/auth"
	"github.com/RedHiwiK/HiwiKInsight/internal/config"
)

// Keep account preferences outside the database accessible to read-only SQL queries.
func appOrderHandler(cfg *config.Config, au *auth.Auth) http.HandlerFunc {
	// Tabs share a session cookie. Bind edits to the account that supplied the
	// original order, without exposing usernames or a stable identifier.
	accounts := make(map[string]string)
	if au.Disabled {
		accounts["local"] = rand.Text()
	} else {
		for _, u := range cfg.Dashboard.Users {
			accounts[u.Username] = rand.Text()
		}
	}
	known := make(map[string]bool, len(cfg.Apps))
	for _, app := range cfg.Apps {
		known[app.BundleID] = true
	}
	defaults := make([]string, 0, len(cfg.Dashboard.PinnedApps))
	for _, key := range cfg.Dashboard.PinnedApps {
		if app, ok := cfg.AppByKey(key); ok {
			defaults = append(defaults, app.BundleID)
		}
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "application/json")
		fail := func(status int, msg string) {
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]string{"error": msg})
		}
		user := au.User(r)
		account := accounts[user]
		if user == "" || account == "" {
			fail(http.StatusUnauthorized, "unauthorized")
			return
		}
		// Usernames may contain path separators. A signed-in user named "local"
		// must also stay separate from the unauthenticated loopback identity.
		file := "local.json"
		if !au.Disabled {
			file = fmt.Sprintf("%x.json", sha256.Sum256([]byte(user)))
		}
		path := filepath.Join(cfg.DataDir, "app-order", file)
		var pins []string
		if r.Method == http.MethodPut {
			mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mediaType != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
				fail(http.StatusUnsupportedMediaType, "expected application/json")
				return
			}
			if values := r.Header.Values("X-App-Order-Account"); len(values) != 1 || values[0] != account {
				fail(http.StatusConflict, "reload the current account's app order before saving")
				return
			}
			var ok bool
			pins, ok = decodeAppOrder(http.MaxBytesReader(w, r.Body, 128<<10), known)
			if !ok {
				fail(http.StatusBadRequest, "expected pinned_apps with unique configured bundle IDs or reset set to true")
				return
			}
			if err := saveAppOrder(path, pins); err != nil {
				fail(http.StatusInternalServerError, "could not save app order")
				return
			}
		} else {
			data, err := os.ReadFile(path)
			if err == nil {
				if json.Unmarshal(data, &pins) != nil || pins == nil {
					fail(http.StatusInternalServerError, "invalid saved app order")
					return
				}
				// A deployment may have removed apps since the last save.
				pins = slices.DeleteFunc(pins, func(id string) bool { return !known[id] })
			} else if !errors.Is(err, os.ErrNotExist) {
				fail(http.StatusInternalServerError, "could not read app order")
				return
			}
		}
		customized := pins != nil
		if !customized {
			pins = defaults
		}
		json.NewEncoder(w).Encode(map[string]any{"account": account, "pinned_apps": pins, "customized": customized})
	}
}

// Decode exactly one field. A nil slice means reset, while [] overrides the defaults.
func decodeAppOrder(body io.Reader, known map[string]bool) ([]string, bool) {
	d := json.NewDecoder(body)
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return nil, false
	}
	field, err := d.Token()
	if err != nil {
		return nil, false
	}
	var pins []string
	switch field {
	case "pinned_apps":
		if d.Decode(&pins) != nil || pins == nil {
			return nil, false
		}
		seen := make(map[string]bool, len(pins))
		for _, id := range pins {
			if !known[id] || seen[id] {
				return nil, false
			}
			seen[id] = true
		}
	case "reset":
		var reset bool
		if d.Decode(&reset) != nil || !reset {
			return nil, false
		}
	default:
		return nil, false
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') {
		return nil, false
	}
	_, err = d.Token()
	return pins, err == io.EOF
}

func saveAppOrder(path string, pins []string) error {
	if pins == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// A same-directory rename publishes one complete 0600 file, even for concurrent saves.
	f, err := os.CreateTemp(dir, ".order-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(json.NewEncoder(f).Encode(pins), f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
