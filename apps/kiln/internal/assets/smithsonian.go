package assets

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Smithsonian is Smithsonian Open Access (https://www.si.edu/openaccess): CC0 3D scans of collection objects, through the Open Access API (https://edan.si.edu/openaccess/apidocs/) at api.si.edu, keyed by an api.data.gov key.
type Smithsonian struct{}

const smithsonianAPI = "https://api.si.edu/openaccess/api/v1.0"

func (Smithsonian) About() About {
	return About{
		Name: "smithsonian", Title: "Smithsonian Open Access", Types: []Type{Model},
		Licenses: "CC0",
		Terms:    "https://www.si.edu/termsofuse",
		Key:      &KeySpec{Env: "DATA_GOV_API_KEY", Page: "https://api.data.gov/signup/", Adds: "CC0 3D scans from the Smithsonian's collections"},
	}
}

// siRecord is a search row and the response of /content/{id}.
type siRecord struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content struct {
		DescriptiveNonRepeating struct {
			RecordLink  string `json:"record_link"`
			DataSource  string `json:"data_source"`
			OnlineMedia struct {
				Media []struct {
					Type      string `json:"type"`
					Thumbnail string `json:"thumbnail"`
					Usage     struct {
						Access string `json:"access"`
					} `json:"usage"`
					Resources []struct {
						URL        string `json:"url"`
						Filename   string `json:"filename"`
						Category   string `json:"category"`
						Attributes []struct {
							FileType  string `json:"FILE_TYPE"`
							ModelType string `json:"MODEL_FILE_TYPE"`
							Draco     bool   `json:"DRACO_COMPRESSED"`
						} `json:"attributes"`
					} `json:"resources"`
				} `json:"media"`
			} `json:"online_media"`
		} `json:"descriptiveNonRepeating"`
	} `json:"content"`
}

// model returns the record's CC0 3D package as a download: an uncompressed .glb by preference (kiln cannot decode Draco), else a glTF or OBJ zip, and its preview image.
func (r *siRecord) model() (dl Remote, thumb string, ok bool) {
	rank := func(fileType, model string, draco bool) int {
		switch {
		case draco:
			return 0
		case fileType == "glb":
			return 3
		case model == "gltf":
			return 2
		case model == "obj":
			return 1
		}
		return 0
	}
	best := 0
	for _, m := range r.Content.DescriptiveNonRepeating.OnlineMedia.Media {
		if m.Type != "3d_voyager" || m.Usage.Access != "CC0" {
			continue
		}
		for _, res := range m.Resources {
			for _, at := range res.Attributes {
				// Full-resolution scans run to gigabytes; take the web-ready meshes.
				if n := rank(at.FileType, at.ModelType, at.Draco); n > best && res.Category != "Full resolution" {
					best, thumb = n, m.Thumbnail
					dl = Remote{Path: res.Filename, URL: res.URL, Archive: at.FileType == "zip"}
				}
			}
		}
	}
	return dl, thumb, best > 0
}

func (r *siRecord) asset(rank int) (Asset, bool) {
	dl, thumb, ok := r.model()
	if !ok {
		return Asset{}, false
	}
	d := r.Content.DescriptiveNonRepeating
	page := d.RecordLink
	if page == "" {
		page = smithsonianAPI + "/content/" + url.PathEscape(r.ID)
	}
	return Asset{
		Source: "smithsonian", ID: r.ID, Name: r.Title, Type: Model, License: CC0,
		Author: d.DataSource, Thumbnail: thumb, Page: page,
		Attribution: attribution(r.Title, page, d.DataSource, "Smithsonian Institution", CC0),
		rank:        rank, extra: dl.URL + "\n" + dl.Path + "\n" + strconv.FormatBool(dl.Archive),
	}, true
}

func siAuth(key string) *Auth { return &Auth{Query: map[string]string{"api_key": key}} }

func (s Smithsonian) Search(ctx context.Context, c *Client, q Query) ([]Asset, error) {
	if q.Type != "" && q.Type != Model || !q.Allowed(CC0) {
		return nil, nil
	}
	key, err := c.key("smithsonian")
	if err != nil {
		return nil, err
	}
	v := url.Values{}
	v.Set("q", strings.Join(q.Words, " ")+` AND online_media_type:"3D Models"`)
	v.Set("rows", strconv.Itoa(min(max(q.Limit*2, 10), 100)))
	var resp struct {
		Response struct {
			Rows []siRecord `json:"rows"`
		} `json:"response"`
	}
	if err := c.getJSON(ctx, smithsonianAPI+"/search?"+v.Encode(), siAuth(key), true, &resp); err != nil {
		return nil, err
	}
	var out []Asset
	for i := range resp.Response.Rows {
		if a, ok := resp.Response.Rows[i].asset(len(resp.Response.Rows) - i); ok {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s Smithsonian) Info(ctx context.Context, c *Client, id string) (*Asset, error) {
	key, err := c.key("smithsonian")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Response siRecord `json:"response"`
	}
	if err := c.getJSON(ctx, smithsonianAPI+"/content/"+url.PathEscape(id), siAuth(key), true, &resp); err != nil {
		if IsNotFound(err) {
			return nil, fmt.Errorf("smithsonian has no record %q", id)
		}
		return nil, err
	}
	a, ok := resp.Response.asset(0)
	if !ok {
		return nil, fmt.Errorf("smithsonian:%s has no CC0 3D model", id)
	}
	return &a, nil
}

func (s Smithsonian) Files(ctx context.Context, c *Client, a *Asset, r Request) ([]Remote, error) {
	parts := strings.SplitN(a.extra, "\n", 3)
	if len(parts) != 3 || parts[0] == "" {
		return nil, fmt.Errorf("smithsonian:%s has no download", a.ID)
	}
	return []Remote{{URL: parts[0], Path: parts[1], Archive: parts[2] == "true"}}, nil
}

func (Smithsonian) CheckKey(ctx context.Context, c *Client, key string) error {
	var resp struct {
		Status int `json:"status"`
	}
	return c.getJSON(ctx, smithsonianAPI+"/terms/online_media_type", siAuth(key), false, &resp)
}
