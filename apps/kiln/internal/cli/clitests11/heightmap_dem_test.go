package clitests11

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"golang.org/x/image/tiff"
)

// The DEM fixture: 9x7 samples of 16-bit values spanning 0 to 65535, written as a 16-bit PNG, an Unreal .r16 and an Esri ASCII grid of 500 + value/100 metres with 2 m cells, so the ASCII relief is 655.35 m and its footprint 16 x 12 m.
const (
	demCols, demRows = 9, 7
	demBase          = 500.0
	demRelief        = 655.35
	demCell          = 2.0
)

func demSample(x, y int) uint16 {
	switch {
	case x == 0 && y == 0:
		return 0
	case x == demCols-1 && y == demRows-1:
		return 65535
	}
	v := 0.5 + 0.3*math.Sin(float64(x)*0.9) + 0.15*math.Cos(float64(y)*1.3+float64(x)*0.4)
	return uint16(math.Round(min(max(v, 0), 1) * 65535))
}

func demHeight(x, y int) float64 { return demBase + float64(demSample(x, y))/100 }

// writeDEMFixtures writes the fixture as h.png, h.r16 and h.asc in dir.
func writeDEMFixtures(t *testing.T, dir string) (pngPath, r16Path, ascPath string) {
	t.Helper()
	img := image.NewGray16(image.Rect(0, 0, demCols, demRows))
	raw := make([]byte, 0, 2*demCols*demRows)
	var asc strings.Builder
	fmt.Fprintf(&asc, "ncols %d\nnrows %d\nxllcorner 350000\nyllcorner 5600000\ncellsize %g\nNODATA_value -9999\n", demCols, demRows, demCell)
	for y := range demRows {
		for x := range demCols {
			v := demSample(x, y)
			img.SetGray16(x, y, color.Gray16{Y: v})
			raw = binary.LittleEndian.AppendUint16(raw, v)
			if x > 0 {
				asc.WriteByte(' ')
			}
			fmt.Fprintf(&asc, "%.2f", demHeight(x, y))
		}
		asc.WriteByte('\n')
	}
	pngPath, r16Path, ascPath = filepath.Join(dir, "h.png"), filepath.Join(dir, "h.r16"), filepath.Join(dir, "h.asc")
	if err := mediaexr.WritePNG(pngPath, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r16Path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ascPath, []byte(asc.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return pngPath, r16Path, ascPath
}

// runKilnJSON runs a kiln command with -json, fails the test unless it succeeds, and decodes its result into doc.
func runKilnJSON(t *testing.T, doc any, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append(args, "-json"), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln %s exited %d; stderr=%s stdout=%s", strings.Join(args, " "), code, stderr.String(), stdout.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
}

// glbPositions returns the vertex positions of every part of a GLB file, in order.
func glbPositions(t *testing.T, path string) [][3]float64 {
	t.Helper()
	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(path)), filepath.Base(path), scenecore2.ImportOptions{})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	var out [][3]float64
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			for _, v := range p.Mesh.Positions {
				out = append(out, [3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
			}
		}
	}
	return out
}

func assertSamePositions(t *testing.T, label string, got, want [][3]float64, tol float64) {
	t.Helper()
	if len(got) != len(want) || len(got) == 0 {
		t.Fatalf("%s: %d positions, want %d", label, len(got), len(want))
	}
	for i := range got {
		for a := range 3 {
			if math.Abs(got[i][a]-want[i][a]) > tol {
				t.Fatalf("%s: position %d = %v, want %v", label, i, got[i], want[i])
			}
		}
	}
}

// assertDEMSource checks the heightmapSource of the fixture read from the ASCII grid.
func assertDEMSource(t *testing.T, src *sceneterraingen.TerrainHeightSource) {
	t.Helper()
	if src == nil || src.Format != "asc" || src.Resolution != [2]int{demCols, demRows} || !src.Metric || src.MinHeight != demBase || math.Abs(src.MaxHeight-demBase-demRelief) > 1e-6 {
		t.Fatalf("heightmapSource = %+v", src)
	}
	if len(src.CellSize) != 2 || src.CellSize[0] != demCell || src.CellSize[1] != demCell {
		t.Fatalf("heightmapSource cell size = %v", src.CellSize)
	}
}

