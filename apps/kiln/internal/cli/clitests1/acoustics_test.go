package clitests1

import (
	"bytes"
	"encoding/json"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/acoustics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// acousticsLevel is the two rooms of TestPortalCLISceneYAMLAndOutputs: 0.5 m walls, floor and ceiling round [0, 10] x [0, 3.5] x [0, 5], split by a 1 m partition at x 4.5 to 5.5 with a doorway 2 m wide (z 1.5 to 3.5) and 2 m tall (y 0.5 to 2.5). Each room's air is 4 x 2.5 x 4 m. The floor is carpeted, and a crate with a dynamic body stays out.
var acousticsLevel = strings.Join([]string{
	"version: 4",
	"name: two_rooms",
	"layers:",
	"  - name: main",
	"    objects:",
	"      - {id: floor, mesh: box, x: 5, \"y\": 0.25, posZ: 2.5, scaleX: 10, scaleY: 0.5, scaleZ: 5, material: carpet.material.yaml}",
	"      - {id: ceiling, mesh: box, x: 5, \"y\": 3.25, posZ: 2.5, scaleX: 10, scaleY: 0.5, scaleZ: 5, material: concrete.material.yaml}",
	"      - {id: wall_west, mesh: box, x: 0.25, \"y\": 1.75, posZ: 2.5, scaleX: 0.5, scaleY: 2.5, scaleZ: 5, material: concrete.material.yaml}",
	"      - {id: wall_east, mesh: box, x: 9.75, \"y\": 1.75, posZ: 2.5, scaleX: 0.5, scaleY: 2.5, scaleZ: 5, material: concrete.material.yaml}",
	"      - {id: wall_north, mesh: box, x: 5, \"y\": 1.75, posZ: 0.25, scaleX: 9, scaleY: 2.5, scaleZ: 0.5, material: concrete.material.yaml}",
	"      - {id: wall_south, mesh: box, x: 5, \"y\": 1.75, posZ: 4.75, scaleX: 9, scaleY: 2.5, scaleZ: 0.5, material: concrete.material.yaml}",
	"      - {id: part_north, mesh: box, x: 5, \"y\": 1.75, posZ: 1.0, scaleX: 1.0, scaleY: 2.5, scaleZ: 1.0, material: concrete.material.yaml}",
	"      - {id: part_south, mesh: box, x: 5, \"y\": 1.75, posZ: 4.0, scaleX: 1.0, scaleY: 2.5, scaleZ: 1.0, material: concrete.material.yaml}",
	"      - {id: part_lintel, mesh: box, x: 5, \"y\": 2.75, posZ: 2.5, scaleX: 1.0, scaleY: 0.5, scaleZ: 2.0, material: concrete.material.yaml}",
	"      - id: crate",
	"        mesh: box",
	"        x: 2",
	"        \"y\": 1",
	"        posZ: 2",
	"        components:",
	"          body3d:",
	"            kind: dynamic",
	"",
}, "\n")

func TestAcousticsCLI(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"level.scene.yaml":       acousticsLevel,
		"carpet.material.yaml":   "type: material\nversion: 1\nname: Carpet\nbaseColor: '#803030'\n",
		"concrete.material.yaml": "type: material\nversion: 1\nname: Concrete\nbaseColor: '#909090'\n",
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"acoustics", filepath.Join(dir, "level.scene.yaml"), "-engine", "steamaudio,wwise,godot,unity,unreal", "-out-dir", out, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s\n%s", code, stderr.String(), stdout.String())
	}
	var doc struct {
		acoustics.Level
		OK    bool     `json:"ok"`
		Files []string `json:"files"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || !doc.Enclosed || len(doc.Rooms) != 2 || len(doc.Portals) != 1 {
		t.Fatalf("ok %v, enclosed %v, %d rooms, %d portals; want two rooms and a portal\n%s", doc.OK, doc.Enclosed, len(doc.Rooms), len(doc.Portals), stdout.String())
	}
	if len(doc.Skipped) != 1 || doc.Skipped[0].Object != "crate" {
		t.Errorf("skipped %+v, want the crate", doc.Skipped)
	}
	p := doc.Portals[0]
	if math.Abs(p.Width-2) > 0.1 || math.Abs(p.Height-2) > 0.1 {
		t.Errorf("portal %.2f x %.2f m, want 2 x 2", p.Width, p.Height)
	}
	for _, r := range doc.Rooms {
		// 40 m³ of room and half of the doorway's 2 x 2 x 1 m tunnel, up to the portal in its middle.
		if math.Abs(r.Volume-42) > 1 {
			t.Errorf("%s volume %.2f m³, want 42", r.Name, r.Volume)
		}
		if len(r.Materials) == 0 || r.Materials[0].Preset != "concrete" || !strings.Contains(stdout.String(), `"preset": "carpet"`) {
			t.Errorf("%s materials %+v, want concrete walls and a carpet floor", r.Name, r.Materials)
		}
		if !(r.RT60[1] > 0.1 && r.RT60[1] < 5) {
			t.Errorf("%s mid RT60 %v s, want a room's", r.Name, r.RT60[1])
		}
	}
	want := []string{
		"level.acoustics.json", "level.acoustics.glb", "level.acoustics-debug.glb",
		"level.steamaudio.json", "level.steamaudio.obj", "level.steamaudio.mtl", "level.wwise.json",
		"level.acoustics.tscn", "level.acoustics_bus_layout.tres",
		"level.acoustics.unity.json", "level.acoustics.unity.cs", "level.acoustics.unreal.json", "level.acoustics.unreal.py",
	}
	if len(doc.Files) != len(want) {
		t.Errorf("files %v, want %v", doc.Files, want)
	}
	for _, name := range want {
		if info, err := os.Stat(filepath.Join(out, name)); err != nil || info.Size() == 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"level.acoustics.glb", "level.acoustics-debug.glb"} {
		sc, ds, _, err := clispatial.LoadModelFile(filepath.Join(out, name), clicore.ModelVars{})
		if err != nil || len(sceneclothedit3.WorldMeshes(sc)) == 0 {
			t.Errorf("%s does not load: %v %v", name, err, ds)
		}
	}
}

func TestAcousticsCLIUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"acoustics"},
		{"acoustics", "a.glb", "-engine", "fmod"},
		{"acoustics", "a.glb", "-material-map", "Wall*=velvet"},
		{"acoustics", "a.glb", "-max-error", "0"},
		{"acoustics", "a.glb", "-cell-size", "-1"},
		{"acoustics", "a.glb", "-min-portal-width", "3", "-max-portal-width", "1"},
		{"acoustics", "a.glb", "-asset-root", "x"},
		{"acoustics", "a.glb", "-ir-order", "3"},
		{"acoustics", "a.glb", "-seed", "3"},
		{"acoustics", "a.glb", "-ir", "ir", "-ir-channels", "3"},
		{"acoustics", "a.glb", "-ir", "ir", "-ir-order", "-1"},
		{"acoustics", "a.glb", "-ir", "ir", "-ir-rate", "8000"},
		{"acoustics", "a.glb", "-ir", "ir", "-ir-bits", "32"},
		{"acoustics", "a.glb", "-ir", "ir", "-ir-seconds", "-1"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage; stderr %s", args, code, stderr.String())
		}
	}
}

// TestAcousticsCLIImpulseResponses writes a stereo 24-bit impulse response per room of the two-room level to a directory beside the output one, whose late tails decay at the rooms' RT60, named by the JSON and the engine files.
func TestAcousticsCLIImpulseResponses(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"level.scene.yaml":       acousticsLevel,
		"carpet.material.yaml":   "type: material\nversion: 1\nname: Carpet\nbaseColor: '#803030'\n",
		"concrete.material.yaml": "type: material\nversion: 1\nname: Concrete\nbaseColor: '#909090'\n",
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, irDir := filepath.Join(dir, "out"), filepath.Join(dir, "ir")
	run := func() (string, []byte) {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"acoustics", filepath.Join(dir, "level.scene.yaml"), "-engine", "wwise,godot,unity,unreal", "-out-dir", out, "-ir", irDir, "-ir-order", "6", "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("exit %d: %s\n%s", code, stderr.String(), stdout.String())
		}
		wav, err := os.ReadFile(filepath.Join(irDir, "level.room_0.ir.wav"))
		if err != nil {
			t.Fatal(err)
		}
		return stdout.String(), wav
	}
	stdout, first := run()
	var doc struct {
		acoustics.Level
		OK    bool     `json:"ok"`
		Files []string `json:"files"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if !doc.OK || len(doc.Rooms) != 2 {
		t.Fatalf("ok %v with %d rooms\n%s", doc.OK, len(doc.Rooms), stdout)
	}
	for _, r := range doc.Rooms {
		ir := r.IR
		if ir == nil {
			t.Fatalf("%s has no impulse response", r.Name)
		}
		want := "../ir/level." + r.Name + ".ir.wav"
		if ir.File != want || !slices.Contains(doc.Files, filepath.Join(irDir, "level."+r.Name+".ir.wav")) {
			t.Errorf("%s impulse response %q, want %q in the files %v", r.Name, ir.File, want, doc.Files)
		}
		if ir.Channels != 2 || ir.Bits != 24 || ir.SampleRate != 48000 || ir.Order != 6 || ir.Reflections < 6 {
			t.Errorf("%s impulse response %+v", r.Name, ir)
		}
		for b := range 3 {
			if math.Abs(ir.RT60[b]-r.RT60[b]) > 0.1*r.RT60[b] {
				t.Errorf("%s band %d: impulse response RT60 %v s, room %v s", r.Name, b, ir.RT60[b], r.RT60[b])
			}
		}
		data, err := os.ReadFile(filepath.Join(irDir, "level."+r.Name+".ir.wav"))
		if err != nil {
			t.Fatal(err)
		}
		buf, err := audioconv.DecodeWAV(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if buf.Channels != 2 || data[34] != 24 || math.Abs(float64(buf.Frames())/48000-ir.Seconds) > 1e-4 {
			t.Errorf("%s WAV: %d channels, %d bits, %d frames for %v s", r.Name, buf.Channels, data[34], buf.Frames(), ir.Seconds)
		}
		if math.Abs(ir.Seconds-1.5*max(r.RT60[0], r.RT60[1], r.RT60[2])) > 0.001 {
			t.Errorf("%s impulse response %v s, want 1.5 times the longest RT60 %v", r.Name, ir.Seconds, r.RT60)
		}
	}
	for _, name := range []string{"level.wwise.json", "level.acoustics.tscn", "level.acoustics.unity.json", "level.acoustics.unreal.json", "level.acoustics.json"} {
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range doc.Rooms {
			if !strings.Contains(string(data), r.IR.File) {
				t.Errorf("%s does not name %s", name, r.IR.File)
			}
		}
	}
	if _, again := run(); !bytes.Equal(first, again) {
		t.Error("a second run wrote a different impulse response")
	}
	var stdout2, stderr2 bytes.Buffer
	code := cliassetgraph.Run([]string{"acoustics", filepath.Join(dir, "level.scene.yaml"), "-out-dir", out, "-ir", irDir, "-ir-channels", "1", "-ir-bits", "16", "-ir-seconds", "0.5", "-seed", "9"}, nil, &stdout2, &stderr2)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr2.String())
	}
	if !strings.Contains(stdout2.String(), "impulse response ../ir/level.room_0.ir.wav: RT60") {
		t.Errorf("text output does not report the impulse response:\n%s", stdout2.String())
	}
	data, err := os.ReadFile(filepath.Join(irDir, "level.room_0.ir.wav"))
	if err != nil {
		t.Fatal(err)
	}
	if buf, err := audioconv.DecodeWAV(bytes.NewReader(data)); err != nil || buf.Channels != 1 || data[34] != 16 || buf.Frames() != 24000 {
		t.Errorf("mono 16-bit 0.5 s WAV: %v, header %v", err, data[20:36])
	}
}
