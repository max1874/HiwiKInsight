package asc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// IconCache is the private directory holding the last good PNG for each app.
type IconCache string

var (
	iconBundle = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*$`)
	iconHost   = regexp.MustCompile(`(?i)^([a-z0-9-]+\.)+mzstatic\.com$`)
)

// Path rejects invalid bundle IDs before using them as file names.
func (cache IconCache) Path(bundle string) string {
	if cache == "" || len(bundle) > 251 || !iconBundle.MatchString(bundle) {
		return ""
	}
	return filepath.Join(string(cache), bundle+".png")
}

// Refresh updates each icon independently so a missing asset or CDN failure
// cannot discard an existing image or block the remaining apps.
func (cache IconCache) Refresh(c *Client, apps map[string]string) error {
	var bundles []string
	for _, bundle := range apps {
		if cache.Path(bundle) != "" {
			bundles = append(bundles, bundle)
		}
	}
	if len(bundles) == 0 {
		return nil
	}
	if err := os.MkdirAll(string(cache), 0700); err != nil {
		return err
	}
	// Isolate the redirect policy from the shared reports client. The CDN
	// must never receive an App Store Connect bearer token.
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	api := &Client{cfg: c.cfg, key: c.key, base: c.base, http: &http.Client{
		Transport: c.http.Transport, Timeout: c.http.Timeout, CheckRedirect: noRedirect,
	}}
	cdn := &http.Client{Timeout: 10 * time.Second, CheckRedirect: noRedirect}

	slices.Sort(bundles)
	size := strings.NewReplacer("{w}", "84", "{h}", "84", "{f}", "png")
	var errs []error
	// Bound the query length even for long bundle IDs. Each comma encodes as %2C.
	for len(bundles) > 0 {
		n, length := 0, 0
		for n < len(bundles) && length+len(bundles[n])+3 <= 6000 {
			length += len(bundles[n]) + 3
			n++
		}
		icons, err := api.iconURLs(bundles[:n])
		if err != nil {
			errs = append(errs, err)
		}
		for bundle, src := range icons {
			if err := refreshIcon(cdn, cache.Path(bundle), size.Replace(src)); err != nil {
				errs = append(errs, fmt.Errorf("icon %s: %w", bundle, err))
			}
		}
		bundles = bundles[n:]
	}
	return errors.Join(errs...)
}

// iconURLs keeps results from earlier pages when a later request fails.
// The sorted bundle IDs also restrict downloads if ASC ignores a filter.
func (c *Client) iconURLs(bundles []string) (map[string]string, error) {
	out := make(map[string]string)
	fields := url.Values{
		"filter[bundleId]":   {strings.Join(bundles, ",")},
		"fields[apps]":       {"bundleId,appStoreIcon"},
		"include":            {"appStoreIcon"},
		"fields[buildIcons]": {"iconAsset"},
		"limit":              {"200"},
	}
	seen := make(map[string]bool)
	q := url.Values{}
	for {
		for k, v := range fields {
			q[k] = v
		}
		path := "/v1/apps?" + q.Encode()
		if seen[path] {
			return out, errors.New("repeated app icon page")
		}
		seen[path] = true
		body, err := c.get(path, nil)
		if err != nil {
			return out, err
		}
		var resp struct {
			Links struct{ Next string }
			Data  []struct {
				Attributes    struct{ BundleID string }
				Relationships struct {
					AppStoreIcon struct{ Data struct{ ID string } }
				}
			}
			Included []struct {
				Type, ID   string
				Attributes struct{ IconAsset struct{ TemplateURL string } }
			}
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return out, err
		}
		icons := make(map[string]string)
		for _, asset := range resp.Included {
			if asset.Type == "buildIcons" && asset.ID != "" {
				icons[asset.ID] = asset.Attributes.IconAsset.TemplateURL
			}
		}
		for _, app := range resp.Data {
			bundle := app.Attributes.BundleID
			if _, ok := slices.BinarySearch(bundles, bundle); !ok {
				continue
			}
			src := icons[app.Relationships.AppStoreIcon.Data.ID]
			if src != "" {
				out[bundle] = src
			}
		}
		next := resp.Links.Next
		if next == "" {
			return out, nil
		}
		// Follow only the query of this endpoint, never a server-supplied origin.
		relative := c.relative(next)
		query, ok := strings.CutPrefix(relative, "/v1/apps?")
		if !ok || (next != relative && next != c.base+relative) {
			return out, errors.New("invalid app icon page URL")
		}
		q, err = url.ParseQuery(query)
		if err != nil {
			return out, errors.New("invalid app icon page query")
		}
		time.Sleep(requestGap)
	}
}

func refreshIcon(client *http.Client, path, src string) error {
	req, err := http.NewRequest(http.MethodGet, src, nil)
	if err != nil || req.URL.Scheme != "https" || req.URL.User != nil || !iconHost.MatchString(req.URL.Host) {
		return errors.New("invalid icon URL")
	}
	req.Header.Set("User-Agent", "HiwiKInsight/1.0")
	req.Header.Set("Accept", "image/png")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("icon download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("CDN HTTP %d", resp.StatusCode)
	}
	const limit = 256 << 10
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if len(b) > limit {
		return errors.New("icon too large")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != 84 || cfg.Height != 84 {
		return errors.New("expected an 84x84 PNG")
	}
	if _, err := png.Decode(bytes.NewReader(b)); err != nil {
		return err
	}
	if prev, err := os.ReadFile(path); err == nil && bytes.Equal(prev, b) {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".icon-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
