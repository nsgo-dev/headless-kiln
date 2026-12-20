package clitests3

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// cardfitTexture is 64x32: a diamond on its left half and a disc on its right, with soft edges.
func cardfitTexture() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			var d float64
			if x < 32 {
				d = (math.Abs(fx-16) + math.Abs(fy-18)) / 10
			} else {
				d = math.Hypot(fx-46, fy-15) / 9
			}
			a := min(max((1.1-d)*3, 0), 1)
			img.SetNRGBA(x, y, color.NRGBA{60, 160, 60, uint8(math.Round(a * 255))})
		}
	}
	return img
}

// cardfitCardPos maps a UV of a test card to its position: card 0 (u from 0 to 0.5) in the XY plane, card 1 (u from 0.5 to 1) in the plane x = 3, its u running along -Z.
func cardfitCardPos(card int, u, v float64) math3d.Vec3 {
	if card == 0 {
		s := u / 0.5
		return math3d.Vec3{X: float32(-1 + 2*s), Y: float32(2 - 2*v)}
	}
	s := (u - 0.5) / 0.5
	return math3d.Vec3{X: 3, Y: float32(2 - 2*v), Z: float32(1 - 2*s)}
}

func cardfitWriteGLB(t *testing.T, path string) {
	t.Helper()
	var m render3d.Mesh
	add := func(u, v float64, n math3d.Vec3) uint32 {
		card := 0
		if n.X > 0 {
			card = 1
		}
		m.Positions = append(m.Positions, cardfitCardPos(card, u, v))
		m.UVs = append(m.UVs, math3d.Vec2{X: float32(u), Y: float32(v)})
		m.Normals = append(m.Normals, n)
		return uint32(len(m.Positions) - 1)
	}
	// Card A shares its four corners; front faces +Z, counter-clockwise seen from there.
	nA := math3d.Vec3{Z: 1}
	a00, a10, a01, a11 := add(0, 0, nA), add(0.5, 0, nA), add(0, 1, nA), add(0.5, 1, nA)
	m.Indices = append(m.Indices, a01, a11, a10, a01, a10, a00)
	// Card B repeats its corners per triangle; front faces +X.
	nB := math3d.Vec3{X: 1}
	b := func(u, v float64) uint32 { return add(u, v, nB) }
	m.Indices = append(m.Indices, b(0.5, 1), b(1, 1), b(1, 0), b(0.5, 1), b(1, 0), b(0.5, 0))
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cards")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cards": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "cards", Parts: []scenemodel.Part{{
			Mesh: m,
			Material: scenemodel.Material{
				Name:             "leaf",
				BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
				BaseColorTexture: &scenemodel.Texture{Name: "leaf.png", Image: cardfitTexture()},
				AlphaMode:        render3d.AlphaMask,
				AlphaCutoff:      0.5,
				DoubleSided:      true,
			},
		}}}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCardfitGLBRecutsCards(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "cards.glb"), filepath.Join(dir, "fit.glb")
	cardfitWriteGLB(t, in)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"cardfit", "-in", in, "-verts", "6", "-dilate", "1px", "-o", out, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("cardfit exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc cliassetgraph.CardfitResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	r := doc.Cards
	if r == nil || r.Cards != 2 || r.Fitted != 2 || !(r.AreaAfter < 0.7*r.AreaBefore) || math.Abs(r.AreaBefore-8) > 1e-4 || r.TrianglesBefore != 4 || r.TrianglesAfter > 8 {
		t.Fatalf("report %+v", r)
	}

	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "fit.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var m *render3d.Mesh
	for _, d := range sc.Built.Drawables {
		for pi := range d.Parts {
			if d.Parts[pi].Material.BaseColorTexture != nil {
				m = &d.Parts[pi].Mesh
			}
		}
	}
	if m == nil {
		t.Fatal("no textured part in the output")
	}
	// Every vertex keeps the UV the card mapped its position to, so each fitted corner shows the texel it showed before.
	for i, p := range m.Positions {
		uv := m.UVs[i]
		card := 0
		if p.X > 2 {
			card = 1
		}
		want := cardfitCardPos(card, float64(uv.X), float64(uv.Y))
		if p.Sub(want).Len() > 1e-5 {
			t.Fatalf("vertex %d at %v has uv %v, which the card put at %v", i, p, uv, want)
		}
	}
	// Triangles keep the card's facing.
	for k := 0; k < len(m.Indices); k += 3 {
		a, b, c := m.Positions[m.Indices[k]], m.Positions[m.Indices[k+1]], m.Positions[m.Indices[k+2]]
		if b.Sub(a).Cross(c.Sub(a)).Dot(m.Normals[m.Indices[k]]) <= 0 {
			t.Fatalf("triangle %d flipped", k/3)
		}
	}
	// Every texel above the threshold is drawn.
	tex := cardfitTexture()
	inTri := func(p, a, b, c math3d.Vec2) bool {
		cr := func(o, x, y math3d.Vec2) float32 { return (x.X-o.X)*(y.Y-o.Y) - (x.Y-o.Y)*(y.X-o.X) }
		d1, d2, d3 := cr(a, b, p), cr(b, c, p), cr(c, a, p)
		const e = 1e-6
		return (d1 >= -e && d2 >= -e && d3 >= -e) || (d1 <= e && d2 <= e && d3 <= e)
	}
	for y := range 32 {
		for x := range 64 {
			if float64(tex.NRGBAAt(x, y).A) <= 0.02*255 {
				continue
			}
			for _, c := range [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				p := math3d.Vec2{X: float32((float64(x) + c[0]) / 64), Y: float32((float64(y) + c[1]) / 32)}
				hit := false
				for k := 0; k < len(m.Indices) && !hit; k += 3 {
					hit = inTri(p, m.UVs[m.Indices[k]], m.UVs[m.Indices[k+1]], m.UVs[m.Indices[k+2]])
				}
				if !hit {
					t.Fatalf("texel (%d,%d) corner %v not covered", x, y, c)
				}
			}
		}
	}

	again := filepath.Join(dir, "again.glb")
	if code := cliassetgraph.Run([]string{"cardfit", "-in", in, "-verts", "6", "-o", again}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("second run exit %d", code)
	}
	a1, _ := os.ReadFile(out)
	a2, _ := os.ReadFile(again)
	if !bytes.Equal(a1, a2) {
		t.Fatal("two runs wrote different GLBs")
	}
}

