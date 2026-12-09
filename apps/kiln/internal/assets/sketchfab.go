package assets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Sketchfab is sketchfab.com's downloadable models, through its Data API v3 (https://docs.sketchfab.com/data-api/v3/) and Download API (https://sketchfab.com/developers/download-api/downloading-models). Search is public; downloading needs an API token, sent only in the Authorization header of the download request.
type Sketchfab struct{}

const (
	sketchfabAPI = "https://api.sketchfab.com/v3"
	// sketchfabMaxCount is the most results one search page returns.
	sketchfabMaxCount = 24
)

func (Sketchfab) About() About {
	return About{
		Name: "sketchfab", Title: "Sketchfab", Types: []Type{Model},
		Licenses: "CC0, CC-BY, CC-BY-SA; NC and ND with -include-nc-nd",
		Terms:    "https://sketchfab.com/terms",
		Key:      &KeySpec{Env: "SKETCHFAB_API_TOKEN", Page: "https://sketchfab.com/settings/password", Adds: "downloads of Sketchfab models; search works without it", SearchFree: true},
	}
}

// sfLicense is a licence as Sketchfab gives it, an object with a label and slug, or as Objaverse copies it, a bare slug.
type sfLicense struct{ Label, Slug string }

func (l *sfLicense) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &l.Slug)
	}
	var o struct {
		Label string `json:"label"`
		Slug  string `json:"slug"`
	}
	err := json.Unmarshal(b, &o)
	l.Label, l.Slug = o.Label, o.Slug
	return err
}

// sfModel is a model in Sketchfab's search and model responses, and an Objaverse annotation, which copies them.
type sfModel struct {
	UID     string    `json:"uid"`
	Name    string    `json:"name"`
	License sfLicense `json:"license"`
	User    struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		ProfileURL  string `json:"profileUrl"`
	} `json:"user"`
	FaceCount      int    `json:"faceCount"`
	ViewerURL      string `json:"viewerUrl"`
	IsDownloadable bool   `json:"isDownloadable"`
	Thumbnails     struct {
		Images []struct {
			URL   string `json:"url"`
			Width int    `json:"width"`
		} `json:"images"`
	} `json:"thumbnails"`
	Tags []struct {
		Name string `json:"name"`
	} `json:"tags"`
}

// sfLicenses maps Sketchfab's licence labels and slugs to SPDX ids; Sketchfab's own store licences become LicenseRef- ids no filter keeps.
var sfLicenses = map[string]string{
	"CC0 Public Domain": CC0, "cc0": CC0,
	"CC Attribution": CCBY, "by": CCBY,
	"CC Attribution-ShareAlike": CCBYSA, "by-sa": CCBYSA,
	"CC Attribution-NoDerivs": CCBYND, "by-nd": CCBYND,
	"CC Attribution-NonCommercial": CCBYNC, "by-nc": CCBYNC,
	"CC Attribution-NonCommercial-ShareAlike": CCBYNCSA, "by-nc-sa": CCBYNCSA,
	"CC Attribution-NonCommercial-NoDerivs": CCBYNCND, "by-nc-nd": CCBYNCND,
}

// spdxSlug is the Sketchfab search slug of a licence family.
func spdxSlug(family string) string {
	if family == "cc0" {
		return "cc0"
	}
	return strings.TrimPrefix(family, "cc-")
}

func (m *sfModel) license() string {
	if id, ok := sfLicenses[m.License.Slug]; ok {
		return id
	}
	if id, ok := sfLicenses[m.License.Label]; ok {
		return id
	}
	label := m.License.Label
	if label == "" {
		label = m.License.Slug
	}
	return "LicenseRef-Sketchfab-" + strings.ReplaceAll(strings.TrimSpace(label), " ", "-")
}

