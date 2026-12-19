package clitests8

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func perfStreamTexture(size int, c color.RGBA) *scenemodel.Texture {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return &scenemodel.Texture{Image: img, Mipmaps: true}
}

// writePerfStreamLevel writes four 10 m floor tiles along +X, each with a unique 64 px base colour and the same 128 px normal map, except tile 2, whose base colour is 512 px, and partitions it into 10 m chunks.
func writePerfStreamLevel(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -5, Z: -5}, {X: 5, Z: -5}, {X: 5, Z: 5}, {X: -5, Z: 5}},
		Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 2, 1, 0, 3, 2},
	}
	for i := range 4 {
		name := fmt.Sprintf("tile%d", i)
		base := perfStreamTexture(64, color.RGBA{uint8(40 * i), 90, 30, 255})
		if i == 2 {
			base = perfStreamTexture(512, color.RGBA{220, 20, 20, 255})
		}
		n := scene3d.NewNode(name)
		n.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: float32(10*i + 5), Z: 5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
		_ = root.AddChild(n)
		b.Objects[name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{
			MeshID:     uint32(i + 1),
			MaterialID: uint32(i + 1),
			Mesh:       mesh,
			Material: scenemodel.Material{
				Name:             name,
				BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
				BaseColorTexture: base,
				NormalTexture:    perfStreamTexture(128, color.RGBA{128, 128, 255, 255}),
			},
		}}})
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	level := filepath.Join(dir, "level.glb")
	if err := os.WriteFile(level, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "chunks")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"partition", level, "-out-dir", outDir, "-chunk-size", "10"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln partition exited %d: %s", code, stderr.String())
	}
	return level
}

func runPerfStreamJSON(t *testing.T, wantCode int, args ...string) cliuv.PerfResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"perf"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != wantCode {
		t.Fatalf("kiln perf %v exited %d, want %d: %s %s", args, code, wantCode, stderr.String(), stdout.String())
	}
	var doc cliuv.PerfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode -json: %v\n%s", err, stdout.String())
	}
	return doc
}

func TestPerfStreamChunksManifest(t *testing.T) {
	dir := t.TempDir()
	writePerfStreamLevel(t, dir)
	manifest := filepath.Join(dir, "chunks", "chunks.json")

	doc := runPerfStreamJSON(t, clicore.ExitOK, manifest, "-radius", "10", "-target", "mobile")
	rep := doc.Streaming
	if !doc.OK || rep == nil || doc.PerfReport != nil {
		t.Fatalf("want a streaming report only, got ok=%v streaming=%v", doc.OK, rep != nil)
	}
	// Every chunk .glb embeds its own copy of the normal map; content hashing counts it once.
	if rep.Chunks != 4 || rep.UniqueTextures != 5 || len(rep.Samples) != 4 {
		t.Fatalf("chunks %d, unique textures %d, samples %d; want 4, 5, 4", rep.Chunks, rep.UniqueTextures, len(rep.Samples))
	}
	if rep.Format != "astc4" || rep.BudgetMB != 128 {
		t.Fatalf("mobile profile: format %s budget %v", rep.Format, rep.BudgetMB)
	}
	worst := rep.Samples[rep.Worst]
	found := false
	for _, id := range worst.Chunks {
		found = found || id == "chunk_2_0"
	}
	if !found || rep.WorstTextures[0].Width != 512 {
		t.Fatalf("worst sample %d (chunks %v, largest texture %+v) should hold the 512 px tile", rep.Worst, worst.Chunks, rep.WorstTextures[0])
	}

	// A path JSON is sampled every -step.
	pathFile := filepath.Join(dir, "path.json")
	if err := os.WriteFile(pathFile, []byte(`{"points": [[5, 0, 5], [35, 0, 5]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc = runPerfStreamJSON(t, clicore.ExitOK, manifest, "-path", pathFile, "-step", "5")
	if n := len(doc.Streaming.Samples); n != 7 {
		t.Fatalf("path samples = %d, want 7", n)
	}

	// -strict fails over budget, and -o keeps the report.
	report := filepath.Join(dir, "stream.json")
	doc = runPerfStreamJSON(t, clicore.ExitFailed, manifest, "-max-vram-mb", "0.01", "-strict", "-o", report)
	if doc.OK || doc.Streaming.Passed || doc.Streaming.OverBudget != 4 || !strings.Contains(doc.Error, "streaming budget exceeded at 4 of 4") {
		t.Fatalf("strict over budget: ok=%v passed=%v over=%d error=%q", doc.OK, doc.Streaming.Passed, doc.Streaming.OverBudget, doc.Error)
	}
	var saved sceneperf.StreamBudgetReport
	if raw, err := os.ReadFile(report); err != nil || json.Unmarshal(raw, &saved) != nil || saved.Worst != doc.Streaming.Worst {
		t.Fatalf("-o report: %v", err)
	}

	// The text report names the worst position and its textures.
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"perf", manifest}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln perf exited %d: %s", code, stderr.String())
	}
	for _, want := range []string{"perf streaming (desktop, bc7", "worst: sample", "Textures at sample"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("text report lacks %q:\n%s", want, stdout.String())
		}
	}
}

func TestPerfStreamNavmeshPath(t *testing.T) {
	dir := t.TempDir()
	level := writePerfStreamLevel(t, dir)
	nav := filepath.Join(dir, "nav.json")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"navmesh", level, "-o", nav}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln navmesh exited %d: %s", code, stderr.String())
	}
	doc := runPerfStreamJSON(t, clicore.ExitOK, filepath.Join(dir, "chunks", "chunks.json"), "-navmesh", nav, "-from", "2,0,5", "-to", "38,0,5", "-step", "4")
	s := doc.Streaming.Samples
	if len(s) < 10 || s[0].Position[0] > 2.5 || s[len(s)-1].Position[0] < 37.5 {
		t.Fatalf("navmesh path samples %d from %v to %v; want x 2 to 38 every 4 m", len(s), s[0].Position, s[len(s)-1].Position)
	}
}

func TestPerfStreamUsageErrors(t *testing.T) {
	dir := t.TempDir()
	writePerfStreamLevel(t, dir)
	manifest := filepath.Join(dir, "chunks", "chunks.json")
	for _, args := range [][]string{
		{manifest, "-max-tris", "10"},
		{manifest, "-navmesh", "nav.json"},
		{manifest, "-from", "0,0,0", "-to", "1,0,0"},
		{manifest, "-path", "p.json", "-navmesh", "n.json", "-from", "0,0,0", "-to", "1,0,0"},
		{manifest, "-resolution", "wide"},
		{manifest, "-fov", "180"},
		{manifest, "-format", "dxt9"},
		{filepath.Join(dir, "level.glb"), "-radius", "10"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"perf"}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("kiln perf %v exited %d, want usage error %d", args, code, clicore.ExitUsage)
		}
	}
}
