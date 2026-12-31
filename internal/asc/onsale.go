package asc

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Storefronts searched for a listing. An app sold in none of them counts as not on sale.
var storefronts = []string{"us", "cn", "jp", "gb", "de", "fr", "kr", "br", "in", "au"}

// OnSale returns the apps customers can find on the App Store, according to its public lookup API.
// App Store Connect cannot tell with a reports key: versions stay READY_FOR_DISTRIBUTION after an
// app is taken off sale everywhere, and territory availability needs a broader role.
func (c *Client) OnSale() ([]App, error) {
	apps, err := c.Apps()
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(apps))
	for i, a := range apps {
		ids[i] = a.ID
	}
	found := map[string]bool{}
	for _, country := range storefronts {
		time.Sleep(requestGap)
		if err := c.lookup(ids, country, found); err != nil {
			return nil, fmt.Errorf("App Store lookup (%s): %w", country, err)
		}
	}
	return slices.DeleteFunc(apps, func(a App) bool { return !found[a.ID] }), nil
}

// lookup marks the apps listed in one storefront. The request carries no App Store Connect token.
func (c *Client) lookup(ids []string, country string, found map[string]bool) error {
	q := url.Values{"id": {strings.Join(ids, ",")}, "country": {country}}
	resp, err := c.http.Get(c.shop + "/lookup?" + q.Encode())
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		Results []struct {
			TrackID int64 `json:"trackId"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return err
	}
	for _, r := range body.Results {
		found[strconv.FormatInt(r.TrackID, 10)] = true
	}
	return nil
}
