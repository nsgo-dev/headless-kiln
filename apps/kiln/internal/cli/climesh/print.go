package climesh

import (
	"fmt"
	"image"
	"image/draw"
	"io"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// printFlagNames are the flags that only mean something with -print.
var PrintFlagNames = []string{"print-up", "print-overhang", "print-bridge", "print-min-hole", "print-min-pin", "print-volume", "print-heatmap"}

// printInfo is the printability of the model as kiln inspect -print -json reports it.
type PrintInfo struct {
	Process PrintProcessInfo `json:"process"`
	// Up is the side of the model facing up the build direction; Rotate turns the model as authored to put it there.
	Up     string       `json:"up"`
	Rotate *PrintRotate `json:"rotate,omitempty"`
	// Size is the model's extent along the build x, y (up) and z.
	Size scenecore2.Vec `json:"size"`
	Fits bool           `json:"fits"`
	// Scale is the largest uniform scale at which the model fits the build volume, present when it does not fit.
	Scale       float64 `json:"scale,omitempty"`
	SupportArea float64 `json:"supportArea"`
	// Orientations are the 18 candidates, best first: fitting the build volume, then least support area, then lowest.
	Orientations []PrintOrientationInfo `json:"orientations"`
	Parts        []PrintPartInfo        `json:"parts"`
	// Clearances are the pairs of parts closer than the process's clearance, intersecting ones included.
	Clearances []clicore.ContactPair `json:"clearances,omitempty"`
	Heatmap    string                `json:"heatmap,omitempty"`
}

type PrintProcessInfo struct {
	Name         string         `json:"name"`
	LayerHeight  float64        `json:"layerHeight"`
	MinWall      float64        `json:"minWall"`
	MinPin       float64        `json:"minPin"`
	MinHole      float64        `json:"minHole"`
	MaxOverhang  float64        `json:"maxOverhang"`
	MaxBridge    float64        `json:"maxBridge"`
	MinClearance float64        `json:"minClearance"`
	BuildVolume  scenecore2.Vec `json:"buildVolume"`
}

type PrintRotate struct {
	Axis    scenecore2.Vec `json:"axis"`
	Degrees float64        `json:"degrees"`
}

type PrintOrientationInfo struct {
	Up          string         `json:"up"`
	SupportArea float64        `json:"supportArea"`
	Size        scenecore2.Vec `json:"size"`
	Fits        bool           `json:"fits"`
}

type PrintPartInfo struct {
	Object           string `json:"object"`
	Watertight       bool   `json:"watertight"`
	BoundaryEdges    int    `json:"boundaryEdges"`
	NonManifoldEdges int    `json:"nonManifoldEdges"`
	InvertedWinding  bool   `json:"invertedWinding,omitempty"`
	// SupportArea is the area of the faces needing support, projected on the build plate, and Supports the connected areas, largest first.
	SupportArea float64           `json:"supportArea"`
	Supports    []PrintRegionInfo `json:"supports,omitempty"`
	LongBridges []PrintRegionInfo `json:"longBridges,omitempty"`
	// Wall is the part's wall thickness, as -thickness measures it, with the samples under the process's minimum wall.
	Wall clicore.WallInfo `json:"wall"`
	// Hole and Pin are the narrowest hole and thinnest pin under the process's limits.
	Hole *PrintFeatureInfo `json:"hole,omitempty"`
	Pin  *PrintFeatureInfo `json:"pin,omitempty"`
}

type PrintRegionInfo struct {
	Area   float64        `json:"area"`
	Span   float64        `json:"span,omitempty"`
	Center scenecore2.Vec `json:"center"`
}

type PrintFeatureInfo struct {
	Size    float64        `json:"size"`
	At      scenecore2.Vec `json:"at"`
	Samples int            `json:"samples"`
}

// plural counts n of noun, adding an s unless n is 1.
func Plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// writePrintSummary writes the text form of -print.
func WritePrintSummary(w io.Writer, p *PrintInfo) {
	if p == nil {
		return
	}
	fmt.Fprintf(w, "print %s with %s up: %s, fits %v, support %g m2\n", p.Process.Name, p.Up, clicore.FmtVec(p.Size), p.Fits, p.SupportArea)
	if len(p.Orientations) > 0 {
		o := p.Orientations[0]
		fmt.Fprintf(w, "  best: %s up, support %g m2, %s\n", o.Up, o.SupportArea, clicore.FmtVec(o.Size))
	}
	for _, pt := range p.Parts {
		fmt.Fprintf(w, "  %s: watertight %v, support %g m2 in %d areas, %d long bridges, wall min %g m", pt.Object, pt.Watertight, pt.SupportArea, len(pt.Supports), len(pt.LongBridges), pt.Wall.Min)
		if pt.Hole != nil {
			fmt.Fprintf(w, ", hole %g m", pt.Hole.Size)
		}
		if pt.Pin != nil {
			fmt.Fprintf(w, ", pin %g m", pt.Pin.Size)
		}
		fmt.Fprintln(w)
	}
	for _, c := range p.Clearances {
		fmt.Fprintf(w, "  clearance %s - %s: %s %g m\n", c.PartA, c.PartB, c.State, c.Clearance)
	}
	if p.Heatmap != "" {
		fmt.Fprintf(w, "  heatmap: %s\n", p.Heatmap)
	}
}

// printColors are the heatmap's linear vertex colours, in the order a face takes the first flag it has.
var printColors = []struct {
	flag cadcore.PrintFlag
	c    math3d.Vec4
}{
	{cadcore.PrintThinPin, math3d.Vec4{X: 0.75, Y: 0.05, Z: 0.75, W: 1}},
	{cadcore.PrintSmallHole, math3d.Vec4{X: 0.02, Y: 0.7, Z: 0.75, W: 1}},
	{cadcore.PrintThin, math3d.Vec4{X: 0.05, Y: 0.2, Z: 0.9, W: 1}},
	{cadcore.PrintLongBridge, math3d.Vec4{X: 1, Y: 0.35, Z: 0.02, W: 1}},
	{cadcore.PrintSupport, math3d.Vec4{X: 0.85, Y: 0.03, Z: 0.02, W: 1}},
}

// writePrintHeatmap renders every part at the print orientation, flat-shaded with one colour per face, from above and below side by side.
func WritePrintHeatmap(path string, rep cadcore.PrintReport) error {
	// The picture is drawn at a size of one metre: the framing camera keeps a minimum distance that leaves a small part a speck.
	bb := cadcore.EmptyBBox()
	for _, p := range rep.Parts {
		for _, tri := range p.Tris {
			for _, q := range tri {
				bb.Expand(rep.Orientation.Rotate(q))
			}
		}
	}
	sz := bb.Size()
	scale := 1 / max(sz.X, sz.Y, sz.Z, 1e-12)
	place := func(q cadcore.Vec3) cadcore.Vec3 { return rep.Orientation.Rotate(q).Sub(bb.Center()).Scale(scale) }
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	grey := math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}
	for i, p := range rep.Parts {
		if len(p.Tris) == 0 {
			continue
		}
		var mesh render3d.Mesh
		var cols []math3d.Vec4
		for t, tri := range p.Tris {
			var r [3]cadcore.Vec3
			for k, q := range tri {
				r[k] = place(q)
			}
			nn := r[1].Sub(r[0]).Cross(r[2].Sub(r[0])).Norm()
			n := math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)}
			c := grey
			for _, pc := range printColors {
				if p.Flags[t]&pc.flag != 0 {
					c = pc.c
					break
				}
			}
			for k := range 3 {
				mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(r[k].X), Y: float32(r[k].Y), Z: float32(r[k].Z)})
				mesh.Normals = append(mesh.Normals, n)
				cols = append(cols, c)
			}
		}
		n := scene3d.NewNode(p.Name)
		_ = root.AddChild(n)
		b.Objects[p.Name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: p.Name, Parts: []scenemodel.Part{{
			Mesh: mesh, VertexColors: cols, MeshID: uint32(i + 1), MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.8},
		}}})
	}
	b.Meshes, b.Materials = len(b.Drawables), 1
	wb, ok, _ := scenecore8.TargetBounds(b, "")
	if !ok {
		return fmt.Errorf("-print-heatmap: the model draws nothing")
	}
	const w, h = 480, 480
	out := image.NewRGBA(image.Rect(0, 0, 2*w, h))
	for i, view := range [][2]float32{{32, 24}, {212, -32}} {
		cam := scenecore7.OrbitCamera(wb, view[0], view[1], 0, 38, 1)
		img, _, err := renderanime.FastPreview(b, cam, renderlookdev.FastPreviewOptions{W: w, H: h, Shading: rendercore.ShadingLit, Workers: 1})
		if err != nil {
			return err
		}
		draw.Draw(out, image.Rect(i*w, 0, (i+1)*w, h), img, img.Bounds().Min, draw.Src)
	}
	return WritePNGFile(path, out)
}
