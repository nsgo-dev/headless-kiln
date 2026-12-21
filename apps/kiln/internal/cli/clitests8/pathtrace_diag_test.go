package clitests8

import (
	"bytes"
	"image"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// pathtraceScene writes a scene with a brushed gold ball, a glass ball, a vertex-colored felt floor, an area light and a depth-of-field camera: -renderer pathtrace draws the metal, the glass, the vertex colors, the floor's sheen and subsurface and the area light as the rasterizer does, including anisotropy and depth of field.
func pathtraceScene(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"materials/gold.material.yaml":  "type: material\nversion: 1\nname: Gold\nbaseColor: '#ffc356'\nmetallic: 1\nroughness: 0.3\nanisotropy:\n  strength: 0.6\n",
		"materials/glass.material.yaml": "type: material\nversion: 1\nname: Glass\nbaseColor: '#ffffff'\ntransmission: 1\nior: 1.5\nroughness: 0.05\n",
		"bob.animation.yaml":            "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: rotY\n    keys: [{time: 0, value: 0}, {time: 1, value: 1}]\n",
		"pt.cutscene.yaml":              "version: 2\nkind: timeline\nscene: pt.scene.yaml\nlength: 250ms\ntracks:\n  - id: bob\n    kind: animation\n    target: gold\n    clips:\n      - start: 0s\n        duration: 250ms\n        animation: bob.animation.yaml\n",
		"materials/clay.material.yaml":  "type: material\nversion: 1\nname: Clay\nbaseColor: '#b0b0b0'\nroughness: 0.8\nvertexColors: true\nsheen: {strength: 0.3}\nsubsurface: {amount: 0.1}\n",
		"pt.scene.yaml": `version: 4
name: Pathtrace limits
layers:
  - name: main
    objects:
      - id: cam
        "y": 1
        posZ: 4
        rotX: -0.2
        camera:
          fov: 45
          current: true
          dof:
            focusDistance: 4
            maxBlur: 6
      - id: panel
        "y": 3
        rotX: -1.57
        light:
          kind: area
          intensity: 30
          size: [2, 2]
      - id: floor
        scaleX: 4
        scaleZ: 4
        mesh: plane
        material: materials/clay.material.yaml
      - id: gold
        x: -0.6
        "y": 0.5
        mesh: sphere
        material: materials/gold.material.yaml
      - id: glass
        x: 0.6
        "y": 0.5
        mesh: sphere
        material: materials/glass.material.yaml
`,
	}
	for name, data := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "pt.scene.yaml")
}

// pathtraceFindings returns the unrendered-field warnings of ds by field.
func pathtraceFindings(ds []diag.Diagnostic) map[string]diag.Diagnostic {
	out := map[string]diag.Diagnostic{}
	for _, d := range ds {
		if d.Code == diag.CodeUnrenderedField && d.Stage == diag.StageRender {
			out[d.Field] = d
		}
	}
	return out
}

func TestPathtraceDiagnosticsCLI(t *testing.T) {
	sc := pathtraceScene(t)

	code, stdout, stderr := clitest1.RunCapture(t, "render", sc, "-renderer", "pathtrace", "-spp", "1", "-bounces", "0", "-size", "16x9", "-o", filepath.Join(t.TempDir(), "pt.png"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render -renderer pathtrace: exit %d, stderr=%s", code, stderr)
	}
	var doc climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &doc)
	got := pathtraceFindings(doc.Diagnostics)
	if len(got) > 0 {
		t.Errorf("unexpected pathtrace diagnostics: %v", got)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "render", sc, "-size", "16x9", "-o", filepath.Join(t.TempDir(), "raster.png"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render: exit %d, stderr=%s", code, stderr)
	}
	var rdoc climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &rdoc)
	if got := pathtraceFindings(rdoc.Diagnostics); len(got) != 0 {
		t.Errorf("raster render has path tracer warnings: %+v", got)
	}

	// frames reports them once for the sequence.
	fdir := t.TempDir()
	code, stdout, stderr = clitest1.RunCapture(t, "frames", sc, "-renderer", "pathtrace", "-spp", "1", "-bounces", "0", "-size", "16x9", "-anim", filepath.Join(filepath.Dir(sc), "pt.cutscene.yaml"), "-fps", "4", "-o", fdir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("frames -renderer pathtrace: exit %d, stderr=%s", code, stderr)
	}
	var fdoc cliassemble3.FramesResult
	clitest1.DecodeOne(t, stdout, &fdoc)
	if got := pathtraceFindings(fdoc.Diagnostics); len(got) != 0 {
		t.Errorf("frames pathtrace warnings = %v, want %d", slices.Collect(maps.Keys(got)), 0)
	}
}

