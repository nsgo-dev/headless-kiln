package clitests12

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/toonshader"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

func runToonCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(args, bytes.NewReader(nil), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestShaderPackEngines checks that kiln gen tex shader -type pack -engine writes each engine's toon shaders beside the pack, that shader_pack.json lists every parameter the shaders declare, and that its values are the shaders' defaults.
func TestShaderPackEngines(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pack")
	code, stdout, stderr := runToonCLI(t, "gen", "tex", "shader", "-type", "pack", "-out-dir", out, "-size", "16", "-bands", "4", "-softness", "0.2", "-engine", "godot,unity-urp,unreal", "-outline-color", "#112233", "-outline-width", "3", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\nstderr: %s\nstdout: %s", code, stderr, stdout)
	}
	var doc clirestored.ShaderResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if strings.Join(doc.Engines, ",") != "godot,unity-urp,unreal" {
		t.Fatalf("engines = %v", doc.Engines)
	}
	for _, f := range []string{"godot/kiln_toon.gdshader", "godot/kiln_toon_outline.gdshader", "godot/kiln_toon.tres", "unity-urp/KilnToon.shader", "unity-urp/KilnToon.shader.meta", "unreal/kiln_toon.py", "unreal/KilnToon.hlsl", "unreal/KilnToonMask.hlsl", "unreal/KilnToonOutline.hlsl"} {
		p := filepath.Join(out, filepath.FromSlash(f))
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
		found := false
		for _, g := range doc.Files {
			found = found || g == p
		}
		if !found {
			t.Errorf("files lacks %s", p)
		}
	}

	data, err := os.ReadFile(filepath.Join(out, "shader_pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Parameters map[string]any `json:"parameters"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	names := toonshader.Names()
	if len(manifest.Parameters) != len(names) {
		t.Errorf("shader_pack.json has %d parameters, the shaders %d", len(manifest.Parameters), len(names))
	}
	godot, _ := os.ReadFile(filepath.Join(out, "godot", "kiln_toon.gdshader"))
	outline, _ := os.ReadFile(filepath.Join(out, "godot", "kiln_toon_outline.gdshader"))
	unity, _ := os.ReadFile(filepath.Join(out, "unity-urp", "KilnToon.shader"))
	script, _ := os.ReadFile(filepath.Join(out, "unreal", "kiln_toon.py"))
	gd := append(append([]byte{}, godot...), outline...)
	for _, p := range names {
		if _, ok := manifest.Parameters[p.Name]; !ok {
			t.Errorf("shader_pack.json lacks %s", p.Name)
		}
		if !regexp.MustCompile(`(?m)^uniform \w+ ` + p.Name + ` :`).Match(gd) {
			t.Errorf("godot does not declare %s", p.Name)
		}
		if !regexp.MustCompile(`(?m)^\t\t(\[\w+\] )?` + p.Name + ` \(`).Match(unity) {
			t.Errorf("unity does not declare %s", p.Name)
		}
		if !strings.Contains(string(script), `"`+p.Name+`"`) {
			t.Errorf("unreal does not name %s", p.Name)
		}
	}
	if manifest.Parameters["kiln_bands"] != 4.0 || manifest.Parameters["kiln_softness"] != 0.2 || manifest.Parameters["kiln_outline_color"] != "#112233" || manifest.Parameters["kiln_outline_width"] != 3.0 || manifest.Parameters["kiln_toon_ramp"] != "toon_ramp.png" {
		t.Errorf("parameters = %v", manifest.Parameters)
	}
	for _, want := range []string{"uniform float kiln_bands : hint_range(2.0, 8.0, 1.0) = 4.0;", "uniform float kiln_softness : hint_range(0.0, 1.0) = 0.2;"} {
		if !strings.Contains(string(godot), want) {
			t.Errorf("godot shader lacks %s", want)
		}
	}
	if !strings.Contains(string(outline), "= vec4(0.066667, 0.133333, 0.2, 1.0);") {
		t.Error("godot outline does not default to -outline-color")
	}
	tres, _ := os.ReadFile(filepath.Join(out, "godot", "kiln_toon.tres"))
	if !strings.Contains(string(tres), `path="../toon_ramp.png"`) || !strings.Contains(string(tres), `path="../rim_lut.png"`) {
		t.Errorf("kiln_toon.tres does not read the pack:\n%s", tres)
	}
}

func TestShaderEngineUsageErrors(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"gen", "tex", "shader", "-type", "toon-ramp", "-o", filepath.Join(dir, "r.png"), "-engine", "godot"},
		{"gen", "tex", "shader", "-type", "rim-lut", "-o", filepath.Join(dir, "r.png"), "-outline-width", "2"},
		{"gen", "tex", "shader", "-type", "pack", "-out-dir", dir, "-engine", "unity-hdrp"},
		{"gen", "tex", "shader", "-type", "pack", "-out-dir", dir, "-engine", ","},
		{"gen", "tex", "shader", "-type", "pack", "-out-dir", dir, "-outline-width", "100"},
		{"gen", "tex", "shader", "-type", "pack", "-out-dir", dir, "-outline-color", "black"},
	} {
		if code, _, stderr := runToonCLI(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage; stderr=%s", args, code, stderr)
		}
	}
}

// TestMaterialExportToon checks kiln material -engine -toon end to end: toon materials for every toon engine, from the default pack or one kiln gen tex shader wrote.
func TestMaterialExportToon(t *testing.T) {
	dir := t.TempDir()
	glb := clitest4.TexsettingsTestGLB(t, dir)
	pack := filepath.Join(dir, "pack")
	if code, stdout, stderr := runToonCLI(t, "gen", "tex", "shader", "-type", "pack", "-out-dir", pack, "-size", "16", "-bands", "2", "-outline-width", "5"); code != clicore.ExitOK {
		t.Fatalf("pack: exit %d\n%s%s", code, stdout, stderr)
	}
	out := filepath.Join(dir, "out")
	code, stdout, stderr := runToonCLI(t, "material", "-engine", "godot,unity-urp,unreal", "-toon-pack", pack, "-out-dir", out, "-json", glb)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\nstderr: %s\nstdout: %s", code, stderr, stdout)
	}
	var doc climesh.MaterialExportResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Toon == nil || doc.Toon.Parameters.Bands != 2 || doc.Toon.Parameters.OutlineWidth != 5 {
		t.Fatalf("toon = %+v", doc.Toon)
	}
	for _, m := range doc.Materials {
		if len(m.Assets) != 3 {
			t.Fatalf("%s: %d assets", m.Name, len(m.Assets))
		}
		for _, a := range m.Assets {
			if !strings.Contains(a.Shader, "KilnToon") && !strings.Contains(a.Shader, "kiln_toon") && a.Shader != toonshader.UnityShaderName {
				t.Errorf("%s %s: shader %s", m.Name, a.Target, a.Shader)
			}
			if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(strings.Split(a.File, "#")[0]))); err != nil {
				t.Error(err)
			}
		}
	}
	if code, _, stderr := runToonCLI(t, "material", "-engine", "godot", "-toon", "-out-dir", filepath.Join(dir, "default"), glb); code != clicore.ExitOK {
		t.Fatalf("default pack: exit %d: %s", code, stderr)
	}
	for _, args := range [][]string{
		{"material", "-toon", glb},
		{"material", "-engine", "unity-hdrp", "-toon", glb},
		{"material", "-engine", "godot,mtlx", "-toon", glb},
	} {
		if code, _, stderr := runToonCLI(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage; stderr=%s", args, code, stderr)
		}
	}
}

