package assets_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets/assetstest"
)

func server(t *testing.T) *assetstest.Server { return assetstest.New(t, "testdata") }

var keys = map[string]string{"polypizza": "pp-secret-key-0001", "smithsonian": "si-secret-key-0002", "sketchfab": "sf-secret-key-0003"}

func search(t *testing.T, s *assetstest.Server, src string, q assets.Query) *assets.Found {
	t.Helper()
	if q.Limit == 0 {
		q.Limit = 10
	}
	found, err := assets.Search(context.Background(), s.Client(t.TempDir(), keys), []assets.Source{assets.Lookup(src)}, q)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return found
}

func refs(as []assets.Asset) []string {
	var out []string
	for _, a := range as {
		out = append(out, a.Ref()+" "+a.License)
	}
	return out
}

func TestSearchParsesEverySource(t *testing.T) {
	s := server(t)
	cases := []struct {
		src   string
		q     assets.Query
		want  []string
		check func(t *testing.T, a assets.Asset)
	}{
		{"polyhaven", assets.Query{Words: []string{"chair"}, Type: assets.Model}, []string{"polyhaven:ArmChair_01 CC0-1.0", "polyhaven:Rockingchair_01 CC0-1.0"}, func(t *testing.T, a assets.Asset) {
			if a.Author != "Kirill Sannikov" || a.Polycount != 5626 || !strings.Contains(a.Thumbnail, "format=png") || a.Page != "https://polyhaven.com/a/ArmChair_01" {
				t.Errorf("asset %+v", a)
			}
		}},
		{"ambientcg", assets.Query{Words: []string{"wood"}}, []string{"ambientcg:Wood099 CC0-1.0", "ambientcg:Wood098 CC0-1.0"}, func(t *testing.T, a assets.Asset) {
			if a.Type != assets.Material || !strings.HasSuffix(a.Thumbnail, "512-PNG/Wood099.png") {
				t.Errorf("asset %+v", a)
			}
		}},
		{"sketchfab", assets.Query{Words: []string{"chair"}}, []string{"sketchfab:9c7f1f712edc4b3196e8dcca39a9a537 CC0-1.0", "sketchfab:40688b848b6044f6af306ecdf2b8b105 CC0-1.0", "sketchfab:c741dcd8720f4a629de8681bdcd4529b CC-BY-4.0"}, func(t *testing.T, a assets.Asset) {
			if a.Author != "The Smithsonian Institution" || a.Polycount == 0 || !strings.Contains(a.Attribution, "https://sketchfab.com/Smithsonian") {
				t.Errorf("asset %+v", a)
			}
		}},
		{"polypizza", assets.Query{Words: []string{"dog"}}, []string{"polypizza:y4wdQpg767 CC0-1.0", "polypizza:wcWiuEqwzq CC0-1.0", "polypizza:52s3JpUSjmX CC-BY-3.0"}, func(t *testing.T, a assets.Asset) {
			if a.Polycount != 1812 || a.Author != "Quaternius" || !strings.HasPrefix(a.Attribution, `"Shiba Inu" by Quaternius`) {
				t.Errorf("asset %+v", a)
			}
		}},
		{"smithsonian", assets.Query{Words: []string{"skull"}}, []string{"smithsonian:ld1-1643414915206-1643414943973-1 CC0-1.0"}, func(t *testing.T, a assets.Asset) {
			if a.Name != "Hesperocyon sp" || !strings.HasSuffix(a.Thumbnail, "-image-thumb.jpg") || !strings.HasPrefix(a.Page, "http://n2t.net/ark:") {
				t.Errorf("asset %+v", a)
			}
		}},
		{"nasa", assets.Query{Words: []string{"dish"}}, []string{"nasa:70-meter-Dish LicenseRef-Public-Domain"}, func(t *testing.T, a assets.Asset) {
			if a.Name != "70-meter Dish" || !strings.HasSuffix(a.Thumbnail, "/70%20meter%20dish.png") || !strings.Contains(a.Attribution, "insignia") {
				t.Errorf("asset %+v", a)
			}
		}},
		{"objaverse", assets.Query{Words: []string{"knife"}}, []string{"objaverse:94db219c315742909fee67deeeacae15 CC-BY-4.0"}, func(t *testing.T, a assets.Asset) {
			if a.Author != "kinektik" || a.Polycount != 1724 || !strings.Contains(a.Attribution, "ODC-By") {
				t.Errorf("asset %+v", a)
			}
		}},
		{"fuel", assets.Query{Words: []string{"mug"}}, []string{"fuel:GoogleResearch/ACE_Coffee_Mug_Kristen_16_oz_cup CC-BY-4.0", "fuel:GoogleResearch/Cole_Hardware_Mug_Classic_Blue CC-BY-4.0"}, func(t *testing.T, a assets.Asset) {
			if a.Author != "GoogleResearch" || !strings.HasSuffix(a.Thumbnail, "/tip/files/thumbnails/0.jpg") {
				t.Errorf("asset %+v", a)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			found := search(t, s, c.src, c.q)
			if got := refs(found.Assets); !slices.Equal(got, c.want) {
				t.Fatalf("results\n%v\nwant\n%v", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
			for _, a := range found.Assets {
				if a.Attribution == "" || a.Page == "" || a.Name == "" {
					t.Errorf("%s lacks attribution, page or name: %+v", a.Ref(), a)
				}
			}
			c.check(t, found.Assets[0])
		})
	}
	for _, r := range s.Requests {
		if ua := r.Header.Get("User-Agent"); ua != assets.UserAgent {
			t.Errorf("%s sent User-Agent %q", r.Path, ua)
		}
	}
	if pp := s.Seen("/polypizza/"); len(pp) == 0 || pp[0].Header.Get("x-auth-token") != keys["polypizza"] {
		t.Errorf("Poly Pizza requests %+v lack the x-auth-token header", pp)
	}
	if si := s.Seen("/smithsonian/"); len(si) == 0 || si[0].Query.Get("api_key") != keys["smithsonian"] || !strings.Contains(si[0].Query.Get("q"), `online_media_type:"3D Models"`) {
		t.Errorf("Smithsonian requests %+v", si)
	}
}

func TestSearchSkipsSourcesWithoutKeys(t *testing.T) {
	s := server(t)
	c := s.Client("", nil)
	found, err := assets.Search(context.Background(), c, []assets.Source{assets.PolyPizza{}, assets.Smithsonian{}, assets.NASA{}}, assets.Query{Words: []string{"dish"}, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(found.NeedsKey, []string{"polypizza", "smithsonian"}) || len(found.Assets) != 1 {
		t.Errorf("needsKey %v, assets %v", found.NeedsKey, refs(found.Assets))
	}
	if len(s.Seen("/polypizza/"))+len(s.Seen("/smithsonian/")) != 0 {
		t.Error("sources without keys were queried")
	}
}

func TestSearchMergesByNameMatches(t *testing.T) {
	s := server(t)
	found, err := assets.Search(context.Background(), s.Client("", keys), []assets.Source{assets.Fuel{}, assets.PolyHaven{}}, assets.Query{Words: []string{"chair"}, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	// Fuel's fixture holds mugs, which the server returns for any query; the chairs that name the word come first.
	if got := refs(found.Assets); len(got) < 2 || !strings.HasPrefix(got[0], "polyhaven:") || !strings.HasPrefix(got[1], "polyhaven:") {
		t.Errorf("order %v", got)
	}
}

func TestObjaverseIndexesShardsLazily(t *testing.T) {
	s := server(t)
	cache := t.TempDir()
	c := s.Client(cache, nil)
	// One knife is enough, so the search stops after the first shard and says how much it covered.
	found, err := assets.Search(context.Background(), c, []assets.Source{assets.Objaverse{}}, assets.Query{Words: []string{"knife"}, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Assets) != 1 || len(found.Warnings) != 1 || !strings.Contains(found.Warnings[0], "searched 1 of 2") {
		t.Errorf("assets %v warnings %v", refs(found.Assets), found.Warnings)
	}
	if _, err := os.Stat(filepath.Join(cache, "objaverse", "000-000.json")); err != nil {
		t.Errorf("shard index not cached: %v", err)
	}
	// The only pillow is CC-BY-NC, left out by default.
	found, err = assets.Search(context.Background(), c, []assets.Source{assets.Objaverse{}}, assets.Query{Words: []string{"pillow"}, Limit: 5})
	if err != nil || len(found.Assets) != 0 || len(found.Warnings) != 0 {
		t.Errorf("default search: %v %v %v", refs(found.Assets), found.Warnings, err)
	}
	found, err = assets.Search(context.Background(), c, []assets.Source{assets.Objaverse{}}, assets.Query{Words: []string{"pillow"}, Limit: 5, Restricted: true})
	if err != nil || len(found.Assets) != 1 || found.Assets[0].License != assets.CCBYNC {
		t.Errorf("restricted search: %v %v", refs(found.Assets), err)
	}
	for _, shard := range []string{"000-000", "000-001"} {
		if n := len(s.Seen("/hf/allenai/objaverse/resolve/main/metadata/" + shard + ".json.gz")); n != 1 {
			t.Errorf("shard %s downloaded %d times, want once", shard, n)
		}
	}
}

func TestLicences(t *testing.T) {
	for _, c := range []struct {
		spdx, family       string
		reusable, restrict bool
	}{
		{"CC0-1.0", "cc0", true, false},
		{assets.PublicDomain, "public-domain", true, false},
		{"CC-BY-3.0", "cc-by", true, false},
		{"CC-BY-4.0", "cc-by", true, false},
		{"CC-BY-SA-4.0", "cc-by-sa", true, false},
		{"CC-BY-ND-4.0", "cc-by-nd", false, true},
		{"CC-BY-NC-4.0", "cc-by-nc", false, true},
		{"CC-BY-NC-SA-4.0", "cc-by-nc-sa", false, true},
		{"CC-BY-NC-ND-4.0", "cc-by-nc-nd", false, true},
		{"LicenseRef-Sketchfab-Standard", "", false, false},
	} {
		if f := assets.Family(c.spdx); f != c.family || assets.Reusable(c.spdx) != c.reusable || assets.Restricted(c.spdx) != c.restrict {
			t.Errorf("%s: family %q reusable %v restricted %v", c.spdx, f, assets.Reusable(c.spdx), assets.Restricted(c.spdx))
		}
		q := assets.Query{}
		if q.Allowed(c.spdx) != c.reusable {
			t.Errorf("%s allowed by default: %v", c.spdx, q.Allowed(c.spdx))
		}
		q.Restricted = true
		if q.Allowed(c.spdx) != (c.reusable || c.restrict) {
			t.Errorf("%s allowed with restricted: %v", c.spdx, q.Allowed(c.spdx))
		}
		if assets.Permitted(c.spdx, false) != c.reusable {
			t.Errorf("%s permitted: %v", c.spdx, assets.Permitted(c.spdx, false))
		}
	}
	got, err := assets.ParseLicenses("cc0, CC-BY-4.0,cc-by-nc")
	if err != nil || !slices.Equal(got, []string{"cc0", "cc-by", "cc-by-nc"}) {
		t.Errorf("ParseLicenses: %v %v", got, err)
	}
	if _, err := assets.ParseLicenses("gpl"); err == nil {
		t.Error("ParseLicenses accepted gpl")
	}
	q := assets.Query{Licenses: []string{"cc-by"}}
	if !q.Allowed("CC-BY-3.0") || q.Allowed(assets.CC0) {
		t.Error("a -license list keeps exactly its families")
	}
}

func TestSketchfabLicenceFilter(t *testing.T) {
	s := server(t)
	all := search(t, s, "sketchfab", assets.Query{Words: []string{"chair"}, Restricted: true})
	if len(all.Assets) != 4 || all.Assets[2].License != assets.CCBYNCND {
		t.Errorf("with -include-nc-nd: %v", refs(all.Assets))
	}
	cc0 := search(t, s, "sketchfab", assets.Query{Words: []string{"chair"}, Licenses: []string{"cc0"}})
	if len(cc0.Assets) != 2 {
		t.Errorf("cc0 only: %v", refs(cc0.Assets))
	}
	if q := s.Seen("/sketchfab/search"); q[len(q)-1].Query.Get("license") != "cc0" {
		t.Errorf("one licence should go to the API: %v", q[len(q)-1].Query)
	}
}

// stage gets id of src into a new directory and commits it.
func stage(t *testing.T, c *assets.Client, src assets.Source, id string, r assets.Request, max int64) (string, *assets.Sidecar, error) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "assets", assets.DirName(assets.Name(src), id))
	st, err := assets.Stage(context.Background(), c, src, id, dir, r, false, max)
	if err != nil {
		return dir, nil, err
	}
	sc, err := st.Commit(dir, time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
	return dir, sc, err
}

func TestGetMaterialWritesSidecar(t *testing.T) {
	s := server(t)
	for _, m := range []string{"diff", "nor_gl", "arm"} {
		s.Bodies["/file/ph-assets/Textures/jpg/1k/rock_wall_08/rock_wall_08_"+m+"_1k.jpg"] = []byte("jpeg " + m)
	}
	dir, sc, err := stage(t, s.Client(t.TempDir(), nil), assets.PolyHaven{}, "rock_wall_08", assets.Request{Res: "1k", Format: "glb"}, assets.DefaultMaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	if sc.Source != "polyhaven" || sc.ID != "rock_wall_08" || sc.License != "CC0-1.0" || sc.Author != "Amal Kumar" || sc.Page != "https://polyhaven.com/a/rock_wall_08" ||
		sc.Retrieved != "2026-12-09T12:00:00Z" || sc.Material != "rock_wall_08.material.yaml" || len(sc.Downloads) != 3 || len(sc.Files) != 4 ||
		!strings.Contains(sc.Attribution, "Poly Haven") {
		t.Errorf("sidecar %+v", sc)
	}
	data, err := os.ReadFile(filepath.Join(dir, assets.SidecarName))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"source: polyhaven", "license: CC0-1.0", "retrieved: \"2026-12-09T12:00:00Z\"", "sha256: ", "attribution: "} {
		if !strings.Contains(string(data), want) {
			t.Errorf("sidecar lacks %q:\n%s", want, data)
		}
	}
	mat, err := os.ReadFile(filepath.Join(dir, sc.Material))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`texture: "rock_wall_08_diff_1k.jpg"`, `texture: "rock_wall_08_nor_gl_1k.jpg"`, `ormMap: "rock_wall_08_arm_1k.jpg"`, "metallic: 1"} {
		if !strings.Contains(string(mat), want) {
			t.Errorf("material lacks %q:\n%s", want, mat)
		}
	}
	if entries, _ := os.ReadDir(filepath.Dir(dir)); len(entries) != 1 {
		t.Errorf("staging left behind: %v", entries)
	}
	back, err := assets.ReadSidecar(dir)
	if err != nil {
		t.Fatal(err)
	}
	if bad, err := back.Verify(dir); err != nil || len(bad) != 0 {
		t.Fatalf("fresh files do not verify: %v %v", bad, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rock_wall_08_arm_1k.jpg"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if bad, _ := back.Verify(dir); !slices.Equal(bad, []string{"rock_wall_08_arm_1k.jpg"}) {
		t.Errorf("Verify after an edit: %v", bad)
	}
}

func TestGetChecksSizeAndMD5(t *testing.T) {
	s := server(t)
	s.Bodies["/file/ph-assets/HDRIs/hdr/1k/abandoned_bakery_1k.hdr"] = []byte("#?RADIANCE")
	c := s.Client("", nil)
	if _, sc, err := stage(t, c, assets.PolyHaven{}, "abandoned_bakery", assets.Request{Res: "1k"}, assets.DefaultMaxBytes); err != nil || sc.HDR != "abandoned_bakery_1k.hdr" {
		t.Fatalf("hdri: %v %+v", err, sc)
	}
	// The fixture states the real file's size and MD5 for a file the server does not rewrite.
	delete(s.Bodies, "/file/ph-assets/HDRIs/hdr/1k/abandoned_bakery_1k.hdr")
	s.Routes["/file/ph-assets/HDRIs/hdr/1k/abandoned_bakery_1k.hdr"] = "polyhaven_info_abandoned_bakery.json"
	if _, _, err := stage(t, c, assets.PolyHaven{}, "abandoned_bakery", assets.Request{Res: "1k"}, assets.DefaultMaxBytes); err == nil || !strings.Contains(err.Error(), "the source states") {
		t.Errorf("a file of the wrong size or MD5 was accepted: %v", err)
	}
}

func TestGetSizeCaps(t *testing.T) {
	s := server(t)
	s.Bodies["/file/ph-assets/HDRIs/hdr/1k/abandoned_bakery_1k.hdr"] = bytes.Repeat([]byte("x"), 4096)
	c := s.Client("", nil)
	if _, _, err := stage(t, c, assets.PolyHaven{}, "abandoned_bakery", assets.Request{Res: "1k"}, 1024); !errors.Is(err, assets.ErrTooLarge) {
		t.Errorf("stated size over the cap: %v", err)
	}
	// ambientCG states zip sizes; a zip that expands past the cap fails too.
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	w, _ := zw.Create("Wood099_1K-JPG_Color.jpg")
	_, _ = w.Write(bytes.Repeat([]byte{0}, 1<<20))
	_ = zw.Close()
	s.Bodies["/get"] = zbuf.Bytes()
	s.Routes["/ambientcg?id=Wood099&include=title,url,type,tags,thumbnails,downloads"] = "ambientcg_search_wood.json"
	if _, _, err := stage(t, c, assets.AmbientCG{}, "Wood099", assets.Request{Res: "1k"}, 64<<10); !errors.Is(err, assets.ErrTooLarge) {
		t.Errorf("zip bomb: %v", err)
	}
}

func TestGetRefusesUnsafePaths(t *testing.T) {
	for _, p := range []string{"../x", "a/../../x", "/etc/passwd", `..\x`, "C:/x", "", ".", "a/\x00"} {
		if _, err := assets.SafePath(p); err == nil {
			t.Errorf("SafePath(%q) passed", p)
		}
	}
	for _, p := range []string{"a.glb", "textures/a.jpg", "a/./b"} {
		if _, err := assets.SafePath(p); err != nil {
			t.Errorf("SafePath(%q): %v", p, err)
		}
	}
	for _, ref := range []string{"polyhaven:../x", "polyhaven:a/../../b", "nope:x", "polyhaven", "fuel:a//b"} {
		if _, _, err := assets.ParseRef(ref); err == nil {
			t.Errorf("ParseRef(%q) passed", ref)
		}
	}
	s := server(t)
	c := s.Client("", nil)
	for name, entry := range map[string]string{"zip-slip": "../../evil.txt", "absolute": "/tmp/evil.txt"} {
		t.Run(name, func(t *testing.T) {
			var zbuf bytes.Buffer
			zw := zip.NewWriter(&zbuf)
			w, _ := zw.Create(entry)
			_, _ = w.Write([]byte("evil"))
			_ = zw.Close()
			s.Bodies["/get"] = zbuf.Bytes()
			s.Routes["/ambientcg?id=Wood099&include=title,url,type,tags,thumbnails,downloads"] = "ambientcg_search_wood.json"
			dir, _, err := stage(t, c, assets.AmbientCG{}, "Wood099", assets.Request{Res: "1k"}, assets.DefaultMaxBytes)
			if err == nil || !strings.Contains(err.Error(), "unsafe path") {
				t.Errorf("archive entry %q: %v", entry, err)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "..", "evil.txt")); err == nil {
				t.Error("the entry escaped the asset directory")
			}
		})
	}
	t.Run("symlink", func(t *testing.T) {
		var zbuf bytes.Buffer
		zw := zip.NewWriter(&zbuf)
		h := &zip.FileHeader{Name: "link.jpg"}
		h.SetMode(os.ModeSymlink | 0o777)
		w, _ := zw.CreateHeader(h)
		_, _ = w.Write([]byte("/etc/passwd"))
		_ = zw.Close()
		s.Bodies["/get"] = zbuf.Bytes()
		if _, _, err := stage(t, c, assets.AmbientCG{}, "Wood099", assets.Request{Res: "1k"}, assets.DefaultMaxBytes); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("symlink entry: %v", err)
		}
	})
}

func TestRetriesAndRedaction(t *testing.T) {
	s := server(t)
	s.Fail["/fuel/models"] = []int{503, 429}
	found := search(t, s, "fuel", assets.Query{Words: []string{"mug"}})
	if len(found.Assets) != 2 || len(s.Seen("/fuel/models")) != 3 {
		t.Errorf("after two retries: %v, %d requests", refs(found.Assets), len(s.Seen("/fuel/models")))
	}
	s.Fail["/smithsonian/search"] = []int{404}
	c := s.Client("", keys)
	_, err := assets.Search(context.Background(), c, []assets.Source{assets.Smithsonian{}}, assets.Query{Words: []string{"skull"}, Limit: 5})
	if err == nil || strings.Contains(err.Error(), keys["smithsonian"]) || len(s.Seen("/smithsonian/search")) != 1 {
		t.Errorf("a 404 is not retried and never shows the key: %v", err)
	}
	s.Close()
	_, err = assets.Search(context.Background(), c, []assets.Source{assets.Smithsonian{}}, assets.Query{Words: []string{"bone"}, Limit: 5})
	if err == nil || strings.Contains(err.Error(), keys["smithsonian"]) {
		t.Errorf("a network error shows the key: %v", err)
	}
}

func TestSearchCacheExpires(t *testing.T) {
	s := server(t)
	cache := t.TempDir()
	now := time.Now()
	c := s.Client(cache, nil)
	c.Now = func() time.Time { return now }
	q := assets.Query{Words: []string{"mug"}, Limit: 5}
	for range 2 {
		if _, err := assets.Search(context.Background(), c, []assets.Source{assets.Fuel{}}, q); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(s.Seen("/fuel/models")); n != 1 {
		t.Errorf("a cached search was sent %d times", n)
	}
	now = now.Add(2 * time.Hour)
	if _, err := assets.Search(context.Background(), c, []assets.Source{assets.Fuel{}}, q); err != nil {
		t.Fatal(err)
	}
	if n := len(s.Seen("/fuel/models")); n != 2 {
		t.Errorf("an expired search was not sent again: %d", n)
	}
}

func TestFuelPreparesTextures(t *testing.T) {
	s := server(t)
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for name, body := range map[string]string{"meshes/model.obj": "o x\n", "meshes/model.mtl": "newmtl m\nmap_Kd texture.png\n", "materials/textures/texture.png": "png"} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	s.Bodies["/fuel/GoogleResearch/models/Cole_Hardware_Mug_Classic_Blue/tip/Cole_Hardware_Mug_Classic_Blue.zip"] = zbuf.Bytes()
	dir, sc, err := stage(t, s.Client("", nil), assets.Fuel{}, "GoogleResearch/Cole_Hardware_Mug_Classic_Blue", assets.Request{Res: "1k", Format: "glb"}, assets.DefaultMaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	if sc.Model != "meshes/model.obj" || sc.License != "CC-BY-4.0" {
		t.Errorf("sidecar %+v", sc)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "meshes", "texture.png")); err != nil || string(b) != "png" {
		t.Errorf("texture not beside the mesh: %v", err)
	}
}