func TestPathtraceDiagnosticsMaterialCLI(t *testing.T) {
	sc := pathtraceScene(t)
	gold := filepath.Join(filepath.Dir(sc), "materials", "gold.material.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "material", gold, "-renderer", "pathtrace", "-spp", "1", "-bounces", "0", "-size", "16x16", "-o", filepath.Join(t.TempDir(), "m.png"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("material -renderer pathtrace: exit %d, stderr=%s", code, stderr)
	}
	var doc climesh.MaterialResult
	clitest1.DecodeOne(t, stdout, &doc)
	got := pathtraceFindings(doc.Diagnostics)
	if len(got) != 0 {
		t.Errorf("unexpected pathtrace material warnings: %v", got)
	}
}

func TestPathtraceDiagnosticsBatchCLI(t *testing.T) {
	sc := pathtraceScene(t)
	dir := filepath.Dir(sc)
	man := filepath.Join(dir, "jobs.yaml")
	out := t.TempDir()
	data := "scene: pt.scene.yaml\nsize: 16x9\njobs:\n  - name: traced\n    renderer: pathtrace\n    spp: 1\n    o: " + filepath.ToSlash(filepath.Join(out, "traced.png")) + "\n  - name: raster\n    o: " + filepath.ToSlash(filepath.Join(out, "raster.png")) + "\n"
	if err := os.WriteFile(man, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "batch", man, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("batch: exit %d, stderr=%s", code, stderr)
	}
	var doc clidraw.BatchResult
	clitest1.DecodeOne(t, stdout, &doc)
	got := pathtraceFindings(doc.Diagnostics)
	if len(got) != 0 {
		t.Errorf("batch pathtrace warnings = %v, want none", slices.Collect(maps.Keys(got)))
	}

}