// nsgoShaderScene is a scene of a camera at (0, 0, dist) with a vertical field of view of 40 degrees looking at one 1 m sphere per material, spread along X by gap.
func nsgoShaderScene(dist, gap float64, materials ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "version: 4\nname: toon\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: %g\n        camera: {fov: 40, current: true}\n", dist)
	for i, m := range materials {
		fmt.Fprintf(&b, "      - id: ball%d\n        x: %g\n        mesh: sphere\n        material: %s\n", i, (float64(i)-float64(len(materials)-1)/2)*gap, m)
	}
	return b.String()
}

// nsgoShaderRender writes the scene in the project dir and renders it at 64x36 on the CPU.
func nsgoShaderRender(t *testing.T, dir, name, scene string) *image.RGBA {
	t.Helper()
	path := filepath.Join(dir, name+".scene.yaml")
	if err := os.WriteFile(path, []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, name+".png")
	if code, _, stderr := clitest1.RunCapture(t, "render", path, "-size", "64x36", "-device", "cpu", "-o", out); code != clicore.ExitOK {
		t.Fatalf("render %s: exit %d\n%s", name, code, stderr)
	}
	return clitest1.ReadPNG(t, out)
}

// nsgoSphereNormal is the normal of the 1 m sphere at the origin where the ray through pixel (x, y) of a 64x36 render from (0, 0, dist) with a vertical field of view of 40 degrees meets it, and whether it does.
func nsgoSphereNormal(x, y int, dist float64) ([3]float64, bool) {
	tan := math.Tan(20 * math.Pi / 180)
	d := [3]float64{((float64(x)+0.5)/64*2 - 1) * tan * 64 / 36, (1 - (float64(y)+0.5)/36*2) * tan, -1}
	l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	for i := range d {
		d[i] /= l
	}
	b := dist * d[2]
	disc := b*b - (dist*dist - 0.25)
	if disc < 0 {
		return [3]float64{}, false
	}
	s := -b - math.Sqrt(disc)
	return [3]float64{s * d[0] / 0.5, s * d[1] / 0.5, (dist + s*d[2]) / 0.5}, true
}

