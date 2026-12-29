package meshha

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/c/meshcr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mhbcDefaultPreset  = "gantry"
	mhbcDefaultScale   = 1.0
	mhbcDefaultTrolley = 0.5
	mhbcDefaultSeed    = int64(1)
)

var MeshharborcraneCommand = &clikit.Command{
	Name:    "meshharborcrane",
	Summary: "Generate procedural container-port STS gantry, RTG yard, shipyard jib, medieval wooden treadwheel, stiff-leg derrick, sci-fi, wharf gantry and jib, timber treadwheel, seaport STS, and rubber-tyred yard harbor crane GLBs",
	Define:  mhbcDefine,
}

type mhbcOptions struct {
	Preset    string
	Scale     float64
	Container bool
	// BoomAngle is the jib's elevation in degrees on the jib, wooden and derrick presets; 0 takes the preset's default.
	BoomAngle float64
	// Trolley is the trolley's travel along the boom, 0..1, on the gantry, rtg and scifi presets.
	Trolley float64
	Color   string
	Seed    int64
}

type mhbcReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Container bool       `json:"container"`
	BoomAngle *float64   `json:"boomAngle,omitempty"`
	Trolley   *float64   `json:"trolley,omitempty"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhbcResult struct {
	clikit.Result
	mhbcReport
}

func mhbcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		container bool
		boomAngle float64
		trolley   float64
		color     string
		seed      int64
		asJSON    bool
		port      mhbcPortFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mhbcDefaultPreset, "harbor crane `style`: gantry, rtg, jib, wooden, derrick, or scifi, or wharf-gantry, wharf-jib, or treadwheel for the wharf ship-to-shore gantry, rail-mounted luffing jib wharf crane and timber quay treadwheel crane, which take -boom-angle -10..70, -trolley 0.1..0.95 and -width, -depth, -height, -hoist and -lit, or seaport or yard-rtg for the seaport ship-to-shore and rubber-tyred yard gantry cranes, which take -trolley, -width, -depth, -height, -hoist and -lit; all five reject -scale and -color; kiln gen mesh crane makes tower and workshop cranes")
	fs.Float64Var(&scale, "scale", mhbcDefaultScale, "uniform model `scale` factor (> 0)")
	fs.BoolVar(&container, "container", true, "include suspended cargo container or crate on spreader")
	fs.Float64Var(&boomAngle, "boom-angle", 0, "jib elevation `degrees` on jib (25..65), wooden (18..46) and derrick (20..64); 0 uses the style default (45, 32, 42)")
	fs.Float64Var(&trolley, "trolley", mhbcDefaultTrolley, "trolley travel along the boom, `fraction` 0..1, on gantry, rtg and scifi")
	fs.StringVar(&color, "color", "", "structural `color` theme: red, blue, yellow, green, rusted, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mhbcDefaultSeed, "deterministic PRNG `seed` for cargo and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	port.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh harborcrane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh harborcrane needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mdkcPresets[preset]; ok {
			return mdkcRun(a, set, mhbcPortArgs{
				preset: preset, boomAngle: boomAngle, trolley: trolley, container: container, seed: seed, out: outPath, asJSON: asJSON, flags: port,
			})
		}
		if preset == "seaport" || preset == "yard-rtg" {
			for _, name := range []string{"scale", "color", "container", "boom-angle"} {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -style %s", name, preset)
				}
			}
			return meshcr.RunGantryCrane(a, meshcr.GantryCraneArgs{
				Preset: preset, Set: set, Width: port.width, Depth: port.depth, Height: port.height, Trolley: trolley, Hoist: port.hoist, Lit: port.lit, Seed: seed, Out: outPath, JSON: asJSON,
			})
		}
		if !mhbcValidPreset(preset) {
			return clikit.Usagef("-style must be gantry, rtg, jib, wooden, derrick, scifi, wharf-gantry, wharf-jib, treadwheel, seaport, or yard-rtg, got %q", preset)
		}
		for _, name := range mhbcPortOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style wharf-gantry, wharf-jib, treadwheel, seaport, or yard-rtg only", name)
			}
		}

		if !mhbcIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if lo, hi, luffing := mhbcBoomRange(preset); luffing {
			if set["trolley"] {
				return clikit.Usagef("-style %s has a luffing jib, not a trolley: set its elevation with -boom-angle %g..%g degrees", preset, lo, hi)
			}
			if set["boom-angle"] && (!mhbcIsFinite(boomAngle) || boomAngle < lo || boomAngle > hi) {
				return clikit.Usagef("-boom-angle on -style %s must be in [%g, %g] degrees, got %v", preset, lo, hi, boomAngle)
			}
		} else {
			if set["boom-angle"] {
				return clikit.Usagef("-style %s has a trolley, not a luffing jib: set its travel with -trolley 0..1", preset)
			}
			if !mhbcIsFinite(trolley) || trolley < 0 || trolley > 1 {
				return clikit.Usagef("-trolley must be finite and in [0, 1], got %v", trolley)
			}
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" && !mhbcValidColor(color) {
			return clikit.Usagef("-color must be red, blue, yellow, green, rusted, or scifi, got %q", color)
		}

		opts := mhbcOptions{
			Preset:    preset,
			Scale:     scale,
			Container: container,
			BoomAngle: boomAngle,
			Trolley:   trolley,
			Color:     color,
			Seed:      seed,
		}

		rep, err := mhbcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhbcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshharborcrane"},
			mhbcReport: rep,
		}
		if !asJSON {
			pose := ""
			if rep.BoomAngle != nil {
				pose = fmt.Sprintf("boom-angle=%g", *rep.BoomAngle)
			} else if rep.Trolley != nil {
				pose = fmt.Sprintf("trolley=%.2f", *rep.Trolley)
			}
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, container=%t, %s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Container, pose, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhbcValidPreset(p string) bool {
	switch p {
	case "gantry", "rtg", "jib", "wooden", "derrick", "scifi":
		return true
	default:
		return false
	}
}

// mhbcBoomRange returns the elevation range in degrees of preset's luffing jib, and false for the presets whose boom is level with a trolley on it.
func mhbcBoomRange(preset string) (lo, hi float64, luffing bool) {
	switch preset {
	case "jib":
		return 25, 65, true
	case "wooden":
		return 18, 46, true
	case "derrick":
		return 20, 64, true
	}
	return 0, 0, false
}

func mhbcValidColor(c string) bool {
	switch c {
	case "red", "blue", "yellow", "green", "rusted", "scifi":
		return true
	default:
		return false
	}
}

func mhbcDefaultColorForPreset(preset string) string {
	switch preset {
	case "gantry":
		return "red"
	case "rtg":
		return "yellow"
	case "jib":
		return "blue"
	case "wooden":
		return "rusted"
	case "derrick":
		return "rusted"
	case "scifi":
		return "scifi"
	default:
		return "red"
	}
}

type mhbcVec3 struct {
	x, y, z float64
}

func mhbcV3(x, y, z float64) mhbcVec3 {
	return mhbcVec3{x: x, y: y, z: z}
}

func (v mhbcVec3) add(o mhbcVec3) mhbcVec3 {
	return mhbcVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mhbcVec3) sub(o mhbcVec3) mhbcVec3 {
	return mhbcVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mhbcVec3) mul(s float64) mhbcVec3 {
	return mhbcVec3{v.x * s, v.y * s, v.z * s}
}

func (v mhbcVec3) dot(o mhbcVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mhbcVec3) cross(o mhbcVec3) mhbcVec3 {
	return mhbcVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mhbcVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mhbcVec3) norm() mhbcVec3 {
	l := v.len()
	if l < 1e-12 {
		return mhbcVec3{0, 1, 0}
	}
	return mhbcVec3{v.x / l, v.y / l, v.z / l}
}

func mhbcLerpV3(a, b mhbcVec3, t float64) mhbcVec3 {
	return mhbcVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

type mhbcRNG struct {
	state uint64
}

func mhbcNewRNG(seed int64) *mhbcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mhbcRNG{state: s}
}

func (r *mhbcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhbcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mhbcRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mhbcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhbcSubmesh) addVertex(p, n mhbcVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhbcSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuad appends a CCW quad whose outward normal is (p1-p0) x (p2-p0).
func (m *mhbcSubmesh) addQuad(p0, p1, p2, p3 mhbcVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mhbcSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mhbcV3(x0, y0, z1), mhbcV3(x1, y0, z1), mhbcV3(x1, y1, z1), mhbcV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	m.addQuad(mhbcV3(x1, y0, z0), mhbcV3(x0, y0, z0), mhbcV3(x0, y1, z0), mhbcV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	m.addQuad(mhbcV3(x1, y0, z1), mhbcV3(x1, y0, z0), mhbcV3(x1, y1, z0), mhbcV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	m.addQuad(mhbcV3(x0, y0, z0), mhbcV3(x0, y0, z1), mhbcV3(x0, y1, z1), mhbcV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	m.addQuad(mhbcV3(x0, y1, z1), mhbcV3(x1, y1, z1), mhbcV3(x1, y1, z0), mhbcV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mhbcV3(x0, y0, z0), mhbcV3(x1, y0, z0), mhbcV3(x1, y0, z1), mhbcV3(x0, y0, z1), 0, 0, sx, sz)
}

// mhbcBasis returns a right-handed orthonormal basis (u, v, dir) for axis dir.
func mhbcBasis(dir mhbcVec3) (mhbcVec3, mhbcVec3, mhbcVec3) {
	d := dir.norm()
	up := mhbcV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.95 {
		up = mhbcV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v, d
}

// addTaperedBeam creates a closed 4-sided rectangular beam from p0 (w0 x h0) to p1 (w1 x h1).
func (m *mhbcSubmesh) addTaperedBeam(p0, p1 mhbcVec3, w0, h0, w1, h1 float64) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 {
		return
	}
	u, v, _ := mhbcBasis(axis)
	hw0, hh0 := w0*0.5, h0*0.5
	hw1, hh1 := w1*0.5, h1*0.5

	a0 := p0.add(u.mul(-hw0)).add(v.mul(-hh0))
	a1 := p0.add(u.mul(hw0)).add(v.mul(-hh0))
	a2 := p0.add(u.mul(hw0)).add(v.mul(hh0))
	a3 := p0.add(u.mul(-hw0)).add(v.mul(hh0))

	b0 := p1.add(u.mul(-hw1)).add(v.mul(-hh1))
	b1 := p1.add(u.mul(hw1)).add(v.mul(-hh1))
	b2 := p1.add(u.mul(hw1)).add(v.mul(hh1))
	b3 := p1.add(u.mul(-hw1)).add(v.mul(hh1))

	// Side faces (outward normals)
	m.addQuad(a0, a1, b1, b0, 0, 0, w0, length)
	m.addQuad(a1, a2, b2, b1, 0, 0, h0, length)
	m.addQuad(a2, a3, b3, b2, 0, 0, w0, length)
	m.addQuad(a3, a0, b0, b3, 0, 0, h0, length)
	// Start cap (-d)
	m.addQuad(a0, a3, a2, a1, 0, 0, w0, h0)
	// End cap (+d)
	m.addQuad(b0, b1, b2, b3, 0, 0, w1, h1)
}

func (m *mhbcSubmesh) addBeam(p0, p1 mhbcVec3, w, h float64) {
	m.addTaperedBeam(p0, p1, w, h, w, h)
}

// addCylinder creates a closed cylinder or frustum along p0->p1 with radii r0 and r1.
func (m *mhbcSubmesh) addCylinder(p0, p1 mhbcVec3, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u, v, d := mhbcBasis(axis)
	ring0 := make([]mhbcVec3, segs)
	ring1 := make([]mhbcVec3, segs)
	radDir := make([]mhbcVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := u.mul(ca).add(v.mul(sa))
		radDir[i] = rd
		ring0[i] = p0.add(rd.mul(r0))
		ring1[i] = p1.add(rd.mul(r1))
	}

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := radDir[i].add(d.mul(slope)).norm()
		n1 := radDir[j].add(d.mul(slope)).norm()

		if r0 > 1e-6 && r1 > 1e-6 {
			v0 := m.addVertex(ring0[i], n0, u0, 0)
			v1 := m.addVertex(ring0[j], n1, u1, 0)
			v2 := m.addVertex(ring1[j], n1, u1, length)
			v3 := m.addVertex(ring1[i], n0, u0, length)
			m.addTri(v0, v1, v2)
			m.addTri(v0, v2, v3)
		} else if r1 <= 1e-6 {
			nMid := radDir[i].add(radDir[j]).mul(0.5).add(d.mul(slope)).norm()
			v0 := m.addVertex(ring0[i], n0, u0, 0)
			v1 := m.addVertex(ring0[j], n1, u1, 0)
			v2 := m.addVertex(p1, nMid, (u0+u1)*0.5, length)
			m.addTri(v0, v1, v2)
		} else {
			nMid := radDir[i].add(radDir[j]).mul(0.5).add(d.mul(slope)).norm()
			v0 := m.addVertex(p0, nMid, (u0+u1)*0.5, 0)
			v1 := m.addVertex(ring1[j], n1, u1, length)
			v2 := m.addVertex(ring1[i], n0, u0, length)
			m.addTri(v0, v1, v2)
		}
	}

	// Bottom cap (-d)
	if r0 > 1e-6 {
		negD := d.mul(-1)
		cIdx := m.addVertex(p0, negD, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ring0[i], negD, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[j], capRing[i])
		}
	}
	// Top cap (+d)
	if r1 > 1e-6 {
		cIdx := m.addVertex(p1, d, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ring1[i], d, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[j])
		}
	}
}

// addLatticeBoom builds a 4-chord open lattice steel truss from p0 to p1.
func (m *mhbcSubmesh) addLatticeBoom(p0, p1 mhbcVec3, w0, h0, w1, h1, chordThick float64, bays int) {
	if bays < 2 {
		bays = 2
	}
	axis := p1.sub(p0)
	if axis.len() < 1e-5 {
		return
	}
	u, v, _ := mhbcBasis(axis)
	braceThick := chordThick * 0.65

	cornerAt := func(t float64, su, sv float64) mhbcVec3 {
		c := mhbcLerpV3(p0, p1, t)
		w := w0 + (w1-w0)*t
		h := h0 + (h1-h0)*t
		return c.add(u.mul(su * w * 0.5)).add(v.mul(sv * h * 0.5))
	}

	signs := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, s := range signs {
		m.addBeam(cornerAt(0, s[0], s[1]), cornerAt(1, s[0], s[1]), chordThick, chordThick)
	}

	for b := 0; b <= bays; b++ {
		t := float64(b) / float64(bays)
		for k := 0; k < 4; k++ {
			kn := (k + 1) % 4
			a := cornerAt(t, signs[k][0], signs[k][1])
			c := cornerAt(t, signs[kn][0], signs[kn][1])
			m.addBeam(a, c, braceThick, braceThick)
		}
		if b < bays {
			tNext := float64(b+1) / float64(bays)
			for k := 0; k < 4; k++ {
				kn := (k + 1) % 4
				if (b+k)%2 == 0 {
					a := cornerAt(t, signs[k][0], signs[k][1])
					c := cornerAt(tNext, signs[kn][0], signs[kn][1])
					m.addBeam(a, c, braceThick*0.85, braceThick*0.85)
				} else {
					a := cornerAt(t, signs[kn][0], signs[kn][1])
					c := cornerAt(tNext, signs[k][0], signs[k][1])
					m.addBeam(a, c, braceThick*0.85, braceThick*0.85)
				}
			}
		}
	}
}

type mhbcMaterials struct {
	structure *mhbcSubmesh
	secondary *mhbcSubmesh
	bogies    *mhbcSubmesh
	glass     *mhbcSubmesh
	rigging   *mhbcSubmesh
	cargo     *mhbcSubmesh
	caution   *mhbcSubmesh
}

func mhbcNewMaterials() *mhbcMaterials {
	return &mhbcMaterials{
		structure: &mhbcSubmesh{},
		secondary: &mhbcSubmesh{},
		bogies:    &mhbcSubmesh{},
		glass:     &mhbcSubmesh{},
		rigging:   &mhbcSubmesh{},
		cargo:     &mhbcSubmesh{},
		caution:   &mhbcSubmesh{},
	}
}

func (ms *mhbcMaterials) all() []*mhbcSubmesh {
	return []*mhbcSubmesh{
		ms.structure,
		ms.secondary,
		ms.bogies,
		ms.glass,
		ms.rigging,
		ms.cargo,
		ms.caution,
	}
}

// mhbcAddShippingContainer adds a corrugated shipping container centered at (cx, cy, cz) with size (lx, ly, lz).
func mhbcAddShippingContainer(ms *mhbcMaterials, cx, cy, cz, lx, ly, lz float64, style string) {
	switch style {
	case "wooden":
		// Braced timber harbor crate with iron corner straps.
		ms.cargo.addBox(cx, cy, cz, lx, ly, lz)
		frame := math.Min(lx, lz) * 0.08
		hx, hy, hz := lx*0.5, ly*0.5, lz*0.5
		// Vertical corner posts
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				ms.secondary.addBox(cx+sx*(hx-frame*0.3), cy, cz+sz*(hz-frame*0.3), frame, ly+0.04, frame)
			}
		}
		// Horizontal rails + diagonal brace on long sides
		for _, sz := range []float64{-1, 1} {
			zFace := cz + sz*(hz+frame*0.2)
			ms.secondary.addBox(cx, cy+hy-frame*0.5, zFace, lx, frame, frame*0.6)
			ms.secondary.addBox(cx, cy-hy+frame*0.5, zFace, lx, frame, frame*0.6)
			ms.secondary.addBeam(
				mhbcV3(cx-hx+frame, cy-hy+frame, zFace),
				mhbcV3(cx+hx-frame, cy+hy-frame, zFace),
				frame*0.75, frame*0.5,
			)
		}
		// Iron corner hoist rings
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				ms.rigging.addBox(cx+sx*(hx-0.12), cy+hy+0.06, cz+sz*(hz-0.12), 0.16, 0.14, 0.16)
			}
		}
	case "scifi":
		// Armored spaceport cargo pod with recessed ribs and glowing status strips.
		ms.cargo.addBox(cx, cy, cz, lx*0.94, ly*0.90, lz*0.92)
		ms.secondary.addBox(cx, cy+ly*0.44, cz, lx*0.86, ly*0.14, lz*0.84)
		ms.secondary.addBox(cx, cy-ly*0.44, cz, lx*0.86, ly*0.14, lz*0.84)
		ribs := 5
		for i := 0; i < ribs; i++ {
			t := float64(i)/float64(ribs-1) - 0.5
			rx := cx + t*lx*0.78
			ms.secondary.addBox(rx, cy, cz, lx*0.06, ly*0.98, lz*1.02)
		}
		// Glowing side lock strips
		for _, sz := range []float64{-1, 1} {
			ms.caution.addBox(cx, cy+ly*0.15, cz+sz*(lz*0.48), lx*0.65, ly*0.09, 0.08)
		}
	default:
		// Standard corrugated intermodal shipping container.
		ms.cargo.addBox(cx, cy, cz, lx*0.98, ly*0.96, lz*0.94)
		// Corner castings and top/bottom frame rails
		rail := 0.14
		hx, hy, hz := lx*0.5, ly*0.5, lz*0.5
		for _, sy := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				ms.cargo.addBox(cx, cy+sy*(hy-rail*0.5), cz+sz*(hz-rail*0.5), lx, rail, rail)
			}
			for _, sx := range []float64{-1, 1} {
				ms.cargo.addBox(cx+sx*(hx-rail*0.5), cy+sy*(hy-rail*0.5), cz, rail, rail, lz)
			}
		}
		// Corrugation ribs along both long sides
		ribs := 10
		ribW := (lx * 0.84) / float64(ribs*2)
		for i := 0; i < ribs; i++ {
			t := (float64(i)+0.5)/float64(ribs) - 0.5
			rx := cx + t*lx*0.84
			for _, sz := range []float64{-1, 1} {
				ms.cargo.addBox(rx, cy, cz+sz*(hz-0.02), ribW, ly*0.80, 0.08)
			}
		}
		// Corner twist-lock castings
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				ms.rigging.addBox(cx+sx*(hx-0.12), cy+hy+0.02, cz+sz*(hz-0.12), 0.22, 0.12, 0.22)
			}
		}
	}
}

// mhbcAddRailBogie adds a two-wheel flanged steel rail bogie grounded at y=0.
func mhbcAddRailBogie(ms *mhbcMaterials, cx, cz, axisSignX, bogieLen float64, alongZ bool) {
	wheelR := 0.42
	wheelW := 0.26
	// Bogie frame beam resting above wheel axles
	if alongZ {
		ms.bogies.addBox(cx, 0.72, cz, 0.78, 0.56, bogieLen)
		for _, dz := range []float64{-bogieLen * 0.30, bogieLen * 0.30} {
			ms.bogies.addCylinder(
				mhbcV3(cx-wheelW*0.5, wheelR, cz+dz),
				mhbcV3(cx+wheelW*0.5, wheelR, cz+dz),
				wheelR, wheelR, 12,
			)
			// Flanges
			ms.rigging.addCylinder(
				mhbcV3(cx-wheelW*0.6, wheelR, cz+dz),
				mhbcV3(cx-wheelW*0.42, wheelR, cz+dz),
				wheelR*1.12, wheelR*1.12, 12,
			)
		}
		ms.caution.addBox(cx, 0.62, cz+axisSignX*(bogieLen*0.5+0.12), 0.66, 0.34, 0.24)
	} else {
		ms.bogies.addBox(cx, 0.72, cz, bogieLen, 0.56, 0.78)
		for _, dx := range []float64{-bogieLen * 0.30, bogieLen * 0.30} {
			ms.bogies.addCylinder(
				mhbcV3(cx+dx, wheelR, cz-wheelW*0.5),
				mhbcV3(cx+dx, wheelR, cz+wheelW*0.5),
				wheelR, wheelR, 12,
			)
		}
		ms.caution.addBox(cx+axisSignX*(bogieLen*0.5+0.12), 0.62, cz, 0.24, 0.34, 0.66)
	}
}

// mhbcBuildGantry constructs a towering Ship-to-Shore (STS) container port crane.
func mhbcBuildGantry(ms *mhbcMaterials, opts mhbcOptions, rng *mhbcRNG) {
	// Rail sill beams at x = -4.6 and x = +4.6, spanning z = -7.0..+7.0
	legX := 4.6
	legZ := 5.6
	sillY := 1.45

	for _, sx := range []float64{-1, 1} {
		x := sx * legX
		// Rail sill girder
		ms.structure.addBox(x, sillY, 0, 1.15, 0.95, 14.4)
		// Hazard end bumpers
		for _, sz := range []float64{-1, 1} {
			ms.caution.addBox(x, sillY-0.1, sz*7.35, 1.05, 0.65, 0.32)
			// Twin rail bogies per corner
			mhbcAddRailBogie(ms, x, sz*4.9, sz, 3.2, true)
		}
	}
	// Electrical cable reel on landside sill
	ms.bogies.addCylinder(mhbcV3(-legX-0.9, sillY+0.5, -1.8), mhbcV3(-legX-0.9, sillY+0.5, -0.8), 0.95, 0.95, 14)
	ms.secondary.addBox(-legX-0.5, sillY+0.8, 1.5, 0.8, 1.1, 1.8)

	// 4 inclined box-girder portal legs rising to y = 18.2
	portalTopY := 18.2
	topX := 3.6
	topZ := 4.2
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mhbcV3(sx*legX, sillY+0.4, sz*legZ)
			p1 := mhbcV3(sx*topX, portalTopY, sz*topZ)
			ms.structure.addTaperedBeam(p0, p1, 1.15, 1.05, 0.90, 0.85)
			// White contrast band near mid-leg
			pMid0 := mhbcLerpV3(p0, p1, 0.45)
			pMid1 := mhbcLerpV3(p0, p1, 0.56)
			ms.secondary.addBeam(pMid0, pMid1, 0.98, 0.96)
		}
		// Portal side tie beams (along Z)
		xLower := sx * (legX + (topX-legX)*0.55)
		zLower := legZ + (topZ-legZ)*0.55
		ms.structure.addBeam(mhbcV3(xLower, 10.6, -zLower), mhbcV3(xLower, 10.6, zLower), 0.78, 0.88)
		ms.structure.addBeam(mhbcV3(sx*topX, portalTopY-0.5, -topZ), mhbcV3(sx*topX, portalTopY-0.5, topZ), 0.88, 0.95)
	}

	// Cross-portal horizontal girders & X-bracing (along X) at front/back Z
	for _, sz := range []float64{-1, 1} {
		zMid := sz * (legZ + (topZ-legZ)*0.55)
		xMid := legX + (topX-legX)*0.55
		ms.structure.addBeam(mhbcV3(-xMid, 10.6, zMid), mhbcV3(xMid, 10.6, zMid), 0.75, 0.85)
		ms.structure.addBeam(mhbcV3(-topX, portalTopY-0.5, sz*topZ), mhbcV3(topX, portalTopY-0.5, sz*topZ), 0.85, 0.95)
		// Diagonal portal braces in upper bay
		ms.secondary.addBeam(mhbcV3(-xMid, 10.6, zMid), mhbcV3(topX, portalTopY-0.6, sz*topZ), 0.36, 0.36)
		ms.secondary.addBeam(mhbcV3(xMid, 10.6, zMid), mhbcV3(-topX, portalTopY-0.6, sz*topZ), 0.36, 0.36)
	}

	// Access ladder & safety cage on landside leg
	ladderX := -legX - 0.55
	ms.rigging.addBeam(mhbcV3(ladderX, sillY+0.5, legZ-0.35), mhbcV3(-topX-0.55, portalTopY, topZ-0.35), 0.10, 0.10)
	ms.rigging.addBeam(mhbcV3(ladderX, sillY+0.5, legZ+0.35), mhbcV3(-topX-0.55, portalTopY, topZ+0.35), 0.10, 0.10)
	for i := 1; i < 16; i++ {
		t := float64(i) / 16.0
		pL := mhbcLerpV3(mhbcV3(ladderX, sillY+0.5, legZ-0.35), mhbcV3(-topX-0.55, portalTopY, topZ-0.35), t)
		pR := mhbcLerpV3(mhbcV3(ladderX, sillY+0.5, legZ+0.35), mhbcV3(-topX-0.55, portalTopY, topZ+0.35), t)
		ms.rigging.addBeam(pL, pR, 0.06, 0.06)
	}

	// Machinery house perched on portal top
	ms.secondary.addBox(-0.8, portalTopY+1.65, 0, 6.2, 2.8, 5.4)
	ms.structure.addBox(-0.8, portalTopY+3.15, 0, 6.4, 0.32, 5.6)
	// Side cooling louver grilles
	for _, sz := range []float64{-1, 1} {
		ms.bogies.addBox(-0.8, portalTopY+1.7, sz*2.74, 3.8, 1.3, 0.12)
	}

	// A-frame apex mast rising above portal top to y = 28.4
	apexY := 28.4
	apexX := 0.2
	for _, sz := range []float64{-1, 1} {
		ms.structure.addTaperedBeam(mhbcV3(-topX, portalTopY, sz*topZ), mhbcV3(apexX, apexY, sz*1.9), 0.82, 0.82, 0.62, 0.62)
		ms.structure.addTaperedBeam(mhbcV3(topX, portalTopY, sz*topZ), mhbcV3(apexX, apexY, sz*1.9), 0.82, 0.82, 0.62, 0.62)
	}
	// Apex cross-head beam & aircraft warning beacons
	ms.secondary.addBox(apexX, apexY+0.25, 0, 1.5, 0.95, 5.2)
	ms.caution.addCylinder(mhbcV3(apexX, apexY+0.72, 0), mhbcV3(apexX, apexY+1.45, 0), 0.22, 0.16, 10)

	// Cantilevered horizontal twin-girder boom (backreach x = -11.5 to waterside outreach x = +21.5)
	boomY := 17.5
	boomMinX := -11.5
	boomMaxX := 21.5
	boomSpanZ := 1.85
	for _, sz := range []float64{-1, 1} {
		// Main boom box girder
		ms.structure.addBox((boomMinX+boomMaxX)*0.5, boomY, sz*boomSpanZ, boomMaxX-boomMinX, 1.15, 0.62)
		// White/secondary upper rail stripe
		ms.secondary.addBox((boomMinX+boomMaxX)*0.5, boomY+0.62, sz*boomSpanZ, boomMaxX-boomMinX, 0.18, 0.56)
		// Lower trolley rail flange
		ms.rigging.addBox((boomMinX+boomMaxX)*0.5, boomY-0.62, sz*boomSpanZ, boomMaxX-boomMinX, 0.16, 0.34)
	}
	// Boom cross-ties along length
	for x := boomMinX + 1.0; x <= boomMaxX-0.5; x += 3.0 {
		ms.structure.addBox(x, boomY+0.42, 0, 0.36, 0.34, boomSpanZ*2.0)
	}
	// Waterside boom tip caution bumper
	ms.caution.addBox(boomMaxX+0.22, boomY, 0, 0.44, 1.1, boomSpanZ*2.2)

	// Tension forestays & backstays from A-frame apex to boom
	for _, sz := range []float64{-1, 1} {
		apexPt := mhbcV3(apexX, apexY+0.1, sz*1.95)
		ms.rigging.addCylinder(apexPt, mhbcV3(boomMaxX-1.4, boomY+0.55, sz*boomSpanZ), 0.10, 0.10, 8)
		ms.rigging.addCylinder(apexPt, mhbcV3(11.8, boomY+0.55, sz*boomSpanZ), 0.09, 0.09, 8)
		ms.rigging.addCylinder(apexPt, mhbcV3(boomMinX+1.2, boomY+0.55, sz*boomSpanZ), 0.10, 0.10, 8)
	}

	// Sliding operator trolley cab along waterside boom (controlled by boom-angle 0..1)
	trolleyX := 3.0 + opts.Trolley*15.2
	trolleyY := boomY - 0.85
	// Trolley carriage frame + bogie wheels
	ms.bogies.addBox(trolleyX, trolleyY, 0, 3.4, 0.55, boomSpanZ*2.3)
	for _, dx := range []float64{-1.2, 1.2} {
		for _, sz := range []float64{-1, 1} {
			ms.rigging.addCylinder(
				mhbcV3(trolleyX+dx, trolleyY+0.22, sz*boomSpanZ-0.18),
				mhbcV3(trolleyX+dx, trolleyY+0.22, sz*boomSpanZ+0.18),
				0.24, 0.24, 10,
			)
		}
	}
	// Underslung panoramic glass operator cab
	cabY := trolleyY - 1.35
	ms.secondary.addBox(trolleyX+0.2, cabY+0.88, 0, 2.4, 0.26, 2.0)
	ms.secondary.addBox(trolleyX+0.2, cabY-0.82, 0, 2.2, 0.24, 1.9)
	ms.glass.addBox(trolleyX+0.25, cabY, 0, 2.15, 1.48, 1.82)
	ms.caution.addBox(trolleyX+1.38, cabY-0.55, 0, 0.16, 0.35, 1.4)

	// Hoist wire ropes descending to telescopic spreader frame
	spreaderY := 7.2 + (1.0-opts.Trolley)*2.2 + (rng.float64()-0.5)*0.4
	for _, dx := range []float64{-1.25, 1.25} {
		for _, dz := range []float64{-1.05, 1.05} {
			ms.rigging.addCylinder(
				mhbcV3(trolleyX+dx*0.9, trolleyY-0.25, dz*1.15),
				mhbcV3(trolleyX+dx, spreaderY+0.35, dz),
				0.045, 0.045, 6,
			)
		}
	}

	// Telescopic container spreader frame
	spreaderLen := 6.2
	spreaderWid := 2.55
	ms.caution.addBox(trolleyX, spreaderY+0.22, 0, spreaderLen, 0.36, spreaderWid)
	ms.rigging.addBox(trolleyX, spreaderY+0.46, 0, 3.0, 0.32, 2.35)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.bogies.addBox(trolleyX+sx*(spreaderLen*0.5-0.14), spreaderY-0.06, sz*(spreaderWid*0.5-0.14), 0.28, 0.26, 0.28)
		}
	}

	if opts.Container {
		contH := 2.55
		mhbcAddShippingContainer(ms, trolleyX, spreaderY-contH*0.5-0.06, 0, 6.0, contH, 2.42, "standard")
	}
}

// mhbcBuildRTG constructs a rubber-tired container yard straddle gantry crane.
func mhbcBuildRTG(ms *mhbcMaterials, opts mhbcOptions, rng *mhbcRNG) {
	spanX := 7.2 // spans 2 container stacks + truck lane
	depthZ := 3.4
	sillY := 1.75
	bridgeY := 14.2

	// 4 twin-wheel rubber tire bogie assemblies grounded at y=0
	tireR := 0.72
	tireW := 0.38
	for _, sx := range []float64{-1, 1} {
		x := sx * spanX
		// Lower sill box beam
		ms.structure.addBox(x, sillY, 0, 1.05, 0.88, depthZ*2.25)
		// Hazard end bumpers
		for _, sz := range []float64{-1, 1} {
			ms.caution.addBox(x, sillY-0.12, sz*(depthZ*1.15), 1.08, 0.52, 0.28)
			z := sz * depthZ
			// Steering yoke
			ms.bogies.addBox(x, 1.05, z, 1.35, 0.65, 1.35)
			// Twin large rubber tires touching y=0
			for _, tx := range []float64{-0.46, 0.46} {
				ms.bogies.addCylinder(
					mhbcV3(x+tx-tireW*0.5, tireR, z),
					mhbcV3(x+tx+tireW*0.5, tireR, z),
					tireR, tireR, 16,
				)
				// Steel wheel rim hubs
				ms.rigging.addCylinder(
					mhbcV3(x+tx-tireW*0.55, tireR, z),
					mhbcV3(x+tx+tireW*0.55, tireR, z),
					tireR*0.44, tireR*0.44, 10,
				)
			}
		}
	}

	// Diesel-electric generator enclosure on right sill
	ms.secondary.addBox(spanX+0.82, sillY+1.05, 0, 1.5, 1.85, 3.6)
	ms.bogies.addBox(spanX+1.58, sillY+1.15, 0, 0.12, 1.1, 2.4)
	ms.rigging.addCylinder(mhbcV3(spanX+0.95, sillY+1.95, -1.2), mhbcV3(spanX+0.95, sillY+3.3, -1.2), 0.11, 0.11, 8)

	// 4 vertical/slightly tapered portal columns
	for _, sx := range []float64{-1, 1} {
		x := sx * spanX
		for _, sz := range []float64{-1, 1} {
			z := sz * (depthZ * 0.72)
			ms.structure.addTaperedBeam(mhbcV3(x, sillY+0.4, z), mhbcV3(x*0.96, bridgeY, z*0.86), 0.92, 0.92, 0.78, 0.78)
		}
		// Side bracing between front and rear columns
		ms.structure.addBeam(mhbcV3(x*0.98, 7.6, -depthZ*0.67), mhbcV3(x*0.98, 7.6, depthZ*0.67), 0.52, 0.58)
		ms.secondary.addBeam(mhbcV3(x, sillY+0.5, -depthZ*0.72), mhbcV3(x*0.98, 7.6, depthZ*0.67), 0.30, 0.30)
		ms.secondary.addBeam(mhbcV3(x, sillY+0.5, depthZ*0.72), mhbcV3(x*0.98, 7.6, -depthZ*0.67), 0.30, 0.30)
		// Knee braces to overhead bridge
		for _, sz := range []float64{-1, 1} {
			z := sz * (depthZ * 0.62)
			ms.caution.addBeam(mhbcV3(x*0.97, bridgeY-2.4, z), mhbcV3(x*0.76, bridgeY-0.3, z), 0.42, 0.42)
		}
	}

	// Twin overhead bridge box girders
	bridgeSpan := spanX*2.0 + 0.8
	girderZ := depthZ * 0.62
	for _, sz := range []float64{-1, 1} {
		ms.structure.addBox(0, bridgeY, sz*girderZ, bridgeSpan, 1.35, 0.78)
		ms.secondary.addBox(0, bridgeY+0.74, sz*girderZ, bridgeSpan, 0.16, 0.70)
		// Top maintenance handrail posts
		for i := -4; i <= 4; i++ {
			px := float64(i) * (bridgeSpan * 0.11)
			ms.rigging.addBox(px, bridgeY+1.25, sz*(girderZ+0.34), 0.07, 0.95, 0.07)
		}
		ms.rigging.addBox(0, bridgeY+1.70, sz*(girderZ+0.34), bridgeSpan*0.92, 0.07, 0.07)
	}
	// End tie beams
	for _, sx := range []float64{-1, 1} {
		ms.structure.addBox(sx*(spanX*0.96), bridgeY, 0, 0.85, 1.25, girderZ*2.2)
	}

	// Traversing trolley along bridge X (controlled by boom-angle 0..1)
	trolleyX := -4.0 + opts.Trolley*8.0
	trolleyY := bridgeY + 0.82
	ms.bogies.addBox(trolleyX, trolleyY, 0, 2.8, 0.68, girderZ*2.25)
	// Winch drum on trolley
	ms.rigging.addCylinder(mhbcV3(trolleyX-0.9, trolleyY+0.55, -0.8), mhbcV3(trolleyX-0.9, trolleyY+0.55, 0.8), 0.48, 0.48, 12)

	// Underslung operator cab attached to trolley
	cabX := trolleyX + 1.45
	cabY := bridgeY - 1.55
	ms.secondary.addBox(cabX, cabY+0.82, 0, 1.8, 0.24, 1.8)
	ms.secondary.addBox(cabX, cabY-0.82, 0, 1.7, 0.24, 1.7)
	ms.glass.addBox(cabX, cabY, 0, 1.68, 1.42, 1.66)

	// Hoist cables & telescopic spreader
	spreaderY := 5.6 + (rng.float64()-0.5)*0.5
	for _, dx := range []float64{-1.05, 1.05} {
		for _, dz := range []float64{-1.15, 1.15} {
			ms.rigging.addCylinder(
				mhbcV3(trolleyX+dx, trolleyY-0.25, dz*1.15),
				mhbcV3(trolleyX+dx, spreaderY+0.35, dz),
				0.045, 0.045, 6,
			)
		}
	}
	ms.caution.addBox(trolleyX, spreaderY+0.20, 0, 2.55, 0.34, 5.8)
	ms.rigging.addBox(trolleyX, spreaderY+0.44, 0, 2.25, 0.28, 2.6)

	if opts.Container {
		contH := 2.52
		// Container aligned along Z so it passes cleanly between the portal legs.
		mhbcAddShippingContainer(ms, trolleyX, spreaderY-contH*0.5-0.04, 0, 2.42, contH, 5.6, "standard")
	}
}

// mhbcBuildJib constructs a classic shipyard portal luffing-jib lattice steel dock crane.
func mhbcBuildJib(ms *mhbcMaterials, opts mhbcOptions, rng *mhbcRNG) {
	legSpan := 3.6
	portalY := 7.2

	// 4 rail bogies grounded at y=0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhbcAddRailBogie(ms, sx*legSpan, sz*legSpan, sz, 2.4, true)
		}
	}

	// 4 tapered portal legs converging into the slewing pedestal collar
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mhbcV3(sx*legSpan, 1.0, sz*legSpan)
			p1 := mhbcV3(sx*1.55, portalY, sz*1.55)
			ms.structure.addTaperedBeam(p0, p1, 0.92, 0.92, 0.68, 0.68)
		}
	}
	// Portal arch tie beams & hazard base skirts
	ms.structure.addBox(0, portalY, 0, 3.8, 0.95, 3.8)
	for _, sx := range []float64{-1, 1} {
		ms.caution.addBox(sx*legSpan, 1.18, 0, 0.72, 0.36, legSpan*1.55)
	}

	// Slewing turntable ring collar
	ms.bogies.addCylinder(mhbcV3(0, portalY+0.45, 0), mhbcV3(0, portalY+1.05, 0), 1.85, 1.85, 18)
	ms.rigging.addCylinder(mhbcV3(0, portalY+0.70, 0), mhbcV3(0, portalY+0.88, 0), 1.98, 1.98, 18)

	// Rotating machinery house
	houseY := portalY + 2.65
	ms.structure.addBox(-0.6, houseY, 0, 5.4, 3.1, 3.6)
	ms.secondary.addBox(-0.6, houseY+1.65, 0, 5.6, 0.28, 3.8)
	// Rear ballast counterweight
	ms.bogies.addBox(-3.75, houseY-0.2, 0, 1.35, 2.4, 3.4)
	ms.caution.addBox(-4.45, houseY-0.9, 0, 0.14, 0.55, 3.2)

	// Forward cantilevered glass operator cabin
	cabX := 2.75
	cabY := houseY + 0.35
	ms.secondary.addBox(cabX, cabY+1.05, 0, 2.0, 0.24, 2.2)
	ms.secondary.addBox(cabX, cabY-1.05, 0, 1.9, 0.24, 2.1)
	ms.glass.addBox(cabX+0.08, cabY, 0, 1.85, 1.88, 2.04)

	// A-frame luffing mast rising above machinery house
	mastTop := mhbcV3(-1.4, houseY+6.2, 0)
	for _, sz := range []float64{-1, 1} {
		ms.structure.addBeam(mhbcV3(-2.6, houseY+1.5, sz*1.35), mastTop.add(mhbcV3(0, 0, sz*0.65)), 0.34, 0.34)
		ms.structure.addBeam(mhbcV3(1.2, houseY+1.5, sz*1.35), mastTop.add(mhbcV3(0, 0, sz*0.65)), 0.32, 0.32)
	}
	ms.rigging.addCylinder(mastTop.add(mhbcV3(0, 0, -0.85)), mastTop.add(mhbcV3(0, 0, 0.85)), 0.36, 0.36, 12)

	// Angled 4-chord lattice luffing jib (25 deg..65 deg from horizontal)
	jibRad := opts.BoomAngle * math.Pi / 180.0
	jibLen := 17.5
	jibRoot := mhbcV3(1.9, houseY+1.25, 0)
	jibTip := mhbcV3(jibRoot.x+math.Cos(jibRad)*jibLen, jibRoot.y+math.Sin(jibRad)*jibLen, 0)
	ms.structure.addLatticeBoom(jibRoot, jibTip, 1.65, 1.35, 0.72, 0.72, 0.16, 10)

	// Jib head sheave pulley & warning beacon
	ms.rigging.addCylinder(jibTip.add(mhbcV3(0, 0, -0.45)), jibTip.add(mhbcV3(0, 0, 0.45)), 0.45, 0.45, 12)
	ms.caution.addCylinder(jibTip.add(mhbcV3(0, 0.45, 0)), jibTip.add(mhbcV3(0, 0.95, 0)), 0.16, 0.12, 8)

	// Twin luffing tie cables from A-frame mast top to jib tip
	for _, sz := range []float64{-0.55, 0.55} {
		ms.rigging.addCylinder(mastTop.add(mhbcV3(0, 0, sz)), jibTip.add(mhbcV3(0, 0.1, sz*0.6)), 0.055, 0.055, 6)
	}

	// Hoist cables & hook block hanging vertically from jib tip
	hookY := math.Max(4.2, jibTip.y-8.5+(rng.float64()-0.5)*0.6)
	for _, dz := range []float64{-0.18, 0.18} {
		ms.rigging.addCylinder(jibTip.add(mhbcV3(0, -0.2, dz)), mhbcV3(jibTip.x, hookY+0.6, dz), 0.045, 0.045, 6)
	}
	ms.caution.addBox(jibTip.x, hookY+0.3, 0, 0.65, 0.75, 0.55)
	ms.rigging.addBox(jibTip.x, hookY-0.25, 0, 0.24, 0.45, 0.24)

	if opts.Container {
		// Spreader beam + slung cargo container
		spY := hookY - 0.75
		ms.rigging.addBox(jibTip.x, spY, 0, 3.4, 0.24, 0.36)
		for _, sx := range []float64{-1.4, 1.4} {
			ms.rigging.addCylinder(mhbcV3(jibTip.x, hookY-0.35, 0), mhbcV3(jibTip.x+sx, spY+0.1, 0), 0.035, 0.035, 6)
		}
		contH := 2.1
		mhbcAddShippingContainer(ms, jibTip.x, spY-contH*0.5-0.12, 0, 3.8, contH, 2.1, "standard")
	}
}

// mhbcBuildWooden constructs a historic medieval Hanseatic/pirate harbor timber treadwheel dock crane.
func mhbcBuildWooden(ms *mhbcMaterials, opts mhbcOptions, rng *mhbcRNG) {
	// Octagonal stone/dark-timber quay plinth grounded at y=0
	ms.bogies.addCylinder(mhbcV3(0, 0, 0), mhbcV3(0, 1.45, 0), 3.45, 3.25, 8)
	ms.bogies.addCylinder(mhbcV3(0, 1.45, 0), mhbcV3(0, 1.70, 0), 3.35, 3.35, 8)
	// Quay mooring bollards
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx, bz := math.Cos(ang)*2.85, math.Sin(ang)*2.85
		ms.bogies.addCylinder(mhbcV3(bx, 1.65, bz), mhbcV3(bx, 2.35, bz), 0.20, 0.24, 8)
	}

	// Sturdy octagonal timber tower body (y = 1.7..7.4)
	towerTopY := 7.4
	ms.structure.addCylinder(mhbcV3(0, 1.7, 0), mhbcV3(0, towerTopY, 0), 2.55, 2.35, 8)
	// Corner timber frame posts & horizontal collar bands
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		cx0, cz0 := math.Cos(ang)*2.58, math.Sin(ang)*2.58
		cx1, cz1 := math.Cos(ang)*2.38, math.Sin(ang)*2.38
		ms.secondary.addBeam(mhbcV3(cx0, 1.7, cz0), mhbcV3(cx1, towerTopY, cz1), 0.26, 0.26)
	}
	ms.secondary.addCylinder(mhbcV3(0, 4.4, 0), mhbcV3(0, 4.75, 0), 2.58, 2.58, 8)
	ms.secondary.addCylinder(mhbcV3(0, towerTopY-0.25, 0), mhbcV3(0, towerTopY+0.15, 0), 2.56, 2.56, 8)

	// Exposed spoked wooden treadwheel drum mounted on the side of the tower
	wheelY := 4.6
	wheelR := 2.25
	wheelZ := 2.25
	ms.structure.addCylinder(mhbcV3(0, wheelY, wheelZ-0.65), mhbcV3(0, wheelY, wheelZ+0.65), wheelR, wheelR, 16)
	ms.secondary.addCylinder(mhbcV3(0, wheelY, wheelZ-0.75), mhbcV3(0, wheelY, wheelZ+0.75), wheelR*0.78, wheelR*0.78, 16)
	// Treadwheel spokes & axle
	ms.rigging.addCylinder(mhbcV3(0, wheelY, -1.8), mhbcV3(0, wheelY, wheelZ+0.95), 0.22, 0.22, 10)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		pOut := mhbcV3(math.Cos(ang)*wheelR*0.95, wheelY+math.Sin(ang)*wheelR*0.95, wheelZ+0.76)
		ms.structure.addBeam(mhbcV3(0, wheelY, wheelZ+0.76), pOut, 0.16, 0.12)
	}

	// Small timber window shutter + lantern on tower face
	ms.glass.addBox(0, 5.6, -2.42, 0.9, 1.1, 0.16)
	ms.caution.addBox(0, 5.6, -2.52, 0.32, 0.42, 0.22)

	// Steep conical shingled roof (y = 7.3..12.6)
	roofBaseY := towerTopY - 0.1
	roofPeakY := 12.6
	ms.secondary.addCylinder(mhbcV3(0, roofBaseY, 0), mhbcV3(0, roofPeakY, 0), 3.15, 0.05, 8)
	// Iron weathervane finial
	ms.rigging.addCylinder(mhbcV3(0, roofPeakY-0.1, 0), mhbcV3(0, roofPeakY+1.4, 0), 0.07, 0.04, 8)
	ms.caution.addBox(0.32, roofPeakY+1.05, 0, 0.65, 0.28, 0.06)

	// Cantilevered heavy timber jib beam jutting from upper turret
	jibRad := opts.BoomAngle * math.Pi / 180.0
	jibLen := 8.8
	jibRoot := mhbcV3(1.2, 6.9, 0)
	jibTip := mhbcV3(jibRoot.x+math.Cos(jibRad)*jibLen, jibRoot.y+math.Sin(jibRad)*jibLen, 0)
	ms.structure.addTaperedBeam(jibRoot, jibTip, 0.52, 0.62, 0.36, 0.44)
	// Twin angled timber knee struts supporting the jib
	jibMid := mhbcLerpV3(jibRoot, jibTip, 0.56)
	for _, sz := range []float64{-0.75, 0.75} {
		ms.structure.addBeam(mhbcV3(1.9, 3.6, sz), jibMid.add(mhbcV3(0, -0.15, sz*0.25)), 0.32, 0.32)
	}
	// Iron reinforcement bands & tip pulley wheel
	for _, t := range []float64{0.3, 0.6, 0.92} {
		pt := mhbcLerpV3(jibRoot, jibTip, t)
		ms.rigging.addBox(pt.x, pt.y, pt.z, 0.22, 0.60, 0.56)
	}
	ms.rigging.addCylinder(jibTip.add(mhbcV3(0, -0.25, -0.25)), jibTip.add(mhbcV3(0, -0.25, 0.25)), 0.42, 0.42, 12)

	// Hemp/iron hoist rope & grapple hook
	hookY := math.Max(3.1, jibTip.y-5.8+(rng.float64()-0.5)*0.4)
	ms.rigging.addCylinder(jibTip.add(mhbcV3(0, -0.25, 0)), mhbcV3(jibTip.x, hookY+0.35, 0), 0.055, 0.055, 8)
	ms.rigging.addBox(jibTip.x, hookY+0.12, 0, 0.34, 0.44, 0.28)

	if opts.Container {
		crateH := 1.75
		// Rope sling + wooden harbor cargo crate
		for _, sx := range []float64{-0.85, 0.85} {
			for _, sz := range []float64{-0.65, 0.65} {
				ms.rigging.addCylinder(
					mhbcV3(jibTip.x, hookY, 0),
					mhbcV3(jibTip.x+sx, hookY-0.65, sz),
					0.032, 0.032, 6,
				)
			}
		}
		mhbcAddShippingContainer(ms, jibTip.x, hookY-0.65-crateH*0.5, 0, 2.0, crateH, 1.6, "wooden")
	}
}

// mhbcBuildDerrick constructs a heavy industrial steel stiff-leg barge/pier cargo derrick.
func mhbcBuildDerrick(ms *mhbcMaterials, opts mhbcOptions, rng *mhbcRNG) {
	// Concrete pier anchor blocks & heavy L-shaped steel sill frame grounded at y=0
	anchorDist := 9.2
	// Central mast pedestal anchor
	ms.bogies.addBox(0, 0.65, 0, 3.2, 1.3, 3.2)
	ms.caution.addBox(0, 1.35, 0, 3.3, 0.14, 3.3)

	// Two rear stiff-leg anchor blocks at 90 degrees behind the mast
	anchorL := mhbcV3(-anchorDist*0.72, 0.65, -anchorDist*0.72)
	anchorR := mhbcV3(-anchorDist*0.72, 0.65, anchorDist*0.72)
	for _, a := range []mhbcVec3{anchorL, anchorR} {
		ms.bogies.addBox(a.x, a.y, a.z, 2.6, 1.3, 2.6)
		ms.caution.addBox(a.x, 1.36, a.z, 2.65, 0.14, 2.65)
		// Horizontal steel sill beams connecting anchor blocks to mast pedestal
		ms.structure.addBeam(mhbcV3(0, 0.85, 0), mhbcV3(a.x, 0.85, a.z), 0.72, 0.62)
	}
	// Rear tie sill connecting the two anchor blocks
	ms.structure.addBeam(mhbcV3(anchorL.x, 0.85, anchorL.z), mhbcV3(anchorR.x, 0.85, anchorR.z), 0.56, 0.52)

	// Horizontal slewing bullwheel at mast base
	bullY := 1.75
	bullR := 2.45
	ms.rigging.addCylinder(mhbcV3(0, bullY-0.12, 0), mhbcV3(0, bullY+0.12, 0), bullR, bullR, 20)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ms.structure.addBeam(mhbcV3(0, bullY, 0), mhbcV3(math.Cos(ang)*bullR, bullY, math.Sin(ang)*bullR), 0.16, 0.18)
	}

	// Electric winch house & glass operator booth on rear sill deck
	ms.secondary.addBox(-3.6, 2.15, 0, 3.4, 2.2, 3.0)
	ms.rigging.addCylinder(mhbcV3(-2.6, 2.0, -1.0), mhbcV3(-2.6, 2.0, 1.0), 0.55, 0.55, 12)
	ms.glass.addBox(-2.1, 2.55, 1.55, 1.35, 1.25, 1.2)

	// Tall vertical 4-chord lattice mast (y = 1.3..14.8)
	mastTopY := 14.8
	ms.structure.addLatticeBoom(mhbcV3(0, 1.3, 0), mhbcV3(0, mastTopY, 0), 1.45, 1.45, 1.05, 1.05, 0.17, 9)
	ms.rigging.addBox(0, mastTopY+0.35, 0, 1.3, 0.75, 1.3)

	// Twin heavy inclined steel stiff-legs bracing the mast top to rear anchors
	for _, a := range []mhbcVec3{anchorL, anchorR} {
		ms.structure.addTaperedBeam(mhbcV3(a.x, 1.2, a.z), mhbcV3(0, mastTopY, 0), 0.62, 0.62, 0.48, 0.48)
		// Mid-leg collar gusset
		mid := mhbcLerpV3(mhbcV3(a.x, 1.2, a.z), mhbcV3(0, mastTopY, 0), 0.5)
		ms.caution.addBox(mid.x, mid.y, mid.z, 0.75, 0.75, 0.75)
	}

	// Pivoting 4-chord lattice cargo boom hinged near mast foot
	boomRad := opts.BoomAngle * math.Pi / 180.0
	boomLen := 18.0
	boomRoot := mhbcV3(0.85, 2.1, 0)
	boomTip := mhbcV3(boomRoot.x+math.Cos(boomRad)*boomLen, boomRoot.y+math.Sin(boomRad)*boomLen, 0)
	ms.structure.addLatticeBoom(boomRoot, boomTip, 1.35, 1.25, 0.68, 0.68, 0.16, 10)
	ms.rigging.addCylinder(boomTip.add(mhbcV3(0, 0, -0.45)), boomTip.add(mhbcV3(0, 0, 0.45)), 0.44, 0.44, 12)

	// Multi-part topping lift cables from mast head to boom tip
	for _, dz := range []float64{-0.26, 0, 0.26} {
		ms.rigging.addCylinder(mhbcV3(0, mastTopY+0.35, dz), boomTip.add(mhbcV3(0, 0.15, dz)), 0.048, 0.048, 6)
	}

	// Heavy hoist tackle & suspended industrial cargo
	hookY := math.Max(3.8, boomTip.y-7.8+(rng.float64()-0.5)*0.5)
	for _, dz := range []float64{-0.18, 0.18} {
		ms.rigging.addCylinder(boomTip.add(mhbcV3(0, -0.2, dz)), mhbcV3(boomTip.x, hookY+0.55, dz), 0.048, 0.048, 6)
	}
	ms.caution.addBox(boomTip.x, hookY+0.25, 0, 0.68, 0.72, 0.56)

	if opts.Container {
		spY := hookY - 0.75
		ms.rigging.addBox(boomTip.x, spY, 0, 3.8, 0.26, 0.42)
		for _, sx := range []float64{-1.6, 1.6} {
			ms.rigging.addCylinder(mhbcV3(boomTip.x, hookY-0.1, 0), mhbcV3(boomTip.x+sx, spY+0.12, 0), 0.04, 0.04, 6)
		}
		contH := 2.25
		mhbcAddShippingContainer(ms, boomTip.x, spY-contH*0.5-0.1, 0, 4.2, contH, 2.2, "standard")
	}
}

// mhbcBuildScifi constructs a futuristic armored spaceport heavy mag-clamp cargo gantry crane.
func mhbcBuildScifi(ms *mhbcMaterials, opts mhbcOptions, rng *mhbcRNG) {
	spanX := 6.2
	depthZ := 5.2
	topY := 17.6

	// Armored mag-lev rail crawler pods grounded at y=0
	for _, sx := range []float64{-1, 1} {
		x := sx * spanX
		ms.bogies.addBox(x, 0.95, 0, 2.2, 1.9, depthZ*2.3)
		// Chamfered upper armor carapace on rail pods
		ms.secondary.addBox(x, 2.05, 0, 1.75, 0.55, depthZ*2.0)
		// Glowing mag-lev energy guide strips along base
		for _, side := range []float64{-1, 1} {
			ms.caution.addBox(x+side*1.12, 0.48, 0, 0.10, 0.24, depthZ*2.1)
		}
		// End emitter pods
		for _, sz := range []float64{-1, 1} {
			ms.caution.addBox(x, 1.0, sz*(depthZ*1.17), 1.35, 0.52, 0.18)
		}
	}

	// Faceted armored portal pylons leaning inward
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mhbcV3(sx*spanX, 2.1, sz*(depthZ*0.76))
			p1 := mhbcV3(sx*(spanX*0.72), topY, sz*(depthZ*0.52))
			ms.structure.addTaperedBeam(p0, p1, 1.65, 1.35, 1.15, 1.05)
			// Armored exterior rib plates + glowing vertical docking guide strips
			for k := 1; k <= 3; k++ {
				t := float64(k) * 0.25
				pm := mhbcLerpV3(p0, p1, t)
				ms.secondary.addBox(pm.x, pm.y, pm.z, 1.55, 0.55, 1.45)
			}
			g0 := mhbcLerpV3(p0, p1, 0.15).add(mhbcV3(-sx*0.78, 0, 0))
			g1 := mhbcLerpV3(p0, p1, 0.85).add(mhbcV3(-sx*0.62, 0, 0))
			ms.caution.addBeam(g0, g1, 0.14, 0.14)
		}
		// Portal side armor web
		ms.secondary.addBox(sx*(spanX*0.78), topY-3.2, 0, 0.95, 2.4, depthZ*1.15)
	}

	// Twin cantilevered armored mag-rail spine extending over landing pad (x = -9.5..+18.5)
	railMinX := -9.5
	railMaxX := 18.5
	railZ := 2.35
	for _, sz := range []float64{-1, 1} {
		ms.structure.addBox((railMinX+railMaxX)*0.5, topY+0.6, sz*railZ, railMaxX-railMinX, 1.65, 1.15)
		ms.secondary.addBox((railMinX+railMaxX)*0.5, topY+1.55, sz*railZ, (railMaxX-railMinX)*0.94, 0.42, 0.88)
		// Continuous glowing mag-rail track strip on underside
		ms.caution.addBox((railMinX+railMaxX)*0.5, topY-0.28, sz*railZ, (railMaxX-railMinX)*0.96, 0.14, 0.28)
	}
	// Transverse armor cross-girders
	for x := railMinX + 1.5; x <= railMaxX-1.0; x += 4.2 {
		ms.structure.addBox(x, topY+1.15, 0, 0.72, 0.65, railZ*2.1)
	}

	// Dorsal armored command bridge & sensor mast
	ms.secondary.addBox(-1.2, topY+3.15, 0, 6.2, 2.8, 5.2)
	ms.glass.addBox(1.98, topY+3.15, 0, 0.35, 1.45, 4.1)
	ms.rigging.addCylinder(mhbcV3(-3.2, topY+4.55, 0), mhbcV3(-3.2, topY+7.8, 0), 0.16, 0.08, 8)
	ms.caution.addCylinder(mhbcV3(-3.2, topY+7.8, 0), mhbcV3(-3.2, topY+8.35, 0), 0.22, 0.18, 10)

	// Sliding armored mag-clamp drone trolley (controlled by boom-angle 0..1)
	trolleyX := 0.5 + opts.Trolley*14.5
	trolleyY := topY - 0.75
	ms.bogies.addBox(trolleyX, trolleyY, 0, 4.2, 1.05, railZ*2.35)
	ms.secondary.addBox(trolleyX, trolleyY-0.72, 0, 3.2, 0.55, 3.6)

	// Telescoping central hydraulic/mag column + 4 articulated mag-clamp arms
	clampY := 8.2 + (1.0-opts.Trolley)*1.8 + (rng.float64()-0.5)*0.4
	ms.rigging.addCylinder(mhbcV3(trolleyX, trolleyY-0.9, 0), mhbcV3(trolleyX, clampY+0.9, 0), 0.42, 0.32, 12)
	ms.secondary.addBox(trolleyX, clampY+0.72, 0, 5.2, 0.62, 2.85)
	// Glowing emitter ring
	ms.caution.addBox(trolleyX, clampY+0.36, 0, 4.6, 0.16, 2.45)

	// 4 downward mag-clamp claws
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := trolleyX + sx*2.55
			cz := sz * 1.28
			ms.rigging.addBox(cx, clampY-0.25, cz, 0.36, 1.35, 0.36)
			ms.caution.addBox(cx-sx*0.18, clampY-0.78, cz, 0.28, 0.22, 0.28)
		}
	}

	if opts.Container {
		podH := 2.45
		mhbcAddShippingContainer(ms, trolleyX, clampY-podH*0.5+0.15, 0, 5.2, podH, 2.55, "scifi")
	}
}

type mhbcPalette struct {
	structure [3]float64
	secondary [3]float64
	bogies    [3]float64
	glass     [3]float64
	rigging   [3]float64
	cargo     [3]float64
	caution   [3]float64
	cautionEm [3]float64
	structMet float32
	structRgh float32
	secMet    float32
	secRgh    float32
}

func mhbcBuildPalette(preset, colorTheme string, rng *mhbcRNG) mhbcPalette {
	p := mhbcPalette{
		secondary: [3]float64{0.82, 0.84, 0.86},
		bogies:    [3]float64{0.06, 0.065, 0.07},
		glass:     [3]float64{0.05, 0.14, 0.22},
		rigging:   [3]float64{0.42, 0.45, 0.49},
		caution:   [3]float64{0.92, 0.64, 0.02},
		structMet: 0.45,
		structRgh: 0.42,
		secMet:    0.25,
		secRgh:    0.50,
	}

	switch colorTheme {
	case "red":
		p.structure = [3]float64{0.62, 0.06, 0.05}
		p.secondary = [3]float64{0.88, 0.88, 0.86}
	case "blue":
		p.structure = [3]float64{0.05, 0.19, 0.46}
		p.secondary = [3]float64{0.78, 0.83, 0.88}
	case "yellow":
		p.structure = [3]float64{0.82, 0.54, 0.03}
		p.secondary = [3]float64{0.18, 0.20, 0.22}
	case "green":
		p.structure = [3]float64{0.06, 0.29, 0.16}
		p.secondary = [3]float64{0.78, 0.82, 0.78}
	case "rusted":
		p.structure = [3]float64{0.34, 0.14, 0.07}
		p.secondary = [3]float64{0.20, 0.16, 0.14}
		p.structMet = 0.30
		p.structRgh = 0.78
	case "scifi":
		p.structure = [3]float64{0.16, 0.19, 0.24}
		p.secondary = [3]float64{0.09, 0.11, 0.14}
		p.structMet = 0.78
		p.structRgh = 0.28
		p.secMet = 0.65
		p.secRgh = 0.36
	}

	if preset == "wooden" && colorTheme == "rusted" {
		// Warm aged oak timber + weathered dark slate shingle roof.
		p.structure = [3]float64{0.26, 0.15, 0.07}
		p.secondary = [3]float64{0.11, 0.08, 0.06}
		p.bogies = [3]float64{0.16, 0.15, 0.14}
		p.structMet = 0.02
		p.structRgh = 0.84
		p.secMet = 0.04
		p.secRgh = 0.88
		p.caution = [3]float64{0.62, 0.42, 0.14}
	}

	if preset == "scifi" {
		p.caution = [3]float64{0.12, 0.78, 0.96}
		p.cautionEm = [3]float64{0.24, 1.35, 1.65}
		p.glass = [3]float64{0.06, 0.28, 0.42}
	}

	// Deterministic cargo container color chosen by seed.
	cargoChoices := [][3]float64{
		{0.58, 0.12, 0.08}, // shipping red-brown
		{0.06, 0.24, 0.48}, // maritime blue
		{0.08, 0.32, 0.18}, // evergreen
		{0.72, 0.34, 0.04}, // cargo orange
		{0.36, 0.38, 0.40}, // weathered grey
	}
	if preset == "wooden" {
		p.cargo = [3]float64{0.38, 0.24, 0.11}
	} else if preset == "scifi" {
		p.cargo = [3]float64{0.24, 0.28, 0.34}
	} else {
		p.cargo = cargoChoices[rng.intn(len(cargoChoices))]
	}
	return p
}

func mhbcBuildScene(opts mhbcOptions) (*scenemodel.Built, mhbcReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhbcDefaultPreset
	}
	if !mhbcValidPreset(preset) {
		return nil, mhbcReport{}, fmt.Errorf("gen mesh harborcrane: invalid style %q", preset)
	}
	scale := opts.Scale
	if !mhbcIsFinite(scale) || scale <= 0 {
		return nil, mhbcReport{}, fmt.Errorf("gen mesh harborcrane: scale must be finite and > 0, got %v", scale)
	}
	lo, hi, luffing := mhbcBoomRange(preset)
	if luffing {
		if opts.BoomAngle == 0 {
			opts.BoomAngle = (lo + hi) / 2
		}
		if !mhbcIsFinite(opts.BoomAngle) || opts.BoomAngle < lo || opts.BoomAngle > hi {
			return nil, mhbcReport{}, fmt.Errorf("gen mesh harborcrane: boom-angle on %s must be in [%g, %g] degrees, got %v", preset, lo, hi, opts.BoomAngle)
		}
	} else if !mhbcIsFinite(opts.Trolley) || opts.Trolley < 0 || opts.Trolley > 1 {
		return nil, mhbcReport{}, fmt.Errorf("gen mesh harborcrane: trolley must be in [0, 1], got %v", opts.Trolley)
	}
	colorTheme := strings.ToLower(strings.TrimSpace(opts.Color))
	if colorTheme == "" {
		colorTheme = mhbcDefaultColorForPreset(preset)
	} else if !mhbcValidColor(colorTheme) {
		return nil, mhbcReport{}, fmt.Errorf("gen mesh harborcrane: invalid color %q", colorTheme)
	}

	rng := mhbcNewRNG(opts.Seed)
	ms := mhbcNewMaterials()

	switch preset {
	case "gantry":
		mhbcBuildGantry(ms, opts, rng)
	case "rtg":
		mhbcBuildRTG(ms, opts, rng)
	case "jib":
		mhbcBuildJib(ms, opts, rng)
	case "wooden":
		mhbcBuildWooden(ms, opts, rng)
	case "derrick":
		mhbcBuildDerrick(ms, opts, rng)
	case "scifi":
		mhbcBuildScifi(ms, opts, rng)
	}

	// Scale and ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * scale)
			sub.positions[i].Y = float32(float64(sub.positions[i].Y) * scale)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * scale)
			if y := float64(sub.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mhbcBuildPalette(preset, colorTheme, rng)
	matDefs := []struct {
		sub *mhbcSubmesh
		mat scenemodel.Material
	}{
		{
			sub: ms.structure,
			mat: scenemodel.Material{
				Name:      "crane_structure",
				BaseColor: math3d.Vec4{X: float32(pal.structure[0]), Y: float32(pal.structure[1]), Z: float32(pal.structure[2]), W: 1},
				Metallic:  pal.structMet,
				Roughness: pal.structRgh,
			},
		},
		{
			sub: ms.secondary,
			mat: scenemodel.Material{
				Name:      "crane_secondary",
				BaseColor: math3d.Vec4{X: float32(pal.secondary[0]), Y: float32(pal.secondary[1]), Z: float32(pal.secondary[2]), W: 1},
				Metallic:  pal.secMet,
				Roughness: pal.secRgh,
			},
		},
		{
			sub: ms.bogies,
			mat: scenemodel.Material{
				Name:      "crane_bogies",
				BaseColor: math3d.Vec4{X: float32(pal.bogies[0]), Y: float32(pal.bogies[1]), Z: float32(pal.bogies[2]), W: 1},
				Metallic:  0.22,
				Roughness: 0.78,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:      "crane_glass",
				BaseColor: math3d.Vec4{X: float32(pal.glass[0]), Y: float32(pal.glass[1]), Z: float32(pal.glass[2]), W: 1},
				Metallic:  0.15,
				Roughness: 0.12,
			},
		},
		{
			sub: ms.rigging,
			mat: scenemodel.Material{
				Name:      "crane_rigging",
				BaseColor: math3d.Vec4{X: float32(pal.rigging[0]), Y: float32(pal.rigging[1]), Z: float32(pal.rigging[2]), W: 1},
				Metallic:  0.82,
				Roughness: 0.34,
			},
		},
		{
			sub: ms.cargo,
			mat: scenemodel.Material{
				Name:      "crane_cargo",
				BaseColor: math3d.Vec4{X: float32(pal.cargo[0]), Y: float32(pal.cargo[1]), Z: float32(pal.cargo[2]), W: 1},
				Metallic:  0.28,
				Roughness: 0.62,
			},
		},
		{
			sub: ms.caution,
			mat: scenemodel.Material{
				Name:      "crane_caution",
				BaseColor: math3d.Vec4{X: float32(pal.caution[0]), Y: float32(pal.caution[1]), Z: float32(pal.caution[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.cautionEm[0]), Y: float32(pal.cautionEm[1]), Z: float32(pal.cautionEm[2])},
				Metallic:  0.18,
				Roughness: 0.44,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("harbor_crane")
	if err := root.AddChild(node); err != nil {
		return nil, mhbcReport{}, fmt.Errorf("gen mesh harborcrane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"harbor_crane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "harbor_crane",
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

	rep := mhbcReport{
		Preset:    preset,
		Scale:     scale,
		Container: opts.Container,
		Color:     colorTheme,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhbcCleanVec3(bMin),
		BoundsMax: mhbcCleanVec3(bMax),
	}
	if luffing {
		rep.BoomAngle = &opts.BoomAngle
	} else {
		rep.Trolley = &opts.Trolley
	}
	return built, rep, nil
}

func mhbcWriteGLB(outPath string, opts mhbcOptions) (mhbcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhbcReport{}, errors.New("gen mesh harborcrane: output path is required")
	}
	built, rep, err := mhbcBuildScene(opts)
	if err != nil {
		return mhbcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhbcReport{}, fmt.Errorf("gen mesh harborcrane: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhbcReport{}, fmt.Errorf("gen mesh harborcrane: mkdir: %w", err)
	}
	if err := mhbcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhbcReport{}, fmt.Errorf("gen mesh harborcrane: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhbcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhbcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhbcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhbcCleanZero(v[0]), mhbcCleanZero(v[1]), mhbcCleanZero(v[2])}
}

func mhbcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshharborcrane-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