func TestPathtraceFocusAndHighlights(t *testing.T) {
	sc := pathtraceScene(t)
	out := filepath.Join(t.TempDir(), "frame.png")
	frame := func() string {
		t.Helper()
		if code, _, stderr := clitest1.RunCapture(t, "render", sc, "-device", "cpu", "-renderer", "pathtrace", "-size", "48x27", "-spp", "8", "-o", out); code != clicore.ExitOK {
			t.Fatal(stderr)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	change := func(file, before, after string) {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		clitest1.WriteTestFile(t, file, strings.Replace(string(data), before, after, 1))
	}
	original := frame()
	change(sc, "maxBlur: 6", "maxBlur: 0")
	sharp := frame()
	if original == sharp {
		t.Fatal("changing camera aperture did not change the render")
	}
	change(filepath.Join(filepath.Dir(sc), "materials", "gold.material.yaml"), "strength: 0.6", "strength: 0")
	if sharp == frame() {
		t.Fatal("changing brushed material did not change the render")
	}
}

func TestPathtraceAdaptive(t *testing.T) {
	sc := pathtraceScene(t)
	dir := filepath.Dir(sc)
	out := t.TempDir()
	check := func(total uint64, passes uint64) {
		t.Helper()
		if total < 16*16*24*passes || total > 16*16*48*passes {
			t.Fatalf("unexpected sample count %d for %d passes", total, passes)
		}
	}
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: %d %s %s", args, code, stdout, stderr)
		}
		return stdout
	}
	base := []string{"-renderer", "pathtrace", "-spp", "48", "-adaptive", "0.05", "-size", "16x16", "-json"}
	var r climesh.RenderResult
	clitest1.DecodeOne(t, run(append([]string{"render", sc, "-o", filepath.Join(out, "r.png")}, base...)...), &r)
	check(r.SamplesTraced, 1)
	if r.AdaptiveError != 0.05 || r.SPP != 48 {
		t.Fatalf("wrong settings %+v", r)
	}
	var transparent climesh.RenderResult
	clitest1.DecodeOne(t, run(append([]string{"render", clitest1.SpinScene, "-transparent", "-o", filepath.Join(out, "alpha.png")}, base...)...), &transparent)
	check(transparent.SamplesTraced, 2)
	var mat climesh.MaterialResult
	clitest1.DecodeOne(t, run(append([]string{"material", filepath.Join(dir, "materials", "gold.material.yaml"), "-o", filepath.Join(out, "mat.png")}, base...)...), &mat)
	check(mat.SamplesTraced, 1)
	var f cliassemble3.FramesResult
	clitest1.DecodeOne(t, run(append([]string{"frames", sc, "-anim", filepath.Join(dir, "pt.cutscene.yaml"), "-fps", "4", "-o", filepath.Join(out, "frames")}, base...)...), &f)
	if f.Manifest == nil || f.Manifest.AdaptiveError != 0.05 || len(f.Manifest.Rendered) == 0 {
		t.Fatal("missing adaptive frame metadata")
	}
	for _, frame := range f.Manifest.Rendered {
		check(frame.SamplesTraced, 1)
	}
	job := filepath.Join(dir, "adaptive.yaml")
	if err := os.WriteFile(job, []byte("scene: pt.scene.yaml\nsize: 16x16\njobs:\n  - name: traced\n    renderer: pathtrace\n    spp: 48\n    adaptive: 0.05\n    o: "+filepath.ToSlash(filepath.Join(out, "job.png"))+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	var batch clidraw.BatchResult
	clitest1.DecodeOne(t, run("batch", job, "-json"), &batch)
	if len(batch.Jobs) != 1 || batch.Jobs[0].AdaptiveError != 0.05 {
		t.Fatal("missing adaptive batch result")
	}
	check(batch.Jobs[0].SamplesTraced, 1)
	for _, v := range []string{"-0.1", "1.01", "NaN", "+Inf"} {
		code, _, stderr := clitest1.RunCapture(t, "render", sc, "-renderer", "pathtrace", "-adaptive", v, "-o", filepath.Join(out, "bad.png"))
		if code != clicore.ExitUsage || !strings.Contains(stderr, "-adaptive") {
			t.Fatalf("adaptive %s: exit %d %s", v, code, stderr)
		}
	}
}

// causticScene writes an amber glass ball hanging 0.5 m over a grey floor under a point light, which the ball focuses to a spot on the floor.
func causticScene(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "materials"), 0o755); err != nil {
		t.Fatal(err)
	}
	clitest1.WriteTestFile(t, filepath.Join(dir, "materials", "glass.material.yaml"), "type: material\nversion: 1\nname: Glass\nbaseColor: '#ffa040'\ntransmission: 1\nior: 1.5\nroughness: 0\n")
	clitest1.WriteTestFile(t, filepath.Join(dir, "materials", "floor.material.yaml"), "type: material\nversion: 1\nname: Floor\nbaseColor: '#c8c8c8'\nroughness: 0.9\n")
	return clitest1.WriteTestFile(t, filepath.Join(dir, "caustic.scene.yaml"), `version: 4
name: Caustic
environment:
  ambientIntensity: 0.05
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.5
        posZ: 3.4
        rotX: -0.36
        camera:
          fov: 42
          current: true
      - {id: lamp, "y": 3.5, light: {kind: point, intensity: 40, range: 20, shadows: true}}
      - {id: floor, scaleX: 4, scaleZ: 4, mesh: plane, material: materials/floor.material.yaml}
      - {id: ball, "y": 1, mesh: sphere, material: materials/glass.material.yaml}
`)
}

