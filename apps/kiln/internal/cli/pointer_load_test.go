package cli

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
)

// pointerTestGLB writes matanimTestGLB keyed by matanim into clip Idle: emissive strength 0 to 4, the Torch light's intensity 5 to 1 and the Cam camera's yfov 0.8 to 0.4 over the second.
func pointerTestGLB(t *testing.T, dir string) string {
	t.Helper()
	in, out := filepath.Join(dir, "rune.glb"), filepath.Join(dir, "lit.glb")
	matanimTestGLB(t, in)
	code, stdout, stderr := runCapture(t, "matanim", in, "-clip", "Idle", "-o", out,
		"-key", "material:Rune.emissiveStrength = 0:0; 1:4",
		"-key", "light:Torch.intensity = 0:5; 1:1",
		"-key", "camera:Cam.yfov = 0:0.8; 1:0.4")
	if code != ExitOK {
		t.Fatalf("matanim: %d %s %s", code, stdout, stderr)
	}
	return out
}

// pointerDiags returns the diagnostics that note KHR_animation_pointer channels Kiln cannot play.
func pointerDiags(ds []diag.Diagnostic) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, d := range ds {
		if d.Code == diag.CodeModelDroppedContent && strings.Contains(d.Message, "KHR_animation_pointer") {
			out = append(out, d)
		}
	}
	return out
}

// TestPointerChannelGLBLoads checks that matanim output loads in inspect, check and frames with one info note for the light channel an imported model without its lights cannot play, and that a model without pointer channels gets none.
func TestPointerChannelGLBLoads(t *testing.T) {
	dir := t.TempDir()
	glb := pointerTestGLB(t, dir)
	plain := filepath.Join(dir, "rune.glb")
	for _, cmd := range []string{"inspect", "check"} {
		for _, file := range []string{glb, plain} {
			code, stdout, stderr := runCapture(t, cmd, file, "-json")
			if code != ExitOK {
				t.Fatalf("%s %s: exit %d\n%s\n%s", cmd, filepath.Base(file), code, stdout, stderr)
			}
			var doc struct {
				Diagnostics []diag.Diagnostic `json:"diagnostics"`
			}
			decodeOne(t, stdout, &doc)
			if diag.HasErrors(doc.Diagnostics) {
				t.Fatalf("%s %s: %+v", cmd, filepath.Base(file), doc.Diagnostics)
			}
			want := 0
			if file == glb {
				want = 1
			}
			if got := pointerDiags(doc.Diagnostics); len(got) != want || (want == 1 && got[0].Severity != diag.Info) {
				t.Errorf("%s %s: pointer notes %+v, want %d info", cmd, filepath.Base(file), got, want)
			}
		}
	}

	// frames on the imported model plays the emissive strength: frame 1 at t=0 has none, frame 2 at t=0.5 glows orange.
	cut := filepath.Join(dir, "glow.cutscene.yaml")
	writeFile(t, cut, "version: 2\nkind: timeline\nlength: 1s\ntracks:\n  - kind: animation\n    target: lit\n    clips:\n      - {start: 0s, duration: 1s, gltfClip: Idle}\n")
	fdir := filepath.Join(dir, "frames")
	code, stdout, stderr := runCapture(t, "frames", glb, "-anim", cut, "-fps", "2", "-size", tinySize, "-device", "cpu", "-o", fdir, "-json")
	if code != ExitOK {
		t.Fatalf("frames: exit %d\n%s\n%s", code, stdout, stderr)
	}
	files := frameFiles(t, fdir)
	if len(files) != 2 {
		t.Fatalf("frames wrote %v, want 2", files)
	}
	sum := func(f string) (r, g int) {
		img := readPNG(t, filepath.Join(fdir, f))
		for p := 0; p+3 < len(img.Pix); p += 4 {
			r += int(img.Pix[p])
			g += int(img.Pix[p+1])
		}
		return r, g
	}
	r1, g1 := sum(files[0])
	r2, g2 := sum(files[1])
	if r2 <= r1+100 || g2 <= g1 {
		t.Errorf("red %d -> %d, green %d -> %d: want the frame at t=0.5 brighter in red and green from the keyed emissive", r1, r2, g1, g2)
	}
}