func TestCardfitSheetCLI(t *testing.T) {
	dir := t.TempDir()
	sheet := filepath.Join(dir, "fx.png")
	if err := mediaexr.WritePNG(sheet, cardfitTexture()); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "cut.json")
	for _, engine := range []string{"texturepacker", "unity", "godot", "unreal", "nsgo"} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"cardfit", "-in", sheet, "-grid", "2x1", "-verts", "8", "-engine", engine, "-o", out, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d: %s %s", engine, code, stderr.String(), stdout.String())
		}
		var doc cliassetgraph.CardfitResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Frames != 2 || len(doc.Engine) == 0 || !(doc.AreaVsFrame > 0 && doc.AreaVsFrame < 0.5) {
			t.Fatalf("%s: %+v", engine, doc)
		}
		for _, p := range doc.Engine {
			if st, err := os.Stat(p); err != nil || st.Size() == 0 {
				t.Fatalf("%s: sidecar %s: %v", engine, p, err)
			}
		}
	}
	var cut mediasprite.CardfitSheet
	data, _ := os.ReadFile(out)
	if err := json.Unmarshal(data, &cut); err != nil || len(cut.Frames) != 2 || cut.Frames[1].Name != "fx_1" {
		t.Fatalf("cutout %v: %+v", err, cut)
	}
	for _, args := range [][]string{
		{"cardfit", "-in", sheet, "-verts", "5"},
		{"cardfit", "-in", sheet, "-engine", "unreal", "-verts", "6", "-grid", "2x1"},
		{"cardfit", "-in", sheet, "-union", "-per-frame"},
		{"cardfit", "-in", sheet, "-grid", "5x1"},
		{"cardfit", "-in", sheet, "-dilate", "-1px"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append(args, "-o", filepath.Join(dir, "x.json")), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
