package clitests10

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func readVolumeMeta(t *testing.T, dir string) clispatial.SmokeVolumeMeta {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "volume.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta clispatial.SmokeVolumeMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	return meta
}

func readRawFloats(t *testing.T, path string) []float32 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]float32, len(data)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:]))
	}
	return out
}

func fileHash(t *testing.T, path string) [32]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(data)
}

// TestSmokesimVolume bakes a fire's volumes every other frame and checks volume.json, the frame count, the atlas against the raw floats and that the flipbook is the one baked without -volume.
func TestSmokesimVolume(t *testing.T) {
	dir := t.TempDir()
	vol := filepath.Join(dir, "vol")
	doc := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, "fire.png"), "-type", "both", "-volume", vol, "-volume-every", "2", "-volume-format", "slices-png,raw-float,raw-half", "-volume-velocity"))
	if v := doc.Volume; v == nil || v.Frames != 3 || v.Resolution != doc.Grid || v.Files != 3*4*3 || v.Meta != filepath.Join(vol, "volume.json") {
		t.Fatalf("volume report = %+v, grid %v", doc.Volume, doc.Grid)
	}
	meta := readVolumeMeta(t, vol)
	if meta.Version != 1 || meta.Frames != 3 || meta.FrameStep != 2 || meta.FrameRate != 12 || meta.Resolution != [3]int{8, 16, 8} || meta.SimResolution != meta.Resolution {
		t.Fatalf("volume.json = %+v", meta)
	}
	if meta.Bounds.Min != [3]float64{-0.5, 0, -0.5} || meta.Bounds.Max != [3]float64{0.5, 2, 0.5} || meta.CellSize != [3]float64{0.125, 0.125, 0.125} {
		t.Fatalf("bounds %+v, cell size %v", meta.Bounds, meta.CellSize)
	}
	if meta.Atlas == nil || meta.Atlas.Columns != 3 || meta.Atlas.Rows != 3 || meta.Atlas.TileWidth != 8 || meta.Atlas.TileHeight != 16 {
		t.Fatalf("atlas = %+v", meta.Atlas)
	}
	var names []string
	for _, c := range meta.Channels {
		names = append(names, c.Name)
	}
	if strings.Join(names, ",") != "density,temperature,flame,velocity" {
		t.Fatalf("channels = %v", names)
	}
	if len(meta.Engines) != 3 {
		t.Fatalf("engines = %+v", meta.Engines)
	}
	if u := meta.Engines[0]; u.Name != "unreal" || u.Units != "cm" || u.Bounds.Min != [3]float64{-50, -50, 0} || u.Bounds.Max != [3]float64{50, 50, 200} || u.UVW != [3]string{"+X", "-Z", "+Y"} {
		t.Fatalf("unreal = %+v", u)
	}
	if u := meta.Engines[1]; u.Name != "unity" || u.Bounds.Max != [3]float64{0.5, 2, 0.5} || u.UVW[0] != "-X" {
		t.Fatalf("unity = %+v", u)
	}
	if g := meta.Engines[2]; g.Name != "godot" || g.Bounds != meta.Bounds || g.UVW[1] != "-Y" {
		t.Fatalf("godot = %+v", g)
	}
	for _, c := range meta.Channels {
		for f, p := range c.Files {
			for n := range 4 {
				_, err := os.Stat(filepath.Join(vol, fmt.Sprintf(p, n)))
				if exists := err == nil; exists != (n < 3) {
					t.Fatalf("%s %s volume %d: exists = %v", c.Name, f, n, exists)
				}
			}
		}
	}

	// The atlas decodes back to the raw floats within half a quantisation step.
	den := meta.Channels[0]
	if den.Range == nil || !(den.Range[1] > 0) || den.Encoding == nil || den.Encoding.Offset != 0 {
		t.Fatalf("density channel = %+v", den)
	}
	for n := range 3 {
		raw := readRawFloats(t, filepath.Join(vol, fmt.Sprintf(den.Files["raw-float"], n)))
		f, err := os.Open(filepath.Join(vol, fmt.Sprintf(den.Files["slices-png"], n)))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		g, ok := img.(*image.Gray16)
		if !ok || g.Rect.Dx() != 24 || g.Rect.Dy() != 48 || len(raw) != 8*16*8 {
			t.Fatalf("atlas %T %v, %d raw values", img, img.Bounds(), len(raw))
		}
		var total float64
		for k := range 8 {
			for j := range 16 {
				for i := range 8 {
					want := float64(raw[i+8*(j+16*k)])
					total += want
					got := float64(g.Gray16At((k%3)*8+i, (k/3)*16+15-j).Y)*den.Encoding.Scale + den.Encoding.Offset
					if math.Abs(got-want) > den.Encoding.Scale/2+1e-7 {
						t.Fatalf("volume %d cell %d,%d,%d: atlas %v, raw %v", n, i, j, k, got, want)
					}
				}
			}
		}
		if n == 2 && !(total > 0) {
			t.Fatal("no density in the last volume")
		}
	}

	// -volume leaves the flipbook as it was.
	plain := filepath.Join(dir, "plain.png")
	pdoc := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(plain, "-type", "both"))
	if fileHash(t, plain) != fileHash(t, filepath.Join(dir, "fire.png")) || pdoc.PixelSHA256 != doc.PixelSHA256 || pdoc.Volume != nil {
		t.Fatal("-volume changed the flipbook")
	}
}

