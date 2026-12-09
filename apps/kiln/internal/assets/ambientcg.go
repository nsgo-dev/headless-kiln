package assets

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// AmbientCG is ambientcg.com: CC0 PBR materials, HDRIs and photogrammetry models, through its keyless API v3 (https://docs.ambientcg.com/api/v3/assets/, licence https://docs.ambientcg.com/license/).
type AmbientCG struct{}

const ambientCGAPI = "https://ambientcg.com/api/v3/assets"

func (AmbientCG) About() About {
	return About{Name: "ambientcg", Title: "ambientCG", Types: []Type{Material, HDRI, Model}, Licenses: "CC0", Terms: "https://docs.ambientcg.com/license/"}
}

type acgAsset struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	URL        string            `json:"url"`
	Type       string            `json:"type"`
	Tags       []string          `json:"tags"`
	Thumbnails map[string]string `json:"thumbnails"`
	Downloads  []struct {
		Attributes string `json:"attributes"`
		Extension  string `json:"extension"`
		URL        string `json:"url"`
		Size       int64  `json:"size"`
	} `json:"downloads"`
}

type acgPage struct {
	Assets []acgAsset `json:"assets"`
}

// acgTypes maps kiln types to the API's.
var acgTypes = map[Type]string{Model: "3d-model", Material: "material", HDRI: "hdri"}

const acgInclude = "title,url,type,tags,thumbnails,downloads"

func (s AmbientCG) asset(a *acgAsset, rank int) Asset {
	t := Material
	for k, v := range acgTypes {
		if v == a.Type {
			t = k
		}
	}
	page := a.URL
	if page == "" {
		page = "https://ambientcg.com/a/" + a.ID
	}
	thumb := a.Thumbnails["512-PNG"]
	if thumb == "" {
		thumb = a.Thumbnails["256-PNG"]
	}
	return Asset{
		Source:      "ambientcg",
		ID:          a.ID,
		Name:        a.Title,
		Type:        t,
		License:     CC0,
		Author:      "ambientCG",
		Thumbnail:   thumb,
		Page:        page,
		Attribution: attribution(a.Title, page, "ambientCG", "", CC0),
		rank:        rank,
	}
}

func (s AmbientCG) Search(ctx context.Context, c *Client, q Query) ([]Asset, error) {
	if !q.Allowed(CC0) {
		return nil, nil
	}
	v := url.Values{}
	v.Set("q", strings.Join(q.Words, " "))
	if q.Type != "" {
		v.Set("type", acgTypes[q.Type])
	} else {
		v.Set("type", "material,hdri,3d-model")
	}
	v.Set("limit", strconv.Itoa(min(max(q.Limit, 1), 100)))
	v.Set("include", acgInclude)
	var page acgPage
	if err := c.getJSON(ctx, ambientCGAPI+"?"+v.Encode(), nil, true, &page); err != nil {
		return nil, err
	}
	var out []Asset
	for i := range page.Assets {
		out = append(out, s.asset(&page.Assets[i], len(page.Assets)-i))
	}
	return out, nil
}

// find returns the raw entry for id.
func (s AmbientCG) find(ctx context.Context, c *Client, id string) (*acgAsset, error) {
	var page acgPage
	if err := c.getJSON(ctx, ambientCGAPI+"?id="+url.QueryEscape(id)+"&include="+acgInclude, nil, true, &page); err != nil {
		return nil, err
	}
	for i := range page.Assets {
		if strings.EqualFold(page.Assets[i].ID, id) {
			return &page.Assets[i], nil
		}
	}
	return nil, fmt.Errorf("ambientcg has no asset %q", id)
}

func (s AmbientCG) Info(ctx context.Context, c *Client, id string) (*Asset, error) {
	a, err := s.find(ctx, c, id)
	if err != nil {
		return nil, err
	}
	as := s.asset(a, 0)
	return &as, nil
}

// Files picks the zip of the requested resolution: JPG maps for materials and models (preferring standard quality for models), and the EXR panorama for HDRIs.
func (s AmbientCG) Files(ctx context.Context, c *Client, as *Asset, r Request) ([]Remote, error) {
	a, err := s.find(ctx, c, as.ID)
	if err != nil {
		return nil, err
	}
	res := strings.ToUpper(r.Res)
	var want []string
	switch as.Type {
	case HDRI:
		want = []string{res}
	case Model:
		want = []string{"SQ-" + res + "-JPG", "LQ-" + res + "-JPG", "HQ-" + res + "-JPG"}
	default:
		want = []string{res + "-JPG"}
	}
	var have []string
	for _, w := range want {
		for _, d := range a.Downloads {
			if strings.EqualFold(d.Attributes, w) && d.Extension == "zip" {
				return []Remote{{Path: base(d.URL), URL: d.URL, Size: d.Size, Archive: true}}, nil
			}
		}
	}
	for _, d := range a.Downloads {
		have = append(have, d.Attributes)
	}
	return nil, fmt.Errorf("ambientcg:%s has no %s download; it has %s", as.ID, want[0], strings.Join(have, ", "))
}
