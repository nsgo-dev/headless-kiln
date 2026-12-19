package clitests8

import (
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
