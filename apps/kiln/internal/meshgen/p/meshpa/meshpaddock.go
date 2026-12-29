package meshpa

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshpaddockCommand = &clikit.Command{
	Name:    "meshpaddock",
	Summary: "Generate procedural horse ranch paddock shelter, equestrian jump hurdle, and pasture hay feeder GLBs",
	Define:  mpdkrDefine,
}

const (
	mpdkrStyleShelter = "shelter"
	mpdkrStyleJump    = "jump"
	mpdkrStyleFeeder  = "feeder"

	mpdkrDefaultStyle  = mpdkrStyleShelter
	mpdkrDefaultWidth  = 4.8
	mpdkrDefaultDepth  = 3.6
	mpdkrDefaultHeight = 2.8
	mpdkrDefaultRails  = 3
	mpdkrDefaultGate   = false
	mpdkrDefaultSeed   = int64(1)

	mpdkrMinDim   = 1.2
	mpdkrMaxDim   = 24.0
	mpdkrMinRails = 1
	mpdkrMaxRails = 6
)

type mpdkrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Rails  int
	Gate   bool
	Seed   int64
}

type mpdkrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Rails     int        `json:"rails"`
	Gate      bool       `json:"gate"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpdkrResult struct {
	clikit.Result
	mpdkrReport
}

func mpdkrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		rails   int
		gate    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mpdkrDefaultStyle, "paddock `style`: shelter, jump, or feeder")
	fs.Float64Var(&width, "width", mpdkrDefaultWidth, "overall paddock section `width` in meters (1.2..24.0)")
	fs.Float64Var(&depth, "depth", mpdkrDefaultDepth, "overall paddock section `depth` in meters (1.2..24.0)")
	fs.Float64Var(&height, "height", mpdkrDefaultHeight, "overall shelter or roof `height` in meters (1.2..24.0)")
	fs.IntVar(&rails, "rails", mpdkrDefaultRails, "number of horizontal fence `rails` (1..6)")
	fs.BoolVar(&gate, "gate", mpdkrDefaultGate, "swing the paddock entry gate open")
	fs.Int64Var(&seed, "seed", mpdkrDefaultSeed, "deterministic PRNG `seed` for timber, hay, and foliage variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh paddock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh paddock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mpdkrValidStyle(style) {
			return clikit.Usagef("-style must be shelter, jump, or feeder, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mpdkrMinDim || width > mpdkrMaxDim {
			return clikit.Usagef("-width must be finite in [1.2, 24.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mpdkrMinDim || depth > mpdkrMaxDim {
			return clikit.Usagef("-depth must be finite in [1.2, 24.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mpdkrMinDim || height > mpdkrMaxDim {
			return clikit.Usagef("-height must be finite in [1.2, 24.0], got %v", height)
		}
		if rails < mpdkrMinRails || rails > mpdkrMaxRails {
			return clikit.Usagef("-rails must be in [1, 6], got %d", rails)
		}

		opts := mpdkrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Rails:  rails,
			Gate:   gate,
			Seed:   seed,
		}

		rep, err := mpdkrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpdkrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpaddock"},
			mpdkrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, rails=%d, gate=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Rails, rep.Gate, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mpdkrValidStyle(s string) bool {
	switch s {
	case mpdkrStyleShelter, mpdkrStyleJump, mpdkrStyleFeeder:
		return true
	default:
		return false
	}
}

// --- Material palette ---

type mpdkrMatSpec struct {
	name      string
	color     [4]float32
	metallic  float32
	roughness float32
	alpha     render3d.AlphaMode
	doubleSid bool
}

type mpdkrPalette struct {
	cedar      mpdkrMatSpec
	timberDark mpdkrMatSpec
	paintWhite mpdkrMatSpec
	jumpStripe mpdkrMatSpec
	galvanized mpdkrMatSpec
	iron       mpdkrMatSpec
	hay        mpdkrMatSpec
	footing    mpdkrMatSpec
	water      mpdkrMatSpec
	foliage    mpdkrMatSpec
	salt       mpdkrMatSpec
}

func mpdkrBuildPalette(seed int64) mpdkrPalette {
	// Vary equestrian jump accent color deterministically across classic show-ring hues.
	stripeColors := [][4]float32{
		{0.72, 0.12, 0.11, 1.0}, // equestrian crimson
		{0.11, 0.24, 0.56, 1.0}, // royal navy
		{0.10, 0.44, 0.22, 1.0}, // hunter green
	}
	idx := int(seed % int64(len(stripeColors)))
	if idx < 0 {
		idx += len(stripeColors)
	}

	return mpdkrPalette{
		cedar: mpdkrMatSpec{
			name:      "paddock_cedar",
			color:     [4]float32{0.46, 0.30, 0.17, 1.0},
			metallic:  0.0,
			roughness: 0.82,
		},
		timberDark: mpdkrMatSpec{
			name:      "paddock_timber_dark",
			color:     [4]float32{0.25, 0.16, 0.09, 1.0},
			metallic:  0.0,
			roughness: 0.86,
		},
		paintWhite: mpdkrMatSpec{
			name:      "paddock_paint_white",
			color:     [4]float32{0.93, 0.92, 0.89, 1.0},
			metallic:  0.02,
			roughness: 0.38,
		},
		jumpStripe: mpdkrMatSpec{
			name:      "paddock_jump_stripe",
			color:     stripeColors[idx],
			metallic:  0.04,
			roughness: 0.34,
		},
		galvanized: mpdkrMatSpec{
			name:      "paddock_galvanized",
			color:     [4]float32{0.65, 0.68, 0.71, 1.0},
			metallic:  0.86,
			roughness: 0.34,
		},
		iron: mpdkrMatSpec{
			name:      "paddock_iron",
			color:     [4]float32{0.14, 0.15, 0.17, 1.0},
			metallic:  0.88,
			roughness: 0.48,
		},
		hay: mpdkrMatSpec{
			name:      "paddock_hay",
			color:     [4]float32{0.78, 0.62, 0.23, 1.0},
			metallic:  0.0,
			roughness: 0.94,
		},
		footing: mpdkrMatSpec{
			name:      "paddock_footing",
			color:     [4]float32{0.55, 0.44, 0.31, 1.0},
			metallic:  0.0,
			roughness: 0.95,
		},
		water: mpdkrMatSpec{
			name:      "paddock_water",
			color:     [4]float32{0.14, 0.36, 0.45, 0.82},
			metallic:  0.05,
			roughness: 0.10,
			alpha:     render3d.AlphaBlend,
			doubleSid: true,
		},
		foliage: mpdkrMatSpec{
			name:      "paddock_foliage",
			color:     [4]float32{0.19, 0.42, 0.18, 1.0},
			metallic:  0.0,
			roughness: 0.78,
		},
		salt: mpdkrMatSpec{
			name:      "paddock_salt",
			color:     [4]float32{0.90, 0.80, 0.77, 1.0},
			metallic:  0.0,
			roughness: 0.72,
		},
	}
}

// --- Geometry builder ---

type mpdkrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	posts     map[[2]int64]bool // fence posts already standing
}

// addPost reports whether no fence post stands at (x, z) yet, and remembers it: two fences that meet at a corner share its post.
func (m *mpdkrSubmesh) addPost(x, z float64) bool {
	key := [2]int64{int64(math.Round(x * 1e4)), int64(math.Round(z * 1e4))}
	if m.posts[key] {
		return false
	}
	if m.posts == nil {
		m.posts = map[[2]int64]bool{}
	}
	m.posts[key] = true
	return true
}

type mpdkrBuilder struct {
	cedar      *mpdkrSubmesh
	timberDark *mpdkrSubmesh
	paintWhite *mpdkrSubmesh
	jumpStripe *mpdkrSubmesh
	galvanized *mpdkrSubmesh
	iron       *mpdkrSubmesh
	hay        *mpdkrSubmesh
	footing    *mpdkrSubmesh
	water      *mpdkrSubmesh
	foliage    *mpdkrSubmesh
	salt       *mpdkrSubmesh
}

func mpdkrNewBuilder() *mpdkrBuilder {
	return &mpdkrBuilder{
		cedar:      &mpdkrSubmesh{},
		timberDark: &mpdkrSubmesh{},
		paintWhite: &mpdkrSubmesh{},
		jumpStripe: &mpdkrSubmesh{},
		galvanized: &mpdkrSubmesh{},
		iron:       &mpdkrSubmesh{},
		hay:        &mpdkrSubmesh{},
		footing:    &mpdkrSubmesh{},
		water:      &mpdkrSubmesh{},
		foliage:    &mpdkrSubmesh{},
		salt:       &mpdkrSubmesh{},
	}
}

func mpdkrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func (m *mpdkrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpdkrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpdkrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mpdkrSubmesh) addQuad(p0, p1, p2, p3 [3]float64, nx, ny, nz float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mpdkrSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 0, 0, 1)
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 0, 0, -1)
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 1, 0, 0)
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, -1, 0, 0)
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 0, 1, 0)
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 0, -1, 0)
}

func (m *mpdkrSubmesh) addBoxCenter(cx, cy, cz, sx, sy, sz float64) {
	m.addBox(cx-sx*0.5, cy-sy*0.5, cz-sz*0.5, cx+sx*0.5, cy+sy*0.5, cz+sz*0.5)
}

func (m *mpdkrSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	rotVec := func(v [3]float64) [3]float64 {
		x, y, z := v[0], v[1], v[2]
		if rx != 0 {
			c, s := math.Cos(rx), math.Sin(rx)
			y, z = y*c-z*s, y*s+z*c
		}
		if ry != 0 {
			c, s := math.Cos(ry), math.Sin(ry)
			x, z = x*c+z*s, -x*s+z*c
		}
		if rz != 0 {
			c, s := math.Cos(rz), math.Sin(rz)
			x, y = x*c-y*s, x*s+y*c
		}
		return [3]float64{x, y, z}
	}
	var pts [8][3]float64
	for i, c := range corners {
		r := rotVec(c)
		pts[i] = [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}
	faces := [6]struct {
		idx [4]int
		n   [3]float64
	}{
		{[4]int{4, 5, 6, 7}, [3]float64{0, 0, 1}},
		{[4]int{1, 0, 3, 2}, [3]float64{0, 0, -1}},
		{[4]int{5, 1, 2, 6}, [3]float64{1, 0, 0}},
		{[4]int{0, 4, 7, 3}, [3]float64{-1, 0, 0}},
		{[4]int{7, 6, 2, 3}, [3]float64{0, 1, 0}},
		{[4]int{0, 1, 5, 4}, [3]float64{0, -1, 0}},
	}
	for _, f := range faces {
		rn := rotVec(f.n)
		m.addQuad(pts[f.idx[0]], pts[f.idx[1]], pts[f.idx[2]], pts[f.idx[3]], rn[0], rn[1], rn[2])
	}
}

// addCylinderX adds a capped horizontal cylinder along the X axis from x0 to x1 at (cy, cz).
func (m *mpdkrSubmesh) addCylinderX(x0, x1, cy, cz, r float64, segs int) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(x0, cy+r*c0, cz+r*s0, 0, c0, s0, u0, 0)
		i1 := m.addVertex(x1, cy+r*c0, cz+r*s0, 0, c0, s0, u0, 1)
		i2 := m.addVertex(x1, cy+r*c1, cz+r*s1, 0, c1, s1, u1, 1)
		i3 := m.addVertex(x0, cy+r*c1, cz+r*s1, 0, c1, s1, u1, 0)
		m.addTri(i0, i2, i1)
		m.addTri(i0, i3, i2)
	}
	// -X cap
	cNeg := m.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		v0 := m.addVertex(x0, cy+r*c0, cz+r*s0, -1, 0, 0, 0.5+0.5*c0, 0.5+0.5*s0)
		v1 := m.addVertex(x0, cy+r*c1, cz+r*s1, -1, 0, 0, 0.5+0.5*c1, 0.5+0.5*s1)
		m.addTri(cNeg, v1, v0)
	}
	// +X cap
	cPos := m.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		v0 := m.addVertex(x1, cy+r*c0, cz+r*s0, 1, 0, 0, 0.5+0.5*c0, 0.5+0.5*s0)
		v1 := m.addVertex(x1, cy+r*c1, cz+r*s1, 1, 0, 0, 0.5+0.5*c1, 0.5+0.5*s1)
		m.addTri(cPos, v0, v1)
	}
}

// addPyramidCap adds a four-sided pyramidal post cap on top of a square post.
func (m *mpdkrSubmesh) addPyramidCap(cx, yBase, cz, halfW, capH float64) {
	apex := [3]float64{cx, yBase + capH, cz}
	corners := [4][3]float64{
		{cx - halfW, yBase, cz + halfW},
		{cx + halfW, yBase, cz + halfW},
		{cx + halfW, yBase, cz - halfW},
		{cx - halfW, yBase, cz - halfW},
	}
	for i := 0; i < 4; i++ {
		p0 := corners[i]
		p1 := corners[(i+1)%4]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{apex[0] - p0[0], apex[1] - p0[1], apex[2] - p0[2]}
		nx := e1[1]*e2[2] - e1[2]*e2[1]
		ny := e1[2]*e2[0] - e1[0]*e2[2]
		nz := e1[0]*e2[1] - e1[1]*e2[0]
		v0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
		v1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
		v2 := m.addVertex(apex[0], apex[1], apex[2], nx, ny, nz, 0.5, 1)
		m.addTri(v0, v1, v2)
	}
}

// addFenceSegment builds a post-and-rail span from (x0,z0) to (x1,z1) with nRails horizontal rails.
func mpdkrAddFenceSegment(postMesh, railMesh *mpdkrSubmesh, x0, z0, x1, z1, fenceH float64, nRails int, withCaps bool) {
	dx, dz := x1-x0, z1-z0
	segLen := math.Hypot(dx, dz)
	if segLen < 1e-4 {
		return
	}
	ry := -math.Atan2(dz, dx)
	postW := 0.11

	// Intermediate posts every ~1.8m.
	spans := int(math.Ceil(segLen / 1.85))
	if spans < 1 {
		spans = 1
	}
	for i := 0; i <= spans; i++ {
		t := float64(i) / float64(spans)
		px := x0 + dx*t
		pz := z0 + dz*t
		if !postMesh.addPost(px, pz) {
			continue
		}
		postMesh.addBox(px-postW*0.5, 0, pz-postW*0.5, px+postW*0.5, fenceH, pz+postW*0.5)
		if withCaps {
			postMesh.addPyramidCap(px, fenceH, pz, postW*0.58, 0.055)
		}
	}

	// Evenly distributed horizontal rails.
	yMin := 0.28
	yMax := fenceH - 0.14
	mx, mz := (x0+x1)*0.5, (z0+z1)*0.5
	for r := 0; r < nRails; r++ {
		var y float64
		if nRails == 1 {
			y = (yMin + yMax) * 0.5
		} else {
			y = yMin + (yMax-yMin)*float64(r)/float64(nRails-1)
		}
		railMesh.addRotatedBox(mx, y, mz, segLen, 0.095, 0.036, 0, ry, 0)
	}
}

// addSwingGate builds a hinged paddock gate pivoted at (hx, hz) along base angle baseYaw,
// opening outward when open is true.
func mpdkrAddSwingGate(frameMesh, ironMesh *mpdkrSubmesh, hx, hz, gateW, gateH, baseYaw float64, nRails int, open bool) {
	yaw := baseYaw
	if open {
		yaw += 1.26 // ~72 degrees swung open
	}
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	localToWorld := func(lx, lz float64) (float64, float64) {
		return hx + lx*cosY + lz*sinY, hz - lx*sinY + lz*cosY
	}

	// Vertical hinge stile and latch stile.
	yBot := 0.14
	yTop := gateH - 0.06
	stileH := yTop - yBot
	stileCY := (yBot + yTop) * 0.5

	sx0, sz0 := localToWorld(0.05, 0)
	frameMesh.addRotatedBox(sx0, stileCY, sz0, 0.08, stileH, 0.055, 0, yaw, 0)
	sx1, sz1 := localToWorld(gateW-0.05, 0)
	frameMesh.addRotatedBox(sx1, stileCY, sz1, 0.08, stileH, 0.055, 0, yaw, 0)

	// Horizontal gate rails.
	yMin := yBot + 0.12
	yMax := yTop - 0.08
	mx, mz := localToWorld(gateW*0.5, 0)
	for r := 0; r < nRails; r++ {
		var y float64
		if nRails == 1 {
			y = (yMin + yMax) * 0.5
		} else {
			y = yMin + (yMax-yMin)*float64(r)/float64(nRails-1)
		}
		frameMesh.addRotatedBox(mx, y, mz, gateW-0.08, 0.085, 0.038, 0, yaw, 0)
	}

	// Diagonal cross-brace for structural realism.
	diagLen := math.Hypot(gateW-0.16, stileH-0.22)
	diagAngle := math.Atan2(stileH-0.22, gateW-0.16)
	frameMesh.addRotatedBox(mx, stileCY, mz, diagLen, 0.065, 0.030, 0, yaw, diagAngle)

	// Dark iron strap hinges near top and bottom of hinge stile.
	for _, hy := range []float64{yMin, yMax} {
		ihx, ihz := localToWorld(0.14, 0.032)
		ironMesh.addRotatedBox(ihx, hy, ihz, 0.30, 0.042, 0.014, 0, yaw, 0)
		// Hinge pin barrel.
		px, pz := localToWorld(0.0, 0.0)
		ironMesh.addBoxCenter(px, hy, pz, 0.036, 0.09, 0.036)
	}

	// Slide-bolt latch on the free end.
	lx, lz := localToWorld(gateW-0.06, 0.034)
	ironMesh.addRotatedBox(lx, yMax-0.04, lz, 0.18, 0.032, 0.022, 0, yaw, 0)
}

// --- Style 1: Shelter (3-sided timber run-in paddock lean-to shelter) ---

func mpdkrBuildShelter(b *mpdkrBuilder, opts mpdkrOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	padH := 0.04

	// Compacted earth/sand footing pad resting at y = 0.
	b.footing.addBox(-W*0.5, 0, -D*0.5, W*0.5, padH, D*0.5)

	// Shelter dimensions: occupies center-left portion, leaving space for fence wings, gate, and trough.
	shW := W * 0.66
	shD := D * 0.68
	shX0 := -shW * 0.5
	shX1 := shW * 0.5
	shZBack := -D*0.5 + 0.16
	shZFront := shZBack + shD

	frontH := H
	backH := math.Max(1.15, H*0.78)
	postW := 0.14

	// 6 main structural posts (3 back, 3 front) with dark iron anchor shoes.
	postXs := []float64{shX0 + postW*0.5, 0, shX1 - postW*0.5}
	for _, px := range postXs {
		// Back post
		b.iron.addBoxCenter(px, padH+0.04, shZBack, postW+0.03, 0.08, postW+0.03)
		b.timberDark.addBox(px-postW*0.5, padH, shZBack-postW*0.5, px+postW*0.5, backH, shZBack+postW*0.5)
	}
	// Front corner posts (leave center open for horses to walk in).
	for _, px := range []float64{shX0 + postW*0.5, shX1 - postW*0.5} {
		b.iron.addBoxCenter(px, padH+0.04, shZFront, postW+0.03, 0.08, postW+0.03)
		b.timberDark.addBox(px-postW*0.5, padH, shZFront-postW*0.5, px+postW*0.5, frontH, shZFront+postW*0.5)
	}

	// Front header beam and rear wall plate.
	b.timberDark.addBox(shX0-0.06, frontH-0.16, shZFront-0.08, shX1+0.06, frontH, shZFront+0.08)
	b.timberDark.addBox(shX0-0.06, backH-0.14, shZBack-0.08, shX1+0.06, backH, shZBack+0.08)

	// Corner knee braces at front opening.
	b.timberDark.addRotatedBox(shX0+0.36, frontH-0.38, shZFront, 0.62, 0.09, 0.09, 0, 0, 0.78)
	b.timberDark.addRotatedBox(shX1-0.36, frontH-0.38, shZFront, 0.62, 0.09, 0.09, 0, 0, -0.78)

	// 3-sided timber plank walls (back, left, right): dark kick-boards below, cedar siding above.
	kickH := math.Min(0.62, backH*0.32)
	b.timberDark.addBox(shX0+0.04, padH, shZBack-0.03, shX1-0.04, padH+kickH, shZBack+0.03)
	b.timberDark.addBox(shX0-0.03, padH, shZBack+0.04, shX0+0.03, padH+kickH, shZFront-0.04)
	b.timberDark.addBox(shX1-0.03, padH, shZBack+0.04, shX1+0.03, padH+kickH, shZFront-0.04)

	// Horizontal cedar siding courses on back wall.
	backCourses := 7
	courseH := (backH - 0.14 - (padH + kickH)) / float64(backCourses)
	for i := 0; i < backCourses; i++ {
		y0 := padH + kickH + float64(i)*courseH
		y1 := y0 + courseH - 0.008
		jitter := (rng.Float64() - 0.5) * 0.008
		b.cedar.addBox(shX0+0.04, y0, shZBack-0.028+jitter, shX1-0.04, y1, shZBack+0.028+jitter)
	}

	// Side walls (stepped top courses to follow roof slope cleanly).
	sideCourses := 8
	for _, sx := range []float64{shX0, shX1} {
		for i := 0; i < sideCourses; i++ {
			t0 := float64(i) / float64(sideCourses)
			t1 := float64(i+1) / float64(sideCourses)
			y0 := padH + kickH + t0*(frontH-0.14-(padH+kickH))
			y1 := padH + kickH + t1*(frontH-0.14-(padH+kickH)) - 0.008
			// Clip Z range where y1 exceeds roof line.
			zStart := shZBack + 0.04
			if y1 > backH-0.12 {
				frac := (y1 - (backH - 0.12)) / math.Max(0.01, (frontH-0.12)-(backH-0.12))
				zStart = shZBack + frac*(shZFront-shZBack)
			}
			if zStart < shZFront-0.06 {
				jitter := (rng.Float64() - 0.5) * 0.006
				b.cedar.addBox(sx-0.026+jitter, y0, zStart, sx+0.026+jitter, y1, shZFront-0.04)
			}
		}
	}

	// Slanted rafters and corrugated galvanized metal roof.
	overhangX := 0.24
	overhangZ := 0.30
	roofZ0 := shZBack - overhangZ
	roofZ1 := shZFront + overhangZ
	roofSpanZ := roofZ1 - roofZ0
	slopeAngle := math.Atan2(frontH-backH, shZFront-shZBack)
	roofLen := roofSpanZ / math.Cos(slopeAngle)
	roofMidZ := (roofZ0 + roofZ1) * 0.5
	roofMidY := (frontH+backH)*0.5 + 0.06

	nRafters := 5
	for i := 0; i < nRafters; i++ {
		t := float64(i) / float64(nRafters-1)
		rx := (shX0 - overhangX*0.5) + t*(shW+overhangX)
		b.timberDark.addRotatedBox(rx, roofMidY-0.04, roofMidZ, 0.07, 0.10, roofLen, -slopeAngle, 0, 0)
	}
	// Corrugated roof base sheet + raised corrugation ribs.
	roofW := shW + 2*overhangX
	b.galvanized.addRotatedBox(0, roofMidY+0.03, roofMidZ, roofW, 0.03, roofLen, -slopeAngle, 0, 0)
	nRibs := int(math.Max(8, math.Round(roofW/0.22)))
	for i := 0; i < nRibs; i++ {
		t := (float64(i) + 0.5) / float64(nRibs)
		rx := -roofW*0.5 + t*roofW
		b.galvanized.addRotatedBox(rx, roofMidY+0.055, roofMidZ, 0.045, 0.026, roofLen-0.02, -slopeAngle, 0, 0)
	}
	// Dark iron front fascia edge strip.
	b.iron.addBox(-roofW*0.5, frontH+0.02, roofZ1-0.03, roofW*0.5, frontH+0.11, roofZ1+0.01)

	// Interior wall hay rack on back wall + golden hay fill + floor straw bedding.
	rackW := math.Min(1.35, shW*0.42)
	rackY0 := padH + 0.85
	rackY1 := rackY0 + 0.62
	rackZ := shZBack + 0.08
	b.timberDark.addBox(-rackW*0.5, rackY0, rackZ, rackW*0.5, rackY0+0.05, rackZ+0.24)
	b.timberDark.addBox(-rackW*0.5, rackY1-0.05, rackZ, rackW*0.5, rackY1, rackZ+0.34)
	nBars := 8
	for i := 0; i < nBars; i++ {
		bx := -rackW*0.46 + float64(i)*(rackW*0.92)/float64(nBars-1)
		b.galvanized.addRotatedBox(bx, (rackY0+rackY1)*0.5, rackZ+0.28, 0.018, rackY1-rackY0+0.02, 0.018, 0.16, 0, 0)
	}
	b.hay.addBox(-rackW*0.44, rackY0+0.05, rackZ+0.03, rackW*0.44, rackY1-0.06, rackZ+0.26)

	// Loose straw bedding tufts inside shelter.
	for i := 0; i < 6; i++ {
		tx := shX0 + 0.35 + rng.Float64()*(shW-0.70)
		tz := shZBack + 0.35 + rng.Float64()*(shD-0.70)
		tw := 0.32 + rng.Float64()*0.36
		td := 0.24 + rng.Float64()*0.30
		b.hay.addRotatedBox(tx, padH+0.025, tz, tw, 0.05, td, 0, rng.Float64()*math.Pi, 0)
	}

	// Split-rail paddock fence wings extending from shelter front corners.
	fenceH := math.Min(1.38, H*0.52)
	mpdkrAddFenceSegment(b.cedar, b.cedar, -W*0.5+0.08, shZFront, shX0, shZFront, fenceH, opts.Rails, false)
	mpdkrAddFenceSegment(b.cedar, b.cedar, -W*0.5+0.08, shZFront, -W*0.5+0.08, D*0.5-0.08, fenceH, opts.Rails, false)

	// Right wing with hinged paddock swing gate.
	gateW := math.Max(0.75, (W*0.5-0.08)-shX1)
	b.cedar.addBox(W*0.5-0.14, 0, shZFront-0.06, W*0.5-0.02, fenceH+0.04, shZFront+0.06)
	mpdkrAddSwingGate(b.cedar, b.iron, shX1+0.06, shZFront, gateW-0.12, fenceH, 0, opts.Rails, opts.Gate)

	// Galvanized water trough outside near right front apron.
	troughX := shX1 - 0.52
	troughZ := math.Min(D*0.5-0.36, shZFront+0.44)
	tW, tD, tH := 1.05, 0.52, 0.46
	wallT := 0.035
	b.galvanized.addBoxCenter(troughX, padH+0.02, troughZ, tW, 0.04, tD)
	b.galvanized.addBox(troughX-tW*0.5, padH, troughZ-tD*0.5, troughX+tW*0.5, padH+tH, troughZ-tD*0.5+wallT)
	b.galvanized.addBox(troughX-tW*0.5, padH, troughZ+tD*0.5-wallT, troughX+tW*0.5, padH+tH, troughZ+tD*0.5)
	b.galvanized.addBox(troughX-tW*0.5, padH, troughZ-tD*0.5, troughX-tW*0.5+wallT, padH+tH, troughZ+tD*0.5)
	b.galvanized.addBox(troughX+tW*0.5-wallT, padH, troughZ-tD*0.5, troughX+tW*0.5, padH+tH, troughZ+tD*0.5)
	// Rolled rim band & water surface.
	b.iron.addBoxCenter(troughX, padH+tH*0.5, troughZ-tD*0.5-0.008, tW+0.02, 0.03, 0.016)
	b.iron.addBoxCenter(troughX, padH+tH*0.5, troughZ+tD*0.5+0.008, tW+0.02, 0.03, 0.016)
	b.water.addBox(troughX-tW*0.5+wallT, padH+tH-0.09, troughZ-tD*0.5+wallT, troughX+tW*0.5-wallT, padH+tH-0.07, troughZ+tD*0.5-wallT)
}

// --- Style 2: Jump (equestrian show-jumping paddock arena section) ---

func mpdkrBuildJump(b *mpdkrBuilder, opts mpdkrOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	padH := 0.04

	// Groomed equestrian sand footing pad at y = 0.
	b.footing.addBox(-W*0.5, 0, -D*0.5, W*0.5, padH, D*0.5)

	// Painted white post-and-rail arena perimeter along back and both sides.
	fenceH := math.Min(1.36, H*0.52)
	mpdkrAddFenceSegment(b.paintWhite, b.paintWhite, -W*0.5+0.08, -D*0.5+0.08, W*0.5-0.08, -D*0.5+0.08, fenceH, opts.Rails, true)
	mpdkrAddFenceSegment(b.paintWhite, b.paintWhite, -W*0.5+0.08, -D*0.5+0.08, -W*0.5+0.08, D*0.5-0.08, fenceH, opts.Rails, true)
	// Right side fence with hinged arena entry gate near front corner.
	gateLen := math.Min(1.35, D*0.42)
	gateZStart := D*0.5 - 0.08 - gateLen
	mpdkrAddFenceSegment(b.paintWhite, b.paintWhite, W*0.5-0.08, -D*0.5+0.08, W*0.5-0.08, gateZStart, fenceH, opts.Rails, true)
	b.paintWhite.addBox(W*0.5-0.14, 0, D*0.5-0.14, W*0.5-0.02, fenceH, D*0.5-0.02)
	b.paintWhite.addPyramidCap(W*0.5-0.08, fenceH, D*0.5-0.08, 0.065, 0.055)
	mpdkrAddSwingGate(b.paintWhite, b.iron, W*0.5-0.08, gateZStart, gateLen-0.06, fenceH, -math.Pi*0.5, opts.Rails, opts.Gate)

	// Centerpiece striped winged oxer hurdle jump.
	poleSpan := math.Min(W*0.56, 3.2)
	oxerSpread := math.Min(D*0.26, 0.95)
	stdH := math.Min(H*0.64, 1.75)
	if stdH < 1.15 {
		stdH = 1.15
	}
	zFront := oxerSpread * 0.5
	zBack := -oxerSpread * 0.5

	// Standards and decorative side wings on left and right.
	for _, side := range []float64{-1, 1} {
		sx := side * (poleSpan * 0.5)
		// Base skids spanning front-to-back standard.
		b.paintWhite.addBoxCenter(sx, padH+0.04, 0, 0.14, 0.08, oxerSpread+0.55)
		b.paintWhite.addBoxCenter(sx+side*0.26, padH+0.04, 0, 0.58, 0.08, 0.14)

		for _, sz := range []float64{zFront, zBack} {
			// Upright standard post + cap.
			b.paintWhite.addBoxCenter(sx, padH+stdH*0.5, sz, 0.10, stdH, 0.10)
			b.paintWhite.addPyramidCap(sx, padH+stdH, sz, 0.065, 0.05)
			// Metallic keyhole track on inner face.
			b.galvanized.addBoxCenter(sx-side*0.055, padH+stdH*0.54, sz, 0.015, stdH*0.72, 0.04)
		}

		// Winged lattice frame extending outward from the front standard.
		wingW := math.Min(0.62, (W*0.5-math.Abs(sx))-0.24)
		if wingW > 0.25 {
			wxOuter := sx + side*wingW
			wingOuterH := stdH * 0.72
			b.paintWhite.addBoxCenter(wxOuter, padH+wingOuterH*0.5, zFront, 0.08, wingOuterH, 0.08)
			b.jumpStripe.addPyramidCap(wxOuter, padH+wingOuterH, zFront, 0.052, 0.045)
			// Top sloped rail & horizontal mid rail.
			wMidX := (sx + wxOuter) * 0.5
			b.paintWhite.addBoxCenter(wMidX, padH+0.26, zFront, wingW, 0.06, 0.04)
			b.jumpStripe.addRotatedBox(wMidX, padH+(stdH*0.90+wingOuterH)*0.5, zFront, wingW, 0.07, 0.05, 0, 0, -side*math.Atan2(stdH*0.90-wingOuterH, wingW))
			// Vertical wing pickets.
			for p := 1; p <= 3; p++ {
				frac := float64(p) / 4.0
				px := sx + side*wingW*frac
				ph := stdH*0.90*(1-frac) + wingOuterH*frac - 0.24
				b.paintWhite.addBoxCenter(px, padH+0.24+ph*0.5, zFront, 0.04, ph, 0.032)
			}
		}
	}

	// Striped horizontal jump poles (2 on front standard, 1 higher on back standard for oxer profile).
	poleRadius := 0.046
	poles := []struct {
		y float64
		z float64
	}{
		{padH + stdH*0.36, zFront},
		{padH + stdH*0.66, zFront},
		{padH + stdH*0.76, zBack},
	}
	nBands := 7
	bandLen := (poleSpan - 0.08) / float64(nBands)
	for _, pl := range poles {
		// Jump cups on left and right standards.
		for _, side := range []float64{-1, 1} {
			cx := side * (poleSpan*0.5 - 0.07)
			b.galvanized.addBoxCenter(cx, pl.y-poleRadius-0.015, pl.z, 0.06, 0.03, 0.08)
		}
		// Alternating colored and white pole bands.
		for i := 0; i < nBands; i++ {
			x0 := -(poleSpan-0.08)*0.5 + float64(i)*bandLen
			x1 := x0 + bandLen
			target := b.paintWhite
			if i%2 == 1 {
				target = b.jumpStripe
			}
			target.addCylinderX(x0, x1, pl.y, pl.z, poleRadius, 12)
		}
	}

	// Ground line pole resting on sand in front of the oxer.
	for i := 0; i < nBands; i++ {
		x0 := -(poleSpan-0.16)*0.5 + float64(i)*((poleSpan-0.16)/float64(nBands))
		x1 := x0 + (poleSpan-0.16)/float64(nBands)
		target := b.jumpStripe
		if i%2 == 1 {
			target = b.paintWhite
		}
		target.addCylinderX(x0, x1, padH+0.04, zFront+0.26, 0.04, 10)
	}

	// White flower planter boxes beneath the oxer and flanking the wings.
	planterXs := []float64{-poleSpan * 0.28, poleSpan * 0.28}
	for _, px := range planterXs {
		pW, pD, pH := 0.72, 0.30, 0.28
		b.paintWhite.addBoxCenter(px, padH+pH*0.5, 0, pW, pH, pD)
		b.footing.addBoxCenter(px, padH+pH+0.01, 0, pW-0.08, 0.03, pD-0.08)
		// Foliage shrubs & bloom clusters.
		for k := 0; k < 4; k++ {
			fx := px - pW*0.34 + float64(k)*(pW*0.68)/3.0 + (rng.Float64()-0.5)*0.04
			fz := (rng.Float64() - 0.5) * 0.06
			fh := 0.16 + rng.Float64()*0.09
			b.foliage.addRotatedBox(fx, padH+pH+fh*0.5, fz, 0.15, fh, 0.15, 0, rng.Float64()*math.Pi, 0)
			b.jumpStripe.addBoxCenter(fx, padH+pH+fh+0.025, fz, 0.065, 0.05, 0.065)
		}
	}
}

// --- Style 3: Feeder (ranch pasture feeding station with covered hay-bale crib) ---

func mpdkrBuildFeeder(b *mpdkrBuilder, opts mpdkrOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	padH := 0.04

	// Compacted pasture earth pad at y = 0.
	b.footing.addBox(-W*0.5, 0, -D*0.5, W*0.5, padH, D*0.5)

	// L-shaped split-rail corral corner along back (-Z) and left (-X) edges.
	fenceH := math.Min(1.36, H*0.50)
	mpdkrAddFenceSegment(b.cedar, b.cedar, -W*0.5+0.08, -D*0.5+0.08, W*0.5-0.08, -D*0.5+0.08, fenceH, opts.Rails, false)
	mpdkrAddFenceSegment(b.cedar, b.cedar, -W*0.5+0.08, -D*0.5+0.08, -W*0.5+0.08, D*0.5-0.08, fenceH, opts.Rails, false)

	// Hinged pasture swing gate on front-right side.
	gateW := math.Min(1.45, W*0.34)
	gateHingeX := W*0.5 - 0.08 - gateW
	b.cedar.addBox(gateHingeX-0.06, 0, D*0.5-0.14, gateHingeX+0.06, fenceH+0.04, D*0.5-0.02)
	b.cedar.addBox(W*0.5-0.14, 0, D*0.5-0.14, W*0.5-0.02, fenceH+0.04, D*0.5-0.02)
	mpdkrAddSwingGate(b.cedar, b.iron, gateHingeX+0.04, D*0.5-0.08, gateW-0.10, fenceH, 0, opts.Rails, opts.Gate)

	// Covered timber hay-bale crib centered slightly toward back-left.
	cribCX := -W * 0.06
	cribCZ := -D * 0.04
	cribW := math.Min(W*0.44, 2.15)
	cribD := math.Min(D*0.46, 1.65)
	eaveH := math.Max(1.45, H*0.76)
	ridgeH := H

	// 4 heavy corner posts with iron base plates.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := cribCX + sx*(cribW*0.5-0.06)
			pz := cribCZ + sz*(cribD*0.5-0.06)
			b.iron.addBoxCenter(px, padH+0.04, pz, 0.15, 0.08, 0.15)
			b.timberDark.addBoxCenter(px, padH+(eaveH-padH)*0.5, pz, 0.12, eaveH-padH, 0.12)
		}
	}

	// Raised wooden hay trough box & corner skirts.
	troughY0 := padH + 0.34
	troughY1 := padH + 0.78
	b.timberDark.addBoxCenter(cribCX, troughY0, cribCZ, cribW-0.04, 0.06, cribD-0.04)
	b.cedar.addBox(cribCX-cribW*0.5, troughY0, cribCZ-cribD*0.5, cribCX+cribW*0.5, troughY1, cribCZ-cribD*0.5+0.05)
	b.cedar.addBox(cribCX-cribW*0.5, troughY0, cribCZ+cribD*0.5-0.05, cribCX+cribW*0.5, troughY1, cribCZ+cribD*0.5)
	b.cedar.addBox(cribCX-cribW*0.5, troughY0, cribCZ-cribD*0.5, cribCX-cribW*0.5+0.05, troughY1, cribCZ+cribD*0.5)
	b.cedar.addBox(cribCX+cribW*0.5-0.05, troughY0, cribCZ-cribD*0.5, cribCX+cribW*0.5, troughY1, cribCZ+cribD*0.5)

	// Angled hay-saver crib slats around all four sides.
	slatTopY := math.Min(eaveH-0.24, troughY1+0.68)
	nSlatsX := 7
	for i := 0; i < nSlatsX; i++ {
		sx := cribCX - cribW*0.42 + float64(i)*(cribW*0.84)/float64(nSlatsX-1)
		b.galvanized.addBoxCenter(sx, (troughY1+slatTopY)*0.5, cribCZ-cribD*0.5+0.04, 0.022, slatTopY-troughY1, 0.022)
		b.galvanized.addBoxCenter(sx, (troughY1+slatTopY)*0.5, cribCZ+cribD*0.5-0.04, 0.022, slatTopY-troughY1, 0.022)
	}
	nSlatsZ := 5
	for i := 0; i < nSlatsZ; i++ {
		sz := cribCZ - cribD*0.38 + float64(i)*(cribD*0.76)/float64(nSlatsZ-1)
		b.galvanized.addBoxCenter(cribCX-cribW*0.5+0.04, (troughY1+slatTopY)*0.5, sz, 0.022, slatTopY-troughY1, 0.022)
		b.galvanized.addBoxCenter(cribCX+cribW*0.5-0.04, (troughY1+slatTopY)*0.5, sz, 0.022, slatTopY-troughY1, 0.022)
	}
	// Top retaining rail for slats.
	b.timberDark.addBoxCenter(cribCX, slatTopY, cribCZ-cribD*0.5+0.04, cribW, 0.06, 0.06)
	b.timberDark.addBoxCenter(cribCX, slatTopY, cribCZ+cribD*0.5-0.04, cribW, 0.06, 0.06)

	// Golden hay bales stacked inside the crib with dark twine bands.
	baleW := cribW * 0.40
	baleH := 0.42
	baleD := cribD * 0.72
	for _, side := range []float64{-1, 1} {
		bx := cribCX + side*(baleW*0.52)
		by := troughY0 + 0.03 + baleH*0.5
		b.hay.addBoxCenter(bx, by, cribCZ, baleW, baleH, baleD)
		// Twine straps.
		b.timberDark.addBoxCenter(bx-baleW*0.24, by, cribCZ, 0.022, baleH+0.01, baleD+0.01)
		b.timberDark.addBoxCenter(bx+baleW*0.24, by, cribCZ, 0.022, baleH+0.01, baleD+0.01)
	}
	// Upper cross-stacked hay bale.
	topBaleY := troughY0 + 0.03 + baleH + baleH*0.44
	b.hay.addRotatedBox(cribCX, topBaleY, cribCZ, baleW*1.15, baleH*0.86, baleD*0.82, 0, (rng.Float64()-0.5)*0.12, 0)

	// Spare hay bale resting beside the crib + scattered straw tufts.
	spareX := cribCX - cribW*0.5 - 0.36
	spareZ := cribCZ + 0.12
	if spareX-0.30 > -W*0.5+0.14 {
		b.hay.addRotatedBox(spareX, padH+0.20, spareZ, 0.56, 0.40, 0.84, 0, 0.18, 0)
	}
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + rng.Float64()*0.4
		rad := math.Max(cribW, cribD)*0.55 + rng.Float64()*0.35
		tx := math.Max(-W*0.44, math.Min(W*0.44, cribCX+math.Cos(ang)*rad))
		tz := math.Max(-D*0.44, math.Min(D*0.44, cribCZ+math.Sin(ang)*rad))
		b.hay.addRotatedBox(tx, padH+0.022, tz, 0.28+rng.Float64()*0.25, 0.044, 0.22+rng.Float64()*0.20, 0, rng.Float64()*math.Pi, 0)
	}

	// Gable corrugated galvanized metal roof over the hay crib.
	roofOverX := 0.26
	roofOverZ := 0.28
	halfSpanZ := cribD*0.5 + roofOverZ
	riseY := math.Max(0.28, ridgeH-eaveH)
	pitch := math.Atan2(riseY, halfSpanZ)
	panelLen := math.Hypot(halfSpanZ, riseY)
	roofW := cribW + 2*roofOverX

	// Top tie beams & gable king posts.
	b.timberDark.addBoxCenter(cribCX, eaveH, cribCZ-cribD*0.5+0.06, cribW+0.08, 0.09, 0.09)
	b.timberDark.addBoxCenter(cribCX, eaveH, cribCZ+cribD*0.5-0.06, cribW+0.08, 0.09, 0.09)
	for _, sx := range []float64{-1, 1} {
		gx := cribCX + sx*(cribW*0.5-0.06)
		b.timberDark.addBoxCenter(gx, eaveH+riseY*0.5, cribCZ, 0.08, riseY, 0.08)
		b.iron.addBoxCenter(gx, eaveH+riseY-0.06, cribCZ, 0.12, 0.14, 0.14)
	}
	// Two pitched roof slopes + ridge cap.
	b.galvanized.addRotatedBox(cribCX, eaveH+riseY*0.5+0.02, cribCZ-halfSpanZ*0.5, roofW, 0.032, panelLen, -pitch, 0, 0)
	b.galvanized.addRotatedBox(cribCX, eaveH+riseY*0.5+0.02, cribCZ+halfSpanZ*0.5, roofW, 0.032, panelLen, pitch, 0, 0)
	b.iron.addBoxCenter(cribCX, eaveH+riseY+0.04, cribCZ, roofW+0.02, 0.055, 0.10)

	// Salt-lick block post in the front-left / right pasture corner.
	saltX := math.Min(W*0.5-0.42, cribCX+cribW*0.5+0.55)
	saltZ := math.Max(-D*0.5+0.42, cribCZ-0.25)
	saltPostH := 0.92
	b.cedar.addBoxCenter(saltX, padH+saltPostH*0.5, saltZ, 0.13, saltPostH, 0.13)
	b.timberDark.addBoxCenter(saltX, padH+saltPostH+0.02, saltZ, 0.30, 0.04, 0.30)
	b.iron.addBoxCenter(saltX, padH+saltPostH-0.06, saltZ, 0.16, 0.04, 0.16)
	b.salt.addBoxCenter(saltX, padH+saltPostH+0.15, saltZ, 0.22, 0.22, 0.22)
}

// --- Scene assembly and GLB export ---

func mpdkrBuildScene(opts mpdkrOptions) (*scenemodel.Built, mpdkrReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !mpdkrValidStyle(style) {
		return nil, mpdkrReport{}, fmt.Errorf("gen mesh paddock: invalid style %q", opts.Style)
	}
	if opts.Width < mpdkrMinDim || opts.Width > mpdkrMaxDim ||
		opts.Depth < mpdkrMinDim || opts.Depth > mpdkrMaxDim ||
		opts.Height < mpdkrMinDim || opts.Height > mpdkrMaxDim {
		return nil, mpdkrReport{}, fmt.Errorf("gen mesh paddock: dimensions out of range [1.2, 24.0]")
	}
	if opts.Rails < mpdkrMinRails || opts.Rails > mpdkrMaxRails {
		return nil, mpdkrReport{}, fmt.Errorf("gen mesh paddock: rails out of range [1, 6]")
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	pal := mpdkrBuildPalette(opts.Seed)
	b := mpdkrNewBuilder()

	switch style {
	case mpdkrStyleShelter:
		mpdkrBuildShelter(b, opts, rng)
	case mpdkrStyleJump:
		mpdkrBuildJump(b, opts, rng)
	case mpdkrStyleFeeder:
		mpdkrBuildFeeder(b, opts, rng)
	}

	slots := []struct {
		sub  *mpdkrSubmesh
		spec mpdkrMatSpec
	}{
		{b.cedar, pal.cedar},
		{b.timberDark, pal.timberDark},
		{b.paintWhite, pal.paintWhite},
		{b.jumpStripe, pal.jumpStripe},
		{b.galvanized, pal.galvanized},
		{b.iron, pal.iron},
		{b.hay, pal.hay},
		{b.footing, pal.footing},
		{b.water, pal.water},
		{b.foliage, pal.foliage},
		{b.salt, pal.salt},
	}

	var parts []scenemodel.Part
	var matNames []string
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.spec.name,
			BaseColor: math3d.Vec4{
				X: sl.spec.color[0],
				Y: sl.spec.color[1],
				Z: sl.spec.color[2],
				W: sl.spec.color[3],
			},
			Metallic:    sl.spec.metallic,
			Roughness:   sl.spec.roughness,
			AlphaMode:   sl.spec.alpha,
			DoubleSided: sl.spec.doubleSid,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("paddock")
	if err := root.AddChild(node); err != nil {
		return nil, mpdkrReport{}, fmt.Errorf("gen mesh paddock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"paddock": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "paddock",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mpdkrReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Rails:     opts.Rails,
		Gate:      opts.Gate,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpdkrCleanVec3(bMin),
		BoundsMax: mpdkrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpdkrWriteGLB(outPath string, opts mpdkrOptions) (mpdkrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpdkrReport{}, errors.New("gen mesh paddock: output path is required")
	}

	built, rep, err := mpdkrBuildScene(opts)
	if err != nil {
		return mpdkrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpdkrReport{}, fmt.Errorf("gen mesh paddock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpdkrReport{}, fmt.Errorf("gen mesh paddock: mkdir: %w", err)
	}
	if err := mpdkrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpdkrReport{}, fmt.Errorf("gen mesh paddock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mpdkrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mpdkr-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func mpdkrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}