// TestPathtraceCaustics renders the glass ball's shadow without and with -transmissive-shadows and -caustics: off it is lit only by the ambient light and bounces and keeps the default render's bytes, with -transmissive-shadows amber, with -caustics amber around a focus brighter than the open floor, the same bytes on every run.
func TestPathtraceCaustics(t *testing.T) {
	sc := causticScene(t)
	dir := t.TempDir()
	render := func(name string, flags ...string) (*image.RGBA, []byte, climesh.RenderResult) {
		t.Helper()
		out := filepath.Join(dir, name+".png")
		args := append([]string{"render", sc, "-device", "cpu", "-renderer", "pathtrace", "-spp", "16", "-size", "64x36", "-o", out, "-json"}, flags...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d %s", flags, code, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return clitest1.ReadPNG(t, out), data, doc
	}
	base, baseBytes, baseDoc := render("base")
	_, offBytes, _ := render("off", "-caustics=false", "-transmissive-shadows=false")
	if !bytes.Equal(baseBytes, offBytes) {
		t.Error("-caustics=false -transmissive-shadows=false changed the render")
	}
	if baseDoc.Caustics || baseDoc.TransmissiveShadows {
		t.Errorf("default render reports caustics %v, transmissive shadows %v", baseDoc.Caustics, baseDoc.TransmissiveShadows)
	}
	tinted, _, tintedDoc := render("tinted", "-transmissive-shadows")
	if tintedDoc.Caustics || !tintedDoc.TransmissiveShadows {
		t.Errorf("-transmissive-shadows reports caustics %v, transmissive shadows %v", tintedDoc.Caustics, tintedDoc.TransmissiveShadows)
	}
	caustic, causticBytes, causticDoc := render("caustic", "-caustics")
	if !causticDoc.Caustics || !causticDoc.TransmissiveShadows {
		t.Errorf("-caustics reports caustics %v, transmissive shadows %v", causticDoc.Caustics, causticDoc.TransmissiveShadows)
	}
	if _, again, _ := render("again", "-caustics"); !bytes.Equal(causticBytes, again) {
		t.Error("two -caustics renders differ")
	}

	lum := func(c color.RGBA) float64 { return 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B) }
	// The open floor at the bottom centre is lit straight by the lamp; the ball's shadow is the floor between the ball and the camera that the default render leaves dark, clear of the background beside the floor.
	open := lum(base.RGBAAt(32, 34))
	type stats struct{ r, b, lum, peak float64 }
	var off, ts, on stats
	n := 0
	for y := 16; y < 28; y++ {
		for x := 16; x < 48; x++ {
			if lum(base.RGBAAt(x, y)) > 0.3*open {
				continue
			}
			n++
			for _, s := range []struct {
				img *image.RGBA
				st  *stats
			}{{base, &off}, {tinted, &ts}, {caustic, &on}} {
				c := s.img.RGBAAt(x, y)
				s.st.r += float64(c.R)
				s.st.b += float64(c.B)
				s.st.lum += lum(c)
				s.st.peak = max(s.st.peak, lum(c))
			}
		}
	}
	if n < 40 {
		t.Fatalf("shadow covers %d pixels, want at least 40", n)
	}
	t.Logf("open floor %.0f; shadow of %d px: off %+v, transmissive %+v, caustics %+v", open, n, off, ts, on)
	if ts.lum < 2*off.lum || ts.r < 1.5*ts.b {
		t.Errorf("-transmissive-shadows shadow: luminance %.0f (off %.0f), red %.0f, blue %.0f; want a lit amber shadow", ts.lum, off.lum, ts.r, ts.b)
	}
	if on.lum < 1.5*off.lum || on.r < 1.5*on.b {
		t.Errorf("-caustics shadow: luminance %.0f (off %.0f), red %.0f, blue %.0f; want a lit amber shadow", on.lum, off.lum, on.r, on.b)
	}
	if on.peak < 1.2*open || on.peak < 1.5*ts.peak {
		t.Errorf("-caustics peak %.0f, want a focus brighter than the open floor %.0f and the -transmissive-shadows peak %.0f", on.peak, open, ts.peak)
	}

	for _, flag := range []string{"-caustics", "-transmissive-shadows"} {
		code, _, stderr := clitest1.RunCapture(t, "render", sc, flag, "-o", filepath.Join(dir, "raster.png"))
		if code != clicore.ExitUsage || !strings.Contains(stderr, flag+" needs -renderer pathtrace") {
			t.Errorf("%s with the raster renderer: exit %d %s", flag, code, stderr)
		}
	}
}

