package meshwh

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
	mwbdDefaultPreset  = "rolling"
	mwbdDefaultScale   = 1.0
	mwbdDefaultNotes   = 6
	mwbdDefaultStrings = true
	mwbdDefaultMarkers = true
	mwbdDefaultSeed    = int64(1)
	mwbdMaxNotes       = 16
)

var MeshwhiteboardCommand = &clikit.Command{
	Name:    "meshwhiteboard",
	Summary: "Generate procedural whiteboard, corkboard, chalkboard, heist board, flipchart, and smartboard GLBs (rolling, detective, chalkboard, heist, flipchart, smartboard)",
	Define:  mwbdDefine,
}

type mwbdOptions struct {
	Preset  string
	Scale   float64
	Notes   int
	Strings bool
	Markers bool
	Finish  string
	Seed    int64
}

type mwbdReport struct {
	Output      string     `json:"output"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Notes       int        `json:"notes"`
	Strings     bool       `json:"strings"`
	Markers     bool       `json:"markers"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mwbdResult struct {
	clikit.Result
	mwbdReport
}

func mwbdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		notes   int
		strWeb  bool
		markers bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwbdDefaultPreset, "board `style`: rolling, detective, chalkboard, heist, flipchart, or smartboard")
	fs.Float64Var(&scale, "scale", mwbdDefaultScale, "overall scale `multiplier` (> 0)")
	fs.IntVar(&notes, "notes", mwbdDefaultNotes, "number of sticky `notes` or pinned clue cards (0..16)")
	fs.BoolVar(&strWeb, "strings", mwbdDefaultStrings, "include red conspiracy string web for detective and heist styles")
	fs.BoolVar(&markers, "markers", mwbdDefaultMarkers, "include tray markers, chalk, styluses, and eraser")
	fs.StringVar(&finish, "finish", "", "frame `finish`: aluminum, oak, black, cork, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwbdDefaultSeed, "deterministic PRNG `seed` for note layout and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh whiteboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh whiteboard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mwbdValidPreset(preset) {
			return clikit.Usagef("-style must be rolling, detective, chalkboard, heist, flipchart, or smartboard, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if notes < 0 || notes > mwbdMaxNotes {
			return clikit.Usagef("-notes must be in [0, %d], got %d", mwbdMaxNotes, notes)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mwbdValidFinish(finish) {
			return clikit.Usagef("-finish must be aluminum, oak, black, cork, or scifi, got %q", finish)
		}

		opts := mwbdOptions{
			Preset:  preset,
			Scale:   scale,
			Notes:   notes,
			Strings: strWeb,
			Markers: markers,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mwbdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwbdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwhiteboard"},
			mwbdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, notes=%d, strings=%t, markers=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Notes, rep.Strings, rep.Markers, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwbdValidPreset(p string) bool {
	switch p {
	case "rolling", "detective", "chalkboard", "heist", "flipchart", "smartboard":
		return true
	default:
		return false
	}
}

func mwbdValidFinish(f string) bool {
	switch f {
	case "aluminum", "oak", "black", "cork", "scifi":
		return true
	default:
		return false
	}
}

func mwbdDefaultFinishForPreset(p string) string {
	switch p {
	case "detective":
		return "cork"
	case "chalkboard":
		return "oak"
	case "heist":
		return "black"
	case "smartboard":
		return "scifi"
	default:
		return "aluminum"
	}
}

// mwbdRNG is a deterministic SplitMix64 PRNG so geometry is identical across platforms.
type mwbdRNG struct {
	state uint64
}

func mwbdNewRNG(seed int64) *mwbdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mwbdRNG{state: s}
}

func (r *mwbdRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwbdRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mwbdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mwbdVec3 is a float64 3D vector used during procedural construction.
type mwbdVec3 struct {
	x, y, z float64
}

func mwbdV3(x, y, z float64) mwbdVec3 { return mwbdVec3{x: x, y: y, z: z} }

func (v mwbdVec3) add(o mwbdVec3) mwbdVec3 { return mwbdVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mwbdVec3) sub(o mwbdVec3) mwbdVec3 { return mwbdVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mwbdVec3) mul(s float64) mwbdVec3  { return mwbdVec3{v.x * s, v.y * s, v.z * s} }
func (v mwbdVec3) dot(o mwbdVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mwbdVec3) cross(o mwbdVec3) mwbdVec3 {
	return mwbdVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mwbdVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mwbdVec3) norm() mwbdVec3 {
	l := v.len()
	if l < 1e-12 {
		return mwbdVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}

// mwbdSubmesh accumulates geometry for one material slot.
type mwbdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwbdSubmesh) addVertex(p, n mwbdVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	nn := n.norm()
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mwbdSubmesh) addQuad(p0, p1, p2, p3, n mwbdVec3) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mwbdSubmesh) addOrientedBox(center, right, up, fwd mwbdVec3, halfW, halfH, halfD float64) {
	r := right.norm().mul(halfW)
	u := up.norm().mul(halfH)
	f := fwd.norm().mul(halfD)

	rn := right.norm()
	un := up.norm()
	fn := fwd.norm()

	// 8 corners
	p000 := center.sub(r).sub(u).sub(f)
	p100 := center.add(r).sub(u).sub(f)
	p110 := center.add(r).add(u).sub(f)
	p010 := center.sub(r).add(u).sub(f)
	p001 := center.sub(r).sub(u).add(f)
	p101 := center.add(r).sub(u).add(f)
	p111 := center.add(r).add(u).add(f)
	p011 := center.sub(r).add(u).add(f)

	// +fwd (front)
	s.addQuad(p001, p101, p111, p011, fn)
	// -fwd (back)
	s.addQuad(p100, p000, p010, p110, fn.mul(-1))
	// +right
	s.addQuad(p101, p100, p110, p111, rn)
	// -right
	s.addQuad(p000, p001, p011, p010, rn.mul(-1))
	// +up
	s.addQuad(p011, p111, p110, p010, un)
	// -up
	s.addQuad(p000, p100, p101, p001, un.mul(-1))
}

func (s *mwbdSubmesh) addBox(minX, minY, minZ, maxX, maxY, maxZ float64) {
	cx := 0.5 * (minX + maxX)
	cy := 0.5 * (minY + maxY)
	cz := 0.5 * (minZ + maxZ)
	hw := 0.5 * math.Abs(maxX-minX)
	hh := 0.5 * math.Abs(maxY-minY)
	hd := 0.5 * math.Abs(maxZ-minZ)
	if hw < 1e-6 || hh < 1e-6 || hd < 1e-6 {
		return
	}
	s.addOrientedBox(mwbdV3(cx, cy, cz), mwbdV3(1, 0, 0), mwbdV3(0, 1, 0), mwbdV3(0, 0, 1), hw, hh, hd)
}

func (s *mwbdSubmesh) addCylinder(p0, p1 mwbdVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	dir := axis.mul(1.0 / length)
	ref := mwbdV3(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = mwbdV3(1, 0, 0)
	}
	uAxis := dir.cross(ref).norm()
	vAxis := dir.cross(uAxis).norm()

	slope := (r0 - r1) / length

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.mul(ca).add(vAxis.mul(sa))
		n := radial.add(dir.mul(slope)).norm()
		v0 := p0.add(radial.mul(r0))
		v1 := p1.add(radial.mul(r1))
		s.addVertex(v0, n, t, 0)
		s.addVertex(v1, n, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		i1 := base + uint32(2*i+1)
		i2 := base + uint32(2*i+2)
		i3 := base + uint32(2*i+3)
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.mul(-1)
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.mul(ca).add(vAxis.mul(sa))
			s.addVertex(p0.add(radial.mul(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.mul(ca).add(vAxis.mul(sa))
			s.addVertex(p1.add(radial.mul(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

// mwbdPlane defines a board's local coordinate frame so notes, frames, trays, and strings align cleanly even on tilted easels.
type mwbdPlane struct {
	center mwbdVec3
	right  mwbdVec3
	up     mwbdVec3
	fwd    mwbdVec3
}

func mwbdMakePlane(center mwbdVec3, tiltBackRad float64) mwbdPlane {
	ct := math.Cos(tiltBackRad)
	st := math.Sin(tiltBackRad)
	return mwbdPlane{
		center: center,
		right:  mwbdV3(1, 0, 0),
		up:     mwbdV3(0, ct, -st),
		fwd:    mwbdV3(0, st, ct),
	}
}

func (pl mwbdPlane) at(x, y, z float64) mwbdVec3 {
	return pl.center.add(pl.right.mul(x)).add(pl.up.mul(y)).add(pl.fwd.mul(z))
}

func (pl mwbdPlane) addBoxLocal(sub *mwbdSubmesh, cx, cy, cz, hw, hh, hd float64) {
	sub.addOrientedBox(pl.at(cx, cy, cz), pl.right, pl.up, pl.fwd, hw, hh, hd)
}

func (pl mwbdPlane) addTiltedBoxLocal(sub *mwbdSubmesh, cx, cy, cz, hw, hh, hd, rollRad float64) {
	cr, sr := math.Cos(rollRad), math.Sin(rollRad)
	r := pl.right.mul(cr).add(pl.up.mul(sr))
	u := pl.right.mul(-sr).add(pl.up.mul(cr))
	sub.addOrientedBox(pl.at(cx, cy, cz), r, u, pl.fwd, hw, hh, hd)
}

// mwbdMeshes holds all material submeshes for a procedural whiteboard prop.
type mwbdMeshes struct {
	frame       mwbdSubmesh
	hardware    mwbdSubmesh
	rubber      mwbdSubmesh
	surface     mwbdSubmesh
	notesWarm   mwbdSubmesh
	notesCool   mwbdSubmesh
	notesAccent mwbdSubmesh
	stringWeb   mwbdSubmesh
	markers     mwbdSubmesh
	emissive    mwbdSubmesh
}

// mwbdAddFrame adds a 4-rail perimeter frame around a board plane.
func mwbdAddFrame(m *mwbdMeshes, pl mwbdPlane, innerW, innerH, railW, depth float64, cornerCaps bool) {
	hw := innerW * 0.5
	hh := innerH * 0.5
	hd := depth * 0.5
	// Top & bottom rails
	pl.addBoxLocal(&m.frame, 0, hh+railW*0.5, 0, hw+railW, railW*0.5, hd)
	pl.addBoxLocal(&m.frame, 0, -hh-railW*0.5, 0, hw+railW, railW*0.5, hd)
	// Left & right rails
	pl.addBoxLocal(&m.frame, -hw-railW*0.5, 0, 0, railW*0.5, hh, hd)
	pl.addBoxLocal(&m.frame, hw+railW*0.5, 0, 0, railW*0.5, hh, hd)

	if cornerCaps {
		capHalf := railW * 0.56
		capD := hd * 1.12
		for _, sx := range []float64{-1, 1} {
			for _, sy := range []float64{-1, 1} {
				pl.addBoxLocal(&m.hardware, sx*(hw+railW*0.5), sy*(hh+railW*0.5), 0, capHalf, capHalf, capD)
			}
		}
	}
}

// mwbdAddCaster adds a locking swivel caster grounded at y=0 under (x, baseY, z).
func mwbdAddCaster(m *mwbdMeshes, x, baseY, z float64) {
	wheelR := 0.030
	wheelW := 0.022
	axleY := wheelR
	// Rubber wheel cylinder aligned along X
	m.rubber.addCylinder(mwbdV3(x-wheelW*0.5, axleY, z), mwbdV3(x+wheelW*0.5, axleY, z), wheelR, wheelR, 14, true, true)
	// Hub axle pin
	m.hardware.addCylinder(mwbdV3(x-wheelW*0.65, axleY, z), mwbdV3(x+wheelW*0.65, axleY, z), 0.008, 0.008, 8, true, true)
	// Swivel fork side plates
	m.hardware.addBox(x-wheelW*0.62, axleY, z-0.012, x-wheelW*0.52, baseY-0.004, z+0.012)
	m.hardware.addBox(x+wheelW*0.52, axleY, z-0.012, x+wheelW*0.62, baseY-0.004, z+0.012)
	// Swivel stem & mounting plate
	m.hardware.addCylinder(mwbdV3(x, baseY-0.016, z), mwbdV3(x, baseY+0.002, z), 0.012, 0.012, 10, true, true)
	// Locking brake lever tab
	m.rubber.addBox(x-0.011, axleY+0.018, z+0.014, x+0.011, axleY+0.028, z+0.044)
}

// mwbdAddMarkerTray adds an extruded marker tray along the bottom front edge of a board plane.
func mwbdAddMarkerTray(m *mwbdMeshes, pl mwbdPlane, trayW, trayY, zFront, trayDepth float64, traySub *mwbdSubmesh) {
	// Horizontal tray bed
	pl.addBoxLocal(traySub, 0, trayY, zFront+trayDepth*0.5, trayW*0.5, 0.004, trayDepth*0.5)
	// Front upturned lip
	pl.addBoxLocal(traySub, 0, trayY+0.009, zFront+trayDepth-0.003, trayW*0.5, 0.011, 0.003)
	// End caps
	pl.addBoxLocal(&m.rubber, -trayW*0.5-0.004, trayY+0.005, zFront+trayDepth*0.5, 0.004, 0.009, trayDepth*0.52)
	pl.addBoxLocal(&m.rubber, trayW*0.5+0.004, trayY+0.005, zFront+trayDepth*0.5, 0.004, 0.009, trayDepth*0.52)
}

// mwbdAddTrayMarkers places dry-erase markers (or chalk) and an eraser along a tray.
func mwbdAddTrayMarkers(m *mwbdMeshes, pl mwbdPlane, trayY, zFront, trayDepth float64, chalkStyle bool, rng *mwbdRNG) {
	zc := zFront + trayDepth*0.48
	if chalkStyle {
		// 4 short chalk sticks + wooden felt eraser
		positions := []float64{-0.26, -0.13, -0.02, 0.09}
		for i, x := range positions {
			halfL := 0.036 + rng.rangeF(-0.006, 0.006)
			y := trayY + 0.010
			p0 := pl.at(x-halfL, y, zc+rng.rangeF(-0.004, 0.004))
			p1 := pl.at(x+halfL, y, zc+rng.rangeF(-0.004, 0.004))
			sub := &m.markers
			if i == 2 {
				sub = &m.notesWarm
			}
			sub.addCylinder(p0, p1, 0.006, 0.006, 10, true, true)
		}
		// Classic wooden chalkboard eraser with dark felt base
		ex := 0.28
		pl.addBoxLocal(&m.rubber, ex, trayY+0.011, zc, 0.068, 0.007, 0.020)
		pl.addBoxLocal(&m.frame, ex, trayY+0.026, zc, 0.068, 0.010, 0.020)
		return
	}

	// 4 dry-erase markers (barrel + colored cap)
	markerX := []float64{-0.36, -0.18, 0.00, 0.18}
	for i, x := range markerX {
		halfL := 0.065
		y := trayY + 0.012
		zOff := rng.rangeF(-0.006, 0.006)
		p0 := pl.at(x-halfL, y, zc+zOff)
		pCap := pl.at(x+halfL*0.45, y, zc+zOff)
		p1 := pl.at(x+halfL, y, zc+zOff)
		// White/light barrel
		m.markers.addCylinder(p0, pCap, 0.0085, 0.0085, 10, true, true)
		// Colored cap
		capSub := &m.rubber
		switch i % 4 {
		case 0:
			capSub = &m.notesAccent
		case 1:
			capSub = &m.notesCool
		case 2:
			capSub = &m.rubber
		case 3:
			capSub = &m.notesWarm
		}
		capSub.addCylinder(pCap, p1, 0.0092, 0.0085, 10, true, true)
	}

	// Magnetic felt-bottom whiteboard eraser
	ex := 0.42
	pl.addBoxLocal(&m.rubber, ex, trayY+0.010, zc, 0.064, 0.006, 0.024)
	pl.addBoxLocal(&m.hardware, ex, trayY+0.023, zc, 0.062, 0.009, 0.022)
}

// mwbdAddPushpin adds a small pushpin protruding along +fwd of the board plane.
func mwbdAddPushpin(m *mwbdMeshes, pl mwbdPlane, x, y, zBase float64, accent bool) {
	p0 := pl.at(x, y, zBase)
	p1 := pl.at(x, y, zBase+0.012)
	p2 := pl.at(x, y, zBase+0.018)
	m.hardware.addCylinder(p0, p1, 0.0022, 0.0022, 8, false, true)
	headSub := &m.hardware
	if accent {
		headSub = &m.notesAccent
	}
	headSub.addCylinder(p1, p2, 0.0068, 0.0052, 10, true, true)
}

// mwbdBuildRolling builds a double-sided rolling office whiteboard.
func mwbdBuildRolling(m *mwbdMeshes, opts mwbdOptions, rng *mwbdRNG) {
	boardW := 1.50
	boardH := 1.00
	boardY := 1.38
	boardD := 0.034
	postX := boardW*0.5 + 0.062
	baseY := 0.088

	// 4 locking casters
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mwbdAddCaster(m, sx*postX, baseY, sz*0.27)
		}
		// T-foot horizontal steel bar
		m.frame.addBox(sx*postX-0.024, baseY, -0.31, sx*postX+0.024, baseY+0.036, 0.31)
		// Rounded foot end caps
		m.rubber.addBox(sx*postX-0.025, baseY-0.002, -0.322, sx*postX+0.025, baseY+0.038, -0.31)
		m.rubber.addBox(sx*postX-0.025, baseY-0.002, 0.31, sx*postX+0.025, baseY+0.038, 0.322)
		// Vertical upright post
		m.frame.addBox(sx*postX-0.020, baseY+0.036, -0.020, sx*postX+0.020, boardY+0.06, 0.020)
		// Gusset brace at base of upright
		m.frame.addOrientedBox(mwbdV3(sx*postX, baseY+0.11, 0.095), mwbdV3(1, 0, 0), mwbdV3(0, 0.707, 0.707), mwbdV3(0, -0.707, 0.707), 0.014, 0.014, 0.11)
		m.frame.addOrientedBox(mwbdV3(sx*postX, baseY+0.11, -0.095), mwbdV3(1, 0, 0), mwbdV3(0, 0.707, -0.707), mwbdV3(0, 0.707, 0.707), 0.014, 0.014, 0.11)
		// Side pivot clamp & locking hand-knob
		m.hardware.addCylinder(mwbdV3(sx*(boardW*0.5+0.018), boardY, 0), mwbdV3(sx*(postX+0.045), boardY, 0), 0.014, 0.014, 12, true, true)
		m.rubber.addCylinder(mwbdV3(sx*(postX+0.042), boardY, 0), mwbdV3(sx*(postX+0.066), boardY, 0), 0.028, 0.024, 12, true, true)
	}

	// Lower horizontal stabilizer crossbar
	m.frame.addBox(-postX+0.020, 0.34, -0.018, postX-0.020, 0.38, 0.018)

	// Board frame & double-sided glossy enamel panel
	pl := mwbdMakePlane(mwbdV3(0, boardY, 0), 0)
	mwbdAddFrame(m, pl, boardW-0.04, boardH-0.04, 0.028, boardD, true)
	pl.addBoxLocal(&m.surface, 0, 0, 0, (boardW-0.04)*0.5, (boardH-0.04)*0.5, boardD*0.36)

	// Subtle dry-erase flowchart diagram markings on the front enamel surface
	zFace := boardD*0.36 + 0.0015
	// Three connected diagram boxes
	mwbdAddDiagramRect(&m.notesCool, pl, -0.34, 0.14, zFace, 0.24, 0.13, 0.008)
	mwbdAddDiagramRect(&m.notesCool, pl, 0.02, 0.14, zFace, 0.24, 0.13, 0.008)
	mwbdAddDiagramRect(&m.notesAccent, pl, 0.38, 0.14, zFace, 0.24, 0.13, 0.008)
	// Connecting horizontal lines & lower bar chart strokes
	pl.addBoxLocal(&m.rubber, -0.16, 0.14, zFace, 0.06, 0.004, 0.0012)
	pl.addBoxLocal(&m.rubber, 0.20, 0.14, zFace, 0.06, 0.004, 0.0012)
	for i := 0; i < 4; i++ {
		bx := -0.38 + float64(i)*0.11
		bh := 0.07 + float64(i%3)*0.045
		pl.addBoxLocal(&m.notesCool, bx, -0.22+bh*0.5, zFace, 0.026, bh*0.5, 0.0012)
	}
	pl.addBoxLocal(&m.rubber, -0.20, -0.225, zFace, 0.26, 0.003, 0.0012)

	// Full-length marker tray
	mwbdAddMarkerTray(m, pl, boardW*0.86, -boardH*0.5-0.005, boardD*0.5, 0.072, &m.frame)
	if opts.Markers {
		mwbdAddTrayMarkers(m, pl, -boardH*0.5-0.005, boardD*0.5, 0.072, false, rng)
	}

	// Sticky notes arranged along board edges
	if opts.Notes > 0 {
		mwbdAddStickyNotes(m, pl, opts.Notes, boardW-0.14, boardH-0.14, zFace+0.0015, rng)
	}
}

func mwbdAddDiagramRect(sub *mwbdSubmesh, pl mwbdPlane, cx, cy, z, w, h, stroke float64) {
	hw, hh := w*0.5, h*0.5
	hs := stroke * 0.5
	pl.addBoxLocal(sub, cx, cy+hh, z, hw, hs, 0.0012)
	pl.addBoxLocal(sub, cx, cy-hh, z, hw, hs, 0.0012)
	pl.addBoxLocal(sub, cx-hw, cy, z, hs, hh, 0.0012)
	pl.addBoxLocal(sub, cx+hw, cy, z, hs, hh, 0.0012)
}

func mwbdAddStickyNotes(m *mwbdMeshes, pl mwbdPlane, count int, areaW, areaH, zSurface float64, rng *mwbdRNG) {
	cols := 4
	noteSize := 0.088
	for i := 0; i < count; i++ {
		// Place in neat-but-organic clusters along left, right, and lower margins
		col := i % cols
		row := i / cols
		var nx, ny float64
		if i < 8 {
			// Right-side column cluster
			nx = areaW*0.5 - 0.08 - float64(col%2)*0.115 + rng.rangeF(-0.012, 0.012)
			ny = areaH*0.5 - 0.10 - float64(row*2+col/2)*0.115 + rng.rangeF(-0.012, 0.012)
		} else {
			// Left-side cluster
			k := i - 8
			nx = -areaW*0.5 + 0.08 + float64(k%2)*0.115 + rng.rangeF(-0.012, 0.012)
			ny = areaH*0.5 - 0.10 - float64(k/2)*0.115 + rng.rangeF(-0.012, 0.012)
		}
		// Clamp inside usable board area
		nx = math.Max(-areaW*0.46, math.Min(areaW*0.46, nx))
		ny = math.Max(-areaH*0.42, math.Min(areaH*0.44, ny))
		roll := rng.rangeF(-0.11, 0.11)

		sub := &m.notesWarm
		switch i % 3 {
		case 1:
			sub = &m.notesCool
		case 2:
			sub = &m.notesAccent
		}
		pl.addTiltedBoxLocal(sub, nx, ny, zSurface+float64(i%3)*0.0008, noteSize*0.5, noteSize*0.5, 0.0018, roll)
	}
}

// mwbdBuildDetective builds a police-precinct corkboard with Polaroid cards, clippings, pushpins, and crimson yarn web.
func mwbdBuildDetective(m *mwbdMeshes, opts mwbdOptions, rng *mwbdRNG) {
	boardW := 1.56
	boardH := 1.04
	boardY := 1.28
	boardD := 0.048
	postX := boardW*0.5 + 0.045

	// Heavy freestanding wooden precinct stand
	for _, sx := range []float64{-1, 1} {
		// Splayed wooden foot beam
		m.frame.addBox(sx*postX-0.032, 0.014, -0.34, sx*postX+0.032, 0.072, 0.34)
		// Rubber foot pads grounded at y=0
		m.rubber.addBox(sx*postX-0.030, 0.0, -0.32, sx*postX+0.030, 0.014, -0.24)
		m.rubber.addBox(sx*postX-0.030, 0.0, 0.24, sx*postX+0.030, 0.014, 0.32)
		// Vertical timber post
		m.frame.addBox(sx*postX-0.028, 0.072, -0.028, sx*postX+0.028, boardY+boardH*0.5+0.02, 0.028)
		// Angled knee braces
		m.frame.addOrientedBox(mwbdV3(sx*postX, 0.18, 0.14), mwbdV3(1, 0, 0), mwbdV3(0, 0.707, 0.707), mwbdV3(0, -0.707, 0.707), 0.020, 0.020, 0.15)
		m.frame.addOrientedBox(mwbdV3(sx*postX, 0.18, -0.14), mwbdV3(1, 0, 0), mwbdV3(0, 0.707, -0.707), mwbdV3(0, 0.707, 0.707), 0.020, 0.020, 0.15)
	}
	// Lower cross rail & shelf
	m.frame.addBox(-postX+0.028, 0.32, -0.045, postX-0.028, 0.36, 0.045)

	// Thick wooden frame & recessed corkboard panel
	pl := mwbdMakePlane(mwbdV3(0, boardY, 0), 0)
	mwbdAddFrame(m, pl, boardW-0.08, boardH-0.08, 0.052, boardD, true)
	// Cork backing slab
	pl.addBoxLocal(&m.surface, 0, 0, -0.004, (boardW-0.08)*0.5, (boardH-0.08)*0.5, 0.012)

	// Wooden bottom ledge for supplies
	zCork := 0.008
	if opts.Markers {
		mwbdAddMarkerTray(m, pl, 0.56, -boardH*0.5-0.010, boardD*0.5, 0.064, &m.frame)
		// Red grease pencil, blue marker, and small brass pushpin tin
		pl.addBoxLocal(&m.hardware, -0.18, -boardH*0.5+0.008, boardD*0.5+0.030, 0.032, 0.012, 0.022)
		m.notesAccent.addCylinder(
			pl.at(-0.04, -boardH*0.5+0.002, boardD*0.5+0.030),
			pl.at(0.10, -boardH*0.5+0.002, boardD*0.5+0.034),
			0.006, 0.006, 10, true, true,
		)
		m.rubber.addCylinder(
			pl.at(0.14, -boardH*0.5+0.002, boardD*0.5+0.026),
			pl.at(0.25, -boardH*0.5+0.002, boardD*0.5+0.028),
			0.007, 0.007, 10, true, true,
		)
	}

	// Pinned Polaroid cards & newspaper clippings
	type pinPt struct {
		x, y float64
	}
	pins := make([]pinPt, 0, opts.Notes)
	usableW := boardW - 0.24
	usableH := boardH - 0.22

	// Predefined investigation layout anchors (central suspect card + surrounding radial clues)
	anchors := [][2]float64{
		{0.00, 0.05},
		{-0.46, 0.26},
		{0.46, 0.24},
		{-0.44, -0.22},
		{0.44, -0.20},
		{-0.18, 0.30},
		{0.22, 0.28},
		{-0.20, -0.26},
		{0.18, -0.26},
		{-0.58, 0.02},
		{0.58, 0.02},
		{-0.32, 0.06},
		{0.32, 0.04},
		{-0.02, 0.34},
		{0.00, -0.32},
		{-0.54, -0.30},
	}

	for i := 0; i < opts.Notes; i++ {
		ax := anchors[i%len(anchors)][0] + rng.rangeF(-0.028, 0.028)
		ay := anchors[i%len(anchors)][1] + rng.rangeF(-0.025, 0.025)
		ax = math.Max(-usableW*0.48, math.Min(usableW*0.48, ax))
		ay = math.Max(-usableH*0.46, math.Min(usableH*0.46, ay))
		roll := rng.rangeF(-0.14, 0.14)

		isPolaroid := i%2 == 0
		cardW := 0.135
		cardH := 0.165
		if !isPolaroid {
			// Newspaper clipping / evidence sheet
			cardW = 0.175
			cardH = 0.125
		}
		if i == 0 {
			// Central prime-suspect Polaroid is slightly larger
			cardW = 0.165
			cardH = 0.200
		}

		zCard := zCork + 0.003 + float64(i%3)*0.0012
		// Cream paper backing
		pl.addTiltedBoxLocal(&m.notesWarm, ax, ay, zCard, cardW*0.5, cardH*0.5, 0.0022, roll)

		if isPolaroid {
			// Recessed dark crime-scene photo inset inside the Polaroid border
			cr, sr := math.Cos(roll), math.Sin(roll)
			r := pl.right.mul(cr).add(pl.up.mul(sr))
			u := pl.right.mul(-sr).add(pl.up.mul(cr))
			photoCenter := pl.at(ax, ay, zCard+0.0024).add(u.mul(cardH * 0.08))
			m.rubber.addOrientedBox(photoCenter, r, u, pl.fwd, cardW*0.41, cardH*0.36, 0.0010)
		} else {
			// Red headline bar + column lines on newspaper clipping
			cr, sr := math.Cos(roll), math.Sin(roll)
			r := pl.right.mul(cr).add(pl.up.mul(sr))
			u := pl.right.mul(-sr).add(pl.up.mul(cr))
			headCenter := pl.at(ax, ay, zCard+0.0024).add(u.mul(cardH * 0.30))
			m.notesAccent.addOrientedBox(headCenter, r, u, pl.fwd, cardW*0.38, 0.009, 0.0009)
			for row := 0; row < 3; row++ {
				lineCenter := pl.at(ax, ay, zCard+0.0024).add(u.mul(cardH * (0.08 - float64(row)*0.16)))
				m.rubber.addOrientedBox(lineCenter, r, u, pl.fwd, cardW*0.36, 0.004, 0.0008)
			}
		}

		// Pushpin near top center of card
		pinX := ax - math.Sin(roll)*(cardH*0.40)
		pinY := ay + math.Cos(roll)*(cardH*0.40)
		mwbdAddPushpin(m, pl, pinX, pinY, zCard+0.002, i%3 == 0)
		pins = append(pins, pinPt{x: pinX, y: pinY})
	}

	// Criss-crossing taut crimson conspiracy yarn strings
	if opts.Strings && len(pins) >= 2 {
		zStr := zCork + 0.017
		// Connect central hub (pin 0) to outer clues
		for i := 1; i < len(pins); i++ {
			p0 := pl.at(pins[0].x, pins[0].y, zStr)
			p1 := pl.at(pins[i].x, pins[i].y, zStr)
			m.stringWeb.addCylinder(p0, p1, 0.0026, 0.0026, 6, false, false)
		}
		// Connect ring cross-links between neighboring clues
		for i := 1; i < len(pins)-1; i++ {
			if i%2 == 1 || len(pins) <= 5 {
				p0 := pl.at(pins[i].x, pins[i].y, zStr+0.0015)
				p1 := pl.at(pins[i+1].x, pins[i+1].y, zStr+0.0015)
				m.stringWeb.addCylinder(p0, p1, 0.0024, 0.0024, 6, false, false)
			}
		}
		if len(pins) >= 4 {
			p0 := pl.at(pins[1].x, pins[1].y, zStr+0.0025)
			p1 := pl.at(pins[len(pins)-1].x, pins[len(pins)-1].y, zStr+0.0025)
			m.stringWeb.addCylinder(p0, p1, 0.0024, 0.0024, 6, false, false)
		}
	}
}

// mwbdBuildChalkboard builds a traditional dark-green slate chalkboard in oak frame on an A-frame wooden easel.
func mwbdBuildChalkboard(m *mwbdMeshes, opts mwbdOptions, rng *mwbdRNG) {
	tiltRad := 9.5 * math.Pi / 180.0
	apexY := 1.84
	apexZ := -0.08
	frontFootX := 0.44
	frontFootZ := apexZ + apexY*math.Tan(tiltRad)

	// Two front splayed oak easel legs
	for _, sx := range []float64{-1, 1} {
		foot := mwbdV3(sx*frontFootX, 0.012, frontFootZ)
		top := mwbdV3(sx*0.13, apexY, apexZ)
		legDir := top.sub(foot).norm()
		legMid := foot.add(top).mul(0.5)
		legLen := top.sub(foot).len()
		side := legDir.cross(mwbdV3(0, 0, 1)).norm()
		fwd := side.cross(legDir).norm()
		m.frame.addOrientedBox(legMid, side, legDir, fwd, 0.022, legLen*0.5, 0.022)
		// Rubber foot pad at bottom
		m.rubber.addBox(foot.x-0.024, 0.0, foot.z-0.024, foot.x+0.024, 0.016, foot.z+0.024)
	}

	// Top wooden header bar & brass apex hinge
	m.frame.addBox(-0.16, apexY-0.04, apexZ-0.026, 0.16, apexY+0.02, apexZ+0.026)
	m.hardware.addCylinder(mwbdV3(-0.07, apexY-0.01, apexZ-0.028), mwbdV3(0.07, apexY-0.01, apexZ-0.028), 0.012, 0.012, 10, true, true)

	// Rear hinged support leg
	rearFoot := mwbdV3(0, 0.012, -0.66)
	rearTop := mwbdV3(0, apexY-0.01, apexZ-0.032)
	rDir := rearTop.sub(rearFoot).norm()
	rMid := rearFoot.add(rearTop).mul(0.5)
	rLen := rearTop.sub(rearFoot).len()
	rSide := mwbdV3(1, 0, 0)
	rFwd := rSide.cross(rDir).norm()
	m.frame.addOrientedBox(rMid, rSide, rDir, rFwd, 0.022, rLen*0.5, 0.022)
	m.rubber.addBox(-0.024, 0.0, rearFoot.z-0.024, 0.024, 0.016, rearFoot.z+0.024)

	// Folding metal stabilizer chain/strut between front crossbar and rear leg
	braceY := 0.56
	braceFrontZ := apexZ + (apexY-braceY)*math.Tan(tiltRad)
	braceRearZ := -0.66 + (braceY/apexY)*(apexZ+0.66)
	m.frame.addBox(-0.34, braceY-0.018, braceFrontZ-0.018, 0.34, braceY+0.018, braceFrontZ+0.018)
	m.hardware.addCylinder(mwbdV3(0, braceY, braceFrontZ-0.01), mwbdV3(0, braceY, braceRearZ+0.01), 0.006, 0.006, 8, true, true)

	// Chalkboard resting on tilted front easel plane
	boardW := 1.18
	boardH := 0.86
	boardD := 0.036
	boardCenterY := 1.24
	boardCenterZ := apexZ + (apexY-boardCenterY)*math.Tan(tiltRad) + 0.044
	pl := mwbdMakePlane(mwbdV3(0, boardCenterY, boardCenterZ), tiltRad)

	// Easel wooden support ledge directly beneath chalkboard
	pl.addBoxLocal(&m.frame, 0, -boardH*0.5-0.026, 0.012, boardW*0.52, 0.018, 0.044)

	// Oak chalkboard frame & dark-green slate panel
	mwbdAddFrame(m, pl, boardW-0.08, boardH-0.08, 0.048, boardD, false)
	pl.addBoxLocal(&m.surface, 0, 0, 0, (boardW-0.08)*0.5, (boardH-0.08)*0.5, boardD*0.32)

	// Subtle chalk lesson equations / geometric diagram on the slate
	zFace := boardD*0.32 + 0.0014
	for row := 0; row < 3; row++ {
		ly := 0.24 - float64(row)*0.11
		pl.addBoxLocal(&m.markers, -0.22, ly, zFace, 0.22-float64(row)*0.03, 0.004, 0.0010)
	}
	// Chalk triangle diagram on right half
	pA := pl.at(0.14, -0.06, zFace)
	pB := pl.at(0.38, -0.06, zFace)
	pC := pl.at(0.26, 0.18, zFace)
	m.markers.addCylinder(pA, pB, 0.0032, 0.0032, 6, false, false)
	m.markers.addCylinder(pB, pC, 0.0032, 0.0032, 6, false, false)
	m.markers.addCylinder(pC, pA, 0.0032, 0.0032, 6, false, false)

	// Chalk tray & chalk sticks + wooden eraser
	mwbdAddMarkerTray(m, pl, boardW*0.78, -boardH*0.5-0.004, boardD*0.5, 0.060, &m.frame)
	if opts.Markers {
		mwbdAddTrayMarkers(m, pl, -boardH*0.5-0.004, boardD*0.5, 0.060, true, rng)
	}

	// Optional pinned classroom handouts / flashcards
	if opts.Notes > 0 {
		mwbdAddStickyNotes(m, pl, opts.Notes, boardW-0.18, boardH-0.18, zFace+0.0014, rng)
	}
}

// mwbdBuildHeist builds a tactical planning room magnetic whiteboard with vault blueprint, red targets, timeline notes, and tactical strings.
func mwbdBuildHeist(m *mwbdMeshes, opts mwbdOptions, rng *mwbdRNG) {
	boardW := 1.66
	boardH := 1.08
	boardY := 1.38
	boardD := 0.040
	postX := boardW*0.5 + 0.058
	baseY := 0.090

	// Heavy-duty industrial rolling steel stand
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mwbdAddCaster(m, sx*postX, baseY, sz*0.30)
		}
		m.frame.addBox(sx*postX-0.028, baseY, -0.34, sx*postX+0.028, baseY+0.042, 0.34)
		m.frame.addBox(sx*postX-0.024, baseY+0.042, -0.024, sx*postX+0.024, boardY+boardH*0.5+0.03, 0.024)
		// Industrial corner gussets
		m.hardware.addOrientedBox(mwbdV3(sx*postX, baseY+0.13, 0.11), mwbdV3(1, 0, 0), mwbdV3(0, 0.707, 0.707), mwbdV3(0, -0.707, 0.707), 0.018, 0.018, 0.13)
		m.hardware.addOrientedBox(mwbdV3(sx*postX, baseY+0.13, -0.11), mwbdV3(1, 0, 0), mwbdV3(0, 0.707, -0.707), mwbdV3(0, 0.707, 0.707), 0.018, 0.018, 0.13)
	}
	// Dual lower equipment crossbars
	m.frame.addBox(-postX+0.024, 0.28, -0.020, postX-0.024, 0.32, 0.020)
	m.frame.addBox(-postX+0.024, 0.56, -0.018, postX-0.024, 0.59, 0.018)

	// Board frame & magnetic surface
	pl := mwbdMakePlane(mwbdV3(0, boardY, 0), 0)
	mwbdAddFrame(m, pl, boardW-0.05, boardH-0.05, 0.036, boardD, true)
	pl.addBoxLocal(&m.surface, 0, 0, 0, (boardW-0.05)*0.5, (boardH-0.05)*0.5, boardD*0.34)

	zFace := boardD*0.34 + 0.0018

	// Blue architectural vault floorplan pinned on left-center
	bpX, bpY := -0.26, 0.02
	bpW, bpH := 0.86, 0.62
	pl.addBoxLocal(&m.notesCool, bpX, bpY, zFace+0.001, bpW*0.5, bpH*0.5, 0.0020)
	// 4 magnetic corner pins holding the blueprint
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			mwbdAddPushpin(m, pl, bpX+sx*(bpW*0.44), bpY+sy*(bpH*0.42), zFace+0.003, false)
		}
	}

	// Crisp white architectural floorplan walls & vault chamber lines on the blueprint
	zPlan := zFace + 0.0042
	mwbdAddDiagramRect(&m.markers, pl, bpX, bpY, zPlan, bpW*0.86, bpH*0.82, 0.008)
	// Inner vault room
	mwbdAddDiagramRect(&m.markers, pl, bpX+0.08, bpY+0.04, zPlan, 0.32, 0.26, 0.009)
	// Security corridor partitions
	pl.addBoxLocal(&m.markers, bpX-0.18, bpY+0.02, zPlan, 0.004, 0.24, 0.0010)
	pl.addBoxLocal(&m.markers, bpX-0.04, bpY-0.14, zPlan, 0.28, 0.004, 0.0010)

	// Red target markers pinned onto the vault blueprint
	targets := [][2]float64{
		{bpX + 0.08, bpY + 0.04}, // main vault lock
		{bpX - 0.26, bpY + 0.16}, // security camera / entry
		{bpX - 0.22, bpY - 0.16}, // extraction tunnel
	}
	for _, t := range targets {
		// Red target disc & pushpin
		m.notesAccent.addCylinder(pl.at(t[0], t[1], zPlan), pl.at(t[0], t[1], zPlan+0.004), 0.022, 0.022, 14, false, true)
		mwbdAddPushpin(m, pl, t[0], t[1], zPlan+0.003, true)
	}

	// Tactical timeline sticky notes on right side of board
	notePins := make([][2]float64, 0, opts.Notes)
	for i := 0; i < opts.Notes; i++ {
		col := i % 2
		row := i / 2
		nx := 0.34 + float64(col)*0.22 + rng.rangeF(-0.012, 0.012)
		ny := 0.34 - float64(row)*0.115 + rng.rangeF(-0.010, 0.010)
		if ny < -0.38 {
			// Overflow notes along top margin above blueprint
			ov := i - 12
			nx = -0.58 + float64(ov)*0.20
			ny = 0.41
		}
		roll := rng.rangeF(-0.07, 0.07)
		sub := &m.notesWarm
		if i%3 == 2 {
			sub = &m.notesAccent
		}
		pl.addTiltedBoxLocal(sub, nx, ny, zFace+0.002, 0.072, 0.046, 0.0018, roll)
		mwbdAddPushpin(m, pl, nx, ny+0.032, zFace+0.003, i%2 == 0)
		notePins = append(notePins, [2]float64{nx, ny + 0.032})
	}

	// Tactical red strings linking blueprint targets to timeline notes
	if opts.Strings && len(notePins) > 0 {
		zStr := zFace + 0.017
		limit := len(notePins)
		if limit > 6 {
			limit = 6
		}
		for i := 0; i < limit; i++ {
			t := targets[i%len(targets)]
			n := notePins[i]
			m.stringWeb.addCylinder(pl.at(t[0], t[1], zStr), pl.at(n[0], n[1], zStr), 0.0025, 0.0025, 6, false, false)
		}
		// Connect targets in sequence (infiltration route)
		for i := 0; i < len(targets)-1; i++ {
			m.stringWeb.addCylinder(
				pl.at(targets[i][0], targets[i][1], zStr+0.001),
				pl.at(targets[i+1][0], targets[i+1][1], zStr+0.001),
				0.0028, 0.0028, 6, false, false,
			)
		}
	}

	// Full-length tactical marker tray
	mwbdAddMarkerTray(m, pl, boardW*0.88, -boardH*0.5-0.006, boardD*0.5, 0.072, &m.frame)
	if opts.Markers {
		mwbdAddTrayMarkers(m, pl, -boardH*0.5-0.006, boardD*0.5, 0.072, false, rng)
	}
}

// mwbdBuildFlipchart builds a conference-room tripod presentation easel holding a thick flip-over paper pad.
func mwbdBuildFlipchart(m *mwbdMeshes, opts mwbdOptions, rng *mwbdRNG) {
	tiltRad := 8.5 * math.Pi / 180.0
	yokeY := 0.96
	yokeZ := -0.02

	// Tripod telescoping legs (2 front, 1 rear) grounded at y=0
	legs := []mwbdVec3{
		mwbdV3(-0.38, 0.016, 0.34),
		mwbdV3(0.38, 0.016, 0.34),
		mwbdV3(0.00, 0.016, -0.46),
	}
	for i, foot := range legs {
		top := mwbdV3(foot.x*0.26, yokeY, yokeZ)
		mid := foot.add(top).mul(0.5)
		// Upper thicker tube
		m.frame.addCylinder(mid, top, 0.014, 0.015, 12, true, true)
		// Lower telescoping thinner tube
		m.hardware.addCylinder(foot, mid, 0.011, 0.012, 12, true, true)
		// Telescoping lock collar
		m.rubber.addCylinder(mid.sub(top.sub(foot).norm().mul(0.022)), mid.add(top.sub(foot).norm().mul(0.022)), 0.018, 0.018, 12, true, true)
		// Rubber foot cap grounded at y=0
		m.rubber.addCylinder(mwbdV3(foot.x, 0.0, foot.z), mwbdV3(foot.x, 0.028, foot.z), 0.020, 0.016, 12, true, true)
		_ = i
	}
	// Central tripod yoke housing
	m.hardware.addBox(-0.14, yokeY-0.03, yokeZ-0.04, 0.14, yokeY+0.04, yokeZ+0.04)

	// Backing board tilted back cleanly
	boardW := 0.74
	boardH := 1.00
	boardD := 0.022
	boardCenterY := 1.38
	boardCenterZ := yokeZ + 0.06
	pl := mwbdMakePlane(mwbdV3(0, boardCenterY, boardCenterZ), tiltRad)

	// Aluminum trim frame & rigid backing board
	mwbdAddFrame(m, pl, boardW-0.03, boardH-0.03, 0.020, boardD, true)
	pl.addBoxLocal(&m.frame, 0, 0, -0.002, (boardW-0.03)*0.5, (boardH-0.03)*0.5, 0.007)

	// Thick stacked flip-over paper pad (layered pad slab + slightly stepped front sheet)
	padW := 0.66
	padH := 0.86
	padZ := boardD*0.5 + 0.011
	pl.addBoxLocal(&m.surface, 0, -0.018, padZ, padW*0.5, padH*0.5, 0.011)
	// Slightly curled/stepped top sheet lip at bottom edge
	pl.addBoxLocal(&m.surface, 0, -0.018-padH*0.46, padZ+0.013, padW*0.495, 0.035, 0.0022)

	// Hinged top metal paper clamping bar with two thumbscrews
	clampY := padH*0.5 - 0.002
	pl.addBoxLocal(&m.hardware, 0, clampY, padZ+0.015, padW*0.51, 0.024, 0.009)
	for _, sx := range []float64{-0.22, 0.22} {
		m.rubber.addCylinder(
			pl.at(sx, clampY, padZ+0.022),
			pl.at(sx, clampY, padZ+0.040),
			0.013, 0.011, 10, true, true,
		)
	}

	// Bold presentation chart sketch on front paper sheet
	zSheet := padZ + 0.0125
	// Title underline
	pl.addBoxLocal(&m.notesAccent, -0.04, 0.30, zSheet, 0.22, 0.008, 0.0010)
	// 3 bullet rows
	for i := 0; i < 3; i++ {
		by := 0.19 - float64(i)*0.075
		pl.addBoxLocal(&m.notesAccent, -0.24, by, zSheet, 0.012, 0.012, 0.0010)
		pl.addBoxLocal(&m.rubber, -0.02, by, zSheet, 0.18-float64(i%2)*0.04, 0.006, 0.0010)
	}
	// Ascending bar chart at bottom
	for i := 0; i < 4; i++ {
		bx := -0.18 + float64(i)*0.115
		bh := 0.08 + float64(i)*0.045
		pl.addBoxLocal(&m.notesCool, bx, -0.28+bh*0.5, zSheet, 0.032, bh*0.5, 0.0010)
	}

	// Narrow clip-on marker tray at bottom edge
	mwbdAddMarkerTray(m, pl, boardW*0.80, -boardH*0.5-0.004, boardD*0.5, 0.056, &m.hardware)
	if opts.Markers {
		mwbdAddTrayMarkers(m, pl, -boardH*0.5-0.004, boardD*0.5, 0.056, false, rng)
	}

	// Optional brainstorming sticky notes on the flipchart pad
	if opts.Notes > 0 {
		mwbdAddStickyNotes(m, pl, opts.Notes, padW-0.10, padH-0.18, zSheet+0.0015, rng)
	}
}

// mwbdBuildSmartboard builds a futuristic frameless glass interactive touchscreen smartboard with glowing cyan UI diagrams.
func mwbdBuildSmartboard(m *mwbdMeshes, opts mwbdOptions, rng *mwbdRNG) {
	screenW := 1.62
	screenH := 0.94
	screenY := 1.38
	screenD := 0.032
	baseY := 0.068

	// Low-profile sculpted stealth rolling base with 4 recessed casters
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mwbdAddCaster(m, sx*0.58, baseY, sz*0.26)
		}
		// Angled sculpted base runners
		m.frame.addBox(sx*0.58-0.036, baseY, -0.32, sx*0.58+0.036, baseY+0.040, 0.32)
	}
	// Central base cross-bridge & dual tapered vertical cantilever columns
	m.frame.addBox(-0.58, baseY+0.006, -0.09, 0.58, baseY+0.042, 0.09)
	for _, sx := range []float64{-0.26, 0.26} {
		m.frame.addBox(sx-0.034, baseY+0.042, -0.048, sx+0.034, screenY+0.12, 0.010)
		// Subtle vertical cyan accent trim strip along front of column
		m.emissive.addBox(sx-0.005, baseY+0.14, 0.010, sx+0.005, screenY-screenH*0.5-0.04, 0.014)
	}
	// Rear compute module housing behind display
	m.hardware.addBox(-0.42, screenY-0.22, -0.085, 0.42, screenY+0.22, -screenD*0.5)

	// Ultra-thin metallic edge bezel & glossy dark-tinted interactive glass panel
	pl := mwbdMakePlane(mwbdV3(0, screenY, 0.026), 0)
	mwbdAddFrame(m, pl, screenW-0.018, screenH-0.018, 0.014, screenD, false)
	pl.addBoxLocal(&m.surface, 0, 0, 0.002, (screenW-0.018)*0.5, (screenH-0.018)*0.5, screenD*0.42)

	// Top integrated conferencing camera / depth sensor bar
	pl.addBoxLocal(&m.hardware, 0, screenH*0.5+0.022, 0.004, 0.14, 0.016, 0.018)
	pl.addBoxLocal(&m.emissive, 0, screenH*0.5+0.022, 0.023, 0.010, 0.005, 0.002)

	// Glowing cyan holographic UI diagrams on the glass surface
	zUI := screenD*0.42 + 0.0045
	// Top HUD header bar
	pl.addBoxLocal(&m.emissive, 0, screenH*0.5-0.048, zUI, screenW*0.44, 0.004, 0.0012)
	// Node-graph topology on left-center
	nodes := [][2]float64{
		{-0.46, 0.16},
		{-0.18, 0.24},
		{-0.06, -0.02},
		{-0.36, -0.14},
		{0.16, 0.14},
	}
	for _, nd := range nodes {
		m.emissive.addCylinder(pl.at(nd[0], nd[1], zUI), pl.at(nd[0], nd[1], zUI+0.003), 0.028, 0.028, 16, false, true)
	}
	edges := [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {1, 4}, {2, 4}}
	for _, e := range edges {
		p0 := pl.at(nodes[e[0]][0], nodes[e[0]][1], zUI+0.001)
		p1 := pl.at(nodes[e[1]][0], nodes[e[1]][1], zUI+0.001)
		m.emissive.addCylinder(p0, p1, 0.0035, 0.0035, 6, false, false)
	}
	// Right-side telemetry panel frame & bars
	mwbdAddDiagramRect(&m.emissive, pl, 0.48, 0.08, zUI, 0.42, 0.44, 0.006)
	for i := 0; i < 5; i++ {
		bx := 0.34 + float64(i)*0.07
		bh := 0.08 + float64((i*2+1)%4)*0.065
		pl.addBoxLocal(&m.emissive, bx, -0.10+bh*0.5, zUI, 0.018, bh*0.5, 0.0012)
	}
	// Bottom interactive dock icons
	for i := -3; i <= 3; i++ {
		pl.addBoxLocal(&m.emissive, float64(i)*0.072, -screenH*0.5+0.062, zUI, 0.020, 0.020, 0.0012)
	}

	// Magnetic digital stylus dock & active styluses
	if opts.Markers {
		dockY := -screenH*0.5 - 0.014
		pl.addBoxLocal(&m.hardware, 0, dockY, 0.022, 0.34, 0.010, 0.024)
		for _, sx := range []float64{-0.16, 0.04} {
			p0 := pl.at(sx-0.065, dockY+0.014, 0.024)
			p1 := pl.at(sx+0.055, dockY+0.014, 0.024)
			pTip := pl.at(sx+0.072, dockY+0.014, 0.024)
			m.rubber.addCylinder(p0, p1, 0.006, 0.006, 10, true, true)
			m.emissive.addCylinder(p1, pTip, 0.0055, 0.0018, 10, false, true)
		}
		// Circular smart eraser puck
		m.hardware.addCylinder(pl.at(0.22, dockY+0.008, 0.024), pl.at(0.22, dockY+0.024, 0.024), 0.024, 0.022, 14, true, true)
	}

	// Optional digital sticky-note widgets along lower-left glass
	if opts.Notes > 0 {
		mwbdAddStickyNotes(m, pl, opts.Notes, screenW-0.18, screenH-0.22, zUI+0.0016, rng)
	}
}

func mwbdFrameMaterial(finish string) scenemodel.Material {
	switch finish {
	case "oak":
		return scenemodel.Material{
			Name:      "whiteboard_frame",
			BaseColor: math3d.Vec4{X: 0.66, Y: 0.47, Z: 0.28, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.02,
		}
	case "black":
		return scenemodel.Material{
			Name:      "whiteboard_frame",
			BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.55,
		}
	case "cork":
		return scenemodel.Material{
			Name:      "whiteboard_frame",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.28, Z: 0.17, W: 1.0},
			Roughness: 0.68,
			Metallic:  0.02,
		}
	case "scifi":
		return scenemodel.Material{
			Name:      "whiteboard_frame",
			BaseColor: math3d.Vec4{X: 0.23, Y: 0.26, Z: 0.31, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.86,
		}
	default: // aluminum
		return scenemodel.Material{
			Name:      "whiteboard_frame",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.82,
		}
	}
}

func mwbdSurfaceMaterial(preset string) scenemodel.Material {
	switch preset {
	case "detective":
		return scenemodel.Material{
			Name:      "whiteboard_surface",
			BaseColor: math3d.Vec4{X: 0.71, Y: 0.52, Z: 0.32, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.0,
		}
	case "chalkboard":
		return scenemodel.Material{
			Name:      "whiteboard_surface",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.24, Z: 0.18, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.02,
		}
	case "heist":
		return scenemodel.Material{
			Name:      "whiteboard_surface",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.12,
		}
	case "flipchart":
		return scenemodel.Material{
			Name:      "whiteboard_surface",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.95, Z: 0.91, W: 1.0},
			Roughness: 0.85,
			Metallic:  0.0,
		}
	case "smartboard":
		return scenemodel.Material{
			Name:      "whiteboard_surface",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.11, Z: 0.14, W: 1.0},
			Roughness: 0.08,
			Metallic:  0.15,
		}
	default: // rolling
		return scenemodel.Material{
			Name:      "whiteboard_surface",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.97, Z: 0.98, W: 1.0},
			Roughness: 0.12,
			Metallic:  0.02,
		}
	}
}

func mwbdBuildScene(opts mwbdOptions) (*scenemodel.Built, mwbdReport, error) {
	if !mwbdValidPreset(opts.Preset) {
		return nil, mwbdReport{}, fmt.Errorf("gen mesh whiteboard: unknown style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mwbdReport{}, fmt.Errorf("gen mesh whiteboard: invalid scale %v", opts.Scale)
	}
	if opts.Notes < 0 || opts.Notes > mwbdMaxNotes {
		return nil, mwbdReport{}, fmt.Errorf("gen mesh whiteboard: notes out of range: %d", opts.Notes)
	}

	finish := opts.Finish
	if finish == "" {
		finish = mwbdDefaultFinishForPreset(opts.Preset)
	}
	if !mwbdValidFinish(finish) {
		return nil, mwbdReport{}, fmt.Errorf("gen mesh whiteboard: unknown finish %q", finish)
	}

	rng := mwbdNewRNG(opts.Seed)
	var meshes mwbdMeshes

	switch opts.Preset {
	case "rolling":
		mwbdBuildRolling(&meshes, opts, rng)
	case "detective":
		mwbdBuildDetective(&meshes, opts, rng)
	case "chalkboard":
		mwbdBuildChalkboard(&meshes, opts, rng)
	case "heist":
		mwbdBuildHeist(&meshes, opts, rng)
	case "flipchart":
		mwbdBuildFlipchart(&meshes, opts, rng)
	case "smartboard":
		mwbdBuildSmartboard(&meshes, opts, rng)
	}

	hardwareMat := scenemodel.Material{
		Name:      "whiteboard_hardware",
		BaseColor: math3d.Vec4{X: 0.68, Y: 0.70, Z: 0.74, W: 1.0},
		Roughness: 0.28,
		Metallic:  0.86,
	}
	if opts.Preset == "detective" || opts.Preset == "chalkboard" {
		// Warm brass pushpins / hinges
		hardwareMat.BaseColor = math3d.Vec4{X: 0.80, Y: 0.64, Z: 0.28, W: 1.0}
	}

	notesWarmMat := scenemodel.Material{
		Name:      "whiteboard_notes_warm",
		BaseColor: math3d.Vec4{X: 0.96, Y: 0.86, Z: 0.42, W: 1.0},
		Roughness: 0.78,
		Metallic:  0.0,
	}
	if opts.Preset == "detective" {
		// Polaroid paper & aged newsprint cream
		notesWarmMat.BaseColor = math3d.Vec4{X: 0.94, Y: 0.91, Z: 0.85, W: 1.0}
	}

	notesCoolMat := scenemodel.Material{
		Name:      "whiteboard_notes_cool",
		BaseColor: math3d.Vec4{X: 0.43, Y: 0.78, Z: 0.91, W: 1.0},
		Roughness: 0.76,
		Metallic:  0.0,
	}
	if opts.Preset == "heist" {
		// Architectural blueprint blue
		notesCoolMat.BaseColor = math3d.Vec4{X: 0.14, Y: 0.33, Z: 0.56, W: 1.0}
		notesCoolMat.Roughness = 0.82
	}

	type mwbdPartCandidate struct {
		sub *mwbdSubmesh
		mat scenemodel.Material
	}
	candidates := []mwbdPartCandidate{
		{sub: &meshes.frame, mat: mwbdFrameMaterial(finish)},
		{sub: &meshes.hardware, mat: hardwareMat},
		{
			sub: &meshes.rubber,
			mat: scenemodel.Material{
				Name:      "whiteboard_rubber",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{sub: &meshes.surface, mat: mwbdSurfaceMaterial(opts.Preset)},
		{sub: &meshes.notesWarm, mat: notesWarmMat},
		{sub: &meshes.notesCool, mat: notesCoolMat},
		{
			sub: &meshes.notesAccent,
			mat: scenemodel.Material{
				Name:      "whiteboard_notes_accent",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.28, Z: 0.28, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.0,
			},
		},
		{
			sub: &meshes.stringWeb,
			mat: scenemodel.Material{
				Name:      "whiteboard_string",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.10, Z: 0.12, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.0,
			},
		},
		{
			sub: &meshes.markers,
			mat: scenemodel.Material{
				Name:      "whiteboard_markers",
				BaseColor: math3d.Vec4{X: 0.93, Y: 0.94, Z: 0.95, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.04,
			},
		},
		{
			sub: &meshes.emissive,
			mat: scenemodel.Material{
				Name:      "whiteboard_emissive",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.91, Z: 1.0, W: 1.0},
				Emissive:  math3d.Vec3{X: 0.22, Y: 1.25, Z: 1.55},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	// Find global minimum Y before scaling and grounding so every style sits cleanly on y=0.
	minY := math.Inf(1)
	for _, c := range candidates {
		for _, v := range c.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}

	sc := float32(opts.Scale)
	yOff := float32(minY)
	parts := make([]scenemodel.Part, 0, len(candidates))
	hasEmissive := false

	for _, c := range candidates {
		if len(c.sub.positions) == 0 {
			continue
		}
		for i := range c.sub.positions {
			p := c.sub.positions[i]
			c.sub.positions[i] = math3d.Vec3{
				X: p.X * sc,
				Y: (p.Y - yOff) * sc,
				Z: p.Z * sc,
			}
		}
		if c.mat.Emissive.X > 0 || c.mat.Emissive.Y > 0 || c.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: c.sub.positions,
				Normals:   c.sub.normals,
				UVs:       c.sub.uvs,
				Indices:   c.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   c.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("whiteboard")
	if err := root.AddChild(node); err != nil {
		return nil, mwbdReport{}, fmt.Errorf("gen mesh whiteboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"whiteboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "whiteboard",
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

	rep := mwbdReport{
		Preset:      opts.Preset,
		Finish:      finish,
		Scale:       opts.Scale,
		Notes:       opts.Notes,
		Strings:     opts.Strings,
		Markers:     opts.Markers,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mwbdCleanVec3(bMin),
		BoundsMax:   mwbdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwbdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mwbdWriteGLB(outPath string, opts mwbdOptions) (mwbdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwbdReport{}, errors.New("gen mesh whiteboard: output path is required")
	}

	built, rep, err := mwbdBuildScene(opts)
	if err != nil {
		return mwbdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwbdReport{}, fmt.Errorf("gen mesh whiteboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwbdReport{}, fmt.Errorf("gen mesh whiteboard: mkdir: %w", err)
	}
	if err := mwbdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwbdReport{}, fmt.Errorf("gen mesh whiteboard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwbdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwhiteboard-*.tmp")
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