// TestPointerChannelsPose checks the material, light and camera state a cutscene poses from the pointer channels of a model used by two objects, the note given only for the object that cannot play them all, and Reset.
func TestPointerChannelsPose(t *testing.T) {
	dir := t.TempDir()
	pointerTestGLB(t, dir)
	scenePath := filepath.Join(dir, "two.scene.yaml")
	writeFile(t, scenePath, "version: 4\nname: two\nlayers:\n  - name: main\n    objects:\n      - id: a\n        model: lit.glb\n        modelLights: true\n      - id: b\n        x: 2\n        model: lit.glb\n")
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("load: %v %+v", err, ds)
	}
	if got := pointerDiags(ds); len(got) != 1 || got[0].Object != "b" || !strings.Contains(got[0].Message, "kiln plays 2 of them") {
		t.Fatalf("pointer notes %+v, want one on b, which has no model lights, saying two of three play", got)
	}
	cut := filepath.Join(dir, "a.cutscene.yaml")
	writeFile(t, cut, "version: 2\nkind: timeline\nlength: 1s\ntracks:\n  - kind: animation\n    target: a\n    clips:\n      - {start: 0s, duration: 1s, gltfClip: Idle}\n")
	clip, ads, err := animimport.Load(cut, sc, animimport.Options{FPS: 2})
	if err != nil || clip == nil || diag.HasErrors(ads) {
		t.Fatalf("anim: %v %+v", err, ads)
	}
	emissive := func(id string) [3]float32 {
		for _, d := range sc.Built.Drawables {
			if d.Object == id && len(d.Parts) == 1 {
				e := d.Parts[0].Material.Emissive
				return [3]float32{e.X, e.Y, e.Z}
			}
		}
		t.Fatalf("no drawable for %s", id)
		return [3]float32{}
	}
	intensity := func() float32 {
		for _, l := range sc.Built.Lights {
			if l.Object == "a" && l.Doc.Intensity != nil {
				return *l.Doc.Intensity
			}
		}
		t.Fatal("no light on a")
		return 0
	}
	fov := func() float32 {
		for _, c := range sc.Built.Cameras {
			if c.Object == "a/Cam" && c.Doc.FOV != nil {
				return *c.Doc.FOV
			}
		}
		t.Fatal("no camera a/Cam")
		return 0
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-4 }
	rest := emissive("a")
	if rest != [3]float32{1, 0.5, 0} || !near(intensity(), 5) {
		t.Fatalf("rest emissive %v intensity %v", rest, intensity())
	}
	clip.Pose(500 * time.Millisecond)
	if e := emissive("a"); !near(e[0], 2) || !near(e[1], 1) || e[2] != 0 {
		t.Errorf("emissive at 0.5s %v, want strength 2 on (1, 0.5, 0)", e)
	}
	if !near(intensity(), 3) {
		t.Errorf("light intensity at 0.5s %v, want 3", intensity())
	}
	if want := float32(0.6 * 180 / math.Pi); !near(fov(), want) {
		t.Errorf("camera fov at 0.5s %v, want %v", fov(), want)
	}
	if e := emissive("b"); e != rest {
		t.Errorf("b, which the cutscene does not play, has emissive %v, want %v", e, rest)
	}
	clip.Pose(0)
	if e := emissive("a"); e != [3]float32{} {
		t.Errorf("emissive at 0s %v, want none", e)
	}
	clip.Reset()
	if e := emissive("a"); e != rest || !near(intensity(), 5) {
		t.Errorf("after Reset emissive %v intensity %v, want the model's own", e, intensity())
	}
}

// TestPointerChannelsExportWarns checks that a .glb export, whose writer cannot carry pointer channels, warns about each model clip that had them and writes a file that loads.
func TestPointerChannelsExportWarns(t *testing.T) {
	dir := t.TempDir()
	pointerTestGLB(t, dir)
	scenePath := filepath.Join(dir, "one.scene.yaml")
	writeFile(t, scenePath, "version: 4\nname: one\nlayers:\n  - name: main\n    objects:\n      - id: lit\n        model: lit.glb\n")
	out := filepath.Join(dir, "again.glb")
	code, stdout, stderr := runCapture(t, "export", scenePath, "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc struct {
		Diagnostics []diag.Diagnostic `json:"diagnostics"`
	}
	decodeOne(t, stdout, &doc)
	var warned []diag.Diagnostic
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeExportAnimDropped && strings.Contains(d.Message, "KHR_animation_pointer") {
			warned = append(warned, d)
		}
	}
	if len(warned) != 1 || warned[0].Severity != diag.Warning || !strings.Contains(warned[0].Message, `"Idle"`) || !strings.Contains(warned[0].Message, "3 KHR_animation_pointer channels") {
		t.Fatalf("export warnings %+v, want one for clip Idle's 3 channels", warned)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"pointer"`) {
		t.Error("the export still holds pointer channels")
	}
	var js struct {
		Animations []struct {
			Name string `json:"name"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(data[20:20+int(uint32(data[12])|uint32(data[13])<<8|uint32(data[14])<<16|uint32(data[15])<<24)], &js); err != nil || len(js.Animations) != 1 || js.Animations[0].Name != "Idle" {
		t.Errorf("export animations %+v (%v), want the node clip Idle kept", js.Animations, err)
	}
}
