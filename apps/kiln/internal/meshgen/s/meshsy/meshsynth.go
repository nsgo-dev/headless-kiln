package meshsy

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshsynthCommand = &clikit.Command{
	Name:    "meshsynth",
	Summary: "Generate procedural synthesizer, modular wall cabinet, stage keyboard rig, keytar, groovebox, and cyber console GLBs",
	Define:  msynDefine,
}

const (
	msynDefaultPreset  = "analog"
	msynDefaultFinish  = "walnut"
	msynDefaultScale   = 1.0
	msynDefaultOctaves = 3
	msynDefaultStand   = true
	msynDefaultLit     = true
	msynDefaultCables  = true
	msynDefaultSeed    = int64(1)

	msynMinOctaves = 2
	msynMaxOctaves = 5
)

type msynOptions struct {
	Preset  string
	Scale   float64
	Octaves int
	Stand   bool
	Lit     bool
	Cables  bool
	Finish  string
	Seed    int64
}

type msynReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Octaves   int        `json:"octaves"`
	Stand     bool       `json:"stand"`
	Lit       bool       `json:"lit"`
	Cables    bool       `json:"cables"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msynResult struct {
	clikit.Result
	msynReport
}

func msynDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		octaves int
		stand   bool
		lit     bool
		cables  bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", msynDefaultPreset, "synthesizer `style`: analog, modular, stage, keytar, groovebox, or cyber")
	fs.Float64Var(&scale, "scale", msynDefaultScale, "overall uniform `scale` multiplier (> 0)")
	fs.IntVar(&octaves, "octaves", msynDefaultOctaves, "keyboard `octaves` (2..5)")
	fs.BoolVar(&stand, "stand", msynDefaultStand, "include X-frame/Z-frame keyboard stand and sustain pedal")
	fs.BoolVar(&lit, "lit", msynDefaultLit, "include emissive LEDs, step pads, and oscilloscope display")
	fs.BoolVar(&cables, "cables", msynDefaultCables, "include draping modular patch cables")
	fs.StringVar(&finish, "finish", msynDefaultFinish, "chassis and cheek `finish`: walnut, black, silver, retro, or cyber")
	fs.Int64Var(&seed, "seed", msynDefaultSeed, "deterministic PRNG `seed` for knob angles, LEDs, and cable routing")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh synth takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh synth needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "analog", "modular", "stage", "keytar", "groovebox", "cyber":
		default:
			return clikit.Usagef("-style must be analog, modular, stage, keytar, groovebox, or cyber, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if octaves < msynMinOctaves || octaves > msynMaxOctaves {
			return clikit.Usagef("-octaves must be in [%d, %d], got %d", msynMinOctaves, msynMaxOctaves, octaves)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "walnut", "black", "silver", "retro", "cyber":
		default:
			return clikit.Usagef("-finish must be walnut, black, silver, retro, or cyber, got %q", finish)
		}

		opts := msynOptions{
			Preset:  preset,
			Scale:   scale,
			Octaves: octaves,
			Stand:   stand,
			Lit:     lit,
			Cables:  cables,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := msynWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msynResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsynth"},
			msynReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, octaves=%d, stand=%t, lit=%t, cables=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Octaves, rep.Stand, rep.Lit, rep.Cables, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// msynVec3 is a 64-bit 3D vector used during procedural geometry construction.
type msynVec3 struct {
	X, Y, Z float64
}

func (v msynVec3) add(o msynVec3) msynVec3 { return msynVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v msynVec3) sub(o msynVec3) msynVec3 { return msynVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v msynVec3) scale(s float64) msynVec3 {
	return msynVec3{v.X * s, v.Y * s, v.Z * s}
}
func (v msynVec3) dot(o msynVec3) float64 { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }
func (v msynVec3) cross(o msynVec3) msynVec3 {
	return msynVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}
func (v msynVec3) len() float64 { return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z) }
func (v msynVec3) norm() msynVec3 {
	l := v.len()
	if l < 1e-12 {
		return msynVec3{0, 1, 0}
	}
	return msynVec3{v.X / l, v.Y / l, v.Z / l}
}
func (v msynVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.X), Y: float32(v.Y), Z: float32(v.Z)}
}

// msynBasis is a right-handed orthonormal local frame (R = +X, U = +Y, F = +Z).
type msynBasis struct {
	R, U, F msynVec3
}

func msynIdentityBasis() msynBasis {
	return msynBasis{
		R: msynVec3{1, 0, 0},
		U: msynVec3{0, 1, 0},
		F: msynVec3{0, 0, 1},
	}
}

func msynBasisRotX(rad float64) msynBasis {
	c, s := math.Cos(rad), math.Sin(rad)
	return msynBasis{
		R: msynVec3{1, 0, 0},
		U: msynVec3{0, c, s},
		F: msynVec3{0, -s, c},
	}
}

func msynBasisRotZ(rad float64) msynBasis {
	c, s := math.Cos(rad), math.Sin(rad)
	return msynBasis{
		R: msynVec3{c, s, 0},
		U: msynVec3{-s, c, 0},
		F: msynVec3{0, 0, 1},
	}
}

func (b msynBasis) world(origin msynVec3, lx, ly, lz float64) msynVec3 {
	return origin.add(b.R.scale(lx)).add(b.U.scale(ly)).add(b.F.scale(lz))
}

func (b msynBasis) dir(lx, ly, lz float64) msynVec3 {
	return b.R.scale(lx).add(b.U.scale(ly)).add(b.F.scale(lz)).norm()
}

// msynRNG is a deterministic xorshift64* generator.
type msynRNG struct {
	state uint64
}

func msynNewRNG(seed int64) *msynRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msynRNG{state: s}
}

func (r *msynRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msynRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(1<<53)
}

func (r *msynRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *msynRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

// msynSubmesh accumulates geometry for a single material slot.
type msynSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msynSubmesh) addVertex(p, n msynVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p.to32())
	s.normals = append(s.normals, n.norm().to32())
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msynSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *msynSubmesh) addQuadFlat(p0, p1, p2, p3 msynVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

type msynBuckets struct {
	chassis  *msynSubmesh
	wood     *msynSubmesh
	whiteKey *msynSubmesh
	blackKey *msynSubmesh
	metal    *msynSubmesh
	ledWarm  *msynSubmesh
	ledCool  *msynSubmesh
	cable    *msynSubmesh
	stand    *msynSubmesh
}

func msynNewBuckets() *msynBuckets {
	return &msynBuckets{
		chassis:  &msynSubmesh{},
		wood:     &msynSubmesh{},
		whiteKey: &msynSubmesh{},
		blackKey: &msynSubmesh{},
		metal:    &msynSubmesh{},
		ledWarm:  &msynSubmesh{},
		ledCool:  &msynSubmesh{},
		cable:    &msynSubmesh{},
		stand:    &msynSubmesh{},
	}
}

func (b *msynBuckets) all() []*msynSubmesh {
	return []*msynSubmesh{
		b.chassis, b.wood, b.whiteKey, b.blackKey,
		b.metal, b.ledWarm, b.ledCool, b.cable, b.stand,
	}
}

// msynAddBox adds an axis-aligned box with center (cx, cy, cz) and full dimensions (sx, sy, sz).
func msynAddBox(s *msynSubmesh, cx, cy, cz, sx, sy, sz float64) {
	msynAddOrientedBox(s, msynVec3{cx, cy, cz}, msynIdentityBasis(), sx, sy, sz)
}

// msynAddOrientedBox adds a box centered at center aligned to basis with full extents (sx, sy, sz).
func msynAddOrientedBox(s *msynSubmesh, center msynVec3, basis msynBasis, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	c := [8]msynVec3{
		basis.world(center, -hx, -hy, -hz), // 0: ---
		basis.world(center, +hx, -hy, -hz), // 1: +--
		basis.world(center, +hx, +hy, -hz), // 2: ++-
		basis.world(center, -hx, +hy, -hz), // 3: -+-
		basis.world(center, -hx, -hy, +hz), // 4: --+
		basis.world(center, +hx, -hy, +hz), // 5: +-+
		basis.world(center, +hx, +hy, +hz), // 6: +++
		basis.world(center, -hx, +hy, +hz), // 7: -++
	}
	// Outward CCW faces.
	s.addQuadFlat(c[4], c[5], c[6], c[7]) // +Z front
	s.addQuadFlat(c[1], c[0], c[3], c[2]) // -Z back
	s.addQuadFlat(c[5], c[1], c[2], c[6]) // +X right
	s.addQuadFlat(c[0], c[4], c[7], c[3]) // -X left
	s.addQuadFlat(c[7], c[6], c[2], c[3]) // +Y top
	s.addQuadFlat(c[0], c[1], c[5], c[4]) // -Y bottom
}

// msynAddWedge builds a trapezoidal side-profile prism extruded along X of thickness widthX.
// The profile is defined in local Y-Z coordinates: bottom from zBack..zFront at y=yBot,
// top from zBack at y=yTopBack to zFront at y=yTopFront.
func msynAddWedge(s *msynSubmesh, cx, widthX, yBot, yTopBack, yTopFront, zBack, zFront float64) {
	hx := widthX * 0.5
	if hx <= 1e-6 {
		return
	}
	// Left (-X) and right (+X) 4-point profiles.
	l0 := msynVec3{cx - hx, yBot, zBack}
	l1 := msynVec3{cx - hx, yBot, zFront}
	l2 := msynVec3{cx - hx, yTopFront, zFront}
	l3 := msynVec3{cx - hx, yTopBack, zBack}

	r0 := msynVec3{cx + hx, yBot, zBack}
	r1 := msynVec3{cx + hx, yBot, zFront}
	r2 := msynVec3{cx + hx, yTopFront, zFront}
	r3 := msynVec3{cx + hx, yTopBack, zBack}

	s.addQuadFlat(l0, l1, l2, l3) // -X face
	s.addQuadFlat(r1, r0, r3, r2) // +X face
	s.addQuadFlat(l1, r1, r2, l2) // +Z front
	s.addQuadFlat(r0, l0, l3, r3) // -Z back
	s.addQuadFlat(l2, r2, r3, l3) // sloped top
	s.addQuadFlat(l0, r0, r1, l1) // bottom
}

// msynOrthoFrame returns two unit vectors perpendicular to axis.
func msynOrthoFrame(axis msynVec3) (msynVec3, msynVec3) {
	a := axis.norm()
	ref := msynVec3{0, 1, 0}
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = msynVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

// msynAddCylinder builds a cylinder or frustum from p0 (radius r0) to p1 (radius r1).
func msynAddCylinder(s *msynSubmesh, p0, p1 msynVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := msynOrthoFrame(dir)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(dir.scale(slope)).norm()
		ring0[i] = s.addVertex(p0.add(radial.scale(r0)), n, t, 0)
		ring1[i] = s.addVertex(p1.add(radial.scale(r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.scale(-1)
		c0 := s.addVertex(p0, n0, 0.5, 0.5)
		capIdx := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capIdx[i] = s.addVertex(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(c0, capIdx[next], capIdx[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		c1 := s.addVertex(p1, dir, 0.5, 0.5)
		capIdx := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capIdx[i] = s.addVertex(p1.add(radial.scale(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(c1, capIdx[i], capIdx[next])
		}
	}
}

// msynAddTube sweeps a circular cross-section of radius r along polyline pts.
func msynAddTube(s *msynSubmesh, pts []msynVec3, r float64, segs int) {
	if len(pts) < 2 || r <= 1e-6 || segs < 3 {
		return
	}
	tangents := make([]msynVec3, len(pts))
	for i := range pts {
		switch {
		case i == 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case i == len(pts)-1:
			tangents[i] = pts[i].sub(pts[i-1]).norm()
		default:
			t := pts[i+1].sub(pts[i-1])
			if t.len() < 1e-9 {
				t = pts[i].sub(pts[i-1])
			}
			tangents[i] = t.norm()
		}
	}

	u, v := msynOrthoFrame(tangents[0])
	rings := make([][]uint32, len(pts))
	for k, p := range pts {
		if k > 0 {
			// Parallel transport frame to avoid twisting.
			t := tangents[k]
			u = u.sub(t.scale(u.dot(t)))
			if u.len() < 1e-6 {
				u, v = msynOrthoFrame(t)
			} else {
				u = u.norm()
				v = t.cross(u).norm()
			}
		}
		ring := make([]uint32, segs+1)
		vv := float64(k) / float64(len(pts)-1)
		for i := 0; i <= segs; i++ {
			uu := float64(i) / float64(segs)
			ang := uu * 2.0 * math.Pi
			radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
			ring[i] = s.addVertex(p.add(radial.scale(r)), radial, uu, vv)
		}
		rings[k] = ring
	}
	for k := 0; k < len(pts)-1; k++ {
		for i := 0; i < segs; i++ {
			a := rings[k][i]
			b := rings[k][i+1]
			c := rings[k+1][i+1]
			d := rings[k+1][i]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// msynAddPatchCable adds two 3.5mm/6.35mm metal jack plugs and a smooth draping cable between p0 and p1.
func msynAddPatchCable(b *msynBuckets, p0, p1 msynVec3, normal msynVec3, droop, radius float64) {
	n := normal.norm()
	plugLen := radius * 4.2
	plugR := radius * 1.65
	tip0 := p0.add(n.scale(plugLen))
	tip1 := p1.add(n.scale(plugLen))
	msynAddCylinder(b.metal, p0, tip0, plugR, plugR*0.85, 8, false, true)
	msynAddCylinder(b.metal, p1, tip1, plugR, plugR*0.85, 8, false, true)

	// Cubic Bezier curve bowing outward along normal and drooping under gravity (-Y).
	bow := math.Max(0.035, p1.sub(p0).len()*0.22)
	c1 := tip0.add(n.scale(bow)).add(msynVec3{0, -droop, 0})
	c2 := tip1.add(n.scale(bow)).add(msynVec3{0, -droop, 0})

	const steps = 14
	pts := make([]msynVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1.0 - t
		b0 := u * u * u
		b1 := 3 * u * u * t
		b2 := 3 * u * t * t
		b3 := t * t * t
		pts[i] = tip0.scale(b0).add(c1.scale(b1)).add(c2.scale(b2)).add(tip1.scale(b3))
	}
	msynAddTube(b.cable, pts, radius, 8)
}

// msynAddKeyboard builds a realistic multi-octave white + black keyboard centered at origin.
// origin is the center of the keybed floor; local +X is right, +Y is up, +Z is toward the player.
func msynAddKeyboard(b *msynBuckets, origin msynVec3, basis msynBasis, octaves int, totalWidth, keyDepth, keyHeight float64, cyberLit bool) {
	whiteCount := octaves*7 + 1
	pitch := totalWidth / float64(whiteCount)
	whiteW := pitch * 0.90
	blackW := pitch * 0.56
	blackDepth := keyDepth * 0.62
	blackH := keyHeight * 0.62

	// Recessed dark keybed base plate.
	msynAddOrientedBox(b.chassis, basis.world(origin, 0, -keyHeight*0.25, 0), basis, totalWidth+0.012, keyHeight*0.5, keyDepth+0.012)

	// White keys.
	startX := -totalWidth*0.5 + pitch*0.5
	for i := 0; i < whiteCount; i++ {
		kx := startX + float64(i)*pitch
		kc := basis.world(origin, kx, keyHeight*0.5, 0)
		msynAddOrientedBox(b.whiteKey, kc, basis, whiteW, keyHeight, keyDepth)
	}

	// Black keys (positions within each octave: C#, D#, F#, G#, A# -> after white indices 0, 1, 3, 4, 5).
	blackOffsets := []float64{0.55, 1.45, 3.55, 4.50, 5.45}
	for oct := 0; oct < octaves; oct++ {
		baseIdx := float64(oct * 7)
		for _, off := range blackOffsets {
			kx := startX + (baseIdx+off)*pitch
			kz := -keyDepth*0.5 + blackDepth*0.5
			kc := basis.world(origin, kx, keyHeight+blackH*0.42, kz)
			msynAddOrientedBox(b.blackKey, kc, basis, blackW, blackH, blackDepth)
		}
	}

	// Optional cyber laser-key light rail along the rear of the keybed.
	if cyberLit {
		railC := basis.world(origin, 0, keyHeight+0.004, -keyDepth*0.5-0.005)
		msynAddOrientedBox(b.ledCool, railC, basis, totalWidth, 0.005, 0.006)
	}
}

// msynAddKnob adds a rotary potentiometer knob with dark skirt, metallic cap, and pointer ridge.
func msynAddKnob(b *msynBuckets, base msynVec3, basis msynBasis, radius, height, angleRad float64) {
	topSkirt := basis.world(base, 0, height*0.72, 0)
	topCap := basis.world(base, 0, height, 0)
	msynAddCylinder(b.chassis, base, topSkirt, radius*1.12, radius*0.96, 12, false, true)
	msynAddCylinder(b.metal, topSkirt, topCap, radius*0.86, radius*0.78, 12, false, true)

	// Pointer indicator tick on the cap.
	dx := math.Cos(angleRad) * radius * 0.42
	dz := math.Sin(angleRad) * radius * 0.42
	tickCenter := basis.world(base, dx, height+0.0015, dz)
	msynAddOrientedBox(b.whiteKey, tickCenter, basis, radius*0.24, 0.0025, radius*0.24)
}

// msynAddSlider adds a vertical fader slot with a silver/metal fader cap at position t in [0..1].
func msynAddSlider(b *msynBuckets, center msynVec3, basis msynBasis, slotLen, t float64) {
	// Dark recessed track bezel.
	msynAddOrientedBox(b.chassis, basis.world(center, 0, 0.002, 0), basis, 0.010, 0.004, slotLen)
	// Cap positioned along local Z (from back -slotLen/2 to front +slotLen/2).
	zOff := (0.5 - t) * (slotLen * 0.78)
	msynAddOrientedBox(b.metal, basis.world(center, 0, 0.011, zOff), basis, 0.014, 0.014, 0.016)
	msynAddOrientedBox(b.whiteKey, basis.world(center, 0, 0.0185, zOff), basis, 0.013, 0.002, 0.003)
}

// msynAddPitchModWheels adds a recessed wheel block with pitch-bend and modulation wheels.
func msynAddPitchModWheels(b *msynBuckets, center msynVec3, basis msynBasis, wheelR, wheelW float64) {
	msynAddOrientedBox(b.chassis, center, basis, wheelW*4.6, wheelR*0.9, wheelR*2.4)
	for _, side := range []float64{-1, 1} {
		wx := side * wheelW * 1.15
		p0 := basis.world(center, wx-wheelW*0.5, wheelR*0.28, 0)
		p1 := basis.world(center, wx+wheelW*0.5, wheelR*0.28, 0)
		msynAddCylinder(b.blackKey, p0, p1, wheelR, wheelR, 14, true, true)
		// Center grip notch.
		msynAddOrientedBox(b.metal, basis.world(center, wx, wheelR*1.24, 0), basis, wheelW*0.9, 0.004, 0.006)
	}
}

// msynAddOscilloscope adds a recessed CRT/OLED screen with a glowing 3D waveform trace.
func msynAddOscilloscope(b *msynBuckets, center msynVec3, basis msynBasis, w, h float64, lit bool, rng *msynRNG) {
	// Outer bezel frame.
	msynAddOrientedBox(b.chassis, basis.world(center, 0, 0.004, 0), basis, w+0.014, 0.008, h+0.014)
	// Screen glass plane.
	screenMat := b.blackKey
	if lit {
		screenMat = b.chassis
	}
	msynAddOrientedBox(screenMat, basis.world(center, 0, 0.007, 0), basis, w, 0.003, h)

	if !lit {
		return
	}
	// Glowing waveform trace across the screen.
	const ptsN = 18
	pts := make([]msynVec3, ptsN)
	freq := 2.0 + float64(rng.intn(3))
	phase := rng.rangeF(0, math.Pi*2)
	for i := 0; i < ptsN; i++ {
		t := float64(i) / float64(ptsN-1)
		lx := (t - 0.5) * (w * 0.86)
		lz := math.Sin(t*freq*math.Pi*2+phase) * (h * 0.30)
		pts[i] = basis.world(center, lx, 0.011, lz)
	}
	msynAddTube(b.ledCool, pts, 0.0024, 6)

	// Center graticule crosshair.
	msynAddOrientedBox(b.ledCool, basis.world(center, 0, 0.009, 0), basis, w*0.92, 0.0012, 0.0016)
}

// msynAddXStand adds a black steel X-frame keyboard stand and optional floor sustain pedal.
func msynAddXStand(b *msynBuckets, width, topY, depth float64, doubleBraced, withPedal bool) {
	halfW := width * 0.40
	halfD := depth * 0.44
	tubeR := 0.014
	footY := 0.018

	// Left and right X-frames (each side has two crossing diagonal legs).
	xOffsets := []float64{-halfW, halfW}
	for _, sx := range xOffsets {
		pBL := msynVec3{sx, footY, -halfD}
		pFL := msynVec3{sx, footY, halfD}
		pBT := msynVec3{sx, topY, -halfD * 0.78}
		pFT := msynVec3{sx, topY, halfD * 0.78}

		msynAddCylinder(b.stand, pBL, pFT, tubeR, tubeR, 10, true, true)
		msynAddCylinder(b.stand, pFL, pBT, tubeR, tubeR, 10, true, true)
		if doubleBraced {
			off := 0.032
			msynAddCylinder(b.stand, pBL.add(msynVec3{off, 0, 0}), pFT.add(msynVec3{off, 0, 0}), tubeR*0.78, tubeR*0.78, 8, true, true)
			msynAddCylinder(b.stand, pFL.add(msynVec3{-off, 0, 0}), pBT.add(msynVec3{-off, 0, 0}), tubeR*0.78, tubeR*0.78, 8, true, true)
		}

		// Top horizontal keyboard support bar and rubber pads.
		msynAddCylinder(b.stand, pBT.add(msynVec3{0, 0, -0.02}), pFT.add(msynVec3{0, 0, 0.02}), tubeR*1.05, tubeR*1.05, 10, true, true)
		// Bottom floor stabilizer bar and rubber end caps.
		msynAddCylinder(b.stand, pBL.add(msynVec3{0, 0, -0.02}), pFL.add(msynVec3{0, 0, 0.02}), tubeR*1.12, tubeR*1.12, 10, true, true)
	}

	// Central locking clutch crossbar connecting left and right X-joints.
	midY := (footY + topY) * 0.5
	msynAddCylinder(b.stand, msynVec3{-halfW - 0.02, midY, 0}, msynVec3{halfW + 0.02, midY, 0}, tubeR*1.2, tubeR*1.2, 10, true, true)
	msynAddCylinder(b.metal, msynVec3{-halfW + 0.015, midY, 0}, msynVec3{-halfW - 0.025, midY, 0}, tubeR*1.65, tubeR*1.65, 12, true, true)
	msynAddCylinder(b.metal, msynVec3{halfW - 0.015, midY, 0}, msynVec3{halfW + 0.025, midY, 0}, tubeR*1.65, tubeR*1.65, 12, true, true)

	if withPedal {
		// Floor sustain pedal positioned slightly right of center.
		px := width * 0.08
		pz := depth * 0.22
		msynAddBox(b.stand, px, 0.018, pz, 0.085, 0.036, 0.16)
		// Chrome piano-style sustain tongue.
		tongueBasis := msynBasisRotX(0.14)
		msynAddOrientedBox(b.metal, msynVec3{px, 0.038, pz + 0.075}, tongueBasis, 0.044, 0.010, 0.095)
		// Pedal cable curving up to the synth rear.
		pts := []msynVec3{
			{px, 0.016, pz - 0.08},
			{px * 0.5, 0.04, -depth * 0.35},
			{px * 0.2, topY * 0.55, -depth * 0.42},
			{px * 0.1, topY + 0.02, -depth * 0.38},
		}
		msynAddTube(b.cable, pts, 0.0045, 6)
	}
}

// msynBuildAnalog constructs a classic walnut-cheeked Minimoog/Prophet style polyphonic analog synth.
func msynBuildAnalog(opts msynOptions, rng *msynRNG, b *msynBuckets) {
	keyW := 0.165*float64(opts.Octaves) + 0.025
	wheelBlockW := 0.115
	cheekW := 0.032
	bodyW := keyW + wheelBlockW + cheekW*2
	bodyD := 0.44
	baseH := 0.082
	panelH := 0.185

	baseY := 0.02
	if opts.Stand {
		standTop := 0.74
		msynAddXStand(b, bodyW*0.92, standTop, bodyD*0.95, false, true)
		baseY = standTop + 0.015
	} else {
		// Rubber desktop feet.
		for _, sx := range []float64{-bodyW * 0.44, bodyW * 0.44} {
			for _, sz := range []float64{-bodyD * 0.40, bodyD * 0.40} {
				msynAddCylinder(b.stand, msynVec3{sx, 0, sz}, msynVec3{sx, baseY, sz}, 0.018, 0.015, 10, true, true)
			}
		}
	}

	// Main lower metal chassis.
	innerW := bodyW - cheekW*2
	msynAddBox(b.chassis, 0, baseY+baseH*0.5, 0, innerW, baseH, bodyD)

	// Angled upper control panel cabinet (Minimoog-inspired tilted faceplate).
	tiltRad := 0.62 // ~35.5 deg tilted toward player (+Z)
	panelDepth := 0.21
	panelCenter := msynVec3{0, baseY + baseH + panelH*0.46, -bodyD * 0.24}
	panelBasis := msynBasisRotX(tiltRad)
	msynAddOrientedBox(b.chassis, panelCenter, panelBasis, innerW, 0.036, panelDepth)

	// Rear vertical enclosure behind angled panel.
	msynAddBox(b.chassis, 0, baseY+baseH+panelH*0.44, -bodyD*0.46, innerW, panelH*0.92, 0.035)

	// Contoured wooden side cheeks (left and right).
	for _, side := range []float64{-1, 1} {
		cx := side * (innerW*0.5 + cheekW*0.5)
		msynAddWedge(b.wood, cx, cheekW, baseY-0.004, baseY+baseH+panelH*0.92, baseY+baseH*1.12, -bodyD*0.50, bodyD*0.50)
	}

	// Keyboard shifted right to make room for pitch/mod wheel block on the left.
	kbCenterX := wheelBlockW * 0.45
	kbOrigin := msynVec3{kbCenterX, baseY + baseH - 0.006, bodyD*0.5 - 0.088}
	msynAddKeyboard(b, kbOrigin, msynIdentityBasis(), opts.Octaves, keyW, 0.145, 0.022, false)

	// Pitch-bend and modulation wheels to the left of the keyboard.
	wheelOrigin := msynVec3{-innerW*0.5 + wheelBlockW*0.52, baseY + baseH + 0.004, bodyD*0.5 - 0.095}
	msynAddPitchModWheels(b, wheelOrigin, msynIdentityBasis(), 0.026, 0.015)

	// Upper control panel populated with rotary knobs, ADSR sliders, and LED indicators.
	panelFace := panelBasis.world(panelCenter, 0, 0.019, 0)
	usableW := innerW - 0.06
	knobCols := int(math.Max(6, math.Floor(usableW/0.062)))
	knobSpanX := usableW * 0.68
	knobStartX := -usableW*0.5 + 0.035

	for row := 0; row < 2; row++ {
		lz := -panelDepth*0.26 + float64(row)*0.072
		for col := 0; col < knobCols; col++ {
			t := 0.5
			if knobCols > 1 {
				t = float64(col) / float64(knobCols-1)
			}
			lx := knobStartX + t*knobSpanX
			base := panelBasis.world(panelFace, lx, 0, lz)
			ang := rng.rangeF(-2.2, 2.2)
			msynAddKnob(b, base, panelBasis, 0.014, 0.019, ang)
			// Small LED indicator above alternating knobs.
			if opts.Lit && (col+row)%2 == 0 {
				ledPos := panelBasis.world(panelFace, lx, 0.004, lz-0.024)
				ledMat := b.ledWarm
				if (col+row)%4 == 0 {
					ledMat = b.ledCool
				}
				msynAddCylinder(ledMat, ledPos, panelBasis.world(ledPos, 0, 0.005, 0), 0.0038, 0.0032, 8, false, true)
			}
		}
	}

	// ADSR slider bank on the right side of the angled panel.
	sliderStartX := knobStartX + knobSpanX + 0.045
	sliderCount := 4
	sliderSpacing := math.Min(0.034, (usableW*0.5-sliderStartX)/float64(sliderCount))
	if sliderSpacing < 0.022 {
		sliderSpacing = 0.022
	}
	for i := 0; i < sliderCount; i++ {
		lx := sliderStartX + float64(i)*sliderSpacing
		sc := panelBasis.world(panelFace, lx, 0, -0.01)
		msynAddSlider(b, sc, panelBasis, 0.095, rng.rangeF(0.15, 0.88))
	}

	// Illuminated preset bar along bottom of angled panel.
	presetCount := 8
	for i := 0; i < presetCount; i++ {
		lx := -usableW*0.36 + float64(i)*(usableW*0.72/float64(presetCount-1))
		bc := panelBasis.world(panelFace, lx, 0.005, panelDepth*0.36)
		mat := b.chassis
		if opts.Lit {
			if i%3 == 0 {
				mat = b.ledWarm
			} else {
				mat = b.ledCool
			}
		}
		msynAddOrientedBox(mat, bc, panelBasis, 0.018, 0.008, 0.012)
	}

	// Optional CV/Gate patch cables on the top-right patch bay.
	if opts.Cables {
		jackX := usableW*0.5 - 0.03
		p0 := panelBasis.world(panelFace, jackX-0.055, 0.004, -panelDepth*0.32)
		p1 := panelBasis.world(panelFace, jackX, 0.004, panelDepth*0.20)
		msynAddPatchCable(b, p0, p1, panelBasis.U, 0.045, 0.0045)

		p2 := panelBasis.world(panelFace, jackX-0.028, 0.004, -panelDepth*0.32)
		p3 := panelBasis.world(panelFace, jackX-0.095, 0.004, panelDepth*0.24)
		msynAddPatchCable(b, p2, p3, panelBasis.U, 0.060, 0.0045)
	}
}

// msynBuildModular constructs a towering vintage Moog/Eurorack modular wall cabinet.
func msynBuildModular(opts msynOptions, rng *msynRNG, b *msynBuckets) {
	cabW := math.Max(0.92, 0.22*float64(opts.Octaves)+0.42)
	cabD := 0.36
	cabH := 1.18
	wallT := 0.034

	baseY := 0.0
	if opts.Stand {
		// Sturdy studio steel plinth legs.
		legH := 0.56
		msynAddXStand(b, cabW*0.90, legH, cabD*1.15, true, false)
		baseY = legH + 0.015
	} else {
		// Low studio wooden plinth base.
		msynAddBox(b.wood, 0, 0.035, 0, cabW*0.96, 0.07, cabD*0.96)
		baseY = 0.07
	}

	// Outer walnut cabinet enclosure (top, bottom, back, and angled side panels).
	msynAddBox(b.wood, 0, baseY+wallT*0.5, 0, cabW, wallT, cabD)
	msynAddBox(b.wood, 0, baseY+cabH-wallT*0.5, -0.02, cabW, wallT, cabD*0.88)
	msynAddBox(b.wood, 0, baseY+cabH*0.5, -cabD*0.5+wallT*0.5, cabW, cabH, wallT)
	for _, side := range []float64{-1, 1} {
		cx := side * (cabW*0.5 - wallT*0.5)
		msynAddWedge(b.wood, cx, wallT, baseY, baseY+cabH, baseY+cabH, -cabD*0.5, cabD*0.5)
	}

	// 3 Eurorack rows of anodized black faceplates + silver rails.
	innerW := cabW - wallT*2
	innerH := cabH - wallT*2
	rows := 3
	rowH := innerH / float64(rows)
	panelZ := cabD*0.5 - 0.045
	frontBasis := msynBasis{
		R: msynVec3{1, 0, 0},
		U: msynVec3{0, 0, 1},  // panel outward normal is +Z
		F: msynVec3{0, -1, 0}, // panel "down" is -Y
	}

	var jackPts []msynVec3
	for r := 0; r < rows; r++ {
		ry := baseY + wallT + (float64(r)+0.5)*rowH
		// Anodized faceplate.
		msynAddBox(b.chassis, 0, ry, panelZ-0.012, innerW, rowH-0.014, 0.024)
		// Silver Eurorack mounting rails above and below row.
		msynAddBox(b.metal, 0, ry+rowH*0.5-0.006, panelZ, innerW, 0.012, 0.016)
		msynAddBox(b.metal, 0, ry-rowH*0.5+0.006, panelZ, innerW, 0.012, 0.016)

		// Module vertical dividers.
		modCount := 6
		modW := innerW / float64(modCount)
		for m := 1; m < modCount; m++ {
			mx := -innerW*0.5 + float64(m)*modW
			msynAddBox(b.metal, mx, ry, panelZ+0.001, 0.004, rowH-0.02, 0.006)
		}

		// Populate modules: top-center is an oscilloscope; others have knobs, LEDs, and jack arrays.
		for m := 0; m < modCount; m++ {
			mx := -innerW*0.5 + (float64(m)+0.5)*modW
			if r == rows-1 && (m == modCount/2-1 || m == modCount/2) {
				if m == modCount/2-1 {
					// Double-wide oscilloscope screen spanning the two center top modules.
					oscCenter := msynVec3{mx + modW*0.5, ry + 0.02, panelZ}
					msynAddOscilloscope(b, oscCenter, frontBasis, modW*1.75, rowH*0.56, opts.Lit, rng)
				}
				continue
			}

			// 2x2 rotary attenuator knobs in upper half of module.
			for ky := 0; ky < 2; ky++ {
				for kx := 0; kx < 2; kx++ {
					px := mx + (float64(kx)-0.5)*(modW*0.44)
					py := ry + rowH*0.26 - float64(ky)*rowH*0.24
					msynAddKnob(b, msynVec3{px, py, panelZ}, frontBasis, 0.016, 0.022, rng.rangeF(-2.4, 2.4))
				}
			}

			// Glowing status LEDs.
			if opts.Lit {
				ledMat := b.ledWarm
				if (r+m)%2 == 0 {
					ledMat = b.ledCool
				}
				ledP := msynVec3{mx, ry + rowH*0.38, panelZ}
				msynAddCylinder(ledMat, ledP, ledP.add(msynVec3{0, 0, 0.007}), 0.005, 0.004, 8, false, true)
			}

			// Bottom patch-jack row (3 metallic 3.5mm jack nuts per module).
			for j := 0; j < 3; j++ {
				jx := mx + (float64(j)-1.0)*(modW*0.28)
				jy := ry - rowH*0.28
				jp := msynVec3{jx, jy, panelZ}
				msynAddCylinder(b.metal, jp, jp.add(msynVec3{0, 0, 0.009}), 0.0075, 0.0065, 8, false, true)
				jackPts = append(jackPts, jp.add(msynVec3{0, 0, 0.008}))
			}
		}
	}

	// Attached lower controller keyboard shelf projecting forward.
	shelfW := math.Min(cabW*0.92, 0.165*float64(opts.Octaves)+0.09)
	shelfD := 0.21
	shelfY := baseY + 0.038
	shelfZ := cabD*0.5 + shelfD*0.46
	msynAddBox(b.chassis, 0, shelfY-0.018, shelfZ, shelfW+0.04, 0.036, shelfD)
	msynAddKeyboard(b, msynVec3{0, shelfY, shelfZ + 0.012}, msynIdentityBasis(), opts.Octaves, shelfW-0.02, 0.135, 0.020, false)

	// Draped colorful patch cables connecting random jack pairs deterministically.
	if opts.Cables && len(jackPts) >= 4 {
		cableCount := 9
		for i := 0; i < cableCount; i++ {
			aIdx := rng.intn(len(jackPts))
			bIdx := (aIdx + 3 + rng.intn(len(jackPts)-3)) % len(jackPts)
			p0 := jackPts[aIdx]
			p1 := jackPts[bIdx]
			dist := p1.sub(p0).len()
			droop := 0.06 + dist*0.28 + rng.rangeF(0.01, 0.05)
			msynAddPatchCable(b, p0, p1, msynVec3{0, 0, 1}, droop, 0.0046)
		}
	}
}

// msynBuildStage constructs a 2-tier live-performance stage keyboard rig with music rack and pedal.
func msynBuildStage(opts msynOptions, rng *msynRNG, b *msynBuckets) {
	lowerOct := opts.Octaves + 1
	if lowerOct > 5 {
		lowerOct = 5
	}
	lowerW := 0.195*float64(lowerOct) + 0.24
	upperW := 0.165*float64(opts.Octaves) + 0.18
	lowerD := 0.36
	upperD := 0.29

	tier1Y := 0.02
	tier2Y := 0.24
	if opts.Stand {
		tier1Y = 0.72
		tier2Y = 1.04
		// Heavy-duty 2-tier X-frame base + upper riser arms.
		msynAddXStand(b, lowerW*0.86, tier1Y, lowerD*1.12, true, true)
		halfW := upperW * 0.40
		for _, sx := range []float64{-halfW, halfW} {
			// Vertical/angled upper-tier riser columns.
			msynAddCylinder(b.stand, msynVec3{sx, tier1Y, -lowerD * 0.36}, msynVec3{sx, tier2Y + 0.03, -lowerD * 0.42}, 0.015, 0.014, 10, true, true)
			// Upper cantilevered support arms tilted slightly toward player.
			msynAddCylinder(b.stand, msynVec3{sx, tier2Y + 0.02, -lowerD * 0.42}, msynVec3{sx, tier2Y - 0.03, -lowerD*0.42 + upperD*0.85}, 0.013, 0.012, 10, true, true)
		}
		// Upper crossbar.
		msynAddCylinder(b.stand, msynVec3{-halfW, tier2Y + 0.01, -lowerD * 0.42}, msynVec3{halfW, tier2Y + 0.01, -lowerD * 0.42}, 0.013, 0.013, 10, true, true)
	} else {
		// Compact studio riser brackets between lower and upper tiers.
		for _, sx := range []float64{-upperW * 0.38, upperW * 0.38} {
			msynAddBox(b.stand, sx, tier1Y+0.12, -lowerD*0.36, 0.026, 0.20, 0.04)
		}
	}

	// Lower tier: 88-key style stage workstation.
	lowerH := 0.088
	msynAddBox(b.chassis, 0, tier1Y+lowerH*0.5, 0, lowerW-0.05, lowerH, lowerD)
	for _, side := range []float64{-1, 1} {
		msynAddBox(b.wood, side*(lowerW*0.5-0.014), tier1Y+lowerH*0.5, 0, 0.028, lowerH+0.008, lowerD+0.008)
	}
	msynAddKeyboard(b, msynVec3{0.04, tier1Y + lowerH - 0.006, lowerD*0.5 - 0.082}, msynIdentityBasis(), lowerOct, lowerW-0.22, 0.145, 0.022, false)
	msynAddPitchModWheels(b, msynVec3{-lowerW*0.5 + 0.085, tier1Y + lowerH + 0.002, lowerD*0.5 - 0.085}, msynIdentityBasis(), 0.024, 0.014)

	// Workstation center LCD and drawbar/slider strip.
	msynAddOscilloscope(b, msynVec3{0, tier1Y + lowerH, -lowerD * 0.20}, msynIdentityBasis(), 0.14, 0.068, opts.Lit, rng)
	for i := 0; i < 6; i++ {
		lx := -lowerW*0.36 + float64(i)*0.032
		msynAddSlider(b, msynVec3{lx, tier1Y + lowerH, -lowerD * 0.18}, msynIdentityBasis(), 0.085, rng.rangeF(0.2, 0.85))
	}

	// Upper tier: angled lead/pad synthesizer.
	upperBasis := msynBasisRotX(0.20)
	upperCenter := msynVec3{0, tier2Y + 0.045, -lowerD * 0.18}
	upperH := 0.072
	msynAddOrientedBox(b.chassis, upperCenter, upperBasis, upperW-0.04, upperH, upperD)
	for _, side := range []float64{-1, 1} {
		msynAddOrientedBox(b.wood, upperBasis.world(upperCenter, side*(upperW*0.5-0.012), 0, 0), upperBasis, 0.024, upperH+0.006, upperD+0.006)
	}
	msynAddKeyboard(b, upperBasis.world(upperCenter, 0, upperH*0.5-0.004, upperD*0.5-0.072), upperBasis, opts.Octaves, upperW-0.12, 0.125, 0.018, false)

	// Upper synth knobs and glowing LEDs.
	upperFace := upperBasis.world(upperCenter, 0, upperH*0.5, -upperD*0.24)
	for i := 0; i < 8; i++ {
		lx := -upperW*0.38 + float64(i)*(upperW*0.76/7.0)
		msynAddKnob(b, upperBasis.world(upperFace, lx, 0, 0), upperBasis, 0.013, 0.018, rng.rangeF(-2.2, 2.2))
		if opts.Lit {
			ledMat := b.ledCool
			if i%2 == 0 {
				ledMat = b.ledWarm
			}
			lp := upperBasis.world(upperFace, lx, 0.004, -0.028)
			msynAddCylinder(ledMat, lp, upperBasis.world(lp, 0, 0.005, 0), 0.0038, 0.0032, 8, false, true)
		}
	}

	// Sheet-music rack mounted above the upper tier.
	rackBasis := msynBasisRotX(1.18)
	rackCenter := msynVec3{0, tier2Y + 0.24, -lowerD * 0.44}
	msynAddOrientedBox(b.stand, rackCenter, rackBasis, 0.44, 0.008, 0.24)
	// Music rack bottom lip ledge.
	msynAddOrientedBox(b.stand, msynVec3{0, tier2Y + 0.13, -lowerD*0.44 + 0.04}, msynIdentityBasis(), 0.44, 0.010, 0.045)
	// Support struts connecting rack to upper rear chassis.
	for _, sx := range []float64{-0.14, 0.14} {
		msynAddCylinder(b.stand, msynVec3{sx, tier2Y + 0.06, -lowerD * 0.36}, msynVec3{sx, tier2Y + 0.14, -lowerD * 0.44}, 0.006, 0.006, 8, true, true)
	}

	// Optional audio/MIDI interconnect cables between upper and lower tiers.
	if opts.Cables {
		for _, sx := range []float64{-upperW * 0.22, upperW * 0.22} {
			p0 := msynVec3{sx, tier2Y + 0.04, -lowerD * 0.33}
			p1 := msynVec3{sx * 1.1, tier1Y + lowerH*0.5, -lowerD * 0.50}
			msynAddPatchCable(b, p0, p1, msynVec3{0, 0, -1}, 0.08, 0.005)
		}
	}
}

// msynBuildKeytar constructs a retro 1980s neon-striped wearable keytar on a display stand.
func msynBuildKeytar(opts msynOptions, rng *msynRNG, b *msynBuckets) {
	keyW := 0.155*float64(opts.Octaves) + 0.02
	bodyW := keyW + 0.14
	bodyD := 0.24
	bodyH := 0.056
	neckLen := 0.28

	// Orient keytar dynamically tilted upright when on display stand, or flat on rubber feet.
	var basis msynBasis
	var origin msynVec3
	if opts.Stand {
		// Sleek A-frame guitar/keytar display stand.
		msynAddCylinder(b.stand, msynVec3{-0.22, 0.015, 0.16}, msynVec3{0, 0.68, -0.06}, 0.013, 0.012, 10, true, true)
		msynAddCylinder(b.stand, msynVec3{0.22, 0.015, 0.16}, msynVec3{0, 0.68, -0.06}, 0.013, 0.012, 10, true, true)
		msynAddCylinder(b.stand, msynVec3{0, 0.015, -0.22}, msynVec3{0, 0.68, -0.06}, 0.013, 0.012, 10, true, true)
		// Lower cradle arms.
		for _, sx := range []float64{-0.16, 0.16} {
			msynAddCylinder(b.stand, msynVec3{sx, 0.20, 0.06}, msynVec3{sx, 0.23, 0.20}, 0.011, 0.011, 8, true, true)
		}
		msynAddCylinder(b.stand, msynVec3{-0.17, 0.20, 0.06}, msynVec3{0.17, 0.20, 0.06}, 0.012, 0.012, 8, true, true)

		// Tilt keytar up so the keyboard faces the viewer cleanly.
		basis = msynBasisRotX(1.12)
		origin = msynVec3{0.04, 0.42, 0.06}
	} else {
		basis = msynIdentityBasis()
		origin = msynVec3{0.04, 0.045, 0}
	}

	// Main angular keytar body.
	msynAddOrientedBox(b.chassis, origin, basis, bodyW, bodyH, bodyD)
	// Swept tailfin wing on the +X end.
	tailCenter := basis.world(origin, bodyW*0.5+0.055, 0, -0.025)
	msynAddOrientedBox(b.wood, tailCenter, basis, 0.12, bodyH*0.86, bodyD*0.72)

	// Retro 1980s accent stripe running along the upper bevel.
	stripeMat := b.ledCool
	if !opts.Lit {
		stripeMat = b.metal
	}
	msynAddOrientedBox(stripeMat, basis.world(origin, 0.02, bodyH*0.5+0.002, -bodyD*0.34), basis, bodyW+0.08, 0.005, 0.014)
	if opts.Lit {
		msynAddOrientedBox(b.ledWarm, basis.world(origin, 0.02, bodyH*0.5+0.002, -bodyD*0.24), basis, bodyW*0.82, 0.004, 0.009)
	}

	// Keyboard on the front half of the body.
	msynAddKeyboard(b, basis.world(origin, 0.02, bodyH*0.5-0.003, 0.032), basis, opts.Octaves, keyW, 0.135, 0.019, false)

	// Left-hand grip neck extending to -X with pitch ribbon, mod wheel, and octave buttons.
	neckCenter := basis.world(origin, -bodyW*0.5-neckLen*0.46, 0, -bodyD*0.18)
	msynAddOrientedBox(b.chassis, neckCenter, basis, neckLen, bodyH*0.78, 0.082)
	// Pitch touch ribbon strip.
	ribbonMat := b.metal
	if opts.Lit {
		ribbonMat = b.ledCool
	}
	msynAddOrientedBox(ribbonMat, basis.world(neckCenter, -0.02, bodyH*0.40, 0), basis, neckLen*0.64, 0.005, 0.022)
	// Neck modulation roller and octave switches.
	msynAddPitchModWheels(b, basis.world(neckCenter, neckLen*0.30, bodyH*0.24, 0.015), basis, 0.018, 0.011)

	// Small parameter knobs on top-left of main body.
	for i := 0; i < 4; i++ {
		lx := -bodyW*0.40 + float64(i)*0.044
		msynAddKnob(b, basis.world(origin, lx, bodyH*0.5, -bodyD*0.16), basis, 0.011, 0.015, rng.rangeF(-2.0, 2.0))
	}

	// Strap buttons and sweeping shoulder strap.
	pinL := basis.world(neckCenter, -neckLen*0.46, 0, -0.042)
	pinR := basis.world(tailCenter, 0.055, 0, -0.042)
	msynAddCylinder(b.metal, pinL, basis.world(pinL, 0, 0, -0.018), 0.009, 0.011, 8, true, true)
	msynAddCylinder(b.metal, pinR, basis.world(pinR, 0, 0, -0.018), 0.009, 0.011, 8, true, true)

	if opts.Cables {
		// Sweeping shoulder strap arching smoothly behind/above the keytar.
		strapPts := []msynVec3{
			pinL,
			basis.world(origin, -bodyW*0.45, -0.06, -bodyD*0.95),
			basis.world(origin, 0, -0.08, -bodyD*1.25),
			basis.world(origin, bodyW*0.45, -0.06, -bodyD*0.95),
			pinR,
		}
		msynAddTube(b.cable, strapPts, 0.012, 8)
	}
}

// msynBuildGroovebox constructs a desktop TR-808/MPC beatmaker drum machine with 16 backlit pads.
func msynBuildGroovebox(opts msynOptions, rng *msynRNG, b *msynBuckets) {
	// Width scales gently with octaves so the flag has meaningful geometric effect.
	w := 0.36 + float64(opts.Octaves-2)*0.045
	d := 0.32
	hFront := 0.044
	hBack := 0.084
	cheekW := 0.022

	baseY := 0.012
	tiltRad := 0.14
	if opts.Stand {
		// Angled desktop studio riser stand.
		for _, sx := range []float64{-w * 0.40, w * 0.40} {
			msynAddBox(b.stand, sx, 0.012, 0, 0.024, 0.024, d*0.92)
			msynAddCylinder(b.stand, msynVec3{sx, 0.018, -d * 0.36}, msynVec3{sx, 0.12, -d * 0.36}, 0.010, 0.010, 8, true, true)
			msynAddCylinder(b.stand, msynVec3{sx, 0.018, d * 0.34}, msynVec3{sx, 0.048, d * 0.34}, 0.010, 0.010, 8, true, true)
		}
		msynAddCylinder(b.stand, msynVec3{-w * 0.40, 0.06, -d * 0.36}, msynVec3{w * 0.40, 0.06, -d * 0.36}, 0.009, 0.009, 8, true, true)
		baseY = 0.048
		tiltRad = 0.24
	} else {
		for _, sx := range []float64{-w * 0.42, w * 0.42} {
			for _, sz := range []float64{-d * 0.40, d * 0.40} {
				msynAddCylinder(b.stand, msynVec3{sx, 0, sz}, msynVec3{sx, baseY, sz}, 0.012, 0.010, 8, true, true)
			}
		}
	}

	basis := msynBasisRotX(tiltRad)
	origin := msynVec3{0, baseY + hFront*0.75, 0}
	innerW := w - cheekW*2

	// Main chassis and wooden side cheeks.
	msynAddOrientedBox(b.chassis, origin, basis, innerW, (hFront+hBack)*0.5, d)
	for _, side := range []float64{-1, 1} {
		msynAddOrientedBox(b.wood, basis.world(origin, side*(innerW*0.5+cheekW*0.5), 0.002, 0), basis, cheekW, (hFront+hBack)*0.5+0.006, d+0.006)
	}

	topFace := basis.world(origin, 0, (hFront+hBack)*0.25, 0)

	// 4x4 MPC-style velocity drum pad grid on left-front quadrant.
	padSize := math.Min(0.036, (innerW*0.48)/4.6)
	padGap := padSize * 1.18
	padOriginX := -innerW * 0.24
	padOriginZ := d * 0.14
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			px := padOriginX + (float64(c)-1.5)*padGap
			pz := padOriginZ + (float64(r)-1.5)*padGap
			padMat := b.whiteKey
			if opts.Lit {
				if (r+c)%2 == 0 {
					padMat = b.ledWarm
				} else {
					padMat = b.ledCool
				}
			}
			msynAddOrientedBox(padMat, basis.world(topFace, px, 0.006, pz), basis, padSize, 0.011, padSize)
		}
	}

	// Backlit OLED screen on top-left.
	msynAddOscilloscope(b, basis.world(topFace, -innerW*0.20, 0, -d*0.30), basis, innerW*0.38, 0.064, opts.Lit, rng)

	// 2x4 rotary filter/tune knobs on top-right.
	for r := 0; r < 2; r++ {
		for c := 0; c < 4; c++ {
			kx := innerW*0.12 + float64(c)*(innerW*0.095)
			kz := -d*0.34 + float64(r)*0.068
			msynAddKnob(b, basis.world(topFace, kx, 0, kz), basis, 0.012, 0.017, rng.rangeF(-2.2, 2.2))
		}
	}

	// 4 channel faders on right-middle.
	for i := 0; i < 4; i++ {
		sx := innerW*0.12 + float64(i)*(innerW*0.095)
		msynAddSlider(b, basis.world(topFace, sx, 0, d*0.08), basis, 0.086, rng.rangeF(0.15, 0.90))
	}

	// TR-808 style 16 step-sequencer keys along the front edge.
	stepCount := 16
	stepSpan := innerW * 0.90
	stepW := (stepSpan / float64(stepCount)) * 0.78
	for i := 0; i < stepCount; i++ {
		sx := -stepSpan*0.5 + (float64(i)+0.5)*(stepSpan/float64(stepCount))
		mat := b.blackKey
		if opts.Lit {
			if (i/4)%2 == 0 {
				mat = b.ledWarm
			} else {
				mat = b.ledCool
			}
		}
		msynAddOrientedBox(mat, basis.world(topFace, sx, 0.006, d*0.41), basis, stepW, 0.010, 0.022)
	}

	// Optional rear MIDI/CV patch cables.
	if opts.Cables {
		p0 := basis.world(origin, -innerW*0.28, 0.005, -d*0.50)
		p1 := basis.world(origin, innerW*0.18, 0.005, -d*0.50)
		msynAddPatchCable(b, p0, p1, basis.F.scale(-1), 0.045, 0.0045)
	}
}

// msynBuildCyber constructs a sleek glowing cyberpunk holographic laser-key synthesizer console.
func msynBuildCyber(opts msynOptions, rng *msynRNG, b *msynBuckets) {
	keyW := 0.17*float64(opts.Octaves) + 0.03
	bodyW := keyW + 0.24
	bodyD := 0.42
	bodyH := 0.068

	baseY := 0.04
	if opts.Stand {
		// Futuristic twin-blade angled Z-pedestal stand.
		standH := 0.78
		for _, side := range []float64{-1, 1} {
			sx := side * bodyW * 0.34
			// Lower base runner on floor.
			msynAddBox(b.stand, sx, 0.02, 0, 0.048, 0.04, 0.48)
			// Swept diagonal spine blade.
			msynAddCylinder(b.stand, msynVec3{sx, 0.03, -0.18}, msynVec3{sx, standH * 0.55, 0.14}, 0.024, 0.020, 6, true, true)
			msynAddCylinder(b.stand, msynVec3{sx, standH * 0.55, 0.14}, msynVec3{sx, standH, -0.12}, 0.020, 0.018, 6, true, true)
			if opts.Lit {
				// Glowing edge accent along pedestal blade.
				msynAddCylinder(b.ledCool, msynVec3{sx, 0.05, -0.15}, msynVec3{sx, standH * 0.55, 0.17}, 0.005, 0.005, 6, false, false)
			}
		}
		// Central floating spine bridge.
		msynAddBox(b.stand, 0, standH*0.55, 0.12, bodyW*0.66, 0.036, 0.042)
		baseY = standH
	}

	// Faceted stealth console deck.
	msynAddBox(b.chassis, 0, baseY+bodyH*0.5, 0, bodyW, bodyH, bodyD)
	// Cantilevered angular wing cheeks.
	for _, side := range []float64{-1, 1} {
		cx := side * (bodyW*0.5 + 0.024)
		msynAddWedge(b.wood, cx, 0.048, baseY-0.01, baseY+bodyH+0.045, baseY+bodyH*0.8, -bodyD*0.54, bodyD*0.48)
		if opts.Lit {
			msynAddBox(b.ledWarm, cx+side*0.026, baseY+bodyH*0.5, 0, 0.006, 0.010, bodyD*0.88)
		}
	}

	// Laser-keybed with glowing rear light bar.
	msynAddKeyboard(b, msynVec3{0, baseY + bodyH - 0.005, bodyD*0.5 - 0.088}, msynIdentityBasis(), opts.Octaves, keyW, 0.145, 0.018, opts.Lit)

	// Capacitive touch-slider strips and metallic precision encoders.
	for i := 0; i < 6; i++ {
		lx := -bodyW*0.36 + float64(i)*(bodyW*0.72/5.0)
		msynAddKnob(b, msynVec3{lx, baseY + bodyH, -bodyD * 0.14}, msynIdentityBasis(), 0.015, 0.016, rng.rangeF(-2.5, 2.5))
		if opts.Lit {
			msynAddBox(b.ledCool, lx, baseY+bodyH+0.003, -bodyD*0.28, 0.010, 0.004, 0.072)
		}
	}

	// Floating holographic wave-display fin above the rear edge.
	holoBasis := msynBasisRotX(1.22)
	holoCenter := msynVec3{0, baseY + bodyH + 0.15, -bodyD * 0.36}
	msynAddOrientedBox(b.metal, msynVec3{0, baseY + bodyH + 0.016, -bodyD * 0.36}, msynIdentityBasis(), bodyW*0.56, 0.018, 0.032)
	if opts.Lit {
		// Holographic frame rails and floating frequency bars.
		holoW := bodyW * 0.54
		holoH := 0.17
		msynAddOrientedBox(b.ledCool, holoBasis.world(holoCenter, 0, 0, -holoH*0.5), holoBasis, holoW, 0.005, 0.006)
		msynAddOrientedBox(b.ledCool, holoBasis.world(holoCenter, 0, 0, holoH*0.5), holoBasis, holoW, 0.005, 0.006)
		bars := 12
		for i := 0; i < bars; i++ {
			bx := -holoW*0.44 + float64(i)*(holoW*0.88/float64(bars-1))
			bh := 0.03 + rng.rangeF(0.01, holoH*0.65)
			mat := b.ledCool
			if i%3 == 0 {
				mat = b.ledWarm
			}
			msynAddOrientedBox(mat, holoBasis.world(holoCenter, bx, 0.004, holoH*0.44-bh*0.5), holoBasis, 0.014, 0.005, bh)
		}
	}

	// Optional glowing fiber-optic patch conduits looping from console rear to wings.
	if opts.Cables {
		for _, side := range []float64{-1, 1} {
			p0 := msynVec3{side * bodyW * 0.22, baseY + bodyH, -bodyD * 0.42}
			p1 := msynVec3{side * bodyW * 0.44, baseY + bodyH*0.6, -bodyD * 0.24}
			msynAddPatchCable(b, p0, p1, msynVec3{0, 1, -0.4}, 0.035, 0.0055)
		}
	}
}

type msynPalette struct {
	chassis [3]float64
	wood    [3]float64
	metal   [3]float64
	ledWarm [3]float64
	ledCool [3]float64
	cable   [3]float64
	stand   [3]float64
	woodMet float32
	woodRgh float32
	chasMet float32
	chasRgh float32
}

func msynFinishPalette(finish string) msynPalette {
	switch finish {
	case "black":
		return msynPalette{
			chassis: [3]float64{0.07, 0.07, 0.08},
			wood:    [3]float64{0.11, 0.10, 0.10},
			metal:   [3]float64{0.72, 0.74, 0.78},
			ledWarm: [3]float64{1.00, 0.22, 0.14},
			ledCool: [3]float64{0.14, 0.85, 1.00},
			cable:   [3]float64{0.88, 0.28, 0.20},
			stand:   [3]float64{0.08, 0.08, 0.09},
			woodMet: 0.08, woodRgh: 0.48,
			chasMet: 0.45, chasRgh: 0.42,
		}
	case "silver":
		return msynPalette{
			chassis: [3]float64{0.68, 0.71, 0.74},
			wood:    [3]float64{0.22, 0.24, 0.27},
			metal:   [3]float64{0.86, 0.88, 0.91},
			ledWarm: [3]float64{1.00, 0.48, 0.12},
			ledCool: [3]float64{0.16, 0.90, 0.96},
			cable:   [3]float64{0.20, 0.52, 0.88},
			stand:   [3]float64{0.14, 0.15, 0.17},
			woodMet: 0.25, woodRgh: 0.36,
			chasMet: 0.82, chasRgh: 0.28,
		}
	case "retro":
		return msynPalette{
			chassis: [3]float64{0.16, 0.17, 0.20},
			wood:    [3]float64{0.58, 0.24, 0.14},
			metal:   [3]float64{0.82, 0.80, 0.76},
			ledWarm: [3]float64{1.00, 0.56, 0.10},
			ledCool: [3]float64{0.96, 0.20, 0.62},
			cable:   [3]float64{0.94, 0.68, 0.16},
			stand:   [3]float64{0.12, 0.12, 0.14},
			woodMet: 0.05, woodRgh: 0.40,
			chasMet: 0.35, chasRgh: 0.45,
		}
	case "cyber":
		return msynPalette{
			chassis: [3]float64{0.09, 0.10, 0.15},
			wood:    [3]float64{0.15, 0.14, 0.22},
			metal:   [3]float64{0.66, 0.76, 0.86},
			ledWarm: [3]float64{1.00, 0.14, 0.58},
			ledCool: [3]float64{0.08, 0.94, 1.00},
			cable:   [3]float64{0.12, 0.86, 0.96},
			stand:   [3]float64{0.08, 0.09, 0.13},
			woodMet: 0.62, woodRgh: 0.26,
			chasMet: 0.72, chasRgh: 0.28,
		}
	default: // walnut
		return msynPalette{
			chassis: [3]float64{0.10, 0.10, 0.11},
			wood:    [3]float64{0.34, 0.19, 0.10},
			metal:   [3]float64{0.78, 0.80, 0.83},
			ledWarm: [3]float64{1.00, 0.32, 0.10},
			ledCool: [3]float64{0.18, 0.92, 0.64},
			cable:   [3]float64{0.86, 0.32, 0.16},
			stand:   [3]float64{0.09, 0.09, 0.10},
			woodMet: 0.04, woodRgh: 0.44,
			chasMet: 0.50, chasRgh: 0.42,
		}
	}
}

func msynScaleAndGround(b *msynBuckets, scale float64) {
	subs := b.all()
	minY := math.Inf(1)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].X = float32(float64(s.positions[i].X) * scale)
			s.positions[i].Y = float32(float64(s.positions[i].Y) * scale)
			s.positions[i].Z = float32(float64(s.positions[i].Z) * scale)
			if float64(s.positions[i].Y) < minY {
				minY = float64(s.positions[i].Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	dy := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += dy
		}
	}
}

func msynCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func msynBuild(opts msynOptions) (*scenemodel.Built, msynReport, error) {
	b := msynNewBuckets()
	rng := msynNewRNG(opts.Seed)

	switch opts.Preset {
	case "analog":
		msynBuildAnalog(opts, rng, b)
	case "modular":
		msynBuildModular(opts, rng, b)
	case "stage":
		msynBuildStage(opts, rng, b)
	case "keytar":
		msynBuildKeytar(opts, rng, b)
	case "groovebox":
		msynBuildGroovebox(opts, rng, b)
	case "cyber":
		msynBuildCyber(opts, rng, b)
	default:
		return nil, msynReport{}, fmt.Errorf("gen mesh synth: unknown style %q", opts.Preset)
	}

	msynScaleAndGround(b, opts.Scale)

	pal := msynFinishPalette(opts.Finish)
	warmEm := math3d.Vec3{}
	coolEm := math3d.Vec3{}
	if opts.Lit {
		warmEm = math3d.Vec3{X: float32(pal.ledWarm[0] * 1.8), Y: float32(pal.ledWarm[1] * 1.8), Z: float32(pal.ledWarm[2] * 1.8)}
		coolEm = math3d.Vec3{X: float32(pal.ledCool[0] * 1.8), Y: float32(pal.ledCool[1] * 1.8), Z: float32(pal.ledCool[2] * 1.8)}
	}

	type msynMatSpec struct {
		sub *msynSubmesh
		mat scenemodel.Material
	}
	specs := []msynMatSpec{
		{
			sub: b.chassis,
			mat: scenemodel.Material{
				Name:      "synth_chassis",
				BaseColor: math3d.Vec4{X: float32(pal.chassis[0]), Y: float32(pal.chassis[1]), Z: float32(pal.chassis[2]), W: 1},
				Roughness: pal.chasRgh,
				Metallic:  pal.chasMet,
			},
		},
		{
			sub: b.wood,
			mat: scenemodel.Material{
				Name:      "synth_wood",
				BaseColor: math3d.Vec4{X: float32(pal.wood[0]), Y: float32(pal.wood[1]), Z: float32(pal.wood[2]), W: 1},
				Roughness: pal.woodRgh,
				Metallic:  pal.woodMet,
			},
		},
		{
			sub: b.whiteKey,
			mat: scenemodel.Material{
				Name:      "synth_white_key",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.94, Z: 0.90, W: 1},
				Roughness: 0.18,
				Metallic:  0.02,
			},
		},
		{
			sub: b.blackKey,
			mat: scenemodel.Material{
				Name:      "synth_black_key",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1},
				Roughness: 0.34,
				Metallic:  0.04,
			},
		},
		{
			sub: b.metal,
			mat: scenemodel.Material{
				Name:      "synth_metal",
				BaseColor: math3d.Vec4{X: float32(pal.metal[0]), Y: float32(pal.metal[1]), Z: float32(pal.metal[2]), W: 1},
				Roughness: 0.24,
				Metallic:  0.90,
			},
		},
		{
			sub: b.ledWarm,
			mat: scenemodel.Material{
				Name:      "synth_led_warm",
				BaseColor: math3d.Vec4{X: float32(pal.ledWarm[0]), Y: float32(pal.ledWarm[1]), Z: float32(pal.ledWarm[2]), W: 1},
				Emissive:  warmEm,
				Roughness: 0.20,
				Metallic:  0.05,
			},
		},
		{
			sub: b.ledCool,
			mat: scenemodel.Material{
				Name:      "synth_led_cool",
				BaseColor: math3d.Vec4{X: float32(pal.ledCool[0]), Y: float32(pal.ledCool[1]), Z: float32(pal.ledCool[2]), W: 1},
				Emissive:  coolEm,
				Roughness: 0.20,
				Metallic:  0.05,
			},
		},
		{
			sub: b.cable,
			mat: scenemodel.Material{
				Name:      "synth_cable",
				BaseColor: math3d.Vec4{X: float32(pal.cable[0]), Y: float32(pal.cable[1]), Z: float32(pal.cable[2]), W: 1},
				Roughness: 0.56,
				Metallic:  0.06,
			},
		},
		{
			sub: b.stand,
			mat: scenemodel.Material{
				Name:      "synth_stand",
				BaseColor: math3d.Vec4{X: float32(pal.stand[0]), Y: float32(pal.stand[1]), Z: float32(pal.stand[2]), W: 1},
				Roughness: 0.46,
				Metallic:  0.62,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("synth")
	if err := root.AddChild(node); err != nil {
		return nil, msynReport{}, fmt.Errorf("gen mesh synth: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"synth": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "synth",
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

	rep := msynReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Octaves:   opts.Octaves,
		Stand:     opts.Stand,
		Lit:       opts.Lit,
		Cables:    opts.Cables,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: msynCleanVec3(bMin),
		BoundsMax: msynCleanVec3(bMax),
	}
	return built, rep, nil
}

func msynWriteGLB(outPath string, opts msynOptions) (msynReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msynReport{}, errors.New("gen mesh synth: output path is required")
	}

	built, rep, err := msynBuild(opts)
	if err != nil {
		return msynReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msynReport{}, fmt.Errorf("gen mesh synth: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msynReport{}, fmt.Errorf("gen mesh synth: mkdir: %w", err)
	}
	if err := msynWriteFileAtomic(outPath, glbBytes); err != nil {
		return msynReport{}, fmt.Errorf("gen mesh synth: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msynWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsynth-*.tmp")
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
