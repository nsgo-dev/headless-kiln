package cli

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

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// atlasLODGrid is a cols x rows grid of quads over [0, 1]^2 on the z = 0 plane, with UVs running 0..repeat along X.
func atlasLODGrid(cols, rows int, repeat float32) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			x, y := float32(c)/float32(cols), float32(r)/float32(rows)
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: repeat * x, Y: 1 - y})
		}
	}
	for r := range rows {
		for c := range cols {
			i := uint32(r*(cols+1) + c)
			j := i + uint32(cols+1)
			m.Indices = append(m.Indices, i, i+1, j+1, i, j+1, j)
		}
	}
	return m
}

// writeAtlasLODFixture writes a .glb holding a checkered board, its texture repeated repeat times along X, with a coarser Board_LOD1 level beside a gold trim.
func writeAtlasLODFixture(t *testing.T, dir string, repeat float32) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			c := color.NRGBA{R: 20, G: 40, B: 200, A: 255}
			if (x/8+y/8)%2 == 1 {
				c = color.NRGBA{R: 240, G: 240, B: 40, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	checker := scenemodel.Material{Name: "Checker", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5, BaseColorTexture: &scenemodel.Texture{
		Name: "checker.png", Image: img, Sampler: render3d.SamplerOptions{MinFilter: gpu.FilterNearest, MagFilter: gpu.FilterNearest, AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat},
	}}
	gold := scenemodel.Material{Name: "Gold", BaseColor: math3d.Vec4{X: 1, Y: 0.7, Z: 0.1, W: 1}, Roughness: 0.5, Metallic: 1}

	root := scene3d.NewNode("root")
	boardN, trimN := scene3d.NewNode("Board"), scene3d.NewNode("Trim")
	trimN.SetPosition(math3d.Vec3{Y: 2})
	_ = root.AddChild(boardN)
	_ = root.AddChild(trimN)
	fine, coarse := atlasLODGrid(4, 2, repeat), atlasLODGrid(1, 1, repeat)
	board := scenemodel.Part{Mesh: fine, MeshID: 1, MaterialID: 1, Material: checker, LODs: []scenemodel.PartLOD{
		{Mesh: fine, MeshID: 1, MinScreenRatio: 0.4, Triangles: 16, Vertices: uint32(len(fine.Positions))},
		{Mesh: coarse, MeshID: 3, Triangles: 2, Vertices: uint32(len(coarse.Positions))},
	}}
	trim := atlasLODGrid(1, 1, 1)
	trim.UVs = nil
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: boardN, Object: "Board", Parts: []scenemodel.Part{board}},
			{Node: trimN, Object: "Trim", Parts: []scenemodel.Part{{Mesh: trim, MeshID: 2, MaterialID: 2, Material: gold}}},
		},
		Meshes: 3, Materials: 2,
		Objects: map[string]*scene3d.Node{"Board": boardN, "Trim": trimN},
	}
	var buf bytes.Buffer
	if err := scenemodel.ExportGLB(b, &buf, scenemodel.ExportOptions{LODs: true}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, fmt.Sprintf("board-%g.glb", repeat))
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// texelAt returns the texel of img that m samples at point (x, y) of its z = 0 plane, or false when m does not cover it.
func texelAt(m render3d.Mesh, img image.Image, x, y float64) (color.NRGBA, bool) {
	tri := func(t int) [3]uint32 { return [3]uint32{m.Indices[t], m.Indices[t+1], m.Indices[t+2]} }
	for t := 0; t+2 < len(m.Indices); t += 3 {
		vs := tri(t)
		var px, py [3]float64
		for k, vi := range vs {
			px[k], py[k] = float64(m.Positions[vi].X), float64(m.Positions[vi].Y)
		}
		den := (py[1]-py[2])*(px[0]-px[2]) + (px[2]-px[1])*(py[0]-py[2])
		if den == 0 {
			continue
		}
		l0 := ((py[1]-py[2])*(x-px[2]) + (px[2]-px[1])*(y-py[2])) / den
		l1 := ((py[2]-py[0])*(x-px[2]) + (px[0]-px[2])*(y-py[2])) / den
		l2 := 1 - l0 - l1
		if l0 < -1e-9 || l1 < -1e-9 || l2 < -1e-9 {
			continue
		}
		u := l0*float64(m.UVs[vs[0]].X) + l1*float64(m.UVs[vs[1]].X) + l2*float64(m.UVs[vs[2]].X)
		v := l0*float64(m.UVs[vs[0]].Y) + l1*float64(m.UVs[vs[1]].Y) + l2*float64(m.UVs[vs[2]].Y)
		bd := img.Bounds()
		ix := bd.Min.X + min(max(int(u*float64(bd.Dx())), 0), bd.Dx()-1)
		iy := bd.Min.Y + min(max(int(v*float64(bd.Dy())), 0), bd.Dy()-1)
		return color.NRGBAModel.Convert(img.At(ix, iy)).(color.NRGBA), true
	}
	return color.NRGBA{}, false
}