func nsgoLuma(c []uint8) float64 {
	return 0.2126*float64(c[0]) + 0.7152*float64(c[1]) + 0.0722*float64(c[2])
}

// nsgoEdit rewrites the material file at path with edit applied, as name beside it, and returns name's path from the project root.
func nsgoEdit(t *testing.T, dir, path, name string, edit func(*resource.Material)) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	m, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatal(err)
	}
	edit(m)
	if data, err = resource.Encode(m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

// TestShaderPackNSGo writes a crisp three-band pack with -engine nsgo inside an NSGo Game project and draws a sphere through each style of its WGSL materials on the CPU: the toon style draws the ramp's bands, brighter towards the light; the MatCap style draws the MatCap texel of each pixel's view-space normal, whatever the light; and the hatch style draws denser, darker strokes in shadow than in the light.
func TestShaderPackNSGo(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game.yaml"), []byte("name: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "toon")
	code, stdout, stderr := runToonCLI(t, "gen", "tex", "shader", "-type", "pack", "-out-dir", out, "-size", "128", "-bands", "3", "-softness", "0", "-engine", "nsgo", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\nstderr: %s\nstdout: %s", code, stderr, stdout)
	}
	var doc clirestored.ShaderResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if strings.Join(doc.Engines, ",") != "nsgo" {
		t.Fatalf("engines = %v", doc.Engines)
	}
	for _, f := range append([]string{toonshader.NSGoShader, toonshader.NSGoWhite}, toonshader.NSGoMaterials...) {
		p := filepath.Join(out, "nsgo", f)
		if !slices.Contains(doc.Files, p) {
			t.Errorf("files lacks %s", p)
		}
	}
	toonMat, matcapMat, hatchMat := "toon/nsgo/"+toonshader.NSGoMaterials[0], "toon/nsgo/"+toonshader.NSGoMaterials[1], "toon/nsgo/"+toonshader.NSGoMaterials[2]
	data, err := os.ReadFile(filepath.Join(out, "nsgo", toonshader.NSGoMaterials[0]))
	if err != nil {
		t.Fatal(err)
	}
	m, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatal(err)
	}
	if m.Shader != "toon/nsgo/"+toonshader.NSGoShader || m.Params.Textures["kiln_toon_ramp"].Path != "toon/toon_ramp.png" || m.Params.Textures["kiln_tam"].Path != "toon/tam.png" || m.Params.Scalars["kiln_bands"] != 3 {
		t.Fatalf("material = %+v", m)
	}

	// The three styles side by side, as NSGo Game draws them.
	trio := nsgoShaderRender(t, dir, "trio", nsgoShaderScene(3.2, 1.15, toonMat, matcapMat, hatchMat))
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests12", "testdata", "shader-pack-nsgo.png"), trio, clitest1.PixelTolerance)

	const dist = 1.8
	// interior lists the pixels of the sphere away from its silhouette, with their normals.
	type px struct {
		off int
		n   [3]float64
	}
	var interior []px
	for y := range 36 {
		for x := range 64 {
			if n, ok := nsgoSphereNormal(x, y, dist); ok && n[2] > 0.35 {
				interior = append(interior, px{trio.PixOffset(x, y), n})
			}
		}
	}
	if len(interior) < 300 {
		t.Fatalf("%d interior pixels", len(interior))
	}
	l := toonshader.NSGoDefaultLightDir
	ll := math.Sqrt(float64(l[0]*l[0] + l[1]*l[1] + l[2]*l[2]))
	ndl := func(n [3]float64) float64 {
		return (n[0]*float64(l[0]) + n[1]*float64(l[1]) + n[2]*float64(l[2])) / ll
	}

	// Toon, without the highlight and the rim: three flat colours cover the sphere, each brighter than the last towards the light.
	bandsMat := nsgoEdit(t, dir, toonMat, "bands.material.yaml", func(m *resource.Material) {
		m.Params.Scalars["kiln_rim_strength"] = 0
		m.Params.Scalars["kiln_specular_size"] = 0
	})
	toon := nsgoShaderRender(t, dir, "toon", nsgoShaderScene(dist, 0, bandsMat))
	counts := map[[3]uint8]int{}
	for _, p := range interior {
		counts[[3]uint8(toon.Pix[p.off:p.off+3])]++
	}
	var top [][3]uint8
	for c := range counts {
		top = append(top, c)
	}
	slices.SortFunc(top, func(a, b [3]uint8) int { return counts[b] - counts[a] })
	if len(top) < 3 {
		t.Fatalf("toon draws %d colours", len(top))
	}
	top = top[:3]
	near := func(a, b []uint8, tol int) bool {
		for k := range 3 {
			if d := int(a[k]) - int(b[k]); d < -tol || d > tol {
				return false
			}
		}
		return true
	}
	covered := 0
	for _, p := range interior {
		for _, c := range top {
			if near(toon.Pix[p.off:p.off+3], c[:], 6) {
				covered++
				break
			}
		}
	}
	if covered < len(interior)*85/100 {
		t.Errorf("the three most common colours %v cover %d of %d interior pixels", top, covered, len(interior))
	}
	slices.SortFunc(top, func(a, b [3]uint8) int { return int(nsgoLuma(a[:]) - nsgoLuma(b[:])) })
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			if near(top[i][:], top[j][:], 15) {
				t.Errorf("bands %v and %v are not distinct", top[i], top[j])
			}
		}
	}
	// Each band, darkest first, is lit more on average than the one before it.
	sumNdl, nBand := make([]float64, 3), make([]int, 3)
	for _, p := range interior {
		for i, c := range top {
			if near(toon.Pix[p.off:p.off+3], c[:], 6) {
				sumNdl[i] += ndl(p.n)
				nBand[i]++
				break
			}
		}
	}
	for i := 1; i < 3; i++ {
		if nBand[i-1] == 0 || nBand[i] == 0 || sumNdl[i]/float64(nBand[i]) <= sumNdl[i-1]/float64(nBand[i-1]) {
			t.Errorf("band %v (mean N·L over %d pixels) is not lit more than band %v: %v", top[i], nBand[i], top[i-1], sumNdl)
		}
	}

	// MatCap: each pixel is the MatCap texel at its view-space normal (the camera looks down -Z, so the world normal), and the light does not change it.
	matcap := nsgoShaderRender(t, dir, "matcap", nsgoShaderScene(dist, 0, matcapMat))
	moved := nsgoShaderRender(t, dir, "matcap-moved", nsgoShaderScene(dist, 0, nsgoEdit(t, dir, matcapMat, "moved.material.yaml", func(m *resource.Material) {
		m.Params.Vec3["kiln_light_direction"] = [3]float32{-0.7, -0.2, 0.3}
	})))
	if !bytes.Equal(matcap.Pix, moved.Pix) {
		t.Error("the MatCap style changes with the light")
	}
	mc := clitest1.ReadPNG(t, filepath.Join(out, "matcap.png"))
	size := mc.Bounds().Dx()
	texel := func(u, v float64) []uint8 {
		x, y := min(max(int(u*float64(size)), 0), size-1), min(max(int(v*float64(size)), 0), size-1)
		o := mc.PixOffset(x, y)
		return mc.Pix[o : o+3]
	}
	var errStraight, errFlipped float64
	for _, p := range interior {
		got := matcap.Pix[p.off : p.off+3]
		want := texel(p.n[0]*0.5+0.5, 0.5-p.n[1]*0.5)
		flipped := texel(p.n[0]*0.5+0.5, 0.5+p.n[1]*0.5)
		for k := range 3 {
			errStraight += math.Abs(float64(got[k]) - float64(want[k]))
			errFlipped += math.Abs(float64(got[k]) - float64(flipped[k]))
		}
	}
	errStraight /= float64(3 * len(interior))
	errFlipped /= float64(3 * len(interior))
	if errStraight > 6 || errFlipped < errStraight+4 {
		t.Errorf("MatCap pixels differ from the texel at their normal by %.2f on average, from the texel at the mirrored normal by %.2f", errStraight, errFlipped)
	}

	// Hatching: in shadow the strokes cover more of the surface and draw it darker than where the light falls.
	hatch := nsgoShaderRender(t, dir, "hatch", nsgoShaderScene(dist, 0, hatchMat))
	var litLuma, darkLuma, litInk, darkInk float64
	var nLit, nDark int
	for _, p := range interior {
		c := hatch.Pix[p.off : p.off+3]
		ink := 0.0
		if nsgoLuma(c) < 128 {
			ink = 1
		}
		switch d := ndl(p.n); {
		case d > 0.6:
			litLuma, litInk, nLit = litLuma+nsgoLuma(c), litInk+ink, nLit+1
		case d < 0:
			darkLuma, darkInk, nDark = darkLuma+nsgoLuma(c), darkInk+ink, nDark+1
		}
	}
	if nLit < 30 || nDark < 30 {
		t.Fatalf("%d lit and %d shadowed pixels", nLit, nDark)
	}
	litLuma, darkLuma, litInk, darkInk = litLuma/float64(nLit), darkLuma/float64(nDark), litInk/float64(nLit), darkInk/float64(nDark)
	if darkLuma > litLuma-60 || darkInk < litInk+0.3 {
		t.Errorf("hatching: lit luma %.1f ink %.2f, shadow luma %.1f ink %.2f", litLuma, litInk, darkLuma, darkInk)
	}
}