// assertBadHeightmapRes checks that a command rejects -heightmap-res values that are malformed, not positive, or given for a file that is not RAW.
func assertBadHeightmapRes(t *testing.T, r16, png string, args ...string) {
	t.Helper()
	for _, c := range []struct{ path, res, want string }{
		{r16, "9x", "-heightmap-res"},
		{r16, "0x7", "must be positive"},
		{png, "9x7", "applies to .r16, .raw and .r32"},
	} {
		var stdout, stderr bytes.Buffer
		full := append(append([]string{}, args...), "-heightmap-res", c.res, "-heightmap", c.path)
		code := cliassetgraph.Run(full, nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), c.want) {
			t.Fatalf("%s -heightmap-res %q on %q: exit %d, stderr %q", args[0], c.res, c.path, code, stderr.String())
		}
	}
}

// TestMeshGridCLIFromDEM: an .r16 displaces a grid exactly as the same 16-bit PNG does, and an Esri ASCII grid sets the height scale to its relief and the footprint to its cell size, its lowest sample at -base-y.
func TestMeshGridCLIFromDEM(t *testing.T) {
	dir := t.TempDir()
	png, r16, asc := writeDEMFixtures(t, dir)
	type result struct {
		Width, Depth    float64
		MinY, MaxY      float64
		UsedHeightmap   bool
		HeightmapSource *sceneterraingen.TerrainHeightSource
	}
	grid := func(name, hm string, extra ...string) (result, [][3]float64) {
		t.Helper()
		out := filepath.Join(dir, name+".glb")
		var doc result
		runKilnJSON(t, &doc, append([]string{"gen", "mesh", "grid", "-o", out, "-heightmap", hm, "-segs-x", "16", "-segs-z", "12"}, extra...)...)
		return doc, glbPositions(t, out)
	}

	pngDoc, pngPos := grid("png", png, "-width", "16", "-depth", "12", "-height-scale", "655.35", "-base-y", "3")
	if pngDoc.HeightmapSource != nil {
		t.Fatalf("PNG reported heightmapSource %+v", pngDoc.HeightmapSource)
	}
	r16Doc, r16Pos := grid("r16", r16, "-heightmap-res", "9x7", "-width", "16", "-depth", "12", "-height-scale", "655.35", "-base-y", "3")
	if src := r16Doc.HeightmapSource; src == nil || src.Format != "r16" || src.Metric || src.MinHeight != 0 || src.MaxHeight != 1 {
		t.Fatalf("r16 heightmapSource = %+v", src)
	}
	assertSamePositions(t, "r16 vs PNG", r16Pos, pngPos, 1e-4)

	ascDoc, ascPos := grid("asc", asc, "-base-y", "3")
	assertDEMSource(t, ascDoc.HeightmapSource)
	if !ascDoc.UsedHeightmap || ascDoc.Width != 16 || ascDoc.Depth != 12 || math.Abs(ascDoc.MinY-3) > 1e-4 || math.Abs(ascDoc.MaxY-3-demRelief) > 1e-3 {
		t.Fatalf("asc grid = %+v", ascDoc)
	}
	assertSamePositions(t, "asc vs PNG", ascPos, pngPos, 1e-3)

	// With one segment per cell, each vertex sits on a sample at its height above the lowest one.
	_, cellPos := grid("cells", asc, "-segs-x", "8", "-segs-z", "6")
	for y := range demRows {
		for x := range demCols {
			p := cellPos[y*demCols+x]
			if math.Abs(p[0]-(float64(x)*demCell-8)) > 1e-4 || math.Abs(p[2]-(float64(y)*demCell-6)) > 1e-4 || math.Abs(p[1]-(demHeight(x, y)-demBase)) > 1e-3 {
				t.Fatalf("vertex %d,%d = %v, want height %v", x, y, p, demHeight(x, y)-demBase)
			}
		}
	}

	over, _ := grid("over", asc, "-width", "40", "-height-scale", "10")
	if over.Width != 40 || over.Depth != 12 || math.Abs(over.MaxY-10) > 1e-4 {
		t.Fatalf("explicit -width and -height-scale ignored: %+v", over)
	}

	assertBadHeightmapRes(t, r16, png, "gen", "mesh", "grid", "-o", filepath.Join(dir, "bad.glb"))
}

