package authorglb

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
)

// texSettingsTestPNG is a w x h image of a gradient with seeded noise, so block compression loses something; alpha varies when withAlpha is set.
func texSettingsTestPNG(t *testing.T, w, h int, seed uint64, withAlpha bool) []byte {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, 7))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{
				R: uint8(min(255, x*239/max(1, w-1)+rng.IntN(16))),
				G: uint8(min(255, y*239/max(1, h-1)+rng.IntN(16))),
				B: uint8(min(255, (x+y)*120/max(1, w+h-2)+rng.IntN(16))),
				A: 255,
			}
			if withAlpha {
				c.A = uint8((x + y) * 255 / max(1, w+h-2))
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// texSettingsTestGLB writes a GLB whose images are: 0 base color, 1 normal, 2 ORM (metallic-roughness and occlusion), 3 the base color of an alpha-blended material, and 4 sampled as emissive by one material and occlusion by another.
func texSettingsTestGLB(t *testing.T, dir string) string {
	t.Helper()
	var bin []byte
	var images, textures []map[string]any
	var views []map[string]any
	names := []string{"albedo", "normal", "orm", "leaves", "shared"}
	for i, name := range names {
		data := texSettingsTestPNG(t, 32, 32, uint64(i+1), i == 3)
		views = append(views, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(data)})
		bin = append(bin, data...)
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		images = append(images, map[string]any{"name": name, "mimeType": "image/png", "bufferView": i})
		textures = append(textures, map[string]any{"source": i})
	}
	ref := func(i int) map[string]any { return map[string]any{"index": i} }
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
		"bufferViews": views,
		"images":      images,
		"textures":    textures,
		"materials": []any{
			map[string]any{"name": "body", "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0), "metallicRoughnessTexture": ref(2)}, "normalTexture": ref(1), "occlusionTexture": ref(2)},
			map[string]any{"name": "leaves", "alphaMode": "BLEND", "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(3)}},
			map[string]any{"name": "glow", "emissiveTexture": ref(4)},
			map[string]any{"name": "dirt", "occlusionTexture": ref(4)},
		},
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "prop.glb")
	if err := os.WriteFile(p, authormeshislands.PackGLBBytes(jb, bin), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func texSettingsRun(t *testing.T, glb string, opts TexSettingsOptions) TexSettingsReport {
	t.Helper()
	rep, err := TexSettings([]string{glb}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Textures) != 5 {
		t.Fatalf("textures = %d, want 5", len(rep.Textures))
	}
	return rep
}

func TestTexSettingsRoles(t *testing.T) {
	glb := texSettingsTestGLB(t, t.TempDir())
	rep := texSettingsRun(t, glb, TexSettingsOptions{})
	want := []struct {
		role        string
		srgb, alpha bool
		desktop     string
		mobile      string
		conflict    bool
	}{
		{TexRoleColor, true, false, "bc7", "astc4x4", false},
		{TexRoleNormal, false, false, "bc7", "astc4x4", false},
		{TexRoleData, false, false, "bc7", "astc4x4", false},
		{TexRoleColor, true, true, "bc7", "astc4x4", false},
		{TexRoleColor, true, false, "bc7", "astc4x4", true},
	}
	for i, w := range want {
		tex := rep.Textures[i]
		if tex.Role != w.role || tex.SRGB != w.srgb || tex.Alpha != w.alpha || (tex.Conflict != "") != w.conflict {
			t.Errorf("image %d: role %s srgb %t alpha %t conflict %q, want %s %t %t %t", i, tex.Role, tex.SRGB, tex.Alpha, tex.Conflict, w.role, w.srgb, w.alpha, w.conflict)
		}
		if tex.Targets[0].Name != "desktop" || tex.Targets[0].Format != w.desktop || tex.Targets[1].Format != w.mobile {
			t.Errorf("image %d: targets %+v", i, tex.Targets)
		}
	}
	if c := rep.Textures[4].Conflict; !strings.Contains(c, "color (emissiveTexture)") || !strings.Contains(c, "data (occlusionTexture)") {
		t.Errorf("conflict = %q", c)
	}
	if rep.Conflicts != 1 {
		t.Errorf("conflicts = %d, want 1", rep.Conflicts)
	}
	if !slices.Equal(rep.Textures[2].Slots, []string{"metallicRoughnessTexture", "occlusionTexture"}) {
		t.Errorf("orm slots = %v", rep.Textures[2].Slots)
	}

	// Formats without alpha are swapped for ones with alpha only where a material uses alpha.
	targets, err := ParseTexTargets("mobile=etc2:1024,desktop=bc1:2048")
	if err != nil {
		t.Fatal(err)
	}
	rep = texSettingsRun(t, glb, TexSettingsOptions{Targets: targets})
	if got := rep.Textures[3].Targets; got[0].Format != "bc3" || got[1].Format != "etc2-rgba" || got[1].MaxSize != 1024 {
		t.Errorf("alpha targets = %+v", got)
	}
	if got := rep.Textures[0].Targets; got[0].Format != "bc1" || got[1].Format != "etc2" {
		t.Errorf("opaque targets = %+v", got)
	}
}

func TestTexSettingsNSGoSidecarDecodes(t *testing.T) {
	dir := t.TempDir()
	glb := texSettingsTestGLB(t, dir)
	targets, err := ParseTexTargets("mobile=astc4x4:1024,desktop=bc7:2048")
	if err != nil {
		t.Fatal(err)
	}
	rep := texSettingsRun(t, glb, TexSettingsOptions{Targets: targets})
	if len(rep.Written) != 5 {
		t.Fatalf("written = %v", rep.Written)
	}
	first := map[string][]byte{}
	for i, tex := range rep.Textures {
		data, err := os.ReadFile(tex.File + importsettings.Suffix)
		if err != nil {
			t.Fatal(err)
		}
		first[tex.File] = data
		f, err := importsettings.Parse(data)
		if err != nil {
			t.Fatalf("image %d: %v\n%s", i, err, data)
		}
		im := f.Image
		if im == nil || im.SRGB == nil || *im.SRGB != tex.SRGB || im.Mipmaps == nil || !*im.Mipmaps || im.Format != "bc7" || im.MaxSize != 2048 {
			t.Fatalf("image %d: sidecar %s", i, data)
		}
		for _, p := range []string{"android", "ios"} {
			if o := im.Targets[p]; o.Format != "astc4x4" || o.MaxSize != 1024 {
				t.Errorf("image %d: %s override %+v", i, p, o)
			}
		}
		if _, ok := im.Targets["macos"]; ok {
			t.Errorf("image %d: desktop platforms should take the base settings", i)
		}
	}
	// A second run writes the same bytes, and settings for other platforms stay.
	tex := rep.Textures[0]
	f, _ := importsettings.Parse(first[tex.File])
	f.Image.Targets["web"] = importsettings.ImageOverride{Format: "rgba8"}
	data, err := importsettings.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tex.File+importsettings.Suffix, data, 0o644); err != nil {
		t.Fatal(err)
	}
	texSettingsRun(t, glb, TexSettingsOptions{Targets: targets})
	for i, tex := range rep.Textures[1:] {
		again, _ := os.ReadFile(tex.File + importsettings.Suffix)
		if !bytes.Equal(again, first[tex.File]) {
			t.Errorf("image %d: sidecar changed on a second run", i+1)
		}
	}
	kept, _ := os.ReadFile(tex.File + importsettings.Suffix)
	if g, _ := importsettings.Parse(kept); g.Image.Targets["web"].Format != "rgba8" {
		t.Errorf("web override dropped:\n%s", kept)
	}
}

func TestTexSettingsEngines(t *testing.T) {
	targets, err := ParseTexTargets("mobile=astc4x4:1024,desktop=bc7:2048")
	if err != nil {
		t.Fatal(err)
	}
	read := func(p string) string {
		t.Helper()
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, engine := range []string{TexEngineUnity, TexEngineUnreal, TexEngineGodot} {
		t.Run(engine, func(t *testing.T) {
			glb := texSettingsTestGLB(t, t.TempDir())
			rep := texSettingsRun(t, glb, TexSettingsOptions{Engine: engine, Targets: targets})
			first := map[string]string{}
			for _, p := range rep.Written {
				first[p] = read(p)
			}
			texSettingsRun(t, glb, TexSettingsOptions{Engine: engine, Targets: targets})
			for _, p := range rep.Written {
				if read(p) != first[p] {
					t.Errorf("%s changed on a second run", p)
				}
			}
			albedo, normal, orm, leaves := rep.Textures[0], rep.Textures[1], rep.Textures[2], rep.Textures[3]
			switch engine {
			case TexEngineUnity:
				a, n, o, l := first[albedo.File+".meta"], first[normal.File+".meta"], first[orm.File+".meta"], first[leaves.File+".meta"]
				for _, s := range []string{"textureType: 0", "sRGBTexture: 1", "enableMipMap: 1", "buildTarget: Standalone\n    maxTextureSize: 2048\n    textureFormat: 25", "buildTarget: Android\n    maxTextureSize: 1024\n    textureFormat: 48", "buildTarget: iPhone\n    maxTextureSize: 1024\n    textureFormat: 48", "alphaUsage: 0"} {
					if !strings.Contains(a, s) {
						t.Errorf("albedo .meta lacks %q:\n%s", s, a)
					}
				}
				for _, s := range []string{"textureType: 1", "sRGBTexture: 0", "buildTarget: Standalone\n    maxTextureSize: 2048\n    textureFormat: 27"} {
					if !strings.Contains(n, s) {
						t.Errorf("normal .meta lacks %q:\n%s", s, n)
					}
				}
				if !strings.Contains(o, "textureType: 0") || !strings.Contains(o, "sRGBTexture: 0") {
					t.Errorf("orm .meta:\n%s", o)
				}
				if !strings.Contains(l, "alphaUsage: 1") {
					t.Errorf("leaves .meta:\n%s", l)
				}
				if normal.Targets[0].EngineFormat != "BC5" || albedo.Targets[1].EngineFormat != "ASTC_4x4" {
					t.Errorf("engine formats %+v %+v", normal.Targets, albedo.Targets)
				}
			case TexEngineUnreal:
				if len(rep.Written) != 1 {
					t.Fatalf("written = %v", rep.Written)
				}
				s := first[rep.Written[0]]
				for _, want := range []string{
					`"tex_00_albedo": {` + "\n" + `        "compression_settings": unreal.TextureCompressionSettings.TC_BC7,` + "\n" + `        "srgb": True,`,
					`"compression_settings": unreal.TextureCompressionSettings.TC_NORMALMAP,` + "\n" + `        "srgb": False,` + "\n" + `        "lod_group": unreal.TextureGroup.TEXTUREGROUP_WORLD_NORMAL_MAP,`,
					`"compression_settings": unreal.TextureCompressionSettings.TC_MASKS,`,
					`"max_texture_size": 2048,`,
					"# mobile: 1024 px",
				} {
					if !strings.Contains(s, want) {
						t.Errorf("script lacks %q:\n%s", want, s)
					}
				}
			case TexEngineGodot:
				a, n, o := first[albedo.File+".import"], first[normal.File+".import"], first[orm.File+".import"]
				for _, s := range []string{`importer="texture"`, "compress/mode=2", "compress/high_quality=true", "compress/normal_map=2", "compress/channel_pack=0", "mipmaps/generate=true", "process/size_limit=2048"} {
					if !strings.Contains(a, s) {
						t.Errorf("albedo .import lacks %q:\n%s", s, a)
					}
				}
				if !strings.Contains(n, "compress/normal_map=1") || !strings.Contains(o, "compress/channel_pack=1") {
					t.Errorf("normal .import:\n%s\norm .import:\n%s", n, o)
				}
			}
		})
	}
}

func TestTexSettingsUnityKeepsGUID(t *testing.T) {
	glb := texSettingsTestGLB(t, t.TempDir())
	rep := texSettingsRun(t, glb, TexSettingsOptions{Engine: TexEngineUnity})
	meta := rep.Textures[0].File + ".meta"
	if err := os.WriteFile(meta, []byte("fileFormatVersion: 2\nguid: 0123456789abcdef0123456789abcdef\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	texSettingsRun(t, glb, TexSettingsOptions{Engine: TexEngineUnity})
	data, _ := os.ReadFile(meta)
	if !strings.Contains(string(data), "guid: 0123456789abcdef0123456789abcdef\n") {
		t.Fatalf("guid not kept:\n%s", data)
	}
}

func TestTexSettingsPreviewPSNR(t *testing.T) {
	glb := texSettingsTestGLB(t, t.TempDir())
	psnr := func(spec string) []float64 {
		t.Helper()
		targets, err := ParseTexTargets(spec)
		if err != nil {
			t.Fatal(err)
		}
		rep := texSettingsRun(t, glb, TexSettingsOptions{Targets: targets, Preview: true})
		var out []float64
		for _, s := range rep.Textures[0].Targets {
			if s.PSNR == nil || math.IsNaN(*s.PSNR) || math.IsInf(*s.PSNR, 0) || *s.PSNR <= 0 {
				t.Fatalf("%s: psnr %v", s.Format, s.PSNR)
			}
			out = append(out, *s.PSNR)
		}
		return out
	}
	got := psnr("desktop=bc7,mobile=bc1")
	if got[0] <= got[1] {
		t.Errorf("bc7 %.2f dB should beat bc1 %.2f dB", got[0], got[1])
	}
	got = psnr("desktop=rgba8,mobile=astc4x4:16")
	if got[0] != 99.99 || got[1] >= got[0] {
		t.Errorf("rgba8 %.2f dB, astc4x4 at 16 px %.2f dB", got[0], got[1])
	}
}

func TestParseTexTargets(t *testing.T) {
	got, err := ParseTexTargets("mobile=astc4x4:1024, desktop=BC7:2048")
	if err != nil {
		t.Fatal(err)
	}
	if want := []TexTarget{{"desktop", "bc7", 2048}, {"mobile", "astc4x4", 1024}}; !slices.Equal(got, want) {
		t.Fatalf("targets = %+v, want %+v", got, want)
	}
	for _, bad := range []string{"", "console=bc7", "desktop=bc5", "desktop=bc7,desktop=bc1", "desktop=bc7:-1", "desktop=bc7:99999", "desktop"} {
		if _, err := ParseTexTargets(bad); err == nil {
			t.Errorf("ParseTexTargets(%q) succeeded", bad)
		}
	}
}

func TestTexSettingsSpecularAA(t *testing.T) {
	read := func(p string) string {
		t.Helper()
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	hasNote := func(rep TexSettingsReport, sub string) bool {
		return slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.Contains(n, sub) })
	}
	t.Run("godot", func(t *testing.T) {
		dir := t.TempDir()
		glb := texSettingsTestGLB(t, dir)
		plain := texSettingsRun(t, glb, TexSettingsOptions{Engine: TexEngineGodot})
		if s := read(plain.Textures[2].File + ".import"); strings.Contains(s, "roughness/") {
			t.Fatalf("roughness settings without -specular-aa:\n%s", s)
		}
		rep := texSettingsRun(t, glb, TexSettingsOptions{Engine: TexEngineGodot, SpecularAA: true})
		if !hasNote(rep, "no project.godot above") || strings.Contains(read(rep.Textures[2].File+".import"), "roughness/") {
			t.Fatalf("without a project: notes %q", rep.Notes)
		}
		if err := os.WriteFile(filepath.Join(dir, "project.godot"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		rep = texSettingsRun(t, glb, TexSettingsOptions{Engine: TexEngineGodot, SpecularAA: true})
		orm, normal := rep.Textures[2], rep.Textures[1]
		if orm.SpecularAANormal != normal.File {
			t.Fatalf("orm pairs with %q, want %q", orm.SpecularAANormal, normal.File)
		}
		rel, _ := filepath.Rel(dir, normal.File)
		want := "roughness/mode=3\nroughness/src_normal=\"res://" + filepath.ToSlash(rel) + "\"\n"
		if s := read(orm.File + ".import"); !strings.Contains(s, want) {
			t.Fatalf("orm .import lacks %q:\n%s", want, s)
		}
		if s := read(normal.File + ".import"); strings.Contains(s, "roughness/") {
			t.Fatalf("normal .import:\n%s", s)
		}
	})
	t.Run("unreal", func(t *testing.T) {
		glb := texSettingsTestGLB(t, t.TempDir())
		plain := texSettingsRun(t, glb, TexSettingsOptions{Engine: TexEngineUnreal})
		if strings.Contains(read(plain.Written[0]), "COMPOSITES") {
			t.Fatal("composites without -specular-aa")
		}
		rep := texSettingsRun(t, glb, TexSettingsOptions{Engine: TexEngineUnreal, SpecularAA: true})
		s := read(rep.Written[0])
		for _, want := range []string{
			"COMPOSITES = {\n    \"tex_02_orm\": \"tex_01_normal\",\n}",
			`asset.set_editor_property("composite_texture", normal_asset)`,
			"unreal.CompositeTextureMode.CTM_NORMAL_ROUGHNESS_TO_GREEN",
			"apply_composites()",
		} {
			if !strings.Contains(s, want) {
				t.Errorf("script lacks %q:\n%s", want, s)
			}
		}
	})
	for engine, sub := range map[string]string{TexEngineNSGo: "NSGo Game's image import settings have no", TexEngineUnity: "Unity's TextureImporter cannot"} {
		t.Run(engine, func(t *testing.T) {
			rep := texSettingsRun(t, texSettingsTestGLB(t, t.TempDir()), TexSettingsOptions{Engine: engine, SpecularAA: true})
			if !hasNote(rep, sub) {
				t.Fatalf("notes %q", rep.Notes)
			}
		})
	}
}
