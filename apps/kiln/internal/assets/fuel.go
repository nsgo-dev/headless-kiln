package assets

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Fuel is Gazebo Fuel (https://app.gazebosim.org), Open Robotics' model library, holding Google Scanned Objects' CC-BY 4.0 household scans and many robot and world models, through its keyless REST API (spec https://fuel.gazebosim.org/1.0/swagger.json). A model downloads as a zip of an SDF package whose meshes are OBJ or COLLADA; kiln uses the OBJ ones.
type Fuel struct{}

const fuelAPI = "https://fuel.gazebosim.org/1.0"

func (Fuel) About() About {
	return About{Name: "fuel", Title: "Gazebo Fuel", Types: []Type{Model}, Licenses: "per model: CC0, CC-BY, CC-BY-SA; NC and ND with -include-nc-nd", Terms: fuelAPI + "/swagger.json"}
}

type fuelModel struct {
	Name        string `json:"name"`
	Owner       string `json:"owner"`
	Description string `json:"description"`
	Downloads   int    `json:"downloads"`
	Filesize    int64  `json:"filesize"`
	LicenseName string `json:"license_name"`
	LicenseURL  string `json:"license_url"`
	Thumbnail   string `json:"thumbnail_url"`
}

func (m *fuelModel) asset(rank int) Asset {
	lic := licenseFromURL(m.LicenseURL)
	if lic == "" {
		lic = "LicenseRef-Fuel-" + strings.ReplaceAll(m.LicenseName, " ", "-")
	}
	page := "https://app.gazebosim.org/" + url.PathEscape(m.Owner) + "/fuel/models/" + url.PathEscape(m.Name)
	thumb := ""
	if m.Thumbnail != "" {
		thumb = fuelAPI + m.Thumbnail
	}
	name := m.Description
	if name == "" {
		name = m.Name
	}
	return Asset{
		Source: "fuel", ID: m.Owner + "/" + m.Name, Name: name, Type: Model, License: lic, Author: m.Owner,
		Thumbnail: thumb, Page: page,
		Attribution: attribution(name, page, m.Owner, "Gazebo Fuel", lic),
		rank:        rank,
	}
}

func (s Fuel) Search(ctx context.Context, c *Client, q Query) ([]Asset, error) {
	if q.Type != "" && q.Type != Model {
		return nil, nil
	}
	v := url.Values{}
	v.Set("q", strings.Join(q.Words, " "))
	v.Set("per_page", strconv.Itoa(min(max(q.Limit*2, 10), 100)))
	var list []fuelModel
	if err := c.getJSON(ctx, fuelAPI+"/models?"+v.Encode(), nil, true, &list); err != nil {
		return nil, err
	}
	var out []Asset
	for i := range list {
		a := list[i].asset(list[i].Downloads)
		if q.Allowed(a.License) {
			out = append(out, a)
		}
	}
	sortAssets(out)
	return out, nil
}

// split parses owner/name.
func (Fuel) split(id string) (owner, name string, err error) {
	owner, name, ok := strings.Cut(id, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", "", fmt.Errorf("fuel ids are <owner>/<model>, such as GoogleResearch/Cole_Hardware_Mug_Classic_Blue, got %q", id)
	}
	return owner, name, nil
}

func (s Fuel) Info(ctx context.Context, c *Client, id string) (*Asset, error) {
	owner, name, err := s.split(id)
	if err != nil {
		return nil, err
	}
	var m fuelModel
	if err := c.getJSON(ctx, fuelAPI+"/"+url.PathEscape(owner)+"/models/"+url.PathEscape(name), nil, true, &m); err != nil {
		if IsNotFound(err) {
			return nil, fmt.Errorf("fuel has no model %q", id)
		}
		return nil, err
	}
	a := m.asset(0)
	return &a, nil
}

func (s Fuel) Files(ctx context.Context, c *Client, a *Asset, r Request) ([]Remote, error) {
	owner, name, err := s.split(a.ID)
	if err != nil {
		return nil, err
	}
	u := fuelAPI + "/" + url.PathEscape(owner) + "/models/" + url.PathEscape(name) + "/tip/" + url.PathEscape(name) + ".zip"
	// The listed filesize is not promised to be the zip's, so the size cap alone bounds it.
	return []Remote{{URL: u, Archive: true}}, nil
}

// Prepare copies the textures a Fuel mesh's MTL names, which Gazebo looks up in the package's materials/textures folder, next to the mesh, where OBJ loaders look for them.
func (Fuel) Prepare(dir string, files []string) ([]string, error) {
	have := map[string]bool{}
	for _, f := range files {
		have[f] = true
	}
	var added []string
	for _, f := range files {
		if !strings.EqualFold(path.Ext(f), ".mtl") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil {
			return nil, err
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 || !strings.HasPrefix(fields[0], "map_") {
				continue
			}
			name := fields[len(fields)-1]
			want := path.Join(path.Dir(f), name)
			from := path.Join("materials/textures", path.Base(name))
			if have[want] || !have[from] {
				continue
			}
			if _, err := SafePath(want); err != nil {
				continue
			}
			if err := copyFile(filepath.Join(dir, filepath.FromSlash(from)), filepath.Join(dir, filepath.FromSlash(want))); err != nil {
				return nil, err
			}
			have[want] = true
			added = append(added, want)
		}
	}
	return added, nil
}