// TestShrinkwrapCLIFromDEM: draping onto an .r16 matches the same 16-bit PNG, and an Esri ASCII grid drapes in metres over its own footprint, centred at the origin.
func TestShrinkwrapCLIFromDEM(t *testing.T) {
	dir := t.TempDir()
	png, r16, asc := writeDEMFixtures(t, dir)
	flat := filepath.Join(dir, "flat.glb")
	var flatDoc struct{ Vertices int }
	runKilnJSON(t, &flatDoc, "gen", "mesh", "grid", "-o", flat, "-width", "16", "-depth", "12", "-segs-x", "8", "-segs-z", "6")

	type result struct {
		VerticesWrapped int
		HeightmapSource *sceneterraingen.TerrainHeightSource
	}
	wrap := func(name, hm string, extra ...string) (result, [][3]float64) {
		t.Helper()
		out := filepath.Join(dir, name+".glb")
		var doc result
		runKilnJSON(t, &doc, append([]string{"shrinkwrap", flat, hm, "-o", out, "-offset", "0"}, extra...)...)
		return doc, glbPositions(t, out)
	}

	pngDoc, pngPos := wrap("png", png, "-terrain-height", "655.35")
	if pngDoc.HeightmapSource != nil || pngDoc.VerticesWrapped != flatDoc.Vertices {
		t.Fatalf("PNG wrap = %+v, want %d vertices wrapped", pngDoc, flatDoc.Vertices)
	}
	r16Doc, r16Pos := wrap("r16", r16, "-heightmap-res", "9x7", "-terrain-height", "655.35")
	if src := r16Doc.HeightmapSource; src == nil || src.Format != "r16" || src.Metric {
		t.Fatalf("r16 heightmapSource = %+v", src)
	}
	assertSamePositions(t, "r16 vs PNG", r16Pos, pngPos, 1e-4)

	ascDoc, ascPos := wrap("asc", asc)
	assertDEMSource(t, ascDoc.HeightmapSource)
	assertSamePositions(t, "asc vs PNG", ascPos, pngPos, 1e-3)
	for y := range demRows {
		for x := range demCols {
			if p := ascPos[y*demCols+x]; math.Abs(p[1]-(demHeight(x, y)-demBase)) > 1e-3 {
				t.Fatalf("vertex %d,%d = %v, want height %v", x, y, p, demHeight(x, y)-demBase)
			}
		}
	}

	// An explicit -terrain-size spans both axes, as it does for a PNG.
	_, half := wrap("half", asc, "-terrain-size", "32", "-terrain-height", "10")
	_, halfPNG := wrap("halfpng", png, "-terrain-size", "32", "-terrain-height", "10")
	assertSamePositions(t, "-terrain-size override", half, halfPNG, 1e-4)

	for _, c := range []struct{ path, res, want string }{
		{r16, "9x", "-heightmap-res"},
		{r16, "0x7", "must be positive"},
		{png, "9x7", "applies to .r16, .raw and .r32"},
	} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"shrinkwrap", flat, c.path, "-o", filepath.Join(dir, "bad.glb"), "-heightmap-res", c.res}, nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), c.want) {
			t.Fatalf("shrinkwrap -heightmap-res %q on %q: exit %d, stderr %q", c.res, c.path, code, stderr.String())
		}
	}
}

