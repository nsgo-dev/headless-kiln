package clitests3

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/alembic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func runClothSimJSON(t *testing.T, args ...string) clirestored.ClothSimResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"clothsim"}, append(args, "-json")...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("clothsim %v: exit %d: %s %s", args, code, stderr.String(), stdout.String())
	}
	var res clirestored.ClothSimResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	if res.Stats == nil {
		t.Fatalf("no stats: %s", stdout.String())
	}
	return res
}

// TestClothSimCLIPinModesFromClothbake covers the pin modes clothbake had: vcolor pins the painted vertices, auto picks vcolor when the input is painted and top when it is not, and bottom pins the lowest row.
func TestClothSimCLIPinModesFromClothbake(t *testing.T) {
	dir := t.TempDir()
	painted, plain := filepath.Join(dir, "painted.glb"), filepath.Join(dir, "plain.glb")
	clitest1.WriteClothSheetTestGLB(t, painted, true)
	clitest1.WriteClothSheetTestGLB(t, plain, false)
	for _, tc := range []struct {
		in, pin, want string
	}{
		{painted, "vcolor", "vcolor"},
		{painted, "auto", "vcolor"},
		{plain, "auto", "top"},
		{plain, "bottom", "bottom"},
	} {
		out := filepath.Join(dir, tc.pin+"-"+filepath.Base(tc.in))
		res := runClothSimJSON(t, tc.in, "-pin", tc.pin, "-frames", "8", "-o", out)
		if res.Stats.Pin != tc.want || res.Stats.PinnedParticles != 6 {
			t.Fatalf("%s -pin %s: pin %q with %d pinned, want %q with 6", filepath.Base(tc.in), tc.pin, res.Stats.Pin, res.Stats.PinnedParticles, tc.want)
		}
		// Pinned vertices keep their rest position in the static drape: vcolor the left edge (x 0), bottom the lowest row (y 0).
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("gltf.Load: %v", err)
		}
		pos := doc.Meshes[0].Primitives[0].Positions
		atRest := 0
		for _, p := range pos {
			switch tc.want {
			case "vcolor":
				if p.X == 0 {
					atRest++
				}
			case "bottom":
				if p.Y == 0 {
					atRest++
				}
			case "top":
				if p.Y == 1 {
					atRest++
				}
			}
		}
		if atRest < 6 {
			t.Fatalf("%s -pin %s: %d vertices stayed on the pinned edge, want at least 6", filepath.Base(tc.in), tc.pin, atRest)
		}
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"clothsim", plain, "-pin", "vcolor", "-o", filepath.Join(dir, "bad.glb")}, strings.NewReader(""), &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("-pin vcolor accepted an unpainted mesh")
	}
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"clothsim", "-pin", "vcolor", "-o", filepath.Join(dir, "bad.glb")}, strings.NewReader(""), &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("-pin vcolor accepted a preset sheet")
	}
}

// TestClothSimCLIWarmup checks that -warmup settles the cloth before the first captured frame, which -warmup 0, the default, leaves at rest.
func TestClothSimCLIWarmup(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "flag.glb")
	clitest1.WriteClothSheetTestGLB(t, in, false)
	args := []string{in, "-pin", "left", "-wind", "3.5,0,1", "-animate", "-frames", "6", "-seed", "11"}
	cold := runClothSimJSON(t, append(args, "-o", filepath.Join(dir, "cold.glb"))...)
	warm := runClothSimJSON(t, append(args, "-warmup", "6", "-o", filepath.Join(dir, "warm.glb"))...)
	if cold.Stats.Warmup != 0 || warm.Stats.Warmup != 6 {
		t.Fatalf("warmup stats %d and %d, want 0 and 6", cold.Stats.Warmup, warm.Stats.Warmup)
	}
	a, _ := os.ReadFile(filepath.Join(dir, "cold.glb"))
	b, _ := os.ReadFile(filepath.Join(dir, "warm.glb"))
	if len(a) == 0 || bytes.Equal(a, b) {
		t.Fatal("-warmup 6 wrote the same animation as no warm-up")
	}
	// The cloth node is named after the output, so the rerun writes the same name into another directory.
	rerun := filepath.Join(dir, "rerun", "warm.glb")
	again := runClothSimJSON(t, append(args, "-warmup", "6", "-o", rerun)...)
	c, _ := os.ReadFile(rerun)
	if again.Stats.Warmup != 6 || !bytes.Equal(b, c) {
		t.Fatal("-warmup reruns differ")
	}
}

