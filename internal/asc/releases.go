package asc

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"
)

const releasesEvery = 15 * time.Minute

// Version states that are (or are becoming) publicly available; in review, pending developer release, etc. do not count
var releasedStates = map[string]bool{
	"READY_FOR_SALE":              true,
	"READY_FOR_DISTRIBUTION":      true,
	"PROCESSING_FOR_APP_STORE":    true,
	"PROCESSING_FOR_DISTRIBUTION": true,
	"REPLACED_WITH_NEW_VERSION":   true,
	"REMOVED_FROM_SALE":           true,
	"DEVELOPER_REMOVED_FROM_SALE": true,
}

// Only explicit pre-release states establish that an iOS version has never shipped.
// An unknown state cannot justify a negative match.
var preReleaseStates = map[string]bool{
	"PREPARE_FOR_SUBMISSION":        true,
	"READY_FOR_REVIEW":              true,
	"WAITING_FOR_REVIEW":            true,
	"IN_REVIEW":                     true,
	"REJECTED":                      true,
	"METADATA_REJECTED":             true,
	"DEVELOPER_REJECTED":            true,
	"INVALID_BINARY":                true,
	"WAITING_FOR_EXPORT_COMPLIANCE": true,
	"PENDING_DEVELOPER_RELEASE":     true,
	"PENDING_APPLE_RELEASE":         true,
}

var errIncompleteReleases = errors.New("incomplete App Store version history")

// ReleasedBuilds returns a complete list of "version|build" pairs. An empty
// successful result requires actual pre-release records for this platform.
func (c *Client) ReleasedBuilds(appID string) ([]string, error) {
	q := url.Values{
		"filter[platform]":         {"IOS"},
		"include":                  {"build"},
		"fields[appStoreVersions]": {"versionString,appStoreState,appVersionState,build"},
		"fields[builds]":           {"version"},
		"limit":                    {"200"},
	}
	body, err := c.get("/v1/apps/"+appID+"/appStoreVersions", q)
	if err != nil {
		return nil, err
	}
	return parseReleases(body)
}

func parseReleases(body []byte) ([]string, error) {
	var resp struct {
		Links struct{ Next string }
		Meta  struct{ Paging struct{ Total *int } }
		Data  []struct {
			ID, Type   string
			Attributes struct {
				VersionString   string `json:"versionString"`
				AppStoreState   string `json:"appStoreState"`
				AppVersionState string `json:"appVersionState"`
			} `json:"attributes"`
			Relationships struct {
				Build struct {
					Data *struct {
						ID, Type string
					} `json:"data"`
				} `json:"build"`
			} `json:"relationships"`
		} `json:"data"`
		Included []struct {
			Type       string `json:"type"`
			ID         string `json:"id"`
			Attributes struct {
				Version string `json:"version"`
			} `json:"attributes"`
		} `json:"included"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, errIncompleteReleases
	}
	// A page of 200 rows or an empty platform query can omit old versions.
	if len(resp.Data) == 0 || resp.Links.Next != "" || resp.Meta.Paging.Total == nil || *resp.Meta.Paging.Total != len(resp.Data) {
		return nil, errIncompleteReleases
	}
	builds := map[string]string{}
	for _, in := range resp.Included {
		if in.Type == "builds" {
			if in.ID == "" || strings.TrimSpace(in.Attributes.Version) == "" || builds[in.ID] != "" {
				return nil, errIncompleteReleases
			}
			builds[in.ID] = in.Attributes.Version
		}
	}
	out := make([]string, 0, len(resp.Data))
	seen := make(map[string]bool)
	for _, v := range resp.Data {
		a := v.Attributes
		if v.Type != "appStoreVersions" || v.ID == "" || seen[v.ID] || strings.TrimSpace(a.VersionString) == "" {
			return nil, errIncompleteReleases
		}
		seen[v.ID] = true
		state := a.AppVersionState
		if state == "" {
			state = a.AppStoreState
		}
		if !releasedStates[state] && !preReleaseStates[state] {
			return nil, errIncompleteReleases
		}
		if old := a.AppStoreState; old != "" && (releasedStates[state] != releasedStates[old] || preReleaseStates[state] != preReleaseStates[old]) {
			return nil, errIncompleteReleases
		}
		if preReleaseStates[state] {
			continue
		}
		d := v.Relationships.Build.Data
		if d == nil || d.Type != "builds" || builds[d.ID] == "" {
			return nil, errIncompleteReleases
		}
		out = append(out, a.VersionString+"|"+builds[d.ID])
	}
	return out, nil
}

type releaseState uint8

const (
	unloaded releaseState = iota
	requestFailed
	incomplete
	complete
)

type releaseHistory struct {
	state   releaseState
	checked time.Time
	builds  map[string]bool
}

// Releases caches evidence for new uploads only. A current build list cannot
// date an old event relative to the first public release of the same binary.
type Releases struct {
	mu       sync.RWMutex
	byBundle map[string]releaseHistory
}

func NewReleases() *Releases { return &Releases{byBundle: make(map[string]releaseHistory)} }

// Released reports a negative match only while the entire history is fresh.
func (r *Releases) Released(bundle, version, build string) (released, known bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h := r.byBundle[bundle]
	if h.state != complete || time.Since(h.checked) >= releasesEvery {
		return false, false
	}
	if len(h.builds) != 0 && (version == "" || build == "") {
		return false, false
	}
	return h.builds[version+"|"+build], true
}

func (r *Releases) update(bundle string, builds []string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h := r.byBundle[bundle]
	switch {
	case errors.Is(err, errIncompleteReleases), err == nil && builds == nil:
		h.state = incomplete
	case err != nil:
		h.state = requestFailed
	default:
		set := make(map[string]bool, len(builds))
		for _, b := range builds {
			set[b] = true
		}
		// A known release disappearing cannot turn an app back into a draft.
		for b := range h.builds {
			if !set[b] {
				h.state = incomplete
				r.byBundle[bundle] = h
				slog.Warn("asc release history lost a published build", "app", bundle)
				return
			}
		}
		if h.state != complete || len(set) != len(h.builds) {
			slog.Info("asc release history loaded", "app", bundle, "builds", len(set))
		}
		h = releaseHistory{state: complete, checked: time.Now(), builds: set}
	}
	r.byBundle[bundle] = h
}

// Loop refreshes configured apps at startup and every 15 minutes.
func (r *Releases) Loop(c *Client, apps map[string]string) {
	ticker := time.NewTicker(releasesEvery)
	defer ticker.Stop()
	for {
		r.refresh(c, apps)
		<-ticker.C
	}
}

func (r *Releases) refresh(c *Client, apps map[string]string) {
	list, err := c.Apps()
	if err != nil {
		slog.Error("asc releases refresh failed", "error", err)
		for _, bundle := range apps {
			r.update(bundle, nil, err)
		}
		return
	}
	ids := make(map[string]string)
	for _, a := range list {
		ids[a.BundleID] = a.ID
	}
	for _, bundle := range apps {
		id := ids[bundle]
		if id == "" {
			r.update(bundle, nil, errIncompleteReleases)
			continue
		}
		time.Sleep(requestGap)
		builds, err := c.ReleasedBuilds(id)
		r.update(bundle, builds, err)
		if err != nil {
			slog.Error("asc releases refresh failed", "app", bundle, "error", err)
		}
	}
}