// TestPathtraceSubsurfaceWalk renders a wax ball lit only from behind: -subsurface-walk carries the light through it to the side the camera sees, the same bytes on every run, -subsurface-anisotropy changes the walk, and without the flag the render keeps the default bytes.
func TestPathtraceSubsurfaceWalk(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "materials"), 0o755); err != nil {
		t.Fatal(err)
	}
	clitest1.WriteTestFile(t, filepath.Join(dir, "materials", "wax.material.yaml"), "type: material\nversion: 1\nname: Wax\nbaseColor: '#f2d8c4'\nroughness: 0.6\nsubsurface: {amount: 1, color: '#ff5030', radius: 0.4}\n")
	sc := clitest1.WriteTestFile(t, filepath.Join(dir, "backlit.scene.yaml"), `version: 4
name: Backlit
environment:
  ambientIntensity: 0.02
layers:
  - name: main
    objects:
      - id: cam
        "y": 0.5
        posZ: 2.4
        camera:
          fov: 40
          current: true
      - {id: lamp, "y": 0.6, posZ: -1.2, light: {kind: point, intensity: 30, range: 20, shadows: true}}
      - {id: ball, "y": 0.5, mesh: sphere, material: materials/wax.material.yaml}
`)
	render := func(name string, flags ...string) (*image.RGBA, []byte, climesh.RenderResult) {
		t.Helper()
		out := filepath.Join(dir, name+".png")
		args := append([]string{"render", sc, "-device", "cpu", "-renderer", "pathtrace", "-spp", "16", "-size", "64x36", "-o", out, "-json"}, flags...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d %s", flags, code, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return clitest1.ReadPNG(t, out), data, doc
	}
	base, baseBytes, baseDoc := render("base")
	if _, off, _ := render("off", "-subsurface-walk=false"); !bytes.Equal(baseBytes, off) {
		t.Error("-subsurface-walk=false changed the render")
	}
	walk, walkBytes, walkDoc := render("walk", "-subsurface-walk")
	if baseDoc.SubsurfaceWalk || !walkDoc.SubsurfaceWalk {
		t.Errorf("subsurfaceWalk reported %v without the flag and %v with it", baseDoc.SubsurfaceWalk, walkDoc.SubsurfaceWalk)
	}
	if _, again, _ := render("again", "-subsurface-walk"); !bytes.Equal(walkBytes, again) {
		t.Error("two -subsurface-walk renders differ")
	}
	if _, forward, doc := render("forward", "-subsurface-walk", "-subsurface-anisotropy", "0.8"); bytes.Equal(walkBytes, forward) || doc.SubsurfaceAnisotropy != 0.8 {
		t.Errorf("-subsurface-anisotropy 0.8 kept the render or reported %v", doc.SubsurfaceAnisotropy)
	}

	// The ball's middle faces the camera, away from the lamp behind it.
	mean := func(img *image.RGBA) float64 {
		sum := 0.0
		for y := 14; y < 23; y++ {
			for x := 28; x < 37; x++ {
				c := img.RGBAAt(x, y)
				sum += 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
			}
		}
		return sum / 81
	}
	t.Logf("ball middle: default %.1f, walk %.1f", mean(base), mean(walk))
	if mean(walk) < 2.5*mean(base) {
		t.Errorf("ball middle %.1f with -subsurface-walk, %.1f without; want the walk to carry the back light through", mean(walk), mean(base))
	}

	for _, tc := range []struct{ args []string }{
		{[]string{"-subsurface-walk"}},
		{[]string{"-renderer", "pathtrace", "-subsurface-anisotropy", "0.5"}},
		{[]string{"-renderer", "pathtrace", "-subsurface-walk", "-subsurface-anisotropy", "1"}},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"render", sc, "-o", filepath.Join(dir, "bad.png")}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, "-subsurface-") {
			t.Errorf("%v: exit %d %s", tc.args, code, stderr)
		}
	}
}