// TestSmokesimVolumeDownsampledKeepsDensity checks that -volume-res keeps the total density the simulation-resolution volume holds, and that volumes repeat byte for byte.
func TestSmokesimVolumeDownsampledKeepsDensity(t *testing.T) {
	dir := t.TempDir()
	run := func(name string, extra ...string) clispatial.SmokeVolumeMeta {
		vol := filepath.Join(dir, name)
		clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, name+".png"), append([]string{"-volume", vol, "-volume-format", "raw-float"}, extra...)...))
		return readVolumeMeta(t, vol)
	}
	full, _, coarse := run("full"), run("again"), run("coarse", "-volume-res", "6")
	if coarse.Resolution != [3]int{3, 6, 3} || coarse.SimResolution != [3]int{8, 16, 8} || coarse.CellSize != [3]float64{0.333333, 0.333333, 0.333333} || full.Frames != 5 {
		t.Fatalf("coarse %v of %v cell %v, %d full frames", coarse.Resolution, coarse.SimResolution, coarse.CellSize, full.Frames)
	}
	ratio := float64(8*16*8) / float64(3*6*3)
	for n := range full.Frames {
		for _, c := range []string{"density", "temperature"} {
			name := fmt.Sprintf("%s_%04d.raw", c, n)
			if fileHash(t, filepath.Join(dir, "full", name)) != fileHash(t, filepath.Join(dir, "again", name)) {
				t.Fatalf("%s differs between runs", name)
			}
			var sf, sc float64
			for _, x := range readRawFloats(t, filepath.Join(dir, "full", name)) {
				sf += float64(x)
			}
			for _, x := range readRawFloats(t, filepath.Join(dir, "coarse", name)) {
				sc += float64(x)
			}
			if math.Abs(sc*ratio-sf) > 1e-4*max(sf, 1) {
				t.Fatalf("%s: coarse sum %v x %v, full %v", name, sc, ratio, sf)
			}
		}
	}
}

