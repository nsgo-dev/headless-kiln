package assets_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
)

// TestLive searches every library and downloads one small asset from each that needs no key, against the real services. It runs only with KILN_LIVE_ASSETS=1, and skips a keyed library whose key is not in the environment, naming where to get one.
func TestLive(t *testing.T) {
	if os.Getenv("KILN_LIVE_ASSETS") != "1" {
		t.Skip("set KILN_LIVE_ASSETS=1 to test against the real asset libraries")
	}
	cases := map[string]struct{ words, get string }{
		"polyhaven":   {"rock wall", "polyhaven:rock_wall_08"},
		"ambientcg":   {"wood floor", "ambientcg:Wood099"},
		"sketchfab":   {"chair", ""},
		"polypizza":   {"dog", ""},
		"smithsonian": {"skull", ""},
		"nasa":        {"dish", "nasa:70-meter-Dish"},
		"objaverse":   {"chair", ""},
		"fuel":        {"mug", "fuel:GoogleResearch/Cole_Hardware_Mug_Classic_Blue"},
	}
	c := assets.NewClient()
	c.CacheDir = t.TempDir()
	c.Key = func(source string) string {
		if ks := assets.Lookup(source).About().Key; ks != nil {
			return os.Getenv(ks.Env)
		}
		return ""
	}
	for _, src := range assets.Sources() {
		name := assets.Name(src)
		t.Run(name, func(t *testing.T) {
			tc := cases[name]
			if ks := src.About().Key; ks != nil && os.Getenv(ks.Env) == "" {
				if !ks.SearchFree {
					t.Skipf("set %s to test %s; get a key at %s", ks.Env, name, ks.Page)
				}
				t.Logf("%s is not set: searching only; get a key at %s", ks.Env, ks.Page)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			found, err := assets.Search(ctx, c, []assets.Source{src}, assets.Query{Words: strings.Fields(tc.words), Limit: 3})
			if err != nil {
				t.Fatal(err)
			}
			if len(found.Assets) == 0 {
				t.Fatalf("no results for %q (warnings %v)", tc.words, found.Warnings)
			}
			for _, a := range found.Assets {
				t.Logf("%s  %s  %s  %s  %q", a.Ref(), a.Type, a.License, a.Author, a.Name)
			}
			if tc.get == "" {
				return
			}
			_, id, err := assets.ParseRef(tc.get)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), assets.DirName(name, id))
			st, err := assets.Stage(ctx, c, src, id, dir, assets.Request{Res: "1k", Format: "glb"}, false, 64<<20)
			if err != nil {
				t.Fatal(err)
			}
			sc, err := st.Commit(dir, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if bad, err := sc.Verify(dir); err != nil || len(bad) != 0 {
				t.Fatalf("verify: %v %v", bad, err)
			}
			t.Logf("got %s: %d files, licence %s, model %q, material %q", tc.get, len(sc.Files), sc.License, sc.Model, sc.Material)
		})
	}
}
