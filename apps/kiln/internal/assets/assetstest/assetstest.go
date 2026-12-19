// Package assetstest serves recorded asset library responses from an httptest server, so tests of kiln assets run offline.
package assetstest

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
)

// Bases maps each source's real base URL to the path the server serves it under.
var Bases = map[string]string{
	"https://api.polyhaven.com":               "/polyhaven",
	"https://ambientcg.com/api/v3/assets":     "/ambientcg",
	"https://api.sketchfab.com/v3":            "/sketchfab",
	"https://api.poly.pizza/v1.1":             "/polypizza",
	"https://api.si.edu/openaccess/api/v1.0":  "/smithsonian",
	"https://api.github.com/repos/nasa/":      "/nasa/",
	"https://raw.githubusercontent.com/nasa/": "/nasaraw/",
	"https://huggingface.co/api/datasets/":    "/hfapi/",
	"https://huggingface.co/datasets/":        "/hf/",
	"https://fuel.gazebosim.org/1.0":          "/fuel",
}

// Recorded maps request paths, or path?query, to the recorded fixtures in internal/assets/testdata that every server starts with.
var Recorded = map[string]string{
	"/polyhaven/assets?type=models":                               "polyhaven_models.json",
	"/polyhaven/assets?type=textures":                             "polyhaven_textures.json",
	"/polyhaven/assets?type=hdris":                                "polyhaven_hdris.json",
	"/polyhaven/info/ArmChair_01":                                 "polyhaven_info_ArmChair_01.json",
	"/polyhaven/info/rock_wall_08":                                "polyhaven_info_rock_wall_08.json",
	"/polyhaven/info/abandoned_bakery":                            "polyhaven_info_abandoned_bakery.json",
	"/polyhaven/files/ArmChair_01":                                "polyhaven_files_ArmChair_01.json",
	"/polyhaven/files/rock_wall_08":                               "polyhaven_files_rock_wall_08.json",
	"/polyhaven/files/abandoned_bakery":                           "polyhaven_files_abandoned_bakery.json",
	"/ambientcg":                                                  "ambientcg_search_wood.json",
	"/sketchfab/search":                                           "sketchfab_search_chair.json",
	"/sketchfab/models/9c7f1f712edc4b3196e8dcca39a9a537":          "sketchfab_model.json",
	"/polypizza/search/dog":                                       "polypizza_search_dog.json",
	"/polypizza/model/52s3JpUSjmX":                                "polypizza_model.json",
	"/smithsonian/search":                                         "smithsonian_search_skull.json",
	"/smithsonian/content/ld1-1643414915206-1643414943973-1":      "smithsonian_content.json",
	"/nasa/NASA-3D-Resources/git/trees/master":                    "nasa_tree.json",
	"/hfapi/allenai/objaverse/tree/main/metadata":                 "objaverse_tree.json",
	"/hf/allenai/objaverse/resolve/main/metadata/000-000.json.gz": "objaverse_000-000.json.gz",
	"/hf/allenai/objaverse/resolve/main/metadata/000-001.json.gz": "objaverse_000-001.json.gz",
	"/fuel/models":                                                "fuel_search_mug.json",
	"/fuel/GoogleResearch/models/Cole_Hardware_Mug_Classic_Blue":  "fuel_model.json",
}

// Request is what the server saw of one request.
type Request struct {
	Path   string
	Query  url.Values
	Header http.Header
}

// Server serves fixture files at routes, raw bodies at paths, and scripted failures.
type Server struct {
	*httptest.Server
	t   *testing.T
	dir string

	mu sync.Mutex
	// Routes maps a request path, or path?query, to a fixture file in dir whose {{base}} becomes the server URL.
	Routes map[string]string
	// Bodies maps a path to the bytes it serves; JSON fixtures naming its URL get its real size and MD5.
	Bodies map[string][]byte
	// Fail maps a path to statuses to answer before serving it.
	Fail map[string][]int
	// Requests are the requests served, in order.
	Requests []Request
}

// New starts a server reading fixtures from dir, serving the Recorded routes.
func New(t *testing.T, dir string) *Server {
	s := &Server{t: t, dir: dir, Routes: map[string]string{}, Bodies: map[string][]byte{}, Fail: map[string][]int{}}
	for k, v := range Recorded {
		s.Routes[k] = v
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Client returns a client pointed at the server, caching under cacheDir ("" for none), with keys from keys.
func (s *Server) Client(cacheDir string, keys map[string]string) *assets.Client {
	base := map[string]string{}
	for from, to := range Bases {
		base[from] = s.URL + to
	}
	return &assets.Client{
		HTTP:      s.Server.Client(),
		CacheDir:  cacheDir,
		SearchTTL: time.Hour,
		Backoff:   time.Millisecond,
		Base:      base,
		Key:       func(source string) string { return keys[source] },
	}
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.Requests = append(s.Requests, Request{Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone()})
	if f := s.Fail[r.URL.Path]; len(f) > 0 {
		s.Fail[r.URL.Path] = f[1:]
		s.mu.Unlock()
		w.Header().Set("Retry-After", "0")
		http.Error(w, "scripted failure", f[0])
		return
	}
	body, isBody := s.Bodies[r.URL.Path]
	name, ok := s.Routes[r.URL.Path+"?"+r.URL.RawQuery]
	if !ok {
		name, ok = s.Routes[r.URL.Path]
	}
	s.mu.Unlock()
	switch {
	case isBody:
		_, _ = w.Write(body)
	case ok:
		data, err := os.ReadFile(filepath.Join(s.dir, name))
		if err != nil {
			s.t.Errorf("fixture %s: %v", name, err)
			http.Error(w, err.Error(), 500)
			return
		}
		if strings.HasSuffix(name, ".json") {
			data = s.rewrite(data)
		}
		_, _ = w.Write(data)
	default:
		http.NotFound(w, r)
	}
}

// rewrite replaces {{base}} and gives every object whose url the server serves a body the size and MD5 of that body.
func (s *Server) rewrite(data []byte) []byte {
	data = []byte(strings.ReplaceAll(string(data), "{{base}}", s.URL))
	var v any
	if json.Unmarshal(data, &v) != nil {
		return data
	}
	var walk func(any)
	walk = func(x any) {
		switch o := x.(type) {
		case map[string]any:
			if u, ok := o["url"].(string); ok {
				if pu, err := url.Parse(u); err == nil {
					s.mu.Lock()
					b, has := s.Bodies[pu.Path]
					s.mu.Unlock()
					if has {
						if _, ok := o["size"]; ok {
							o["size"] = len(b)
						}
						if _, ok := o["md5"]; ok {
							h := md5.Sum(b)
							o["md5"] = hex.EncodeToString(h[:])
						}
					}
				}
			}
			for _, c := range o {
				walk(c)
			}
		case []any:
			for _, c := range o {
				walk(c)
			}
		}
	}
	walk(v)
	out, err := json.Marshal(v)
	if err != nil {
		return data
	}
	return out
}

// Seen returns the requests whose path starts with prefix.
func (s *Server) Seen(prefix string) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Request
	for _, r := range s.Requests {
		if strings.HasPrefix(r.Path, prefix) {
			out = append(out, r)
		}
	}
	return out
}