// TestVectorfieldFromSmokesim bakes a smoke plume's velocity into engine fields at the volume's grid, from the directory and from one atlas.
func TestVectorfieldFromSmokesim(t *testing.T) {
	dir := t.TempDir()
	vol := filepath.Join(dir, "plume")
	clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, "plume.png"), "-volume", vol, "-volume-format", "slices-png,raw-float", "-volume-velocity"))
	raw := clitest3.RunVectorfield(t, "-from-smokesim", vol, "-format", "raw-float", "-preview", "none", "-o", filepath.Join(dir, "a"))
	if raw.Resolution != [3]int{8, 16, 8} || raw.Bounds.Max != [3]float64{0.5, 2, 0.5} || !(raw.MaxMagnitude > 0) {
		t.Fatalf("from directory: %+v", raw)
	}
	// The baked field holds the first volume's velocity exactly, in Kiln's frame.
	got := readRawFloats(t, filepath.Join(dir, "a", "field.raw"))
	want := readRawFloats(t, filepath.Join(vol, "velocity_0000.raw"))
	if len(got) != len(want) || !bytes.Equal(float32Bytes(got), float32Bytes(want)) {
		t.Fatal("field.raw is not the volume's first velocity")
	}
	fromAtlas := clitest3.RunVectorfield(t, "-from-smokesim", filepath.Join(vol, "velocity_0004.png"), "-format", "vf", "-normalize", "-strength", "2", "-preview", "none", "-o", filepath.Join(dir, "b"))
	if fromAtlas.Resolution != raw.Resolution || math.Abs(fromAtlas.MaxMagnitude-2) > 1e-5 {
		t.Fatalf("from atlas: %+v", fromAtlas)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"vectorfield", "-from-smokesim", vol, "-curl", "1"}, nil, &stdout, &stderr); code != clicore.ExitUsage || !strings.Contains(stderr.String(), "-curl") {
		t.Fatalf("-from-smokesim with -curl: exit %d, %s", code, stderr.String())
	}
	noVel := filepath.Join(dir, "novel")
	clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, "novel.png"), "-volume", noVel))
	if code := cliassetgraph.Run([]string{"vectorfield", "-from-smokesim", noVel}, nil, &stdout, &stderr); code == clicore.ExitOK || !strings.Contains(stderr.String(), "-volume-velocity") {
		t.Fatalf("-from-smokesim without velocity: exit %d, %s", code, stderr.String())
	}
}

func float32Bytes(v []float32) []byte {
	b := make([]byte, 0, 4*len(v))
	for _, x := range v {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(x))
	}
	return b
}

func TestSmokesimVolumeUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "s.png")
	vol := filepath.Join(dir, "v")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"smokesim", "-o", out, "-volume-every", "2"}, "need -volume"},
		{[]string{"smokesim", "-o", out, "-volume", vol, "-volume-every", "0"}, "-volume-every"},
		{[]string{"smokesim", "-o", out, "-volume", vol, "-volume-format", "nanovdb"}, "-volume-format"},
		{[]string{"smokesim", "-o", out, "-resolution", "16", "-volume", vol, "-volume-res", "17"}, "-volume-res"},
		{[]string{"smokesim", "-o", out, "-resolution", "128", "-frames", "1024", "-volume", vol}, "raise -volume-every"},
	} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%v: exit=%d stderr=%q, want usage error with %q", tc.args, code, stderr.String(), tc.want)
		}
	}
}

// TestSmokesimVolumeVDB checks that -volume-format vdb writes one file a volume with every channel, the same bytes each time.
func TestSmokesimVolumeVDB(t *testing.T) {
	dir := t.TempDir()
	bake := func(name string) (string, []byte) {
		vol := filepath.Join(dir, name)
		doc := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, name+".png"), "-type", "both", "-volume", vol, "-volume-every", "2", "-volume-format", "vdb", "-volume-velocity"))
		if v := doc.Volume; v == nil || v.Frames != 3 || v.Files != 3 {
			t.Fatalf("volume report = %+v", doc.Volume)
		}
		data, err := os.ReadFile(filepath.Join(vol, "volume_0002.vdb"))
		if err != nil {
			t.Fatal(err)
		}
		return vol, data
	}
	vol, data := bake("a")
	if _, again := bake("b"); !bytes.Equal(data, again) {
		t.Error("the same fire gave another .vdb")
	}
	if !bytes.HasPrefix(data, []byte(" BDV")) {
		t.Errorf("the file starts with %q", data[:8])
	}
	for _, grid := range []string{"density", "temperature", "flame", "velocity"} {
		if !bytes.Contains(data, []byte("\x00\x00\x00"+grid+"\x1a\x00\x00\x00Tree_")) {
			t.Errorf("no grid %s", grid)
		}
	}
	meta := readVolumeMeta(t, vol)
	if meta.Atlas != nil || len(meta.Channels) != 4 {
		t.Errorf("volume.json = %+v", meta)
	}
	for _, c := range meta.Channels {
		if c.Files["vdb"] != "volume_%04d.vdb" || c.Encoding != nil {
			t.Errorf("channel %s = %+v", c.Name, c)
		}
	}
}
