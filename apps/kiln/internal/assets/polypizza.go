package assets

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// PolyPizza is poly.pizza: CC0 and CC-BY low-poly models as .glb, through its API v1.1 (https://poly.pizza/docs/api/v1.1, spec https://poly.pizza/apispec/v1.1.yaml). Every request, including file downloads from static.poly.pizza, carries the key in an x-auth-token header.
type PolyPizza struct{}

const polyPizzaAPI = "https://api.poly.pizza/v1.1"

func (PolyPizza) About() About {
	return About{
		Name: "polypizza", Title: "Poly Pizza", Types: []Type{Model},
		Licenses: "CC0, CC-BY",
		Terms:    "https://poly.pizza/docs/tos",
		Key:      &KeySpec{Env: "POLYPIZZA_API_KEY", Page: "https://poly.pizza/settings/api", Adds: "CC0 and CC-BY low-poly models, Quaternius's among them"},
	}
}

type ppModel struct {
	ID          string   `json:"ID"`
	Title       string   `json:"Title"`
	Attribution string   `json:"Attribution"`
	Thumbnail   string   `json:"Thumbnail"`
	Download    string   `json:"Download"`
	TriCount    int      `json:"Tri Count"`
	Licence     string   `json:"Licence"`
	Tags        []string `json:"Tags"`
	Creator     struct {
		Username string `json:"Username"`
	} `json:"Creator"`
}

var ppLicence = regexp.MustCompile(`^(CC0|CC-BY(?:-SA|-NC|-ND|-NC-SA|-NC-ND)?) (\d\.\d)$`)

// license maps "CC0 1.0" and "CC-BY 3.0" to SPDX ids.
func (m *ppModel) license() string {
	if g := ppLicence.FindStringSubmatch(strings.TrimSpace(m.Licence)); g != nil {
		return g[1] + "-" + g[2]
	}
	return "LicenseRef-PolyPizza-" + strings.ReplaceAll(m.Licence, " ", "-")
}

func ppAuth(key string) *Auth { return &Auth{Header: map[string]string{"x-auth-token": key}} }

func (m *ppModel) asset(key string, rank int) Asset {
	page := "https://poly.pizza/m/" + m.ID
	lic := m.license()
	credit := m.Attribution
	if credit == "" {
		credit = attribution(m.Title, page, m.Creator.Username, "Poly Pizza", lic)
	}
	return Asset{
		Source: "polypizza", ID: m.ID, Name: m.Title, Type: Model, License: lic,
		Author: m.Creator.Username, Polycount: m.TriCount, Thumbnail: m.Thumbnail, Page: page,
		Attribution: credit, rank: rank, extra: m.Download, thumbAuth: ppAuth(key),
	}
}

func (s PolyPizza) Search(ctx context.Context, c *Client, q Query) ([]Asset, error) {
	if q.Type != "" && q.Type != Model {
		return nil, nil
	}
	key, err := c.key("polypizza")
	if err != nil {
		return nil, err
	}
	u := polyPizzaAPI + "/search/" + url.PathEscape(strings.Join(q.Words, " ")) + "?Limit=32"
	if len(q.Licenses) == 1 && q.Licenses[0] == "cc0" {
		u += "&License=1"
	}
	var page struct {
		Results []ppModel `json:"results"`
	}
	if err := c.getJSON(ctx, u, ppAuth(key), true, &page); err != nil {
		return nil, err
	}
	var out []Asset
	for i := range page.Results {
		a := page.Results[i].asset(key, len(page.Results)-i)
		if q.Allowed(a.License) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s PolyPizza) Info(ctx context.Context, c *Client, id string) (*Asset, error) {
	key, err := c.key("polypizza")
	if err != nil {
		return nil, err
	}
	var m ppModel
	if err := c.getJSON(ctx, polyPizzaAPI+"/model/"+url.PathEscape(id), ppAuth(key), true, &m); err != nil {
		if IsNotFound(err) {
			return nil, fmt.Errorf("polypizza has no model %q", id)
		}
		return nil, err
	}
	a := m.asset(key, 0)
	return &a, nil
}

func (s PolyPizza) Files(ctx context.Context, c *Client, a *Asset, r Request) ([]Remote, error) {
	key, err := c.key("polypizza")
	if err != nil {
		return nil, err
	}
	if a.extra == "" {
		return nil, fmt.Errorf("polypizza:%s has no download", a.ID)
	}
	return []Remote{{Path: a.ID + ".glb", URL: a.extra, Auth: ppAuth(key)}}, nil
}

func (PolyPizza) CheckKey(ctx context.Context, c *Client, key string) error {
	var page struct {
		Total int `json:"total"`
	}
	return c.getJSON(ctx, polyPizzaAPI+"/search/cube?Limit=1", ppAuth(key), false, &page)
}
