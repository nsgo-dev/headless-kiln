package assets

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// NASA is NASA 3D Resources (https://github.com/nasa/NASA-3D-Resources): public-domain models of spacecraft, instruments and terrain, and 3D-printable STL files. Search reads the repository's file tree once a day through GitHub's API; files come from raw.githubusercontent.com.
type NASA struct{}

const (
	nasaRepo = "https://api.github.com/repos/nasa/NASA-3D-Resources/git/trees/master?recursive=1"
	nasaRaw  = "https://raw.githubusercontent.com/nasa/NASA-3D-Resources/master/"
	nasaPage = "https://github.com/nasa/NASA-3D-Resources/tree/master/"
	// nasaUsage is NASA's media usage guidelines, which restrict its insignia and logos though the models are public domain.
	nasaUsage = "https://www.nasa.gov/nasa-brand-center/images-and-media/"
)

func (NASA) About() About {
	return About{Name: "nasa", Title: "NASA 3D Resources", Types: []Type{Model}, Licenses: "public domain (NASA insignia restricted)", Terms: nasaUsage}
}

// nasaDirs are the top-level folders holding models, and the id prefix of each.
var nasaDirs = []struct{ dir, prefix string }{{"3D Models/", ""}, {"3D Printing/", "print-"}}

// nasaEntry is one model folder.
type nasaEntry struct {
	id, name, dir, thumb string
	files                []Remote
}

// slug turns a folder name into an id of letters, digits and dashes.
func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// tree lists the model folders.
func (NASA) tree(ctx context.Context, c *Client) ([]*nasaEntry, error) {
	var t struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			Size int64  `json:"size"`
		} `json:"tree"`
	}
	if err := c.getJSON(ctx, nasaRepo, nil, true, &t); err != nil {
		return nil, err
	}
	byDir := map[string]*nasaEntry{}
	var out []*nasaEntry
	for _, e := range t.Tree {
		if e.Type != "blob" {
			continue
		}
		for _, d := range nasaDirs {
			rest, ok := strings.CutPrefix(e.Path, d.dir)
			folder, file, nested := strings.Cut(rest, "/")
			if !ok || !nested {
				continue
			}
			key := d.dir + folder
			en := byDir[key]
			if en == nil {
				en = &nasaEntry{id: d.prefix + slug(folder), name: folder, dir: key}
				byDir[key] = en
				out = append(out, en)
			}
			raw := nasaRaw + escapePath(e.Path)
			if ext := strings.ToLower(path.Ext(file)); (ext == ".png" || ext == ".jpg") && en.thumb == "" {
				en.thumb = raw
			}
			en.files = append(en.files, Remote{Path: file, URL: raw, Size: e.Size})
		}
	}
	return out, nil
}

// escapePath escapes each element of a slash-separated path for a URL.
func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func (NASA) asset(e *nasaEntry, rank int) Asset {
	page := nasaPage + escapePath(e.dir)
	return Asset{
		Source: "nasa", ID: e.id, Name: e.name, Type: Model, License: PublicDomain, Author: "NASA",
		Thumbnail: e.thumb, Page: page,
		Attribution: attribution(e.name, page, "NASA", "", PublicDomain) + "; NASA insignia and logos are restricted (" + nasaUsage + ")",
		rank:        rank,
	}
}

func (s NASA) Search(ctx context.Context, c *Client, q Query) ([]Asset, error) {
	if q.Type != "" && q.Type != Model || !q.Allowed(PublicDomain) {
		return nil, nil
	}
	entries, err := s.tree(ctx, c)
	if err != nil {
		return nil, err
	}
	var out []Asset
	for _, e := range entries {
		if matches(q.Words, e.name, e.id) {
			out = append(out, s.asset(e, 0))
		}
	}
	return out, nil
}

func (s NASA) find(ctx context.Context, c *Client, id string) (*nasaEntry, error) {
	entries, err := s.tree(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if strings.EqualFold(e.id, id) {
			return e, nil
		}
	}
	return nil, fmt.Errorf("nasa has no model %q", id)
}

func (s NASA) Info(ctx context.Context, c *Client, id string) (*Asset, error) {
	e, err := s.find(ctx, c, id)
	if err != nil {
		return nil, err
	}
	a := s.asset(e, 0)
	return &a, nil
}

func (s NASA) Files(ctx context.Context, c *Client, a *Asset, r Request) ([]Remote, error) {
	e, err := s.find(ctx, c, a.ID)
	if err != nil {
		return nil, err
	}
	return e.files, nil
}
