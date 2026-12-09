package assets

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sort"
	"strings"
)

// PolyHaven is polyhaven.com: CC0 models (glTF), textures and HDRIs, through its keyless public API (https://api.polyhaven.com, terms https://github.com/Poly-Haven/Public-API/blob/master/ToS.md).
type PolyHaven struct{}

const polyHavenAPI = "https://api.polyhaven.com"

func (PolyHaven) About() About {
	return About{Name: "polyhaven", Title: "Poly Haven", Types: []Type{Model, Material, HDRI}, Licenses: "CC0", Terms: "https://github.com/Poly-Haven/Public-API/blob/master/ToS.md"}
}

// phAsset is an entry of /assets and the body of /info/{id}.
type phAsset struct {
	Name          string            `json:"name"`
	Type          int               `json:"type"`
	Tags          []string          `json:"tags"`
	Categories    []string          `json:"categories"`
	Authors       map[string]string `json:"authors"`
	Polycount     int               `json:"polycount"`
	DownloadCount int               `json:"download_count"`
	Thumbnail     string            `json:"thumbnail_url"`
}

// phTypes maps kiln types to the API's type names and numbers.
var phTypes = map[Type]struct {
	name string
	num  int
}{HDRI: {"hdris", 0}, Material: {"textures", 1}, Model: {"models", 2}}

func (p PolyHaven) asset(id string, a *phAsset) Asset {
	t := Model
	for k, v := range phTypes {
		if v.num == a.Type {
			t = k
		}
	}
	authors := slices.Sorted(maps.Keys(a.Authors))
	author := strings.Join(authors, ", ")
	page := "https://polyhaven.com/a/" + id
	return Asset{
		Source:      "polyhaven",
		ID:          id,
		Name:        a.Name,
		Type:        t,
		License:     CC0,
		Author:      author,
		Polycount:   a.Polycount,
		Thumbnail:   pngThumb(a.Thumbnail),
		Page:        page,
		Attribution: attribution(a.Name, page, author, "Poly Haven", CC0),
		rank:        a.DownloadCount,
	}
}

// pngThumb asks Poly Haven's image CDN for PNG instead of WebP, which Go's standard library cannot decode.
func pngThumb(u string) string {
	pu, err := url.Parse(u)
	if err != nil || u == "" {
		return u
	}
	q := pu.Query()
	if q.Get("format") != "" {
		q.Set("format", "png")
		pu.RawQuery = q.Encode()
	}
	return pu.String()
}

func (p PolyHaven) Search(ctx context.Context, c *Client, q Query) ([]Asset, error) {
	types := []Type{Model, Material, HDRI}
	if q.Type != "" {
		types = []Type{q.Type}
	}
	if !q.Allowed(CC0) {
		return nil, nil
	}
	var out []Asset
	for _, t := range types {
		var all map[string]*phAsset
		if err := c.getJSON(ctx, polyHavenAPI+"/assets?type="+phTypes[t].name, nil, true, &all); err != nil {
			return nil, err
		}
		for id, a := range all {
			if matches(q.Words, append(append([]string{id, a.Name}, a.Tags...), a.Categories...)...) {
				as := p.asset(id, a)
				// Words in the name outrank words only in the tags; downloads break ties.
				for _, w := range q.Words {
					if matches([]string{w}, id, a.Name) {
						as.rank += 1 << 40
					}
				}
				out = append(out, as)
			}
		}
	}
	sortAssets(out)
	return out, nil
}

func (p PolyHaven) Info(ctx context.Context, c *Client, id string) (*Asset, error) {
	var a phAsset
	if err := c.getJSON(ctx, polyHavenAPI+"/info/"+url.PathEscape(id), nil, true, &a); err != nil {
		if IsNotFound(err) {
			return nil, fmt.Errorf("polyhaven has no asset %q", id)
		}
		return nil, err
	}
	as := p.asset(id, &a)
	return &as, nil
}

// phFile is a leaf of /files/{id}.
type phFile struct {
	URL     string             `json:"url"`
	Size    int64              `json:"size"`
	MD5     string             `json:"md5"`
	Include map[string]*phFile `json:"include"`
}

// phMaps are the texture maps a Poly Haven material uses, by the key /files lists them under; the ORM map (arm) carries roughness and metalness.
var phMaps = []string{"Diffuse", "nor_gl", "arm", "Rough"}

func (p PolyHaven) Files(ctx context.Context, c *Client, a *Asset, r Request) ([]Remote, error) {
	// Keys such as tonemapped hold a file directly rather than files by resolution, so each key decodes on its own.
	var raw map[string]json.RawMessage
	if err := c.getJSON(ctx, polyHavenAPI+"/files/"+url.PathEscape(a.ID), nil, true, &raw); err != nil {
		return nil, err
	}
	files := map[string]map[string]map[string]*phFile{}
	for _, key := range append([]string{"gltf", "hdri"}, phMaps...) {
		var byRes map[string]map[string]*phFile
		if raw[key] != nil && json.Unmarshal(raw[key], &byRes) == nil {
			files[key] = byRes
		}
	}
	pick := func(key, format string) (*phFile, error) {
		byRes := files[key]
		f := byRes[r.Res][format]
		if f == nil {
			return nil, fmt.Errorf("polyhaven:%s has no %s %s at %s; it has %s", a.ID, key, format, r.Res, strings.Join(slices.Sorted(maps.Keys(byRes)), ", "))
		}
		return f, nil
	}
	switch a.Type {
	case Model:
		f, err := pick("gltf", "gltf")
		if err != nil {
			return nil, err
		}
		out := []Remote{{Path: base(f.URL), URL: f.URL, Size: f.Size, MD5: f.MD5}}
		for _, name := range slices.Sorted(maps.Keys(f.Include)) {
			inc := f.Include[name]
			out = append(out, Remote{Path: name, URL: inc.URL, Size: inc.Size, MD5: inc.MD5})
		}
		return out, nil
	case HDRI:
		f, err := pick("hdri", "hdr")
		if err != nil {
			return nil, err
		}
		return []Remote{{Path: base(f.URL), URL: f.URL, Size: f.Size, MD5: f.MD5}}, nil
	}
	var out []Remote
	for _, key := range phMaps {
		if key == "Rough" && files["arm"] != nil {
			continue
		}
		f, err := pick(key, "jpg")
		if err != nil {
			if key == "arm" || key == "Rough" {
				continue
			}
			return nil, err
		}
		out = append(out, Remote{Path: base(f.URL), URL: f.URL, Size: f.Size, MD5: f.MD5})
	}
	return out, nil
}

// base is the last element of a URL's path.
func base(u string) string {
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	return u[strings.LastIndexByte(u, '/')+1:]
}

// sortAssets orders by rank, best first, then by id.
func sortAssets(as []Asset) {
	sort.SliceStable(as, func(i, j int) bool {
		if as[i].rank != as[j].rank {
			return as[i].rank > as[j].rank
		}
		return as[i].ID < as[j].ID
	})
}