// TestSplatCLIFromDEM: an .r16 gives the same splatmap as the same 16-bit PNG, and an Esri ASCII grid derives the height scale from its relief over its cell size, giving what the PNG gives at that scale.
func TestSplatCLIFromDEM(t *testing.T) {
	dir := t.TempDir()
	png, r16, asc := writeDEMFixtures(t, dir)
	type result struct {
		Width, Height   int
		TerrainStats    struct{ MeanAltitude, MeanSlope, MeanConcavity float64 }
		HeightmapSource *sceneterraingen.TerrainHeightSource
	}
	splat := func(name, hm string, extra ...string) (result, *image.NRGBA) {
		t.Helper()
		out := filepath.Join(dir, name)
		var doc result
		runKilnJSON(t, &doc, append([]string{"splat", "-heightmap", hm, "-out-dir", out}, extra...)...)
		f, err := os.Open(filepath.Join(out, "splatmap.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		n, ok := img.(*image.NRGBA)
		if !ok {
			b := img.Bounds()
			n = image.NewNRGBA(b)
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					n.Set(x, y, img.At(x, y))
				}
			}
		}
		return doc, n
	}
	same := func(label string, a, b *image.NRGBA, da, db result) {
		t.Helper()
		if a.Bounds() != b.Bounds() {
			t.Fatalf("%s: bounds %v vs %v", label, a.Bounds(), b.Bounds())
		}
		for i := range a.Pix {
			if d := int(a.Pix[i]) - int(b.Pix[i]); d < -1 || d > 1 {
				t.Fatalf("%s: splatmap byte %d = %d, want %d", label, i, a.Pix[i], b.Pix[i])
			}
		}
		sa, sb := da.TerrainStats, db.TerrainStats
		if math.Abs(sa.MeanAltitude-sb.MeanAltitude) > 1e-6 || math.Abs(sa.MeanSlope-sb.MeanSlope) > 1e-6 || math.Abs(sa.MeanConcavity-sb.MeanConcavity) > 1e-6 {
			t.Fatalf("%s: terrain stats %+v, want %+v", label, sa, sb)
		}
	}

	scale := fmt.Sprint(demRelief / demCell)
	pngDoc, pngImg := splat("png", png, "-height-scale", scale)
	if pngDoc.HeightmapSource != nil {
		t.Fatalf("PNG reported heightmapSource %+v", pngDoc.HeightmapSource)
	}
	r16Doc, r16Img := splat("r16", r16, "-heightmap-res", "9x7", "-height-scale", scale)
	if src := r16Doc.HeightmapSource; src == nil || src.Format != "r16" || r16Doc.Width != demCols || r16Doc.Height != demRows {
		t.Fatalf("r16 splat = %+v", r16Doc)
	}
	same("r16 vs PNG", r16Img, pngImg, r16Doc, pngDoc)

	ascDoc, ascImg := splat("asc", asc)
	assertDEMSource(t, ascDoc.HeightmapSource)
	same("asc vs PNG", ascImg, pngImg, ascDoc, pngDoc)

	// An explicit -height-scale wins over the derived one.
	overDoc, overImg := splat("over", asc, "-height-scale", "3")
	pngOverDoc, pngOverImg := splat("pngover", png, "-height-scale", "3")
	same("-height-scale override", overImg, pngOverImg, overDoc, pngOverDoc)
	if overDoc.TerrainStats.MeanSlope >= ascDoc.TerrainStats.MeanSlope {
		t.Fatalf("mean slope at -height-scale 3 = %v, want below %v", overDoc.TerrainStats.MeanSlope, ascDoc.TerrainStats.MeanSlope)
	}

	assertBadHeightmapRes(t, r16, png, "splat", "-out-dir", filepath.Join(dir, "bad"))
}

// TestHeightmapCLIRGBTIFFMatchesPNG: a plain RGB TIFF is still read as an image, so meshgrid, splat and terrain write the same files from it as from the same image saved as a PNG, and report no heightmapSource.
func TestHeightmapCLIRGBTIFFMatchesPNG(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 12, 10))
	for y := range 10 {
		for x := range 12 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 25), B: uint8((x + y) * 9), A: 255})
		}
	}
	pngPath, tifPath := filepath.Join(dir, "rgb.png"), filepath.Join(dir, "rgb.tif")
	if err := mediaexr.WritePNG(pngPath, img); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tiff.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tifPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var source struct {
		HeightmapSource *sceneterraingen.TerrainHeightSource
	}
	for _, c := range []struct {
		name string
		args func(hm, out string) []string
		file string
	}{
		{"meshgrid", func(hm, out string) []string {
			return []string{"gen", "mesh", "grid", "-heightmap", hm, "-segs-x", "15", "-segs-z", "11", "-o", filepath.Join(out, "g.glb")}
		}, "g.glb"},
		{"splat", func(hm, out string) []string { return []string{"splat", "-heightmap", hm, "-out-dir", out} }, "splatmap.png"},
		{"terrain", func(hm, out string) []string {
			return []string{"terrain", "-heightmap", hm, "-resolution", "16", "-o", filepath.Join(out, "t.glb")}
		}, "t.glb"},
	} {
		pngOut, tifOut := filepath.Join(dir, c.name+"-png"), filepath.Join(dir, c.name+"-tif")
		for _, d := range []string{pngOut, tifOut} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		runKilnJSON(t, &source, c.args(pngPath, pngOut)...)
		source.HeightmapSource = nil
		runKilnJSON(t, &source, c.args(tifPath, tifOut)...)
		if source.HeightmapSource != nil {
			t.Fatalf("%s: RGB TIFF reported heightmapSource %+v", c.name, source.HeightmapSource)
		}
		if !bytes.Equal(read(filepath.Join(pngOut, c.file)), read(filepath.Join(tifOut, c.file))) {
			t.Fatalf("%s: %s from the RGB TIFF differs from the PNG's", c.name, c.file)
		}
	}
}