func TestAtlasCLIWritesLODs(t *testing.T) {
	dir := t.TempDir()
	// Remap squeezes each vertex's UV into its tile, so only a texture read once survives a level with fewer vertices; rebake keeps a tiling one.
	for _, tc := range []struct {
		mode   string
		repeat float32
	}{{"remap", 1}, {"rebake", 2}} {
		mode := tc.mode
		in := writeAtlasLODFixture(t, dir, tc.repeat)
		t.Run(mode, func(t *testing.T) {
			out := filepath.Join(dir, mode, "board-atlas.glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"atlas", in, "-o", out, "-size", "128", "-margin", "2", "-mode", mode, "-json"}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
				t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}
			var doc struct {
				ImportSidecar string `json:"importSidecar"`
				Diagnostics   []struct {
					Message string `json:"message"`
				} `json:"diagnostics"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			if doc.ImportSidecar == "" {
				t.Error("no import sidecar written for the LOD chain")
			}
			for _, d := range doc.Diagnostics {
				if strings.Contains(d.Message, "detail level") {
					t.Errorf("unexpected diagnostic %q", d.Message)
				}
			}
			sc, ds, err := loadMeshInput(out)
			if err != nil || sc == nil {
				t.Fatalf("load %s: %v %v", out, err, ds)
			}
			var board *scenemodel.Part
			for _, d := range sc.Built.Drawables {
				for pi := range d.Parts {
					if len(d.Parts[pi].LODs) > 0 {
						board = &d.Parts[pi]
					}
				}
			}
			if board == nil || len(board.LODs) != 2 {
				t.Fatal("the written model does not load with the board's two detail levels")
			}
			atlas := board.Material.BaseColorTexture
			if atlas == nil || atlas.Image == nil {
				t.Fatal("the board does not draw with the atlas")
			}
			fine, coarse := board.LODs[0].Mesh, board.LODs[1].Mesh
			if len(coarse.UVs) != len(coarse.Positions) {
				t.Fatalf("coarse level has %d UVs for %d vertices", len(coarse.UVs), len(coarse.Positions))
			}
			for _, pt := range [][2]float64{{0.1, 0.3}, {0.4, 0.8}, {0.6, 0.2}, {0.9, 0.7}} {
				want, ok1 := texelAt(fine, atlas.Image, pt[0], pt[1])
				got, ok2 := texelAt(coarse, atlas.Image, pt[0], pt[1])
				if !ok1 || !ok2 {
					t.Fatalf("a level does not cover %v", pt)
				}
				if d := max(absDiff(uint32(want.R), uint32(got.R)), absDiff(uint32(want.G), uint32(got.G)), absDiff(uint32(want.B), uint32(got.B))); d > 3 {
					t.Errorf("at %v the finest level samples %v but the coarser one %v", pt, want, got)
				}
			}
		})
	}
}