// TestClothSimCLIFormatsFromClothbake writes the animation as a soft VAT bundle, an Alembic cache and a simbones skinned mesh, each with the frame count of the simulation, and turns -animate on for them.
func TestClothSimCLIFormatsFromClothbake(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "banner.glb")
	clitest1.WriteClothSheetTestGLB(t, in, true)
	args := []string{in, "-pin", "auto", "-wind", "2.5,0,0.8", "-frames", "8", "-fps", "24", "-warmup", "4"}

	outDir := filepath.Join(dir, "vat-out")
	vat := runClothSimJSON(t, append(args, "-loop", "-format", "vat", "-out-dir", outDir)...)
	if vat.Format != "vat" || vat.VAT == nil || vat.OutDir != outDir || !vat.Stats.Animated {
		t.Fatalf("vat result %+v", vat)
	}
	if vat.VAT.Mode != sceneclothproxy.VATModeSoft || vat.VAT.FrameCount != 8 || vat.VAT.FPS != 24 || vat.VAT.VertexCount != 36 || len(vat.VAT.Clips) != 1 || !vat.VAT.Clips[0].Loop {
		t.Fatalf("vat metadata %+v", vat.VAT)
	}
	metaBytes, err := os.ReadFile(filepath.Join(outDir, "vat.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta sceneclothproxy.VATMetadata
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		t.Fatalf("decode vat.json: %v", err)
	}
	if meta.FrameCount != 8 || vat.MetadataFile != filepath.Join(outDir, "vat.json") {
		t.Fatalf("vat.json %+v at %s", meta, vat.MetadataFile)
	}
	for _, name := range []string{meta.MeshFile, meta.PosTexture, meta.NormTexture} {
		if st, err := os.Stat(filepath.Join(outDir, name)); err != nil || st.Size() == 0 {
			t.Fatalf("bundle file %q: %v", name, err)
		}
	}

	abcPath := filepath.Join(dir, "banner.abc")
	abc := runClothSimJSON(t, append(args, "-format", "abc", "-o", abcPath)...)
	if abc.Format != "abc" || abc.Alembic == nil || abc.Alembic.Frames != 8 || abc.Alembic.FPS != 24 {
		t.Fatalf("abc result %+v", abc.Alembic)
	}
	abcData, err := os.ReadFile(abcPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := alembic.Read(abcData); err != nil {
		t.Fatalf("alembic.Read: %v", err)
	}

	sbPath := filepath.Join(dir, "sb.glb")
	sb := runClothSimJSON(t, append(args, "-simbones", "3", "-o", sbPath)...)
	if sb.SimBones == nil || sb.SimBones.Bones != 3 || sb.SimBones.Frames != 8 {
		t.Fatalf("simbones %+v", sb.SimBones)
	}
	data, err := os.ReadFile(sbPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) < 3 {
		t.Fatalf("simbones output has %d skins", len(doc.Skins))
	}
}

func TestClothSimCLIBakeUsageErrors(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"-format", "morph", "-o", "a.glb"},
		{"-format", "vat"},
		{"-format", "vat", "-out-dir", dir, "-o", "a.glb"},
		{"-format", "abc", "-o", "a.glb"},
		{"-out-dir", dir, "-o", "a.glb"},
		{"-format", "vat", "-out-dir", dir, "-simbones", "4"},
		{"-simbones", "-1", "-o", "a.glb"},
		{"-warmup", "-1", "-o", "a.glb"},
		{"-warmup", "601", "-o", "a.glb"},
		{"-clip", "walk", "-o", "a.glb"},
		{"-pin-joint", "Root", "-o", "a.glb"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"clothsim"}, args...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("clothsim %v: exit %d, want usage: %s", args, code, stderr.String())
		}
	}
}

// TestClothSimCLIDevice holds -device to the CPU solver where NSGo Game's GPU cloth cannot run: auto falls back and says why, and gpu with wind is a usage error. internal/cli's tests link no GPU, so auto falls back without wind too and must write the cpu's bytes.
func TestClothSimCLIDevice(t *testing.T) {
	dir := t.TempDir()
	// The output's stem names the cloth's node, so both runs write curtain.glb.
	cpuOut, autoOut := filepath.Join(dir, "cpu", "curtain.glb"), filepath.Join(dir, "auto", "curtain.glb")
	for _, d := range []string{filepath.Dir(cpuOut), filepath.Dir(autoOut)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cpu := runClothSimJSON(t, "-preset", "curtain", "-resolution", "8,8", "-frames", "6", "-device", "cpu", "-o", cpuOut)
	if cpu.Device != "cpu" || cpu.DeviceFallback != "" {
		t.Fatalf("-device cpu: device %q, fallback %q", cpu.Device, cpu.DeviceFallback)
	}
	auto := runClothSimJSON(t, "-preset", "curtain", "-resolution", "8,8", "-frames", "6", "-device", "auto", "-o", autoOut)
	if auto.Device != "cpu" || auto.DeviceFallback == "" {
		t.Fatalf("-device auto without a GPU: device %q, fallback %q", auto.Device, auto.DeviceFallback)
	}
	a, err := os.ReadFile(cpuOut)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(autoOut)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("-device auto without a GPU wrote other bytes than -device cpu")
	}
	wind := runClothSimJSON(t, "-preset", "flag", "-resolution", "8,8", "-frames", "6", "-wind", "3,0,0", "-device", "auto", "-o", filepath.Join(dir, "wind.glb"))
	if wind.Device != "cpu" || !strings.Contains(wind.DeviceFallback, "aerodynamic wind") {
		t.Fatalf("-device auto -wind: device %q, fallback %q", wind.Device, wind.DeviceFallback)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"clothsim", "-preset", "flag", "-wind", "3,0,0", "-device", "gpu", "-o", filepath.Join(dir, "gpu.glb")}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage || !strings.Contains(stderr.String(), "aerodynamic wind") {
		t.Fatalf("-device gpu -wind: exit %d, stderr %q", code, stderr.String())
	}
}
