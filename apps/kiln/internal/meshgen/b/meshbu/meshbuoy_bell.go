package meshbu

import (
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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	mbblDefaultStyle  = "bell"
	mbblDefaultWidth  = 2.6
	mbblDefaultDepth  = 2.6
	mbblDefaultHeight = 5.2
	mbblDefaultLit    = true
	mbblDefaultSeed   = int64(1)

	mbblMinWidth  = 0.8
	mbblMaxWidth  = 12.0
	mbblMinHeight = 1.5
	mbblMaxHeight = 18.0
)

var MeshbuoybellCommand = &clikit.Command{
	Name:    "meshbuoybell",
	Summary: "Generate procedural maritime channel bell buoy, harbor fog-gong buoy, and offshore weather spar buoy GLBs",
	Define:  mbblDefine,
}

type mbblOptions struct {
	Style  string
	Color  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mbblReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Color     string     `json:"color"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbblResult struct {
	clikit.Result
	mbblReport
}

func mbblStyles() []string {
	return []string{"bell", "gong", "weather"}
}

func mbblColors() []string {
	return []string{"red", "green", "yellow"}
}

func mbblDefaultColorForStyle(style string) string {
	switch style {
	case "gong":
		return "green"
	case "weather":
		return "yellow"
	default:
		return "red"
	}
}

func mbblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		color   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbblDefaultStyle,
		fmt.Sprintf("buoy `style`: %s", strings.Join(mbblStyles(), ", ")))
	fs.StringVar(&color, "color", "",
		fmt.Sprintf("hull marine enamel `color`: %s (empty uses style default)", strings.Join(mbblColors(), ", ")))
	fs.Float64Var(&width, "width", mbblDefaultWidth,
		fmt.Sprintf("hull X footprint in `meters` (%.1f..%.1f)", mbblMinWidth, mbblMaxWidth))
	fs.Float64Var(&depth, "depth", mbblDefaultDepth,
		fmt.Sprintf("hull Z footprint in `meters` (%.1f..%.1f)", mbblMinWidth, mbblMaxWidth))
	fs.Float64Var(&height, "height", mbblDefaultHeight,
		fmt.Sprintf("overall buoy height in `meters` (%.1f..%.1f)", mbblMinHeight, mbblMaxHeight))
	fs.BoolVar(&lit, "lit", mbblDefaultLit, "enable emissive glowing LED navigation beacon")
	fs.Int64Var(&seed, "seed", mbblDefaultSeed, "deterministic PRNG `seed` for subtle weathering and clapper variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh buoybell takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh buoybell needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "bell", "gong", "weather":
		default:
			return clikit.Usagef("-style must be bell, gong, or weather, got %q", style)
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if colorNorm == "" {
			colorNorm = mbblDefaultColorForStyle(styleNorm)
		} else {
			switch colorNorm {
			case "red", "green", "yellow":
			default:
				return clikit.Usagef("-color must be red, green, or yellow, got %q", color)
			}
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mbblMinWidth || width > mbblMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mbblMinWidth, mbblMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mbblMinWidth || depth > mbblMaxWidth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mbblMinWidth, mbblMaxWidth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mbblMinHeight || height > mbblMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mbblMinHeight, mbblMaxHeight, height)
		}

		opts := mbblOptions{
			Style:  styleNorm,
			Color:  colorNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mbblWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbblResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbuoybell"},
			mbblReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, color=%s, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Color, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mbblRNG struct {
	state uint64
}

func mbblNewRNG(seed int64) *mbblRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mbblRNG{state: s}
}

func (r *mbblRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbblRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbblRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Vector helpers ---

type mbblVec3 struct {
	x, y, z float64
}

func mbblV3(x, y, z float64) mbblVec3 { return mbblVec3{x, y, z} }

func (v mbblVec3) add(o mbblVec3) mbblVec3 { return mbblVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mbblVec3) sub(o mbblVec3) mbblVec3 { return mbblVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mbblVec3) mul(s float64) mbblVec3  { return mbblVec3{v.x * s, v.y * s, v.z * s} }
func (v mbblVec3) cross(o mbblVec3) mbblVec3 {
	return mbblVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mbblVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mbblVec3) norm() mbblVec3 {
	l := v.len()
	if l < 1e-12 {
		return mbblVec3{0, 1, 0}
	}
	return mbblVec3{v.x / l, v.y / l, v.z / l}
}
func (v mbblVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// --- Submesh accumulator ---

type mbblSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mbblSubmesh) addVertex(p, n mbblVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p.to32())
	sm.normals = append(sm.normals, n.norm().to32())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mbblSubmesh) addFlatTri(p0, p1, p2 mbblVec3, u0, v0, u1, v1, u2, v2 float64) {
	cr := p1.sub(p0).cross(p2.sub(p0))
	if cr.len() < 1e-11 {
		return
	}
	n := cr.norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v1)
	i2 := sm.addVertex(p2, n, u2, v2)
	sm.indices = append(sm.indices, i0, i1, i2)
}

func (sm *mbblSubmesh) addFlatQuad(p0, p1, p2, p3 mbblVec3, u0, v0, u1, v1 float64) {
	cr := p1.sub(p0).cross(p2.sub(p0))
	if cr.len() < 1e-11 {
		cr = p2.sub(p0).cross(p3.sub(p0))
		if cr.len() < 1e-11 {
			return
		}
	}
	n := cr.norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v0)
	i2 := sm.addVertex(p2, n, u1, v1)
	i3 := sm.addVertex(p3, n, u0, v1)
	sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
}

type mbblMeshSet struct {
	enamel     *mbblSubmesh
	rust       *mbblSubmesh
	bronze     *mbblSubmesh
	galvanized *mbblSubmesh
	darkIron   *mbblSubmesh
	solar      *mbblSubmesh
	beacon     *mbblSubmesh
	radome     *mbblSubmesh
}

func mbblNewMeshSet() *mbblMeshSet {
	return &mbblMeshSet{
		enamel:     &mbblSubmesh{},
		rust:       &mbblSubmesh{},
		bronze:     &mbblSubmesh{},
		galvanized: &mbblSubmesh{},
		darkIron:   &mbblSubmesh{},
		solar:      &mbblSubmesh{},
		beacon:     &mbblSubmesh{},
		radome:     &mbblSubmesh{},
	}
}

func (ms *mbblMeshSet) all() []*mbblSubmesh {
	return []*mbblSubmesh{
		ms.enamel, ms.rust, ms.bronze, ms.galvanized,
		ms.darkIron, ms.solar, ms.beacon, ms.radome,
	}
}

// --- Procedural primitives ---

func mbblAddBox(sm *mbblSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	sm.addFlatQuad(mbblV3(x0, y0, z1), mbblV3(x1, y0, z1), mbblV3(x1, y1, z1), mbblV3(x0, y1, z1), 0, 0, 1, 1) // +Z
	sm.addFlatQuad(mbblV3(x1, y0, z0), mbblV3(x0, y0, z0), mbblV3(x0, y1, z0), mbblV3(x1, y1, z0), 0, 0, 1, 1) // -Z
	sm.addFlatQuad(mbblV3(x1, y0, z1), mbblV3(x1, y0, z0), mbblV3(x1, y1, z0), mbblV3(x1, y1, z1), 0, 0, 1, 1) // +X
	sm.addFlatQuad(mbblV3(x0, y0, z0), mbblV3(x0, y0, z1), mbblV3(x0, y1, z1), mbblV3(x0, y1, z0), 0, 0, 1, 1) // -X
	sm.addFlatQuad(mbblV3(x0, y1, z1), mbblV3(x1, y1, z1), mbblV3(x1, y1, z0), mbblV3(x0, y1, z0), 0, 0, 1, 1) // +Y
	sm.addFlatQuad(mbblV3(x0, y0, z0), mbblV3(x1, y0, z0), mbblV3(x1, y0, z1), mbblV3(x0, y0, z1), 0, 0, 1, 1) // -Y
}

func mbblAddRotatedBox(sm *mbblSubmesh, cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cxr, sxr := math.Cos(rotX), math.Sin(rotX)
	cyr, syr := math.Cos(rotY), math.Sin(rotY)
	czr, szr := math.Cos(rotZ), math.Sin(rotZ)

	pt := func(lx, ly, lz float64) mbblVec3 {
		// Z -> X -> Y Euler rotation
		x1 := lx*czr - ly*szr
		y1 := lx*szr + ly*czr
		z1 := lz

		y2 := y1*cxr - z1*sxr
		z2 := y1*sxr + z1*cxr
		x2 := x1

		x3 := x2*cyr + z2*syr
		z3 := -x2*syr + z2*cyr
		y3 := y2

		return mbblV3(cx+x3, cy+y3, cz+z3)
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	sm.addFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	sm.addFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	sm.addFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	sm.addFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	sm.addFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	sm.addFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

// mbblAddEllipticLathe revolves a (y, radiusScale) profile around (cx, cz) with elliptical X/Z radii (rx, rz).
func mbblAddEllipticLathe(sm *mbblSubmesh, cx, cz, rx, rz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for ring := 0; ring < len(profile)-1; ring++ {
		y0, s0 := profile[ring][0], profile[ring][1]
		y1, s1 := profile[ring+1][0], profile[ring+1][1]
		rx0, rz0 := rx*s0, rz*s0
		rx1, rz1 := rx*s1, rz*s1
		v0 := float64(ring) / float64(len(profile)-1)
		v1 := float64(ring+1) / float64(len(profile)-1)

		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			c0, sn0 := math.Cos(a0), math.Sin(a0)
			c1, sn1 := math.Cos(a1), math.Sin(a1)

			p00 := mbblV3(cx+c0*rx0, y0, cz+sn0*rz0)
			p10 := mbblV3(cx+c1*rx0, y0, cz+sn1*rz0)
			p11 := mbblV3(cx+c1*rx1, y1, cz+sn1*rz1)
			p01 := mbblV3(cx+c0*rx1, y1, cz+sn0*rz1)

			if s0 > 1e-5 && s1 > 1e-5 {
				sm.addFlatQuad(p10, p00, p01, p11, u0, v0, u1, v1)
			} else if s0 > 1e-5 {
				sm.addFlatTri(p10, p00, p11, u1, v0, u0, v0, u1, v1)
			} else if s1 > 1e-5 {
				sm.addFlatTri(p00, p01, p11, u0, v0, u0, v1, u1, v1)
			}
		}
	}

	if capBottom && profile[0][1] > 1e-5 {
		y := profile[0][0]
		s := profile[0][1]
		center := mbblV3(cx, y, cz)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			p0 := mbblV3(cx+math.Cos(a0)*rx*s, y, cz+math.Sin(a0)*rz*s)
			p1 := mbblV3(cx+math.Cos(a1)*rx*s, y, cz+math.Sin(a1)*rz*s)
			sm.addFlatTri(center, p0, p1, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}

	if capTop && profile[len(profile)-1][1] > 1e-5 {
		last := profile[len(profile)-1]
		y := last[0]
		s := last[1]
		center := mbblV3(cx, y, cz)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			p0 := mbblV3(cx+math.Cos(a0)*rx*s, y, cz+math.Sin(a0)*rz*s)
			p1 := mbblV3(cx+math.Cos(a1)*rx*s, y, cz+math.Sin(a1)*rz*s)
			sm.addFlatTri(center, p1, p0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
	}
}

// mbblAddCylinder adds a tapered cylinder segment between p0 and p1 with end radii r0 and r1.
func mbblAddCylinder(sm *mbblSubmesh, p0, p1 mbblVec3, r0, r1 float64, segs int, capEnds bool) {
	d := p1.sub(p0)
	length := d.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := d.mul(1.0 / length)
	var ref mbblVec3
	if math.Abs(axis.y) < 0.9 {
		ref = mbblV3(0, 1, 0)
	} else {
		ref = mbblV3(1, 0, 0)
	}
	u := ref.cross(axis).norm()
	v := axis.cross(u).norm()

	ringPt := func(base mbblVec3, r, ang float64) mbblVec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		return base.add(u.mul(r * c)).add(v.mul(r * s))
	}

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		b0 := ringPt(p0, r0, a0)
		b1 := ringPt(p0, r0, a1)
		t0 := ringPt(p1, r1, a0)
		t1 := ringPt(p1, r1, a1)

		if r0 > 1e-5 && r1 > 1e-5 {
			sm.addFlatQuad(b0, b1, t1, t0, u0, 0, u1, 1)
		} else if r0 > 1e-5 {
			sm.addFlatTri(b0, b1, p1, u0, 0, u1, 0, 0.5, 1)
		} else if r1 > 1e-5 {
			sm.addFlatTri(p0, t1, t0, 0.5, 0, u1, 1, u0, 1)
		}

		if capEnds {
			if r0 > 1e-5 {
				sm.addFlatTri(p0, b1, b0, 0.5, 0.5, 1, 0, 0, 0)
			}
			if r1 > 1e-5 {
				sm.addFlatTri(p1, t0, t1, 0.5, 0.5, 0, 1, 1, 1)
			}
		}
	}
}

// mbblAddTorus adds a horizontal torus ring centered at (cx, cy, cz) with major radii (rx, rz) and tube radius tubeR.
func mbblAddTorus(sm *mbblSubmesh, cx, cy, cz, rx, rz, tubeR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 || tubeR <= 1e-5 {
		return
	}
	pt := func(theta, phi float64) mbblVec3 {
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		return mbblV3(
			cx+ct*(rx+tubeR*cp),
			cy+tubeR*sp,
			cz+st*(rz+tubeR*cp),
		)
	}
	for i := 0; i < majSegs; i++ {
		t0 := float64(i) * 2.0 * math.Pi / float64(majSegs)
		t1 := float64(i+1) * 2.0 * math.Pi / float64(majSegs)
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			p0 := float64(j) * 2.0 * math.Pi / float64(minSegs)
			p1 := float64(j+1) * 2.0 * math.Pi / float64(minSegs)
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)

			q00 := pt(t0, p0)
			q10 := pt(t1, p0)
			q11 := pt(t1, p1)
			q01 := pt(t0, p1)
			sm.addFlatQuad(q10, q00, q01, q11, u0, v0, u1, v1)
		}
	}
}

// mbblAddSphere adds a UV sphere (or ellipsoid) centered at (cx, cy, cz).
func mbblAddSphere(sm *mbblSubmesh, cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if stacks < 2 || slices < 3 {
		return
	}
	profile := make([][2]float64, stacks+1)
	for i := 0; i <= stacks; i++ {
		phi := -math.Pi*0.5 + math.Pi*float64(i)/float64(stacks)
		profile[i] = [2]float64{cy + math.Sin(phi)*ry, math.Max(0, math.Cos(phi))}
	}
	mbblAddEllipticLathe(sm, cx, cz, rx, rz, profile, slices, false, false)
}

// mbblAddHemisphereCup adds an open thin-walled wind anemometer cup facing direction dir.
func mbblAddHemisphereCup(sm *mbblSubmesh, center, dir mbblVec3, radius float64, segs int) {
	axis := dir.norm()
	var ref mbblVec3
	if math.Abs(axis.y) < 0.9 {
		ref = mbblV3(0, 1, 0)
	} else {
		ref = mbblV3(1, 0, 0)
	}
	u := ref.cross(axis).norm()
	v := axis.cross(u).norm()

	rings := 5
	for r := 0; r < rings; r++ {
		a0 := float64(r) * (math.Pi * 0.5) / float64(rings)
		a1 := float64(r+1) * (math.Pi * 0.5) / float64(rings)
		rad0, rad1 := math.Sin(a0)*radius, math.Sin(a1)*radius
		z0, z1 := -math.Cos(a0)*radius, -math.Cos(a1)*radius
		for s := 0; s < segs; s++ {
			t0 := float64(s) * 2.0 * math.Pi / float64(segs)
			t1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
			ringP := func(rad, zOff, th float64) mbblVec3 {
				return center.add(axis.mul(zOff)).add(u.mul(math.Cos(th) * rad)).add(v.mul(math.Sin(th) * rad))
			}
			p00 := ringP(rad0, z0, t0)
			p10 := ringP(rad0, z0, t1)
			p11 := ringP(rad1, z1, t1)
			p01 := ringP(rad1, z1, t0)
			if r == 0 {
				sm.addFlatTri(p00, p11, p01, 0.5, 0.5, 1, 1, 0, 1)
				sm.addFlatTri(p00, p01, p11, 0.5, 0.5, 0, 1, 1, 1)
			} else {
				sm.addFlatQuad(p00, p10, p11, p01, 0, 0, 1, 1)
				sm.addFlatQuad(p10, p00, p01, p11, 0, 0, 1, 1)
			}
		}
	}
}

// --- Shared maritime sub-assemblies ---

// mbblAddMarineBeacon builds a detailed marine LED navigation lantern with Fresnel lens, guard bars and bird spike.
func mbblAddMarineBeacon(ms *mbblMeshSet, cx, baseY, cz, topY, radius float64) {
	h := topY - baseY
	if h <= 0.05 {
		return
	}
	pedH := h * 0.28
	lensBot := baseY + pedH
	lensTop := baseY + h*0.76
	capTop := baseY + h*0.88

	// Heavy dark cast-iron lantern pedestal & flange
	mbblAddEllipticLathe(ms.darkIron, cx, cz, radius, radius, [][2]float64{
		{baseY, 1.32},
		{baseY + pedH*0.28, 1.32},
		{baseY + pedH*0.42, 1.05},
		{lensBot, 1.02},
	}, 16, true, true)

	// Glowing Fresnel LED lens with stepped optical ribs
	lensProf := [][2]float64{
		{lensBot, 0.88},
		{lensBot + (lensTop-lensBot)*0.18, 0.94},
		{lensBot + (lensTop-lensBot)*0.32, 0.86},
		{lensBot + (lensTop-lensBot)*0.50, 0.95},
		{lensBot + (lensTop-lensBot)*0.68, 0.86},
		{lensBot + (lensTop-lensBot)*0.84, 0.90},
		{lensTop, 0.78},
	}
	mbblAddEllipticLathe(ms.beacon, cx, cz, radius, radius, lensProf, 20, true, true)

	// Top lantern cap & bird-deterrent finial
	mbblAddEllipticLathe(ms.darkIron, cx, cz, radius, radius, [][2]float64{
		{lensTop, 0.96},
		{capTop, 0.72},
		{capTop + h*0.04, 0.25},
	}, 16, true, true)
	mbblAddCylinder(ms.galvanized, mbblV3(cx, capTop, cz), mbblV3(cx, topY, cz), radius*0.09, radius*0.03, 8, true)

	// 4 vertical protective lantern guard rods
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		gx := cx + math.Cos(ang)*radius*1.04
		gz := cz + math.Sin(ang)*radius*1.04
		mbblAddCylinder(ms.darkIron, mbblV3(gx, baseY+pedH*0.4, gz), mbblV3(gx, lensTop+h*0.03, gz), radius*0.07, radius*0.07, 6, true)
	}
}

// mbblAddRadarReflector builds an octahedral 4-vane galvanized radar reflector.
func mbblAddRadarReflector(ms *mbblMeshSet, cx, cy, cz, rad, height float64) {
	thick := math.Max(0.015, rad*0.06)
	mbblAddBox(ms.galvanized, cx, cy, cz, rad*2.0, height, thick)
	mbblAddBox(ms.galvanized, cx, cy, cz, thick, height, rad*2.0)
	// Horizontal mid-plate completes the corner-cube trihedrals
	mbblAddBox(ms.galvanized, cx, cy, cz, rad*1.85, thick, rad*1.85)
}

// mbblAddSolarPanel builds a framed photovoltaic panel tilted around X then rotated around Y.
func mbblAddSolarPanel(ms *mbblMeshSet, cx, cy, cz, w, h, thick, tiltX, yawY float64) {
	mbblAddRotatedBox(ms.galvanized, cx, cy, cz, w, h, thick, tiltX, yawY, 0)
	// Photovoltaic cell surface slightly offset forward along panel normal
	ny := -math.Sin(tiltX)
	nz := math.Cos(tiltX)
	nx := nz * math.Sin(yawY)
	nzRot := nz * math.Cos(yawY)
	off := thick * 0.42
	mbblAddRotatedBox(ms.solar, cx+nx*off, cy+ny*off, cz+nzRot*off, w*0.90, h*0.88, thick*0.38, tiltX, yawY, 0)
}

// mbblAddBoardingLadder builds a vertical or gently sloped galvanized steel boarding ladder.
func mbblAddBoardingLadder(ms *mbblMeshSet, pBot, pTop mbblVec3, width float64, rungs int) {
	d := pTop.sub(pBot)
	if d.len() < 1e-4 || rungs < 2 {
		return
	}
	// Horizontal right vector perpendicular to radial ladder plane
	horiz := mbblV3(pBot.x, 0, pBot.z)
	if horiz.len() < 1e-4 {
		horiz = mbblV3(1, 0, 0)
	}
	outDir := horiz.norm()
	side := mbblV3(0, 1, 0).cross(outDir).norm()
	halfW := width * 0.5
	railR := math.Max(0.016, width*0.055)
	rungR := railR * 0.72

	mbblAddCylinder(ms.galvanized, pBot.sub(side.mul(halfW)), pTop.sub(side.mul(halfW)), railR, railR, 8, true)
	mbblAddCylinder(ms.galvanized, pBot.add(side.mul(halfW)), pTop.add(side.mul(halfW)), railR, railR, 8, true)

	for i := 0; i < rungs; i++ {
		t := (float64(i) + 0.5) / float64(rungs)
		c := pBot.add(d.mul(t))
		mbblAddCylinder(ms.galvanized, c.sub(side.mul(halfW)), c.add(side.mul(halfW)), rungR, rungR, 6, true)
	}
}

// mbblAddCastBronzeBell builds an authentic flared cast-bronze fog bell with crown loop and sound bow.
func mbblAddCastBronzeBell(ms *mbblMeshSet, cx, topY, cz, bellH, bellR float64) {
	botY := topY - bellH
	// Outer bell contour from lip up to crown
	outer := [][2]float64{
		{botY, 1.00},
		{botY + bellH*0.07, 1.03}, // thickened sound bow rim
		{botY + bellH*0.18, 0.84}, // flare transition
		{botY + bellH*0.42, 0.64}, // waist
		{botY + bellH*0.70, 0.54}, // upper waist
		{botY + bellH*0.86, 0.46}, // shoulder
		{botY + bellH*0.95, 0.24}, // crown dome
		{topY, 0.14},              // crown neck
	}
	mbblAddEllipticLathe(ms.bronze, cx, cz, bellR, bellR, outer, 24, false, true)

	// Inner recessed acoustic lip bevel so viewing from below looks hollow and solid-cast
	inner := [][2]float64{
		{botY + bellH*0.26, 0.56},
		{botY + bellH*0.05, 0.85},
		{botY, 0.94},
	}
	mbblAddEllipticLathe(ms.bronze, cx, cz, bellR, bellR, inner, 24, true, false)

	// Suspension canon loop at crown
	mbblAddTorus(ms.bronze, cx, topY+bellH*0.06, cz, bellR*0.16, bellR*0.16, bellR*0.06, 12, 8)
}

// --- Style 1: Coast-Guard Steel Channel Bell Buoy ---

func mbblBuildBellBuoy(ms *mbblMeshSet, opts mbblOptions, rng *mbblRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	rMean := (rx + rz) * 0.5
	H := opts.Height

	skirtBot := 0.0
	hullBot := H * 0.14
	chineY := H * 0.23
	deckY := H * 0.31
	towerTopY := H * 0.80
	platTopY := H * 0.83
	beaconTopY := H

	// 1. Submerged counterweight skirt & rusted waterline hull
	skirtProf := [][2]float64{
		{skirtBot, 0.34},
		{H * 0.04, 0.38},
		{H * 0.12, 0.58},
		{hullBot, 0.78},
		{chineY - H*0.02, 0.97},
	}
	mbblAddEllipticLathe(ms.rust, 0, 0, rx, rz, skirtProf, 24, true, false)

	// 4 vertical stabilizing keel fins on ballast skirt
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		fx := math.Cos(ang) * rx * 0.44
		fz := math.Sin(ang) * rz * 0.44
		mbblAddRotatedBox(ms.rust, fx, H*0.075, fz, rMean*0.22, H*0.11, rMean*0.04, 0, -ang, 0)
	}
	// Bottom mooring bridle shackle collar
	mbblAddTorus(ms.darkIron, 0, skirtBot+H*0.015, 0, rx*0.24, rz*0.24, rMean*0.035, 16, 8)

	// 2. Flared riveted floating hull pontoon (marine enamel)
	hullProf := [][2]float64{
		{chineY - H*0.02, 0.98},
		{chineY, 1.00},
		{chineY + H*0.03, 0.96},
		{deckY - H*0.01, 0.86},
		{deckY, 0.82},
		{deckY + H*0.012, 0.76},
	}
	mbblAddEllipticLathe(ms.enamel, 0, 0, rx, rz, hullProf, 24, false, true)

	// Heavy dark-iron perimeter rub-rail fender at hull waist
	mbblAddTorus(ms.darkIron, 0, chineY, 0, rx*0.99, rz*0.99, rMean*0.045, 24, 10)

	// Deck rivet bosses (16 around rim) & 4 mooring/lifting padeyes
	for i := 0; i < 16; i++ {
		ang := float64(i) * 2.0 * math.Pi / 16.0
		bx := math.Cos(ang) * rx * 0.78
		bz := math.Sin(ang) * rz * 0.78
		mbblAddCylinder(ms.galvanized, mbblV3(bx, deckY, bz), mbblV3(bx, deckY+H*0.015, bz), rMean*0.024, rMean*0.022, 6, true)
	}
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := math.Cos(ang) * rx * 0.86
		pz := math.Sin(ang) * rz * 0.86
		mbblAddRotatedBox(ms.darkIron, px, deckY+H*0.02, pz, rMean*0.10, H*0.045, rMean*0.04, 0, -ang, 0)
	}

	// Raised bolted deck hatch cover
	mbblAddEllipticLathe(ms.enamel, rx*0.30, 0, rx*0.18, rz*0.18, [][2]float64{
		{deckY, 1.0},
		{deckY + H*0.024, 1.0},
		{deckY + H*0.030, 0.88},
	}, 12, false, true)

	// 3. 4-legged tapered lattice steel tower
	botSpreadX := rx * 0.54
	botSpreadZ := rz * 0.54
	topSpreadX := rx * 0.25
	topSpreadZ := rz * 0.25
	legR := math.Max(0.028, rMean*0.044)
	braceR := legR * 0.58

	legPos := func(corner int, t float64) mbblVec3 {
		ang := float64(corner)*math.Pi*0.5 + math.Pi*0.25
		sx := botSpreadX + (topSpreadX-botSpreadX)*t
		sz := botSpreadZ + (topSpreadZ-botSpreadZ)*t
		y := deckY + (towerTopY-deckY)*t
		return mbblV3(math.Cos(ang)*sx, y, math.Sin(ang)*sz)
	}

	for c := 0; c < 4; c++ {
		p0 := legPos(c, 0)
		p1 := legPos(c, 1)
		mbblAddCylinder(ms.enamel, p0, p1, legR, legR*0.82, 8, true)
		// Base gusset plate on deck
		mbblAddBox(ms.darkIron, p0.x, deckY+H*0.012, p0.z, legR*3.4, H*0.024, legR*3.4)
	}

	// Horizontal tower ring girders & X-bracing bays
	tiers := []float64{0.08, 0.36, 0.68, 0.96}
	for _, t := range tiers {
		for c := 0; c < 4; c++ {
			a := legPos(c, t)
			b := legPos((c+1)%4, t)
			mbblAddCylinder(ms.enamel, a, b, braceR*1.15, braceR*1.15, 6, true)
		}
	}
	// X-bracing on upper and lower bays (leaving bell bay open for clapper visibility)
	for _, bay := range [][2]float64{{0.08, 0.36}, {0.68, 0.96}} {
		for c := 0; c < 4; c++ {
			a0 := legPos(c, bay[0])
			b0 := legPos((c+1)%4, bay[0])
			a1 := legPos(c, bay[1])
			b1 := legPos((c+1)%4, bay[1])
			mbblAddCylinder(ms.enamel, a0, b1, braceR*0.82, braceR*0.82, 6, true)
			mbblAddCylinder(ms.enamel, b0, a1, braceR*0.82, braceR*0.82, 6, true)
		}
	}

	// Side boarding ladder along +X face
	ladBot := mbblV3(rx*0.60, deckY+H*0.01, 0)
	ladTop := mbblV3(rx*0.33, deckY+(towerTopY-deckY)*0.86, 0)
	mbblAddBoardingLadder(ms, ladBot, ladTop, rMean*0.24, 9)

	// 4. Central hanging cast-bronze fog bell & 4 swinging steel clapper hammers
	bellTopY := deckY + (towerTopY-deckY)*0.63
	bellH := (towerTopY - deckY) * 0.34
	bellR := rMean * 0.25

	// Forged iron cross-yoke beam supporting bell crown
	yokeY := bellTopY + bellH*0.10
	yokeA := legPos(0, 0.68).add(legPos(1, 0.68)).mul(0.5)
	yokeB := legPos(2, 0.68).add(legPos(3, 0.68)).mul(0.5)
	yokeA.y, yokeB.y = yokeY, yokeY
	mbblAddCylinder(ms.darkIron, yokeA, yokeB, braceR*1.35, braceR*1.35, 8, true)
	mbblAddCylinder(ms.darkIron, mbblV3(0, yokeY, 0), mbblV3(0, bellTopY, 0), braceR*0.9, braceR*0.9, 8, true)

	mbblAddCastBronzeBell(ms, 0, bellTopY, 0, bellH, bellR)

	// 4 swinging galvanized steel clapper hammers flanking the bell
	clapperY := bellTopY - bellH*0.84
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		swing := rng.rangeFloat(-0.08, 0.08)
		hingeR := rMean * 0.42
		hx := math.Cos(ang) * hingeR
		hz := math.Sin(ang) * hingeR
		pivot := mbblV3(hx, clapperY+bellH*0.34, hz)

		// Bracket connecting pivot to tower frame
		framePt := mbblV3(math.Cos(ang)*rMean*0.48, clapperY+bellH*0.34, math.Sin(ang)*rMean*0.48)
		mbblAddCylinder(ms.darkIron, framePt, pivot, braceR*0.8, braceR*0.8, 6, true)

		// Hammer shaft swinging toward bell sound bow
		strikeR := bellR*1.08 + swing*rMean*0.22
		head := mbblV3(math.Cos(ang)*strikeR, clapperY, math.Sin(ang)*strikeR)
		mbblAddCylinder(ms.galvanized, pivot, head, braceR*0.62, braceR*0.62, 6, true)
		mbblAddSphere(ms.galvanized, head.x, head.y, head.z, rMean*0.052, rMean*0.044, rMean*0.052, 6, 8)
	}

	// 5. Upper lantern platform, daymark panels, radar reflector, solar panel & LED beacon
	mbblAddEllipticLathe(ms.enamel, 0, 0, rx*0.34, rz*0.34, [][2]float64{
		{towerTopY, 1.0},
		{platTopY, 1.0},
	}, 18, true, true)
	// Platform safety rail ring
	railY := platTopY + H*0.055
	mbblAddTorus(ms.galvanized, 0, railY, 0, rx*0.33, rz*0.33, legR*0.38, 18, 6)
	for i := 0; i < 6; i++ {
		ang := float64(i) * 2.0 * math.Pi / 6.0
		sx := math.Cos(ang) * rx * 0.33
		sz := math.Sin(ang) * rz * 0.33
		mbblAddCylinder(ms.galvanized, mbblV3(sx, platTopY, sz), mbblV3(sx, railY, sz), legR*0.34, legR*0.34, 6, true)
	}

	// Daymark visibility plates on upper tower bay
	dmY := deckY + (towerTopY-deckY)*0.82
	dmH := (towerTopY - deckY) * 0.22
	dmW := rMean * 0.36
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dx := math.Cos(ang) * rx * 0.29
		dz := math.Sin(ang) * rz * 0.29
		mbblAddRotatedBox(ms.radome, dx, dmY, dz, rMean*0.025, dmH, dmW, 0, -ang, 0)
	}

	// Radar reflector perched above lantern platform
	refY := platTopY + (beaconTopY-platTopY)*0.30
	refH := (beaconTopY - platTopY) * 0.38
	mbblAddRadarReflector(ms, 0, refY, 0, rMean*0.18, refH)

	// Angled solar charging panel mounted on gallery rim
	mbblAddSolarPanel(ms, -rx*0.34, platTopY+H*0.04, 0, rMean*0.34, rMean*0.24, rMean*0.025, -0.52, -math.Pi*0.5)

	// Top marine LED navigation beacon
	beaconBaseY := refY + refH*0.50
	mbblAddMarineBeacon(ms, 0, beaconBaseY, 0, beaconTopY, rMean*0.115)
}

// --- Style 2: Heavy Harbor Fog-Gong Navigation Buoy ---

func mbblBuildGongBuoy(ms *mbblMeshSet, opts mbblOptions, rng *mbblRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	rMean := (rx + rz) * 0.5
	H := opts.Height

	skirtBot := 0.0
	hullBot := H * 0.16
	chineY := H * 0.24
	deckY := H * 0.33
	cageTopY := H * 0.81
	platTopY := H * 0.84
	beaconTopY := H

	// 1. Deep heavy counterweight skirt & anti-roll strakes
	skirtProf := [][2]float64{
		{skirtBot, 0.42},
		{H * 0.03, 0.46},
		{H * 0.13, 0.64},
		{hullBot, 0.84},
		{chineY - H*0.02, 0.98},
	}
	mbblAddEllipticLathe(ms.rust, 0, 0, rx, rz, skirtProf, 24, true, false)

	// 6 vertical anti-roll strakes around counterweight skirt
	for i := 0; i < 6; i++ {
		ang := float64(i) * 2.0 * math.Pi / 6.0
		sx := math.Cos(ang) * rx * 0.52
		sz := math.Sin(ang) * rz * 0.52
		mbblAddRotatedBox(ms.rust, sx, H*0.08, sz, rMean*0.20, H*0.13, rMean*0.035, 0, -ang, 0)
	}
	mbblAddTorus(ms.darkIron, 0, skirtBot+H*0.02, 0, rx*0.44, rz*0.44, rMean*0.04, 18, 8)

	// 2. Heavy harbor pontoon body with twin rub-rails
	hullProf := [][2]float64{
		{chineY - H*0.02, 0.98},
		{chineY, 1.00},
		{deckY - H*0.02, 0.94},
		{deckY, 0.88},
		{deckY + H*0.015, 0.82},
	}
	mbblAddEllipticLathe(ms.enamel, 0, 0, rx, rz, hullProf, 24, false, true)
	mbblAddTorus(ms.darkIron, 0, chineY, 0, rx*1.00, rz*1.00, rMean*0.042, 24, 10)
	mbblAddTorus(ms.darkIron, 0, deckY-H*0.015, 0, rx*0.92, rz*0.92, rMean*0.032, 24, 8)

	// Bolted battery-well hatch & lifting lugs
	mbblAddEllipticLathe(ms.galvanized, -rx*0.32, rz*0.18, rx*0.16, rz*0.16, [][2]float64{
		{deckY, 1.0},
		{deckY + H*0.026, 1.0},
		{deckY + H*0.032, 0.85},
	}, 12, false, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		lx := math.Cos(ang) * rx * 0.84
		lz := math.Sin(ang) * rz * 0.84
		mbblAddRotatedBox(ms.darkIron, lx, deckY+H*0.025, lz, rMean*0.11, H*0.05, rMean*0.042, 0, -ang, 0)
	}

	// 3. Braced steel gong cage (4 sturdy corner stanchions)
	botSpreadX := rx * 0.50
	botSpreadZ := rz * 0.50
	topSpreadX := rx * 0.34
	topSpreadZ := rz * 0.34
	legR := math.Max(0.030, rMean*0.046)
	braceR := legR * 0.56

	legPos := func(corner int, t float64) mbblVec3 {
		ang := float64(corner)*math.Pi*0.5 + math.Pi*0.25
		sx := botSpreadX + (topSpreadX-botSpreadX)*t
		sz := botSpreadZ + (topSpreadZ-botSpreadZ)*t
		y := deckY + (cageTopY-deckY)*t
		return mbblV3(math.Cos(ang)*sx, y, math.Sin(ang)*sz)
	}

	for c := 0; c < 4; c++ {
		p0 := legPos(c, 0)
		p1 := legPos(c, 1)
		mbblAddCylinder(ms.enamel, p0, p1, legR, legR*0.88, 8, true)
		mbblAddBox(ms.darkIron, p0.x, deckY+H*0.015, p0.z, legR*3.4, H*0.03, legR*3.4)
	}

	ringTs := []float64{0.06, 0.34, 0.66, 0.96}
	for _, t := range ringTs {
		for c := 0; c < 4; c++ {
			mbblAddCylinder(ms.enamel, legPos(c, t), legPos((c+1)%4, t), braceR*1.15, braceR*1.15, 6, true)
		}
	}
	// Diagonal bracing on lower and upper cage bays
	for _, bay := range [][2]float64{{0.06, 0.34}, {0.66, 0.96}} {
		for c := 0; c < 4; c++ {
			mbblAddCylinder(ms.enamel, legPos(c, bay[0]), legPos((c+1)%4, bay[1]), braceR*0.8, braceR*0.8, 6, true)
		}
	}

	// Full-height galvanized boarding ladder with top hoop on +X side
	ladBot := mbblV3(rx*0.58, deckY+H*0.01, 0)
	ladTop := mbblV3(rx*0.42, cageTopY, 0)
	mbblAddBoardingLadder(ms, ladBot, ladTop, rMean*0.26, 11)
	mbblAddTorus(ms.galvanized, rx*0.42, cageTopY-H*0.06, 0, rMean*0.18, rMean*0.18, legR*0.36, 12, 6)

	// 4. Stacked tuned cast-bronze gong rings inside the cage
	gongBotY := deckY + (cageTopY-deckY)*0.16
	gongTopY := deckY + (cageTopY-deckY)*0.76
	// Central forged suspension column
	mbblAddCylinder(ms.darkIron, mbblV3(0, deckY, 0), mbblV3(0, cageTopY, 0), rMean*0.055, rMean*0.055, 10, true)

	const numGongs = 4
	gongRadii := [numGongs]float64{0.31, 0.27, 0.23, 0.19}
	for g := 0; g < numGongs; g++ {
		t := float64(g) / float64(numGongs-1)
		gy := gongBotY + (gongTopY-gongBotY)*t
		gr := rMean * gongRadii[g]
		gh := (gongTopY - gongBotY) * 0.17

		// Tuned bronze gong bell-ring with rolled acoustic lip
		gongProf := [][2]float64{
			{gy - gh*0.5, 1.00},
			{gy - gh*0.2, 1.04},
			{gy + gh*0.2, 0.92},
			{gy + gh*0.5, 0.66},
			{gy + gh*0.56, 0.25},
		}
		mbblAddEllipticLathe(ms.bronze, 0, 0, gr, gr, gongProf, 24, false, true)
		mbblAddTorus(ms.bronze, 0, gy-gh*0.45, 0, gr*0.98, gr*0.98, gh*0.16, 24, 8)

		// Exterior striker pendulum assembly for this gong tier
		ang := float64(g)*math.Pi*0.5 + math.Pi*0.125
		jitter := rng.rangeFloat(-0.06, 0.06)
		pivot := mbblV3(math.Cos(ang)*rMean*0.44, gy+gh*0.65, math.Sin(ang)*rMean*0.44)
		strikeR := gr*1.08 + jitter*rMean*0.15
		head := mbblV3(math.Cos(ang)*strikeR, gy-gh*0.20, math.Sin(ang)*strikeR)
		mbblAddCylinder(ms.galvanized, pivot, head, braceR*0.6, braceR*0.6, 6, true)
		mbblAddSphere(ms.galvanized, head.x, head.y, head.z, rMean*0.048, rMean*0.040, rMean*0.048, 6, 8)
	}

	// High-visibility white daymark bands near top of cage
	dmY := deckY + (cageTopY-deckY)*0.84
	dmH := (cageTopY - deckY) * 0.16
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dx := math.Cos(ang) * rx * 0.36
		dz := math.Sin(ang) * rz * 0.36
		mbblAddRotatedBox(ms.radome, dx, dmY, dz, rMean*0.025, dmH, rMean*0.42, 0, -ang, 0)
	}

	// 5. Upper crow's-nest platform, twin solar panels, radar reflector & green beacon
	mbblAddEllipticLathe(ms.enamel, 0, 0, rx*0.42, rz*0.42, [][2]float64{
		{cageTopY, 1.0},
		{platTopY, 1.0},
	}, 20, true, true)
	railY := platTopY + H*0.055
	mbblAddTorus(ms.galvanized, 0, railY, 0, rx*0.40, rz*0.40, legR*0.38, 20, 6)
	for i := 0; i < 8; i++ {
		ang := float64(i) * 2.0 * math.Pi / 8.0
		sx := math.Cos(ang) * rx * 0.40
		sz := math.Sin(ang) * rz * 0.40
		mbblAddCylinder(ms.galvanized, mbblV3(sx, platTopY, sz), mbblV3(sx, railY, sz), legR*0.32, legR*0.32, 6, true)
	}

	// Twin opposing solar panels on upper gallery
	mbblAddSolarPanel(ms, -rx*0.42, platTopY+H*0.035, 0, rMean*0.34, rMean*0.22, rMean*0.024, -0.48, -math.Pi*0.5)
	mbblAddSolarPanel(ms, rx*0.42, platTopY+H*0.035, 0, rMean*0.34, rMean*0.22, rMean*0.024, -0.48, math.Pi*0.5)

	refY := platTopY + (beaconTopY-platTopY)*0.28
	refH := (beaconTopY - platTopY) * 0.36
	mbblAddRadarReflector(ms, 0, refY, 0, rMean*0.19, refH)
	mbblAddMarineBeacon(ms, 0, refY+refH*0.48, 0, beaconTopY, rMean*0.12)
}

// --- Style 3: Bright Yellow Offshore Oceanographic Discus Weather Buoy ---

func mbblBuildWeatherBuoy(ms *mbblMeshSet, opts mbblOptions, rng *mbblRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	rMean := (rx + rz) * 0.5
	H := opts.Height

	keelBot := 0.0
	chineY := H * 0.14
	deckY := H * 0.23
	mastTopY := H * 0.85
	beaconTopY := H

	// 1. Central stabilizing counterweight keel & shallow lower discus chine
	keelProf := [][2]float64{
		{keelBot, 0.20},
		{H * 0.05, 0.24},
		{H * 0.09, 0.56},
		{chineY - H*0.015, 0.94},
	}
	mbblAddEllipticLathe(ms.rust, 0, 0, rx, rz, keelProf, 28, true, false)
	mbblAddTorus(ms.darkIron, 0, keelBot+H*0.015, 0, rx*0.16, rz*0.16, rMean*0.03, 14, 8)

	// 2. Broad oceanographic discus hull (bright yellow enamel)
	discusProf := [][2]float64{
		{chineY - H*0.015, 0.95},
		{chineY + H*0.02, 1.00},
		{deckY - H*0.025, 0.98},
		{deckY, 0.91},
		{deckY + H*0.014, 0.78},
	}
	mbblAddEllipticLathe(ms.enamel, 0, 0, rx, rz, discusProf, 28, false, true)

	// Heavy perimeter rubber fender bumper
	mbblAddTorus(ms.darkIron, 0, chineY+H*0.025, 0, rx*1.00, rz*1.00, rMean*0.048, 28, 10)

	// Central bolted instrument well hatch
	mbblAddEllipticLathe(ms.galvanized, 0, 0, rx*0.36, rz*0.36, [][2]float64{
		{deckY + H*0.01, 1.0},
		{deckY + H*0.032, 1.0},
		{deckY + H*0.038, 0.92},
	}, 18, false, true)

	// Perimeter safety grab-rail around discus deck
	railY := deckY + H*0.095
	mbblAddTorus(ms.galvanized, 0, railY, 0, rx*0.82, rz*0.82, rMean*0.022, 24, 6)
	for i := 0; i < 8; i++ {
		ang := float64(i) * 2.0 * math.Pi / 8.0
		sx := math.Cos(ang) * rx * 0.82
		sz := math.Sin(ang) * rz * 0.82
		mbblAddCylinder(ms.galvanized, mbblV3(sx, deckY, sz), mbblV3(sx, railY, sz), rMean*0.022, rMean*0.022, 6, true)
	}

	// 3. Central aluminum tripod mast (3 tapered legs at 120-degree intervals)
	botSpreadX := rx * 0.44
	botSpreadZ := rz * 0.44
	topSpreadX := rx * 0.14
	topSpreadZ := rz * 0.14
	legR := math.Max(0.024, rMean*0.038)
	braceR := legR * 0.56

	triPos := func(leg int, t float64) mbblVec3 {
		ang := float64(leg)*2.0*math.Pi/3.0 + math.Pi/6.0
		sx := botSpreadX + (topSpreadX-botSpreadX)*t
		sz := botSpreadZ + (topSpreadZ-botSpreadZ)*t
		y := deckY + H*0.02 + (mastTopY-deckY-H*0.02)*t
		return mbblV3(math.Cos(ang)*sx, y, math.Sin(ang)*sz)
	}

	for l := 0; l < 3; l++ {
		p0 := triPos(l, 0)
		p1 := triPos(l, 1)
		mbblAddCylinder(ms.galvanized, p0, p1, legR, legR*0.78, 8, true)
		mbblAddCylinder(ms.darkIron, p0.sub(mbblV3(0, H*0.015, 0)), p0.add(mbblV3(0, H*0.02, 0)), legR*1.9, legR*1.6, 8, true)
	}

	// Triangular collar frames & diagonal bracing
	for _, t := range []float64{0.18, 0.48, 0.78, 0.98} {
		for l := 0; l < 3; l++ {
			mbblAddCylinder(ms.galvanized, triPos(l, t), triPos((l+1)%3, t), braceR, braceR, 6, true)
		}
	}
	for _, bay := range [][2]float64{{0.18, 0.48}, {0.48, 0.78}} {
		for l := 0; l < 3; l++ {
			mbblAddCylinder(ms.galvanized, triPos(l, bay[0]), triPos((l+1)%3, bay[1]), braceR*0.75, braceR*0.75, 6, true)
		}
	}

	// Mid-mast meteorological sensor enclosure & louvered barometer stack
	boxY := deckY + (mastTopY-deckY)*0.56
	mbblAddBox(ms.radome, 0, boxY, 0, rMean*0.26, H*0.085, rMean*0.22)
	for plate := 0; plate < 4; plate++ {
		py := boxY + H*0.065 + float64(plate)*H*0.018
		mbblAddEllipticLathe(ms.radome, rMean*0.18, 0, rMean*0.065, rMean*0.065, [][2]float64{
			{py, 1.0},
			{py + H*0.008, 0.88},
		}, 12, true, true)
	}

	// 4. Twin tilted solar panels on opposing tripod sides
	solY := deckY + (mastTopY-deckY)*0.34
	solW := rMean * 0.56
	solH := rMean * 0.36
	solT := rMean * 0.028
	mbblAddSolarPanel(ms, -rx*0.42, solY, 0, solW, solH, solT, -0.58, -math.Pi*0.5)
	mbblAddSolarPanel(ms, rx*0.42, solY, 0, solW, solH, solT, -0.58, math.Pi*0.5)
	// Mounting struts from tripod to solar panels
	mbblAddCylinder(ms.galvanized, mbblV3(-rx*0.26, solY, 0), mbblV3(-rx*0.40, solY, 0), braceR*0.9, braceR*0.9, 6, true)
	mbblAddCylinder(ms.galvanized, mbblV3(rx*0.26, solY, 0), mbblV3(rx*0.40, solY, 0), braceR*0.9, braceR*0.9, 6, true)

	// 5. Upper instrument crossbar: 3-cup anemometer, wind vane, satellite radome & VHF antennas
	barY := mastTopY - H*0.04
	armSpan := rx * 0.52
	mbblAddCylinder(ms.galvanized, mbblV3(-armSpan, barY, 0), mbblV3(armSpan, barY, 0), braceR*1.1, braceR*1.1, 8, true)

	// 3-cup anemometer on +X crossbar tip
	anemX := armSpan
	anemTopY := barY + H*0.075
	mbblAddCylinder(ms.darkIron, mbblV3(anemX, barY, 0), mbblV3(anemX, anemTopY, 0), rMean*0.022, rMean*0.018, 8, true)
	anemYaw := rng.rangeFloat(0, 2.0*math.Pi)
	armLen := rMean * 0.14
	cupR := rMean * 0.042
	for c := 0; c < 3; c++ {
		ang := anemYaw + float64(c)*2.0*math.Pi/3.0
		tip := mbblV3(anemX+math.Cos(ang)*armLen, anemTopY, math.Sin(ang)*armLen)
		mbblAddCylinder(ms.galvanized, mbblV3(anemX, anemTopY, 0), tip, rMean*0.008, rMean*0.008, 6, true)
		// Cup faces tangent direction around spin axis
		tang := mbblV3(-math.Sin(ang), 0, math.Cos(ang))
		mbblAddHemisphereCup(ms.galvanized, tip, tang, cupR, 10)
	}

	// Wind vane fin on -X crossbar tip
	vaneX := -armSpan
	vaneTopY := barY + H*0.075
	vaneYaw := rng.rangeFloat(-0.6, 0.6)
	mbblAddCylinder(ms.darkIron, mbblV3(vaneX, barY, 0), mbblV3(vaneX, vaneTopY, 0), rMean*0.020, rMean*0.016, 8, true)
	mbblAddRotatedBox(ms.galvanized, vaneX, vaneTopY, 0, rMean*0.24, rMean*0.016, rMean*0.016, 0, vaneYaw, 0)
	// Tail fin
	finOffX := -math.Cos(vaneYaw) * rMean * 0.11
	finOffZ := math.Sin(vaneYaw) * rMean * 0.11
	mbblAddRotatedBox(ms.enamel, vaneX+finOffX, vaneTopY+rMean*0.02, finOffZ, rMean*0.09, rMean*0.07, rMean*0.012, 0, vaneYaw, 0)

	// White hemispherical satellite telemetry / GPS radome on front bracket (+Z)
	radomeZ := rz * 0.28
	mbblAddCylinder(ms.galvanized, mbblV3(0, barY-H*0.06, 0), mbblV3(0, barY-H*0.06, radomeZ), braceR*0.9, braceR*0.9, 6, true)
	mbblAddEllipticLathe(ms.radome, 0, radomeZ, rMean*0.13, rMean*0.13, [][2]float64{
		{barY - H*0.06, 0.92},
		{barY - H*0.01, 1.00},
		{barY + H*0.04, 0.86},
		{barY + H*0.075, 0.52},
		{barY + H*0.095, 0.0},
	}, 18, true, false)

	// Twin slender VHF telemetry whip antennas
	for _, side := range []float64{-1, 1} {
		ax := side * rx * 0.18
		az := -rz * 0.16
		mbblAddCylinder(ms.galvanized, mbblV3(ax, mastTopY-H*0.02, az), mbblV3(ax, mastTopY+H*0.12, az), rMean*0.012, rMean*0.005, 6, true)
	}

	// Top mast cap plate & amber strobe navigation beacon
	mbblAddEllipticLathe(ms.galvanized, 0, 0, rx*0.18, rz*0.18, [][2]float64{
		{mastTopY - H*0.015, 1.0},
		{mastTopY + H*0.01, 1.0},
	}, 14, true, true)
	mbblAddMarineBeacon(ms, 0, mastTopY+H*0.01, 0, beaconTopY, rMean*0.105)
}

// --- Material palette & scene assembly ---

func mbblEnamelColor(color string) math3d.Vec4 {
	switch color {
	case "green":
		return math3d.Vec4{X: 0.11, Y: 0.44, Z: 0.24, W: 1.0}
	case "yellow":
		return math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.10, W: 1.0}
	default: // red
		return math3d.Vec4{X: 0.74, Y: 0.14, Z: 0.11, W: 1.0}
	}
}

func mbblBeaconColors(style, color string, lit bool) (math3d.Vec4, math3d.Vec3) {
	switch {
	case style == "weather" || color == "yellow":
		if lit {
			return math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.18, W: 1.0}, math3d.Vec3{X: 2.30, Y: 1.45, Z: 0.12}
		}
		return math3d.Vec4{X: 0.46, Y: 0.34, Z: 0.08, W: 1.0}, math3d.Vec3{}
	case color == "green":
		if lit {
			return math3d.Vec4{X: 0.24, Y: 0.96, Z: 0.44, W: 1.0}, math3d.Vec3{X: 0.18, Y: 2.10, Z: 0.42}
		}
		return math3d.Vec4{X: 0.10, Y: 0.36, Z: 0.18, W: 1.0}, math3d.Vec3{}
	default: // red
		if lit {
			return math3d.Vec4{X: 0.98, Y: 0.24, Z: 0.18, W: 1.0}, math3d.Vec3{X: 2.20, Y: 0.22, Z: 0.15}
		}
		return math3d.Vec4{X: 0.42, Y: 0.10, Z: 0.08, W: 1.0}, math3d.Vec3{}
	}
}

func mbblBuildScene(opts mbblOptions) (*scenemodel.Built, mbblReport, error) {
	if opts.Color == "" {
		opts.Color = mbblDefaultColorForStyle(opts.Style)
	}
	rng := mbblNewRNG(opts.Seed)
	ms := mbblNewMeshSet()

	switch opts.Style {
	case "gong":
		mbblBuildGongBuoy(ms, opts, rng)
	case "weather":
		mbblBuildWeatherBuoy(ms, opts, rng)
	default:
		mbblBuildBellBuoy(ms, opts, rng)
	}

	// Ground mesh cleanly so BoundsMin[1] == 0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		for _, sm := range ms.all() {
			for i, p := range sm.positions {
				sm.positions[i] = math3d.Vec3{X: p.X, Y: float32(float64(p.Y) - minY), Z: p.Z}
			}
		}
	}

	enamelCol := mbblEnamelColor(opts.Color)
	beaconBase, beaconEmit := mbblBeaconColors(opts.Style, opts.Color, opts.Lit)

	entries := []struct {
		sm  *mbblSubmesh
		mat scenemodel.Material
	}{
		{
			sm: ms.enamel,
			mat: scenemodel.Material{
				Name:      "buoy_hull_enamel",
				BaseColor: enamelCol,
				Roughness: 0.42,
				Metallic:  0.36,
			},
		},
		{
			sm: ms.rust,
			mat: scenemodel.Material{
				Name:      "buoy_waterline_rust",
				BaseColor: math3d.Vec4{X: 0.34, Y: 0.17, Z: 0.11, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.28,
			},
		},
		{
			sm: ms.bronze,
			mat: scenemodel.Material{
				Name:      "buoy_bronze",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.49, Z: 0.24, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.88,
			},
		},
		{
			sm: ms.galvanized,
			mat: scenemodel.Material{
				Name:      "buoy_galvanized",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.74, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.84,
			},
		},
		{
			sm: ms.darkIron,
			mat: scenemodel.Material{
				Name:      "buoy_dark_iron",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
				Roughness: 0.56,
				Metallic:  0.78,
			},
		},
		{
			sm: ms.solar,
			mat: scenemodel.Material{
				Name:      "buoy_solar",
				BaseColor: math3d.Vec4{X: 0.07, Y: 0.13, Z: 0.26, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.42,
			},
		},
		{
			sm: ms.beacon,
			mat: scenemodel.Material{
				Name:      "buoy_beacon_lens",
				BaseColor: beaconBase,
				Emissive:  beaconEmit,
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
		{
			sm: ms.radome,
			mat: scenemodel.Material{
				Name:      "buoy_white_radome",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.93, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.06,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   e.sm.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("buoybell")
	if err := root.AddChild(node); err != nil {
		return nil, mbblReport{}, fmt.Errorf("gen mesh buoybell: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"buoybell": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "buoybell",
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

	rep := mbblReport{
		Style:     opts.Style,
		Color:     opts.Color,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbblCleanVec3(bMin),
		BoundsMax: mbblCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbblCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mbblWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshbuoybell-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func mbblWriteGLB(outPath string, opts mbblOptions) (mbblReport, error) {
	built, rep, err := mbblBuildScene(opts)
	if err != nil {
		return mbblReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbblReport{}, fmt.Errorf("gen mesh buoybell: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbblReport{}, fmt.Errorf("gen mesh buoybell: mkdir: %w", err)
	}
	if err := mbblWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbblReport{}, fmt.Errorf("gen mesh buoybell: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
