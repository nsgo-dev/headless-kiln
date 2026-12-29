package meshwa

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mgdtDefaultStyle       = "military"
	mgdtDefaultWidth       = 3.2
	mgdtDefaultDepth       = 3.2
	mgdtDefaultHeight      = 8.5
	mgdtDefaultSearchlight = true
	mgdtDefaultSeed        = int64(1)

	mgdtMinSpan   = 1.5
	mgdtMaxSpan   = 12.0
	mgdtMinHeight = 4.0
	mgdtMaxHeight = 24.0
)

// mgdtCommand builds the military-steel, frontier and scifi-guard styles of kiln gen mesh watchtower, the models kiln gen mesh guardtower made before it was merged into watchtower.
var mgdtCommand = &clikit.Command{
	Name:   "meshwatchtower",
	Define: mgdtDefine,
}

type mgdtOptions struct {
	Style       string
	Width       float64
	Depth       float64
	Height      float64
	Searchlight bool
	Seed        int64
}

type mgdtReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Searchlight bool       `json:"searchlight"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mgdtResult struct {
	clikit.Result
	mgdtReport
}

func mgdtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		style       string
		width       float64
		depth       float64
		height      float64
		searchlight bool
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgdtDefaultStyle, "guard tower `style`: military, frontier, or scifi")
	fs.Float64Var(&width, "width", mgdtDefaultWidth, "tower footprint `width` in meters (1.5..12.0)")
	fs.Float64Var(&depth, "depth", mgdtDefaultDepth, "tower footprint `depth` in meters (1.5..12.0)")
	fs.Float64Var(&height, "height", mgdtDefaultHeight, "overall tower `height` in meters (4.0..24.0)")
	fs.BoolVar(&searchlight, "spotlight", mgdtDefaultSearchlight, "include swivel searchlight, hanging lantern, or illumination pods")
	fs.Int64Var(&seed, "seed", mgdtDefaultSeed, "deterministic PRNG `seed` for detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh watchtower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh watchtower needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "military", "frontier", "scifi":
		default:
			return clikit.Usagef("-style must be military, frontier, or scifi, got %q", style)
		}

		if !mgdtIsFinite(width) || width < mgdtMinSpan || width > mgdtMaxSpan {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mgdtMinSpan, mgdtMaxSpan, width)
		}
		if !mgdtIsFinite(depth) || depth < mgdtMinSpan || depth > mgdtMaxSpan {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mgdtMinSpan, mgdtMaxSpan, depth)
		}
		if !mgdtIsFinite(height) || height < mgdtMinHeight || height > mgdtMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mgdtMinHeight, mgdtMaxHeight, height)
		}

		opts := mgdtOptions{
			Style:       styleNorm,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Searchlight: searchlight,
			Seed:        seed,
		}

		rep, err := mgdtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgdtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwatchtower"},
			mgdtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, searchlight=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Searchlight, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG & Math Helpers
// ============================================================================

type mgdtRNG struct {
	state uint64
}

func mgdtNewRNG(seed int64) *mgdtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgdtRNG{state: s}
}

func (r *mgdtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mgdtRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mgdtRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mgdtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgdtSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mgdtAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mgdtScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mgdtCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgdtNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-9 || !mgdtIsFinite(l) {
		return [3]float64{0, 1, 0}
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}
}

func mgdtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// ============================================================================
// Submesh & Primitive Builders
// ============================================================================

type mgdtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgdtMeshSet struct {
	concrete  *mgdtSubmesh
	steel     *mgdtSubmesh
	darkMetal *mgdtSubmesh
	timber    *mgdtSubmesh
	burlap    *mgdtSubmesh
	glass     *mgdtSubmesh
	emissive  *mgdtSubmesh
	beacon    *mgdtSubmesh
}

func mgdtNewMeshSet() *mgdtMeshSet {
	return &mgdtMeshSet{
		concrete:  &mgdtSubmesh{},
		steel:     &mgdtSubmesh{},
		darkMetal: &mgdtSubmesh{},
		timber:    &mgdtSubmesh{},
		burlap:    &mgdtSubmesh{},
		glass:     &mgdtSubmesh{},
		emissive:  &mgdtSubmesh{},
		beacon:    &mgdtSubmesh{},
	}
}

func (ms *mgdtMeshSet) allSubmeshes() []*mgdtSubmesh {
	return []*mgdtSubmesh{
		ms.concrete,
		ms.steel,
		ms.darkMetal,
		ms.timber,
		ms.burlap,
		ms.glass,
		ms.emissive,
		ms.beacon,
	}
}

func (s *mgdtSubmesh) addTri(p0, p1, p2, n [3]float64, uv0, uv1, uv2 [2]float64) {
	base := uint32(len(s.positions))
	nv := mgdtNorm3(n)
	n32 := math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	s.normals = append(s.normals, n32, n32, n32)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mgdtSubmesh) addQuad(p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	base := uint32(len(s.positions))
	nv := mgdtNorm3(n)
	n32 := math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	s.normals = append(s.normals, n32, n32, n32, n32)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mgdtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y top
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[3]float64{0, 1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[3]float64{0, -1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// +Z front
	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[3]float64{0, 0, 1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[3]float64{0, 0, -1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[3]float64{1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[3]float64{-1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
}

// addOrientedBox adds a rectangular box centered at c with orthonormal basis axes (ux, uy, uz) and sizes (sx, sy, sz).
func (s *mgdtSubmesh) addOrientedBox(c, ux, uy, uz [3]float64, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ux = mgdtNorm3(ux)
	uy = mgdtNorm3(uy)
	uz = mgdtNorm3(uz)
	hx := mgdtScale3(ux, sx*0.5)
	hy := mgdtScale3(uy, sy*0.5)
	hz := mgdtScale3(uz, sz*0.5)

	pt := func(ax, ay, az float64) [3]float64 {
		p := c
		p = mgdtAdd3(p, mgdtScale3(hx, ax))
		p = mgdtAdd3(p, mgdtScale3(hy, ay))
		p = mgdtAdd3(p, mgdtScale3(hz, az))
		return p
	}

	// +Y
	s.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1),
		uy, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y
	s.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1),
		mgdtScale3(uy, -1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// +Z
	s.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1),
		uz, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z
	s.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1),
		mgdtScale3(uz, -1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X
	s.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1),
		ux, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X
	s.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1),
		mgdtScale3(ux, -1), [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
}

// addBeam adds a rectangular strut from p0 to p1 with cross-section thickness w x t.
func (s *mgdtSubmesh) addBeam(p0, p1 [3]float64, w, t float64) {
	d := mgdtSub3(p1, p0)
	length := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if length <= 1e-6 || w <= 1e-6 || t <= 1e-6 {
		return
	}
	dir := mgdtScale3(d, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := mgdtNorm3(mgdtCross3(ref, dir))
	up := mgdtNorm3(mgdtCross3(dir, right))
	mid := mgdtScale3(mgdtAdd3(p0, p1), 0.5)
	s.addOrientedBox(mid, right, up, dir, w, t, length)
}

// addTube adds a cylindrical tube between p0 and p1 with given radii and radial segments.
func (s *mgdtSubmesh) addTube(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	d := mgdtSub3(p1, p0)
	length := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if length <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	axis := mgdtScale3(d, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	ux := mgdtNorm3(mgdtCross3(ref, axis))
	uy := mgdtNorm3(mgdtCross3(axis, ux))

	circ := 2.0 * math.Pi * math.Max(r0, r1)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		rad0 := mgdtAdd3(mgdtScale3(ux, ca0), mgdtScale3(uy, sa0))
		rad1 := mgdtAdd3(mgdtScale3(ux, ca1), mgdtScale3(uy, sa1))

		v00 := mgdtAdd3(p0, mgdtScale3(rad0, r0))
		v10 := mgdtAdd3(p0, mgdtScale3(rad1, r0))
		v11 := mgdtAdd3(p1, mgdtScale3(rad1, r1))
		v01 := mgdtAdd3(p1, mgdtScale3(rad0, r1))

		nMid := mgdtNorm3(mgdtAdd3(mgdtAdd3(rad0, rad1), mgdtScale3(axis, slope*2.0)))
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ

		s.addQuad(v00, v10, v11, v01, nMid,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})

		if capEnds {
			if r0 > 1e-6 {
				s.addTri(p0, v10, v00, mgdtScale3(axis, -1),
					[2]float64{0.5, 0.5},
					[2]float64{0.5 + 0.5*ca1, 0.5 + 0.5*sa1},
					[2]float64{0.5 + 0.5*ca0, 0.5 + 0.5*sa0})
			}
			if r1 > 1e-6 {
				s.addTri(p1, v01, v11, axis,
					[2]float64{0.5, 0.5},
					[2]float64{0.5 + 0.5*ca0, 0.5 + 0.5*sa0},
					[2]float64{0.5 + 0.5*ca1, 0.5 + 0.5*sa1})
			}
		}
	}
}

// addVerticalFrustum adds a Y-aligned polygonal frustum/prism with optional angle offset (e.g., hex or cylinder).
func (s *mgdtSubmesh) addVerticalFrustum(cx, y0, y1, cz, r0, r1 float64, segs int, angleOffset float64, capEnds bool) {
	if y1-y0 <= 1e-6 || segs < 3 {
		return
	}
	h := y1 - y0
	circ := 2.0 * math.Pi * math.Max(r0, r1)
	slope := (r0 - r1) / h

	for i := 0; i < segs; i++ {
		a0 := angleOffset + 2.0*math.Pi*float64(i)/float64(segs)
		a1 := angleOffset + 2.0*math.Pi*float64(i+1)/float64(segs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		v00 := [3]float64{cx + ca0*r0, y0, cz + sa0*r0}
		v10 := [3]float64{cx + ca1*r0, y0, cz + sa1*r0}
		v11 := [3]float64{cx + ca1*r1, y1, cz + sa1*r1}
		v01 := [3]float64{cx + ca0*r1, y1, cz + sa0*r1}

		// Outward normal: note (ca, 0, sa) with winding v00 -> v01 -> v11 -> v10 gives outward normal in RH coords.
		am := 0.5 * (a0 + a1)
		n := mgdtNorm3([3]float64{math.Cos(am), slope, math.Sin(am)})
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ

		s.addQuad(v00, v01, v11, v10, n,
			[2]float64{u0, 0}, [2]float64{u0, h}, [2]float64{u1, h}, [2]float64{u1, 0})

		if capEnds {
			if r0 > 1e-6 {
				s.addTri([3]float64{cx, y0, cz}, v00, v10, [3]float64{0, -1, 0},
					[2]float64{0.5, 0.5},
					[2]float64{0.5 + 0.5*ca0, 0.5 + 0.5*sa0},
					[2]float64{0.5 + 0.5*ca1, 0.5 + 0.5*sa1})
			}
			if r1 > 1e-6 {
				s.addTri([3]float64{cx, y1, cz}, v11, v01, [3]float64{0, 1, 0},
					[2]float64{0.5, 0.5},
					[2]float64{0.5 + 0.5*ca1, 0.5 + 0.5*sa1},
					[2]float64{0.5 + 0.5*ca0, 0.5 + 0.5*sa0})
			}
		}
	}
}

// addSphere adds a UV sphere centered at (cx, cy, cz) with radius r.
func (s *mgdtSubmesh) addSphere(cx, cy, cz, r float64, rings, segs int) {
	if r <= 1e-6 || rings < 3 || segs < 4 {
		return
	}
	for iy := 0; iy < rings; iy++ {
		t0 := math.Pi * float64(iy) / float64(rings)
		t1 := math.Pi * float64(iy+1) / float64(rings)
		y0, r0 := math.Cos(t0)*r, math.Sin(t0)*r
		y1, r1 := math.Cos(t1)*r, math.Sin(t1)*r
		v0 := float64(iy) / float64(rings)
		v1 := float64(iy+1) / float64(rings)

		for ix := 0; ix < segs; ix++ {
			a0 := 2.0 * math.Pi * float64(ix) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ix+1) / float64(segs)
			u0 := float64(ix) / float64(segs)
			u1 := float64(ix+1) / float64(segs)

			p00 := [3]float64{cx + math.Cos(a0)*r0, cy + y0, cz + math.Sin(a0)*r0}
			p10 := [3]float64{cx + math.Cos(a1)*r0, cy + y0, cz + math.Sin(a1)*r0}
			p11 := [3]float64{cx + math.Cos(a1)*r1, cy + y1, cz + math.Sin(a1)*r1}
			p01 := [3]float64{cx + math.Cos(a0)*r1, cy + y1, cz + math.Sin(a0)*r1}

			am := 0.5 * (a0 + a1)
			tm := 0.5 * (t0 + t1)
			n := mgdtNorm3([3]float64{math.Sin(tm) * math.Cos(am), math.Cos(tm), math.Sin(tm) * math.Sin(am)})

			if iy == 0 {
				s.addTri(p00, p11, p01, n, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if iy == rings-1 {
				s.addTri(p00, p10, p01, n, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
			} else {
				s.addQuad(p00, p10, p11, p01, n, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// addSandbag adds a beveled pillow-shaped sandbag centered at c aligned along ux (length) and uz (depth).
func (s *mgdtSubmesh) addSandbag(c, ux, uz [3]float64, length, height, depth float64) {
	ux = mgdtNorm3(ux)
	uz = mgdtNorm3(uz)
	uy := [3]float64{0, 1, 0}

	// Main pillow body
	s.addOrientedBox(c, ux, uy, uz, length*0.86, height*0.82, depth*0.86)
	// Slightly narrower upper/lower crown for rounded bag silhouette
	s.addOrientedBox(mgdtAdd3(c, [3]float64{0, height * 0.44, 0}), ux, uy, uz, length*0.72, height*0.14, depth*0.66)
	// Tapered end ears
	earOff := mgdtScale3(ux, length*0.46)
	s.addOrientedBox(mgdtAdd3(c, earOff), ux, uy, uz, length*0.10, height*0.56, depth*0.68)
	s.addOrientedBox(mgdtSub3(c, earOff), ux, uy, uz, length*0.10, height*0.56, depth*0.68)
}

// addDish adds a parabolic radar dish centered at apex, facing along aimDir, with radius r and depth d.
func (s *mgdtSubmesh) addDish(apex, aimDir [3]float64, r, depth float64, segs int) {
	if r <= 1e-6 || depth <= 1e-6 || segs < 6 {
		return
	}
	axis := mgdtNorm3(aimDir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	ux := mgdtNorm3(mgdtCross3(ref, axis))
	uy := mgdtNorm3(mgdtCross3(axis, ux))

	rings := 3
	thick := math.Max(0.03, r*0.06)
	for ir := 0; ir < rings; ir++ {
		f0 := float64(ir) / float64(rings)
		f1 := float64(ir+1) / float64(rings)
		r0, r1 := f0*r, f1*r
		z0, z1 := f0*f0*depth, f1*f1*depth

		for is := 0; is < segs; is++ {
			a0 := 2.0 * math.Pi * float64(is) / float64(segs)
			a1 := 2.0 * math.Pi * float64(is+1) / float64(segs)
			rad0 := mgdtAdd3(mgdtScale3(ux, math.Cos(a0)), mgdtScale3(uy, math.Sin(a0)))
			rad1 := mgdtAdd3(mgdtScale3(ux, math.Cos(a1)), mgdtScale3(uy, math.Sin(a1)))

			// Front concave face
			p00 := mgdtAdd3(mgdtAdd3(apex, mgdtScale3(axis, z0)), mgdtScale3(rad0, r0))
			p10 := mgdtAdd3(mgdtAdd3(apex, mgdtScale3(axis, z0)), mgdtScale3(rad1, r0))
			p11 := mgdtAdd3(mgdtAdd3(apex, mgdtScale3(axis, z1)), mgdtScale3(rad1, r1))
			p01 := mgdtAdd3(mgdtAdd3(apex, mgdtScale3(axis, z1)), mgdtScale3(rad0, r1))

			// Back convex face offset by -thick*axis
			bOff := mgdtScale3(axis, -thick)
			b00 := mgdtAdd3(p00, bOff)
			b10 := mgdtAdd3(p10, bOff)
			b11 := mgdtAdd3(p11, bOff)
			b01 := mgdtAdd3(p01, bOff)

			u0 := float64(is) / float64(segs)
			u1 := float64(is+1) / float64(segs)
			nFront := mgdtNorm3(mgdtSub3(axis, mgdtScale3(mgdtAdd3(rad0, rad1), 0.25*depth/r)))
			nBack := mgdtScale3(nFront, -1)

			if ir == 0 {
				s.addTri(p00, p01, p11, nFront, [2]float64{0.5, 0.5}, [2]float64{u0, f1}, [2]float64{u1, f1})
				s.addTri(b00, b11, b01, nBack, [2]float64{0.5, 0.5}, [2]float64{u1, f1}, [2]float64{u0, f1})
			} else {
				s.addQuad(p00, p01, p11, p10, nFront, [2]float64{u0, f0}, [2]float64{u0, f1}, [2]float64{u1, f1}, [2]float64{u1, f0})
				s.addQuad(b00, b10, b11, b01, nBack, [2]float64{u0, f0}, [2]float64{u1, f0}, [2]float64{u1, f1}, [2]float64{u0, f1})
			}

			// Rim cap on outermost ring
			if ir == rings-1 {
				nRim := mgdtNorm3(mgdtAdd3(rad0, rad1))
				s.addQuad(p01, b01, b11, p11, nRim, [2]float64{u0, 0}, [2]float64{u0, thick}, [2]float64{u1, thick}, [2]float64{u1, 0})
			}
		}
	}
}

// mgdtAddSearchlight builds a swiveling military/industrial searchlight assembly.
func mgdtAddSearchlight(ms *mgdtMeshSet, basePos [3]float64, yawRad, pitchRad, scale float64) {
	// Pedestal
	pedH := 0.28 * scale
	ms.darkMetal.addVerticalFrustum(basePos[0], basePos[1], basePos[1]+pedH, basePos[2], 0.14*scale, 0.10*scale, 10, 0, true)

	// Yoke pivot
	pivot := [3]float64{basePos[0], basePos[1] + pedH + 0.18*scale, basePos[2]}
	dir := [3]float64{
		math.Sin(yawRad) * math.Cos(pitchRad),
		math.Sin(pitchRad),
		math.Cos(yawRad) * math.Cos(pitchRad),
	}
	dir = mgdtNorm3(dir)
	right := mgdtNorm3([3]float64{math.Cos(yawRad), 0, -math.Sin(yawRad)})
	up := mgdtNorm3(mgdtCross3(dir, right))

	// Yoke arms
	yokeHalf := 0.24 * scale
	ms.darkMetal.addBeam(
		[3]float64{basePos[0], basePos[1] + pedH, basePos[2]},
		mgdtAdd3(pivot, mgdtScale3(right, yokeHalf)),
		0.04*scale, 0.04*scale,
	)
	ms.darkMetal.addBeam(
		[3]float64{basePos[0], basePos[1] + pedH, basePos[2]},
		mgdtAdd3(pivot, mgdtScale3(right, -yokeHalf)),
		0.04*scale, 0.04*scale,
	)

	// Drum housing
	drumBack := mgdtAdd3(pivot, mgdtScale3(dir, -0.22*scale))
	drumFront := mgdtAdd3(pivot, mgdtScale3(dir, 0.20*scale))
	drumR := 0.20 * scale
	ms.darkMetal.addTube(drumBack, drumFront, drumR*0.88, drumR, 14, true)
	// Protective hood/bezel
	hoodFront := mgdtAdd3(drumFront, mgdtScale3(dir, 0.08*scale))
	ms.steel.addTube(drumFront, hoodFront, drumR*1.04, drumR*1.08, 14, false)
	// Emissive lens disc slightly recessed in front
	lensBack := mgdtAdd3(drumFront, mgdtScale3(dir, -0.01*scale))
	lensFront := mgdtAdd3(drumFront, mgdtScale3(dir, 0.025*scale))
	ms.emissive.addTube(lensBack, lensFront, drumR*0.84, drumR*0.84, 14, true)
	// Rear cooling handle
	handlePos := mgdtAdd3(drumBack, mgdtAdd3(mgdtScale3(dir, -0.05*scale), mgdtScale3(up, 0.0)))
	ms.steel.addOrientedBox(handlePos, right, up, dir, 0.16*scale, 0.05*scale, 0.05*scale)
}

// ============================================================================
// Style 1: Military Concrete & Steel Perimeter Guard Tower
// ============================================================================

func mgdtBuildMilitary(ms *mgdtMeshSet, opts mgdtOptions, rng *mgdtRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	// Vertical zoning
	footH := math.Min(0.45, h*0.055)
	deckY := h * 0.60
	deckThick := 0.22
	boothH := math.Max(2.15, h*0.26)
	roofBaseY := deckY + deckThick + boothH
	roofRise := math.Min(0.55, d*0.12)
	if roofBaseY+roofRise > h {
		// Clamp booth height so overall tower stays close to requested height.
		boothH = math.Max(1.8, h-deckY-deckThick-roofRise)
		roofBaseY = deckY + deckThick + boothH
	}

	// Leg batter: legs are slightly wider at ground than at deck underside.
	botHalfX := w * 0.50
	botHalfZ := d * 0.50
	topHalfX := w * 0.41
	topHalfZ := d * 0.41

	cornersSign := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	legThick := math.Max(0.14, math.Min(w, d)*0.055)

	// 1. Concrete foundation footings & 4 steel stilts
	var botPts, topPts [4][3]float64
	for i, sgn := range cornersSign {
		bx, bz := sgn[0]*botHalfX, sgn[1]*botHalfZ
		tx, tz := sgn[0]*topHalfX, sgn[1]*topHalfZ
		botPts[i] = [3]float64{bx, footH, bz}
		topPts[i] = [3]float64{tx, deckY, tz}

		// Tapered concrete footing plinth
		footW := legThick * 3.1
		ms.concrete.addBox(bx, footH*0.5, bz, footW, footH, footW)
		// Steel anchor baseplate
		ms.darkMetal.addBox(bx, footH+0.025, bz, legThick*2.1, 0.05, legThick*2.1)
		// Main steel leg column
		ms.steel.addBeam(botPts[i], topPts[i], legThick, legThick)
	}

	// 2. Multi-tier horizontal girts & X-bracing across all 4 faces
	tiers := 2
	if deckY >= 6.5 {
		tiers = 3
	}
	braceThick := legThick * 0.48
	girtThick := legThick * 0.62

	lerpPt := func(a, b [3]float64, t float64) [3]float64 {
		return [3]float64{
			a[0] + (b[0]-a[0])*t,
			a[1] + (b[1]-a[1])*t,
			a[2] + (b[2]-a[2])*t,
		}
	}

	for tier := 0; tier < tiers; tier++ {
		t0 := float64(tier) / float64(tiers)
		t1 := float64(tier+1) / float64(tiers)
		for f := 0; f < 4; f++ {
			fn := (f + 1) % 4
			p00 := lerpPt(botPts[f], topPts[f], t0)
			p10 := lerpPt(botPts[fn], topPts[fn], t0)
			p01 := lerpPt(botPts[f], topPts[f], t1)
			p11 := lerpPt(botPts[fn], topPts[fn], t1)

			// Horizontal girt at top of tier
			ms.steel.addBeam(p01, p11, girtThick, girtThick)
			// X-braces
			ms.steel.addBeam(p00, p11, braceThick, braceThick)
			ms.steel.addBeam(p10, p01, braceThick, braceThick)
		}
	}

	// 3. Cantilevered catwalk deck & underside gusset brackets
	deckW := w * 1.16
	deckD := d * 1.16
	ms.concrete.addBox(0, deckY+deckThick*0.5, 0, deckW, deckThick, deckD)
	// Steel perimeter deck fascia rim
	rimT := 0.06
	ms.darkMetal.addBox(0, deckY+deckThick*0.5, deckD*0.5+rimT*0.5, deckW+rimT*2, deckThick+0.02, rimT)
	ms.darkMetal.addBox(0, deckY+deckThick*0.5, -deckD*0.5-rimT*0.5, deckW+rimT*2, deckThick+0.02, rimT)
	ms.darkMetal.addBox(deckW*0.5+rimT*0.5, deckY+deckThick*0.5, 0, rimT, deckThick+0.02, deckD)
	ms.darkMetal.addBox(-deckW*0.5-rimT*0.5, deckY+deckThick*0.5, 0, rimT, deckThick+0.02, deckD)

	// Diagonal support gussets from upper leg to overhanging deck corners
	for i, sgn := range cornersSign {
		legAttach := lerpPt(botPts[i], topPts[i], 0.80)
		deckCorner := [3]float64{sgn[0] * deckW * 0.46, deckY, sgn[1] * deckD * 0.46}
		ms.steel.addBeam(legAttach, deckCorner, legThick*0.55, legThick*0.55)
	}

	// 4. Perimeter safety railing (with entry gap on -Z face for ladder)
	railBaseY := deckY + deckThick
	railH := 1.05
	railPostT := 0.045
	railBarT := 0.036
	rx := deckW*0.5 - 0.06
	rz := deckD*0.5 - 0.06
	ladderX := -w * 0.16
	ladderW := 0.48

	// Corner posts
	for _, sgn := range cornersSign {
		ms.steel.addBox(sgn[0]*rx, railBaseY+railH*0.5, sgn[1]*rz, railPostT, railH, railPostT)
	}
	// Front (+Z), Right (+X), Left (-X) full rails + kickplates
	addRailSpan := func(p0, p1 [3]float64) {
		ms.steel.addBeam([3]float64{p0[0], railBaseY + railH, p0[2]}, [3]float64{p1[0], railBaseY + railH, p1[2]}, railBarT, railBarT)
		ms.steel.addBeam([3]float64{p0[0], railBaseY + railH*0.52, p0[2]}, [3]float64{p1[0], railBaseY + railH*0.52, p1[2]}, railBarT*0.85, railBarT*0.85)
		ms.darkMetal.addBeam([3]float64{p0[0], railBaseY + 0.07, p0[2]}, [3]float64{p1[0], railBaseY + 0.07, p1[2]}, 0.025, 0.12)
		// Mid post
		mid := mgdtScale3(mgdtAdd3(p0, p1), 0.5)
		ms.steel.addBox(mid[0], railBaseY+railH*0.5, mid[2], railPostT*0.85, railH, railPostT*0.85)
	}
	addRailSpan([3]float64{-rx, 0, rz}, [3]float64{rx, 0, rz})
	addRailSpan([3]float64{rx, 0, -rz}, [3]float64{rx, 0, rz})
	addRailSpan([3]float64{-rx, 0, -rz}, [3]float64{-rx, 0, rz})

	// Back (-Z) rail split around ladder opening
	gapL := ladderX - ladderW*0.75
	gapR := ladderX + ladderW*0.75
	if gapL > -rx+0.15 {
		ms.steel.addBox(gapL, railBaseY+railH*0.5, -rz, railPostT, railH, railPostT)
		addRailSpan([3]float64{-rx, 0, -rz}, [3]float64{gapL, 0, -rz})
	}
	if gapR < rx-0.15 {
		ms.steel.addBox(gapR, railBaseY+railH*0.5, -rz, railPostT, railH, railPostT)
		addRailSpan([3]float64{gapR, 0, -rz}, [3]float64{rx, 0, -rz})
	}

	// 5. Caged vertical access ladder on -Z face
	ladderZ := -deckD*0.5 - 0.12
	ladderTopY := railBaseY + railH*0.95
	ms.darkMetal.addBox(ladderX-ladderW*0.5, ladderTopY*0.5, ladderZ, 0.04, ladderTopY, 0.05)
	ms.darkMetal.addBox(ladderX+ladderW*0.5, ladderTopY*0.5, ladderZ, 0.04, ladderTopY, 0.05)
	rungSpacing := 0.32
	for y := 0.30; y < railBaseY+0.15; y += rungSpacing {
		ms.darkMetal.addTube(
			[3]float64{ladderX - ladderW*0.5, y, ladderZ},
			[3]float64{ladderX + ladderW*0.5, y, ladderZ},
			0.014, 0.014, 6, true,
		)
	}
	// Safety cage hoops starting at 2.1m up to deck top
	cageStartY := math.Min(2.1, deckY*0.45)
	cageR := 0.38
	cageCenterZ := ladderZ - cageR*0.78
	hoopSegs := 6
	for y := cageStartY; y <= railBaseY+0.2; y += 0.85 {
		for is := 0; is < hoopSegs; is++ {
			a0 := math.Pi * float64(is) / float64(hoopSegs)
			a1 := math.Pi * float64(is+1) / float64(hoopSegs)
			p0 := [3]float64{ladderX + math.Cos(a0)*cageR, y, cageCenterZ - math.Sin(a0)*cageR}
			p1 := [3]float64{ladderX + math.Cos(a1)*cageR, y, cageCenterZ - math.Sin(a1)*cageR}
			ms.steel.addBeam(p0, p1, 0.025, 0.03)
		}
	}
	// Vertical cage straps
	for _, ang := range []float64{math.Pi * 0.2, math.Pi * 0.5, math.Pi * 0.8} {
		sx := ladderX + math.Cos(ang)*cageR
		sz := cageCenterZ - math.Sin(ang)*cageR
		ms.steel.addBeam([3]float64{sx, cageStartY, sz}, [3]float64{sx, railBaseY + 0.2, sz}, 0.022, 0.022)
	}

	// 6. Armored concrete & steel observation booth
	boothW := w * 0.68
	boothD := d * 0.68
	wallT := 0.16
	kneeH := boothH * 0.45
	slitH := boothH * 0.34
	headH := boothH - kneeH - slitH

	// Lower armored concrete knee wall (solid block with armored corner trim)
	ms.concrete.addBox(0, railBaseY+kneeH*0.5, 0, boothW, kneeH, boothD)
	// Upper armored concrete header band
	headY := railBaseY + kneeH + slitH + headH*0.5
	ms.concrete.addBox(0, headY, 0, boothW, headH, boothD)
	// Recessed tinted armored glass observation band
	glassY := railBaseY + kneeH + slitH*0.5
	ms.glass.addBox(0, glassY, 0, boothW-wallT*0.7, slitH+0.02, boothD-wallT*0.7)

	// Corner armored steel pillars & window mullions around the observation slit
	for _, sgn := range cornersSign {
		px := sgn[0] * (boothW*0.5 - wallT*0.45)
		pz := sgn[1] * (boothD*0.5 - wallT*0.45)
		ms.steel.addBox(px, railBaseY+boothH*0.5, pz, wallT*0.95, boothH+0.02, wallT*0.95)
	}
	// Mid mullions on each side
	ms.darkMetal.addBox(0, glassY, boothD*0.5-0.03, 0.07, slitH, 0.07)
	ms.darkMetal.addBox(0, glassY, -boothD*0.5+0.03, 0.07, slitH, 0.07)
	ms.darkMetal.addBox(boothW*0.5-0.03, glassY, 0, 0.07, slitH, 0.07)
	ms.darkMetal.addBox(-boothW*0.5+0.03, glassY, 0, 0.07, slitH, 0.07)
	// Window sill & drip hood ledges
	ms.darkMetal.addBox(0, railBaseY+kneeH+0.025, 0, boothW+0.08, 0.05, boothD+0.08)
	ms.darkMetal.addBox(0, railBaseY+kneeH+slitH-0.02, 0, boothW+0.12, 0.05, boothD+0.12)

	// Rear armored access door (-Z face)
	doorW := math.Min(0.76, boothW*0.36)
	doorH := math.Min(1.92, boothH*0.86)
	ms.darkMetal.addBox(0, railBaseY+doorH*0.5, -boothD*0.5-0.03, doorW, doorH, 0.06)
	ms.steel.addBox(doorW*0.34, railBaseY+doorH*0.48, -boothD*0.5-0.07, 0.08, 0.03, 0.04)

	// 7. Slanted corrugated roof canopy
	roofW := boothW * 1.38
	roofD := boothD * 1.38
	roofPitch := math.Atan2(roofRise, roofD)
	roofUX := [3]float64{1, 0, 0}
	roofUZ := [3]float64{0, -math.Sin(roofPitch), math.Cos(roofPitch)}
	roofUY := [3]float64{0, math.Cos(roofPitch), math.Sin(roofPitch)}
	roofCenter := [3]float64{0, roofBaseY + roofRise*0.5 + 0.06, 0}
	roofLen := math.Sqrt(roofD*roofD + roofRise*roofRise)
	ms.steel.addOrientedBox(roofCenter, roofUX, roofUY, roofUZ, roofW, 0.09, roofLen)

	// Corrugation ribs along roof width
	ribCount := int(math.Max(6, math.Round(roofW/0.24)))
	for i := 0; i < ribCount; i++ {
		f := -0.46 + 0.92*float64(i)/float64(ribCount-1)
		rc := mgdtAdd3(roofCenter, mgdtAdd3(mgdtScale3(roofUX, f*roofW), mgdtScale3(roofUY, 0.065)))
		ms.darkMetal.addOrientedBox(rc, roofUX, roofUY, roofUZ, 0.04, 0.04, roofLen*0.98)
	}

	// 8. Rooftop searchlight, PA loudspeaker horn, beacon & whip antenna
	roofTopYAt := func(z float64) float64 {
		// Higher toward -Z, lower toward +Z
		return roofBaseY + roofRise*(0.5-z/roofD) + 0.11
	}

	if opts.Searchlight {
		slX := boothW * 0.28
		slZ := boothD * 0.26
		slYaw := rng.rangeFloat(-0.45, 0.45)
		slPitch := rng.rangeFloat(-0.28, -0.10)
		mgdtAddSearchlight(ms, [3]float64{slX, roofTopYAt(slZ), slZ}, slYaw, slPitch, 1.0)
	}

	// PA loudspeaker horn on front-left roof corner
	paX := -boothW * 0.32
	paZ := boothD * 0.24
	paBaseY := roofTopYAt(paZ)
	paTop := [3]float64{paX, paBaseY + 0.42, paZ}
	ms.darkMetal.addVerticalFrustum(paX, paBaseY, paTop[1], paZ, 0.03, 0.025, 8, 0, true)
	paYaw := rng.rangeFloat(-0.55, -0.15)
	paDir := mgdtNorm3([3]float64{math.Sin(paYaw), -0.18, math.Cos(paYaw)})
	ms.darkMetal.addTube(paTop, mgdtAdd3(paTop, mgdtScale3(paDir, 0.34)), 0.04, 0.15, 10, true)

	// Red perimeter warning beacon & whip antenna on rear-right roof corner
	bcX := boothW * 0.34
	bcZ := -boothD * 0.30
	bcBaseY := roofTopYAt(bcZ)
	ms.darkMetal.addVerticalFrustum(bcX, bcBaseY, bcBaseY+0.48, bcZ, 0.035, 0.028, 8, 0, true)
	ms.beacon.addSphere(bcX, bcBaseY+0.55, bcZ, 0.085, 8, 12)

	// Whip antenna on rear-left roof corner
	antX := -boothW * 0.34
	antZ := -boothD * 0.32
	antBaseY := roofTopYAt(antZ)
	ms.darkMetal.addVerticalFrustum(antX, antBaseY, antBaseY+1.35, antZ, 0.022, 0.008, 6, 0, true)
}

// ============================================================================
// Style 2: Frontier Timber Palisade Fort Watchtower
// ============================================================================

func mgdtBuildFrontier(ms *mgdtMeshSet, opts mgdtOptions, rng *mgdtRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	deckY := h * 0.56
	canopyEaveY := math.Min(h-0.95, deckY+math.Max(2.2, h*0.26))
	roofPeakY := h

	logR := math.Max(0.11, math.Min(w, d)*0.044)
	botHX := w * 0.48
	botHZ := d * 0.48
	topHX := w * 0.43
	topHZ := d * 0.43

	cornersSign := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	var botPts, deckPts, eavePts [4][3]float64

	// 1. Stone foundation pads & 4 continuous timber corner log posts
	for i, sgn := range cornersSign {
		bx, bz := sgn[0]*botHX, sgn[1]*botHZ
		dx, dz := sgn[0]*topHX, sgn[1]*topHZ
		botPts[i] = [3]float64{bx, 0.16, bz}
		deckPts[i] = [3]float64{dx, deckY, dz}
		eavePts[i] = [3]float64{dx, canopyEaveY, dz}

		// Stone footing pad
		ms.concrete.addVerticalFrustum(bx, 0, 0.18, bz, logR*1.85, logR*1.55, 8, math.Pi/8, true)
		// Lower battered log from footing to deck
		ms.timber.addTube(botPts[i], deckPts[i], logR*1.08, logR, 10, true)
		// Upper vertical log from deck to roof eaves
		ms.timber.addTube(deckPts[i], eavePts[i], logR, logR*0.92, 10, true)
	}

	// 2. Horizontal timber cross-beams & diagonal log knee-braces
	lerpPt := func(a, b [3]float64, t float64) [3]float64 {
		return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
	}
	braceR := logR * 0.62
	for f := 0; f < 4; f++ {
		fn := (f + 1) % 4
		midA := lerpPt(botPts[f], deckPts[f], 0.48)
		midB := lerpPt(botPts[fn], deckPts[fn], 0.48)
		ms.timber.addTube(midA, midB, braceR, braceR, 8, true)

		// Diagonal X-logs on lower & upper bays (skip lower +X face slightly if stairs pass through, keep clean)
		ms.timber.addTube(botPts[f], midB, braceR*0.82, braceR*0.82, 8, true)
		ms.timber.addTube(midA, deckPts[fn], braceR*0.82, braceR*0.82, 8, true)

		// Upper deck support beam
		ms.timber.addTube(deckPts[f], deckPts[fn], logR*0.85, logR*0.85, 8, true)
	}

	// 3. Timber plank deck overhanging corner posts
	deckW := w * 1.18
	deckD := d * 1.18
	plankThick := 0.08
	joistH := 0.14
	// Floor joists
	joistCount := 4
	for i := 0; i < joistCount; i++ {
		f := -0.45 + 0.90*float64(i)/float64(joistCount-1)
		ms.timber.addBox(f*deckW, deckY-joistH*0.5, 0, 0.12, joistH, deckD*0.96)
	}
	// Individual deck planks
	plankCount := int(math.Max(8, math.Round(deckD/0.24)))
	plankPitch := deckD / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -deckD*0.5 + (float64(i)+0.5)*plankPitch
		jitter := rng.rangeFloat(-0.015, 0.015)
		ms.timber.addBox(jitter, deckY+plankThick*0.5, pz, deckW, plankThick, plankPitch*0.88)
	}

	// 4. Angled exterior timber stairs on the +X side ascending from ground to deck
	stairEntryX := deckW*0.5 + 0.36
	stairStartZ := -deckD * 0.48
	stairRun := math.Min(deckY*0.92, d*1.25+1.4)
	stairGroundZ := stairStartZ - stairRun
	stairW := 0.78
	stairTopY := deckY + plankThick

	// Stair stringers
	sL0 := [3]float64{stairEntryX - stairW*0.45, 0.05, stairGroundZ}
	sL1 := [3]float64{stairEntryX - stairW*0.45, stairTopY - 0.04, stairStartZ}
	sR0 := [3]float64{stairEntryX + stairW*0.45, 0.05, stairGroundZ}
	sR1 := [3]float64{stairEntryX + stairW*0.45, stairTopY - 0.04, stairStartZ}
	ms.timber.addBeam(sL0, sL1, 0.08, 0.20)
	ms.timber.addBeam(sR0, sR1, 0.08, 0.20)

	// Stair treads
	steps := int(math.Max(8, math.Round(stairTopY/0.28)))
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps+1)
		ty := stairTopY * t
		tz := stairGroundZ + (stairStartZ-stairGroundZ)*t
		ms.timber.addBox(stairEntryX, ty, tz, stairW*0.96, 0.06, 0.24)
	}
	// Landing bridge connecting stairs to deck on +X side
	landingZ := stairStartZ + 0.38
	ms.timber.addBox(stairEntryX, deckY+plankThick*0.5, landingZ, stairW+0.12, plankThick, 0.78)
	ms.timber.addTube(
		[3]float64{stairEntryX + stairW*0.42, 0, landingZ + 0.32},
		[3]float64{stairEntryX + stairW*0.42, deckY + 0.95, landingZ + 0.32},
		logR*0.65, logR*0.60, 8, true,
	)
	// Outer stair handrail & posts
	ms.timber.addTube(
		[3]float64{stairEntryX + stairW*0.45, 0, stairGroundZ},
		[3]float64{stairEntryX + stairW*0.45, 0.92, stairGroundZ},
		0.05, 0.045, 8, true,
	)
	ms.timber.addTube(
		[3]float64{stairEntryX + stairW*0.45, 0.90, stairGroundZ},
		[3]float64{stairEntryX + stairW*0.45, deckY + 0.95, landingZ + 0.32},
		0.04, 0.04, 8, true,
	)

	// 5. Sandbag parapet wall wrapping around the platform deck (leaving opening at +X stair landing)
	parapetBaseY := deckY + plankThick
	bagLen := 0.56
	bagH := 0.21
	bagD := 0.32
	courses := 4

	buildSandbagRun := func(p0, p1 [3]float64) {
		dv := mgdtSub3(p1, p0)
		span := math.Sqrt(dv[0]*dv[0] + dv[2]*dv[2])
		if span < bagLen*0.6 {
			return
		}
		ux := mgdtNorm3([3]float64{dv[0], 0, dv[2]})
		uz := mgdtNorm3([3]float64{-ux[2], 0, ux[0]})
		nBags := int(math.Max(2, math.Round(span/bagLen)))
		actualLen := span / float64(nBags)
		for c := 0; c < courses; c++ {
			stagger := 0.0
			count := nBags
			if c%2 == 1 && nBags > 2 {
				stagger = actualLen * 0.45
				count = nBags - 1
			}
			cy := parapetBaseY + (float64(c)+0.5)*bagH
			for i := 0; i < count; i++ {
				dist := stagger + (float64(i)+0.5)*actualLen
				pos := mgdtAdd3(p0, mgdtScale3(ux, dist))
				pos[1] = cy
				// Subtle deterministic jitter so bags look hand-stacked
				pos = mgdtAdd3(pos, mgdtScale3(uz, rng.rangeFloat(-0.025, 0.025)))
				ms.burlap.addSandbag(pos, ux, uz, actualLen*0.98, bagH*0.96, bagD)
			}
		}
	}

	px := deckW*0.5 - bagD*0.55
	pz := deckD*0.5 - bagD*0.55
	// Front (+Z), Back (-Z), Left (-X) full sandbag walls
	buildSandbagRun([3]float64{-px, 0, pz}, [3]float64{px, 0, pz})
	buildSandbagRun([3]float64{px, 0, -pz}, [3]float64{-px, 0, -pz})
	buildSandbagRun([3]float64{-px, 0, -pz}, [3]float64{-px, 0, pz})
	// Right (+X) partial sandbag wall leaving stair landing entry open
	if pz > landingZ+0.55 {
		buildSandbagRun([3]float64{px, 0, landingZ + 0.45}, [3]float64{px, 0, pz})
	}

	// Timber reinforcement rail along parapet top
	topRailY := parapetBaseY + float64(courses)*bagH + 0.05
	ms.timber.addBox(0, topRailY, pz, deckW*0.96, 0.08, 0.14)
	ms.timber.addBox(0, topRailY, -pz, deckW*0.96, 0.08, 0.14)
	ms.timber.addBox(-px, topRailY, 0, 0.14, 0.08, deckD*0.96)

	// 6. Pitched wooden roof canopy with ridge beam, rafters & gable ends
	roofOverhang := 0.55
	roofW := deckW + roofOverhang*2
	roofD := deckD + roofOverhang*2
	roofRise := math.Max(0.85, roofPeakY-canopyEaveY)
	halfSpan := roofW * 0.5
	slopeLen := math.Sqrt(halfSpan*halfSpan + roofRise*roofRise)
	slopeAng := math.Atan2(roofRise, halfSpan)

	// Perimeter eave beams
	for f := 0; f < 4; f++ {
		fn := (f + 1) % 4
		ms.timber.addTube(eavePts[f], eavePts[fn], logR*0.78, logR*0.78, 8, true)
	}
	// Ridge beam
	ms.timber.addBox(0, canopyEaveY+roofRise, 0, 0.14, 0.18, roofD)

	// Left (-X) and Right (+X) roof planes
	ca, sa := math.Cos(slopeAng), math.Sin(slopeAng)
	// Right slope
	rCenter := [3]float64{halfSpan * 0.5, canopyEaveY + roofRise*0.5 + 0.06, 0}
	rUX := [3]float64{ca, -sa, 0}
	rUY := [3]float64{sa, ca, 0}
	rUZ := [3]float64{0, 0, 1}
	ms.timber.addOrientedBox(rCenter, rUX, rUY, rUZ, slopeLen+0.12, 0.09, roofD)
	// Left slope
	lCenter := [3]float64{-halfSpan * 0.5, canopyEaveY + roofRise*0.5 + 0.06, 0}
	lUX := [3]float64{ca, sa, 0}
	lUY := [3]float64{-sa, ca, 0}
	ms.timber.addOrientedBox(lCenter, lUX, lUY, rUZ, slopeLen+0.12, 0.09, roofD)

	// Rafters underneath roof planes
	rafterCount := 5
	for i := 0; i < rafterCount; i++ {
		rz := -roofD*0.44 + 0.88*roofD*float64(i)/float64(rafterCount-1)
		ms.timber.addBeam([3]float64{0, canopyEaveY + roofRise - 0.06, rz}, [3]float64{halfSpan, canopyEaveY - 0.04, rz}, 0.08, 0.10)
		ms.timber.addBeam([3]float64{0, canopyEaveY + roofRise - 0.06, rz}, [3]float64{-halfSpan, canopyEaveY - 0.04, rz}, 0.08, 0.10)
	}

	// Gable end triangular plank boards (+Z and -Z)
	for _, zSgn := range []float64{-1, 1} {
		gz := zSgn * (topHZ + 0.02)
		n := [3]float64{0, 0, zSgn}
		pL := [3]float64{-topHX, canopyEaveY, gz}
		pR := [3]float64{topHX, canopyEaveY, gz}
		pTop := [3]float64{0, canopyEaveY + roofRise, gz}
		if zSgn > 0 {
			ms.timber.addTri(pL, pR, pTop, n, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w * 0.5, roofRise})
		} else {
			ms.timber.addTri(pR, pL, pTop, n, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w * 0.5, roofRise})
		}
	}

	// 7. Hanging iron lantern (when searchlight=true) & corner lookout flagpole
	if opts.Searchlight {
		postX, postZ := -topHX, topHZ
		armY := canopyEaveY - 0.18
		armEnd := [3]float64{postX - 0.48, armY, postZ + 0.34}
		ms.darkMetal.addBeam([3]float64{postX, armY, postZ}, armEnd, 0.04, 0.04)
		ms.darkMetal.addBeam([3]float64{postX, armY - 0.28, postZ}, [3]float64{postX - 0.26, armY, postZ + 0.18}, 0.03, 0.03)
		// Chain & lantern body
		lanTopY := armY - 0.22
		ms.darkMetal.addVerticalFrustum(armEnd[0], lanTopY, armY, armEnd[2], 0.014, 0.014, 6, 0, true)
		ms.darkMetal.addVerticalFrustum(armEnd[0], lanTopY-0.06, lanTopY+0.02, armEnd[2], 0.15, 0.05, 8, 0, true)
		ms.emissive.addVerticalFrustum(armEnd[0], lanTopY-0.32, lanTopY-0.06, armEnd[2], 0.095, 0.11, 8, 0, true)
		ms.darkMetal.addVerticalFrustum(armEnd[0], lanTopY-0.38, lanTopY-0.32, armEnd[2], 0.12, 0.12, 8, 0, true)
	}

	// Tall corner lookout pennant pole
	poleX, poleZ := topHX, -topHZ
	ms.timber.addTube([3]float64{poleX, canopyEaveY - 0.2, poleZ}, [3]float64{poleX, roofPeakY + 1.15, poleZ}, 0.045, 0.025, 8, true)
	ms.burlap.addBox(poleX+0.34, roofPeakY+0.88, poleZ, 0.65, 0.34, 0.03)
}

// ============================================================================
// Style 3: Sci-Fi Hexagonal Armored Perimeter Sentry & Laser-Turret Tower
// ============================================================================

func mgdtBuildScifi(ms *mgdtMeshSet, opts mgdtOptions, rng *mgdtRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	baseR := 0.5 * math.Min(w, d)
	shaftBaseR := baseR * 0.72
	shaftTopR := baseR * 0.54
	podOuterR := baseR * 1.18

	plinthH := math.Min(0.75, h*0.09)
	podBaseY := h * 0.58
	podH := math.Max(1.95, h*0.25)
	roofY := podBaseY + podH
	hexOff := math.Pi / 6.0

	// 1. Stepped hexagonal armored base plinth & 6 radial buttress fins
	ms.concrete.addVerticalFrustum(0, 0, plinthH*0.55, 0, baseR*1.08, baseR*0.98, 6, hexOff, true)
	ms.steel.addVerticalFrustum(0, plinthH*0.55, plinthH, 0, baseR*0.94, shaftBaseR*1.08, 6, hexOff, true)

	for i := 0; i < 6; i++ {
		ang := hexOff + 2.0*math.Pi*float64(i)/6.0
		ux := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
		uz := [3]float64{-math.Sin(ang), 0, math.Cos(ang)}
		pBot := [3]float64{ux[0] * baseR * 1.02, plinthH * 0.5, ux[2] * baseR * 1.02}
		pTop := [3]float64{ux[0] * shaftBaseR * 0.88, plinthH + (podBaseY-plinthH)*0.34, ux[2] * shaftBaseR * 0.88}
		ms.darkMetal.addBeam(pBot, pTop, 0.16, 0.24)
		// Base anchor glow node on alternating fins
		if i%2 == 0 {
			glowPos := mgdtAdd3([3]float64{0, plinthH * 0.85, 0}, mgdtScale3(ux, baseR*0.96))
			ms.emissive.addOrientedBox(glowPos, ux, [3]float64{0, 1, 0}, uz, 0.06, 0.18, 0.14)
		}
	}

	// 2. Tapered hexagonal armored shaft with vertical ribs & glowing status strips
	ms.steel.addVerticalFrustum(0, plinthH, podBaseY, 0, shaftBaseR, shaftTopR, 6, hexOff, true)

	// Mid-shaft armor collar ring
	midY := plinthH + (podBaseY-plinthH)*0.52
	midR := 0.5*(shaftBaseR+shaftTopR) + 0.10
	ms.darkMetal.addVerticalFrustum(0, midY-0.16, midY+0.16, 0, midR, midR, 6, hexOff, true)

	// Vertical external armor ribs & alternating cyan status strips
	for i := 0; i < 6; i++ {
		ang := hexOff + 2.0*math.Pi*float64(i)/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * (shaftBaseR + 0.03), plinthH + 0.1, sa * (shaftBaseR + 0.03)}
		p1 := [3]float64{ca * (shaftTopR + 0.03), podBaseY - 0.1, sa * (shaftTopR + 0.03)}
		ms.darkMetal.addBeam(p0, p1, 0.12, 0.14)

		if i%2 == 1 {
			faceAng := ang + math.Pi/6.0
			fc, fs := math.Cos(faceAng), math.Sin(faceAng)
			fR0 := shaftBaseR*0.866 + 0.02
			fR1 := shaftTopR*0.866 + 0.02
			s0 := [3]float64{fc * fR0, plinthH + 0.35, fs * fR0}
			s1 := [3]float64{fc * fR1, podBaseY - 0.35, fs * fR1}
			ms.emissive.addBeam(s0, s1, 0.06, 0.04)
		}
	}

	// Base recessed armored airlock door (-Z face)
	ms.darkMetal.addBox(0, plinthH+0.95, -shaftBaseR*0.88, 0.84, 1.80, 0.16)
	ms.emissive.addBox(0.32, plinthH+1.05, -shaftBaseR*0.88-0.09, 0.08, 0.22, 0.03)

	// 3. Cantilevered hexagonal armored observation pod
	flareH := 0.52
	ms.darkMetal.addVerticalFrustum(0, podBaseY-flareH, podBaseY, 0, shaftTopR*1.04, podOuterR, 6, hexOff, true)
	// Underside glowing status ring
	ms.emissive.addVerticalFrustum(0, podBaseY-0.06, podBaseY+0.02, 0, podOuterR*1.01, podOuterR*1.01, 6, hexOff, false)

	// Lower armored pod hull
	lowerPodH := podH * 0.42
	slitH := podH * 0.34

	ms.steel.addVerticalFrustum(0, podBaseY, podBaseY+lowerPodH, 0, podOuterR, podOuterR*1.06, 6, hexOff, true)
	// Slanted tinted armored observation glass slits
	slitY0 := podBaseY + lowerPodH
	slitY1 := slitY0 + slitH
	ms.glass.addVerticalFrustum(0, slitY0, slitY1, 0, podOuterR*1.00, podOuterR*0.92, 6, hexOff, false)
	// Upper armored brow hood
	ms.steel.addVerticalFrustum(0, slitY1, roofY, 0, podOuterR*1.04, podOuterR*0.86, 6, hexOff, true)

	// 6 heavy angled corner armor pillars framing the slanted observation slits
	for i := 0; i < 6; i++ {
		ang := hexOff + 2.0*math.Pi*float64(i)/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := [3]float64{ca * podOuterR * 1.04, slitY0 - 0.04, sa * podOuterR * 1.04}
		pTop := [3]float64{ca * podOuterR * 0.96, slitY1 + 0.04, sa * podOuterR * 0.96}
		ms.darkMetal.addBeam(pBot, pTop, 0.18, 0.16)
	}

	// Underside searchlight pods (when searchlight=true)
	if opts.Searchlight {
		for _, idx := range []int{0, 2, 4} {
			ang := hexOff + 2.0*math.Pi*float64(idx)/6.0 + math.Pi/6.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			podPos := [3]float64{ca * podOuterR * 0.88, podBaseY - 0.24, sa * podOuterR * 0.88}
			aim := mgdtNorm3([3]float64{ca, -0.45, sa})
			tip := mgdtAdd3(podPos, mgdtScale3(aim, 0.34))
			ms.darkMetal.addTube(podPos, tip, 0.12, 0.15, 10, true)
			ms.emissive.addTube(tip, mgdtAdd3(tip, mgdtScale3(aim, 0.04)), 0.12, 0.12, 10, true)
		}
	}

	// 4. Rooftop automated twin-barrel laser turret
	turretBaseR := podOuterR * 0.44
	turretH := math.Min(0.68, math.Max(0.42, (h-roofY)*0.48))
	ms.darkMetal.addVerticalFrustum(0, roofY, roofY+0.14, 0, turretBaseR*1.12, turretBaseR, 8, 0, true)
	ms.steel.addVerticalFrustum(0, roofY+0.14, roofY+turretH, 0, turretBaseR, turretBaseR*0.76, 6, hexOff, true)

	turretYaw := rng.rangeFloat(-0.65, 0.65)
	turretPitch := rng.rangeFloat(-0.12, 0.12)
	tDir := mgdtNorm3([3]float64{
		math.Sin(turretYaw) * math.Cos(turretPitch),
		math.Sin(turretPitch),
		math.Cos(turretYaw) * math.Cos(turretPitch),
	})
	tRight := mgdtNorm3([3]float64{math.Cos(turretYaw), 0, -math.Sin(turretYaw)})
	tPivot := [3]float64{0, roofY + turretH*0.58, 0}

	// Twin parallel laser cannon barrels with cooling collars and glowing emitter muzzles
	barrelLen := math.Max(1.05, baseR*0.75)
	for _, side := range []float64{-1, 1} {
		bStart := mgdtAdd3(tPivot, mgdtScale3(tRight, side*0.18))
		bEnd := mgdtAdd3(bStart, mgdtScale3(tDir, barrelLen))
		ms.darkMetal.addTube(bStart, bEnd, 0.075, 0.055, 10, true)
		// Cooling shroud
		shroudEnd := mgdtAdd3(bStart, mgdtScale3(tDir, barrelLen*0.55))
		ms.steel.addTube(bStart, shroudEnd, 0.10, 0.09, 8, true)
		// Glowing laser emitter tip
		ms.beacon.addTube(bEnd, mgdtAdd3(bEnd, mgdtScale3(tDir, 0.08)), 0.052, 0.042, 10, true)
	}
	// Turret optical sensor eye
	sensorPos := mgdtAdd3(tPivot, mgdtAdd3(mgdtScale3(tDir, turretBaseR*0.82), [3]float64{0, 0.14, 0}))
	ms.emissive.addSphere(sensorPos[0], sensorPos[1], sensorPos[2], 0.08, 8, 10)

	// 5. Offset rooftop parabolic radar dish & warning beacon
	dishX := -podOuterR * 0.50
	dishZ := -podOuterR * 0.36
	dishMastH := 0.72
	ms.darkMetal.addVerticalFrustum(dishX, roofY, roofY+dishMastH, dishZ, 0.06, 0.045, 8, 0, true)
	dishYaw := rng.rangeFloat(-math.Pi*0.75, math.Pi*0.75)
	dishAim := mgdtNorm3([3]float64{math.Sin(dishYaw), 0.32, math.Cos(dishYaw)})
	dishApex := [3]float64{dishX, roofY + dishMastH + 0.04, dishZ}
	dishR := math.Max(0.42, baseR*0.28)
	ms.steel.addDish(dishApex, dishAim, dishR, dishR*0.30, 12)
	// Radar feed horn
	feedTip := mgdtAdd3(dishApex, mgdtScale3(dishAim, dishR*0.62))
	ms.darkMetal.addTube(dishApex, feedTip, 0.025, 0.018, 6, true)
	ms.emissive.addSphere(feedTip[0], feedTip[1], feedTip[2], 0.045, 6, 8)

	// Rooftop beacon mast
	bcX := podOuterR * 0.52
	bcZ := -podOuterR * 0.34
	ms.darkMetal.addVerticalFrustum(bcX, roofY, roofY+0.82, bcZ, 0.035, 0.02, 6, 0, true)
	ms.beacon.addSphere(bcX, roofY+0.88, bcZ, 0.075, 8, 10)
}

// ============================================================================
// Scene Assembly, Grounding & GLB Export
// ============================================================================

type mgdtMatEntry struct {
	sub *mgdtSubmesh
	mat scenemodel.Material
}

func mgdtGroundToY0(ms *mgdtMeshSet) {
	minY := math.Inf(1)
	for _, s := range ms.allSubmeshes() {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, s := range ms.allSubmeshes() {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

func mgdtBuild(opts mgdtOptions) (*scenemodel.Built, mgdtReport, error) {
	ms := mgdtNewMeshSet()
	rng := mgdtNewRNG(opts.Seed)

	switch opts.Style {
	case "military":
		mgdtBuildMilitary(ms, opts, rng)
	case "frontier":
		mgdtBuildFrontier(ms, opts, rng)
	case "scifi":
		mgdtBuildScifi(ms, opts, rng)
	default:
		return nil, mgdtReport{}, fmt.Errorf("gen mesh watchtower: unsupported style %q", opts.Style)
	}

	mgdtGroundToY0(ms)

	// Style-tuned PBR palettes
	steelColor := math3d.Vec4{X: 0.27, Y: 0.30, Z: 0.26, W: 1.0} // olive-drab steel
	steelRough := float32(0.48)
	steelMetal := float32(0.76)
	emissiveColor := math3d.Vec4{X: 1.0, Y: 0.95, Z: 0.82, W: 1.0}
	emissiveFactor := math3d.Vec3{X: 1.8, Y: 1.65, Z: 1.30}

	switch opts.Style {
	case "frontier":
		steelColor = math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.22, W: 1.0}
		steelRough = 0.56
		steelMetal = 0.72
		emissiveColor = math3d.Vec4{X: 1.0, Y: 0.72, Z: 0.30, W: 1.0}
		emissiveFactor = math3d.Vec3{X: 1.65, Y: 1.05, Z: 0.35}
	case "scifi":
		steelColor = math3d.Vec4{X: 0.23, Y: 0.26, Z: 0.31, W: 1.0}
		steelRough = 0.36
		steelMetal = 0.84
		emissiveColor = math3d.Vec4{X: 0.18, Y: 0.92, Z: 1.0, W: 1.0}
		emissiveFactor = math3d.Vec3{X: 0.35, Y: 1.60, Z: 1.90}
	}

	entries := []mgdtMatEntry{
		{
			sub: ms.concrete,
			mat: scenemodel.Material{
				Name:      "guardtower_concrete",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.51, Z: 0.48, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.steel,
			mat: scenemodel.Material{
				Name:      "guardtower_steel",
				BaseColor: steelColor,
				Roughness: steelRough,
				Metallic:  steelMetal,
			},
		},
		{
			sub: ms.darkMetal,
			mat: scenemodel.Material{
				Name:      "guardtower_dark_metal",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.85,
			},
		},
		{
			sub: ms.timber,
			mat: scenemodel.Material{
				Name:      "guardtower_timber",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.29, Z: 0.18, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.burlap,
			mat: scenemodel.Material{
				Name:      "guardtower_burlap",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.55, Z: 0.41, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:      "guardtower_glass",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.18, Z: 0.22, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.25,
			},
		},
		{
			sub: ms.emissive,
			mat: scenemodel.Material{
				Name:      "guardtower_emissive",
				BaseColor: emissiveColor,
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  emissiveFactor,
			},
		},
		{
			sub: ms.beacon,
			mat: scenemodel.Material{
				Name:      "guardtower_beacon",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.15, Z: 0.12, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.10,
				Emissive:  math3d.Vec3{X: 1.80, Y: 0.22, Z: 0.15},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("guardtower")
	if err := root.AddChild(node); err != nil {
		return nil, mgdtReport{}, fmt.Errorf("gen mesh watchtower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"guardtower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "guardtower",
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

	rep := mgdtReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Searchlight: opts.Searchlight,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mgdtCleanVec3(bMin),
		BoundsMax:   mgdtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgdtWriteGLB(outPath string, opts mgdtOptions) (mgdtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgdtReport{}, errors.New("gen mesh watchtower: output path is required")
	}
	built, rep, err := mgdtBuild(opts)
	if err != nil {
		return mgdtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgdtReport{}, fmt.Errorf("gen mesh watchtower: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgdtReport{}, fmt.Errorf("gen mesh watchtower: mkdir: %w", err)
	}
	if err := mgdtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgdtReport{}, fmt.Errorf("gen mesh watchtower: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgdtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwatchtower-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