// asset converts m; publisher is the library that serves it.
func (m *sfModel) asset(source, publisher string, rank int) Asset {
	author := m.User.DisplayName
	if author == "" {
		author = m.User.Username
	}
	page := m.ViewerURL
	if page == "" {
		page = "https://sketchfab.com/3d-models/" + m.UID
	}
	thumb, best := "", 0
	for _, im := range m.Thumbnails.Images {
		if im.Width <= 1024 && im.Width > best {
			thumb, best = im.URL, im.Width
		}
	}
	lic := m.license()
	credit := author
	if m.User.ProfileURL != "" {
		credit += " (" + m.User.ProfileURL + ")"
	}
	return Asset{
		Source:      source,
		ID:          m.UID,
		Name:        m.Name,
		Type:        Model,
		License:     lic,
		Author:      author,
		Polycount:   m.FaceCount,
		Thumbnail:   thumb,
		Page:        page,
		Attribution: attribution(m.Name, page, credit, publisher, lic),
		rank:        rank,
	}
}

func (s Sketchfab) Search(ctx context.Context, c *Client, q Query) ([]Asset, error) {
	if q.Type != "" && q.Type != Model {
		return nil, nil
	}
	v := url.Values{}
	v.Set("type", "models")
	v.Set("q", strings.Join(q.Words, " "))
	v.Set("downloadable", "true")
	// The API filters by one licence at a time, so several are filtered here.
	if len(q.Licenses) == 1 {
		v.Set("license", spdxSlug(q.Licenses[0]))
	}
	v.Set("count", strconv.Itoa(sketchfabMaxCount))
	var page struct {
		Results []sfModel `json:"results"`
	}
	if err := c.getJSON(ctx, sketchfabAPI+"/search?"+v.Encode(), nil, true, &page); err != nil {
		return nil, err
	}
	var out []Asset
	for i := range page.Results {
		m := &page.Results[i]
		a := m.asset("sketchfab", "Sketchfab", len(page.Results)-i)
		if m.IsDownloadable && q.Allowed(a.License) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s Sketchfab) Info(ctx context.Context, c *Client, id string) (*Asset, error) {
	var m sfModel
	if err := c.getJSON(ctx, sketchfabAPI+"/models/"+url.PathEscape(id), nil, true, &m); err != nil {
		if IsNotFound(err) {
			return nil, fmt.Errorf("sketchfab has no model %q", id)
		}
		return nil, err
	}
	if !m.IsDownloadable {
		return nil, fmt.Errorf("sketchfab:%s is not downloadable", id)
	}
	a := m.asset("sketchfab", "Sketchfab", 0)
	return &a, nil
}

// tokenAuth sends a Sketchfab API token; Bearer is for OAuth access tokens.
func tokenAuth(key string) *Auth {
	return &Auth{Header: map[string]string{"Authorization": "Token " + key}}
}

func (s Sketchfab) Files(ctx context.Context, c *Client, a *Asset, r Request) ([]Remote, error) {
	key, err := c.key("sketchfab")
	if err != nil {
		return nil, err
	}
	var dl map[string]*struct {
		URL  string `json:"url"`
		Size int64  `json:"size"`
	}
	if err := c.getJSON(ctx, sketchfabAPI+"/models/"+url.PathEscape(a.ID)+"/download", tokenAuth(key), false, &dl); err != nil {
		if se, ok := errors.AsType[*statusError](err); ok && (se.Status == 401 || se.Status == 403) {
			return nil, fmt.Errorf("sketchfab refused the download (HTTP %d): check the key with kiln assets key set sketchfab", se.Status)
		}
		return nil, err
	}
	// The links are signed and expire within minutes; the files themselves need no token.
	if f := dl["glb"]; r.Format == "glb" && f != nil && f.URL != "" {
		return []Remote{{Path: a.ID + ".glb", URL: f.URL, Size: f.Size}}, nil
	}
	if f := dl["gltf"]; f != nil && f.URL != "" {
		return []Remote{{Path: base(f.URL), URL: f.URL, Size: f.Size, Archive: true}}, nil
	}
	return nil, fmt.Errorf("sketchfab:%s offers no glTF download", a.ID)
}

func (Sketchfab) CheckKey(ctx context.Context, c *Client, key string) error {
	var me struct {
		Username string `json:"username"`
	}
	return c.getJSON(ctx, sketchfabAPI+"/me", tokenAuth(key), false, &me)
}
