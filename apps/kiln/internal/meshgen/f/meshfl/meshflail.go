package meshfl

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mflxDefaultPreset = "knight"
	mflxDefaultFinish = "iron"
	mflxDefaultScale  = 1.0
	mflxDefaultHeads  = 1
	mflxDefaultLinks  = 8
	mflxDefaultSpikes = 14
	mflxDefaultSeed   = int64(1)

	mflxMinHeads  = 1
	mflxMaxHeads  = 3
	mflxMinLinks  = 4
	mflxMaxLinks  = 14
	mflxMinSpikes = 6
	mflxMaxSpikes = 24
)

var MeshflailCommand = &clikit.Command{
	Name:    "meshflail",
	Summary: "Generate procedural medieval war flail, triple-headed flail, two-handed grain flail, gothic censer flail, meteor hammer, and armory display GLBs",
	Define:  mflxDefine,
}

type mflxOptions struct {
	Preset string
	Finish string
	Scale  float64
	Heads  int
	Links  int
	Spikes int
	Seed   int64
}

type mflxReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Heads     int        `json:"heads"`
	Links     int        `json:"links"`
	Spikes    int        `json:"spikes"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mflxResult struct {
	clikit.Result
	mflxReport
}

func mflxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		heads   int
		links   int
		spikes  int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mflxDefaultPreset, "flail `style`: knight, triple, twohand, gothic, meteor, or display")
	fs.Float64Var(&scale, "scale", mflxDefaultScale, "uniform scale `multiplier` (> 0)")
	fs.IntVar(&heads, "heads", mflxDefaultHeads, "number of chained `heads` (1..3; defaults per style when unset)")
	fs.IntVar(&links, "links", mflxDefaultLinks, "chain `links` per head (4..14; defaults per style when unset)")
	fs.IntVar(&spikes, "spikes", mflxDefaultSpikes, "forged `spikes` per head (6..24; defaults per style when unset)")
	fs.StringVar(&finish, "finish", mflxDefaultFinish, "metal `finish`: iron, steel, gilded, or weathered")
	fs.Int64Var(&seed, "seed", mflxDefaultSeed, "deterministic PRNG `seed` for forged detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh flail takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh flail needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mflxValidPreset(preset) {
			return clikit.Usagef("-style must be knight, triple, twohand, gothic, meteor, or display, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mflxValidFinish(finish) {
			return clikit.Usagef("-finish must be iron, steel, gilded, or weathered, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		var headsSet, linksSet, spikesSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "heads":
				headsSet = true
			case "links":
				linksSet = true
			case "spikes":
				spikesSet = true
			}
		})

		if !headsSet {
			heads = mflxPresetDefaultHeads(preset)
		}
		if heads < mflxMinHeads || heads > mflxMaxHeads {
			return clikit.Usagef("-heads must be in [%d, %d], got %d", mflxMinHeads, mflxMaxHeads, heads)
		}

		if !linksSet {
			links = mflxPresetDefaultLinks(preset)
		}
		if links < mflxMinLinks || links > mflxMaxLinks {
			return clikit.Usagef("-links must be in [%d, %d], got %d", mflxMinLinks, mflxMaxLinks, links)
		}

		if !spikesSet {
			spikes = mflxPresetDefaultSpikes(preset)
		}
		if spikes < mflxMinSpikes || spikes > mflxMaxSpikes {
			return clikit.Usagef("-spikes must be in [%d, %d], got %d", mflxMinSpikes, mflxMaxSpikes, spikes)
		}

		opts := mflxOptions{
			Preset: preset,
			Finish: finish,
			Scale:  scale,
			Heads:  heads,
			Links:  links,
			Spikes: spikes,
			Seed:   seed,
		}

		rep, err := mflxWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mflxResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshflail"},
			mflxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, heads=%d, links=%d, spikes=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Heads, rep.Links, rep.Spikes, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mflxValidPreset(p string) bool {
	switch p {
	case "knight", "triple", "twohand", "gothic", "meteor", "display":
		return true
	default:
		return false
	}
}

func mflxValidFinish(f string) bool {
	switch f {
	case "iron", "steel", "gilded", "weathered":
		return true
	default:
		return false
	}
}

func mflxPresetDefaultHeads(preset string) int {
	switch preset {
	case "triple":
		return 3
	case "meteor":
		return 2
	default:
		return 1
	}
}

func mflxPresetDefaultLinks(preset string) int {
	switch preset {
	case "twohand":
		return 4
	case "meteor":
		return 12
	case "triple", "gothic":
		return 7
	default:
		return 8
	}
}

func mflxPresetDefaultSpikes(preset string) int {
	switch preset {
	case "triple":
		return 10
	case "twohand", "gothic":
		return 12
	case "meteor":
		return 16
	default:
		return 14
	}
}

// mflxRNG is a deterministic splitmix64 PRNG for procedural weapon variation.
type mflxRNG struct {
	state uint64
}

func mflxNewRNG(seed int64) *mflxRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mflxRNG{state: s}
}

func (r *mflxRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mflxRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mflxRNG) signed(amp float64) float64 {
	return (r.float64()*2.0 - 1.0) * amp
}

// mflxVec3 is a float64 3D vector for clean intermediate geometry math.
type mflxVec3 struct {
	x, y, z float64
}

func mflxV(x, y, z float64) mflxVec3 { return mflxVec3{x: x, y: y, z: z} }

func (v mflxVec3) add(o mflxVec3) mflxVec3 { return mflxVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mflxVec3) sub(o mflxVec3) mflxVec3 { return mflxVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mflxVec3) mul(s float64) mflxVec3  { return mflxVec3{v.x * s, v.y * s, v.z * s} }
func (v mflxVec3) dot(o mflxVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mflxVec3) len() float64            { return math.Sqrt(v.dot(v)) }

func (v mflxVec3) cross(o mflxVec3) mflxVec3 {
	return mflxVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mflxVec3) norm() mflxVec3 {
	l := v.len()
	if l < 1e-12 {
		return mflxVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}

func (v mflxVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// mflxBasis builds an orthonormal frame (right, forward, up) from an axis up vector.
func mflxBasis(up mflxVec3) (mflxVec3, mflxVec3, mflxVec3) {
	u := up.norm()
	ref := mflxV(1, 0, 0)
	if math.Abs(u.dot(ref)) > 0.9 {
		ref = mflxV(0, 0, 1)
	}
	right := ref.cross(u).norm()
	forward := u.cross(right).norm()
	return right, forward, u
}

type mflxSubmesh struct {
	name      string
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mflxSubmesh) addVert(p, n mflxVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p.to32())
	s.normals = append(s.normals, n.norm().to32())
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mflxSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mflxSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

type mflxSlots struct {
	head     *mflxSubmesh
	chain    *mflxSubmesh
	haft     *mflxSubmesh
	grip     *mflxSubmesh
	fittings *mflxSubmesh
}

func mflxNewSlots() *mflxSlots {
	return &mflxSlots{
		head:     &mflxSubmesh{name: "flail_head"},
		chain:    &mflxSubmesh{name: "flail_chain"},
		haft:     &mflxSubmesh{name: "flail_haft"},
		grip:     &mflxSubmesh{name: "flail_grip"},
		fittings: &mflxSubmesh{name: "flail_fittings"},
	}
}

func (sl *mflxSlots) all() []*mflxSubmesh {
	return []*mflxSubmesh{sl.head, sl.chain, sl.haft, sl.grip, sl.fittings}
}

// mflxAddCylinder appends a tapered cylinder or frustum between p0 and p1.
func mflxAddCylinder(s *mflxSubmesh, p0, p1 mflxVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-8 {
		return
	}
	right, forward, up := mflxBasis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := right.mul(ca).add(forward.mul(sa))
		n := radial.add(up.mul(slope)).norm()
		ring0[i] = s.addVert(p0.add(radial.mul(r0)), n, u, 0)
		ring1[i] = s.addVert(p1.add(radial.mul(r1)), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		nBot := up.mul(-1)
		center := s.addVert(p0, nBot, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.mul(ca).add(forward.mul(sa))
			capRing[i] = s.addVert(p0.add(radial.mul(r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, capRing[i+1], capRing[i])
		}
	}

	if cap1 && r1 > 1e-7 {
		nTop := up
		center := s.addVert(p1, nTop, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.mul(ca).add(forward.mul(sa))
			capRing[i] = s.addVert(p1.add(radial.mul(r1)), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, capRing[i], capRing[i+1])
		}
	}
}

// mflxAddLathe builds a surface of revolution along axis using (height, radius) profile pairs.
func mflxAddLathe(s *mflxSubmesh, origin, axis mflxVec3, profile [][2]float64, segs int, cap0, cap1 bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	right, forward, up := mflxBasis(axis)
	rings := make([][]uint32, len(profile))
	minH, maxH := profile[0][0], profile[len(profile)-1][0]
	span := maxH - minH
	if math.Abs(span) < 1e-8 {
		span = 1.0
	}

	for r := range profile {
		h := profile[r][0]
		rad := profile[r][1]
		var dh, dr float64
		switch {
		case r == 0:
			dh = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		case r == len(profile)-1:
			dh = profile[r][0] - profile[r-1][0]
			dr = profile[r][1] - profile[r-1][1]
		default:
			dh = profile[r+1][0] - profile[r-1][0]
			dr = profile[r+1][1] - profile[r-1][1]
		}
		vCoord := (h - minH) / span
		rings[r] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.mul(ca).add(forward.mul(sa))
			pos := origin.add(up.mul(h)).add(radial.mul(rad))
			n := radial.mul(dh).add(up.mul(-dr)).norm()
			rings[r][i] = s.addVert(pos, n, u, vCoord)
		}
	}
	for r := 0; r < len(profile)-1; r++ {
		for i := 0; i < segs; i++ {
			s.addQuad(rings[r][i], rings[r][i+1], rings[r+1][i+1], rings[r+1][i])
		}
	}

	if cap0 && profile[0][1] > 1e-7 {
		p0 := origin.add(up.mul(profile[0][0]))
		nBot := up.mul(-1)
		c := s.addVert(p0, nBot, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.mul(ca).add(forward.mul(sa))
			ring[i] = s.addVert(p0.add(radial.mul(profile[0][1])), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(c, ring[i+1], ring[i])
		}
	}
	if cap1 && profile[len(profile)-1][1] > 1e-7 {
		last := profile[len(profile)-1]
		p1 := origin.add(up.mul(last[0]))
		nTop := up
		c := s.addVert(p1, nTop, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.mul(ca).add(forward.mul(sa))
			ring[i] = s.addVert(p1.add(radial.mul(last[1])), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(c, ring[i], ring[i+1])
		}
	}
}

// mflxAddSphere appends a UV sphere centered at center.
func mflxAddSphere(s *mflxSubmesh, center mflxVec3, radius float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	rings := make([][]uint32, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := (v - 0.5) * math.Pi
		cPhi, sPhi := math.Cos(phi), math.Sin(phi)
		rings[lat] = make([]uint32, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			nx := cPhi * math.Cos(theta)
			ny := sPhi
			nz := cPhi * math.Sin(theta)
			n := mflxV(nx, ny, nz)
			rings[lat][lon] = s.addVert(center.add(n.mul(radius)), n, u, v)
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := rings[lat][lon]
			b := rings[lat][lon+1]
			c := rings[lat+1][lon+1]
			d := rings[lat+1][lon]
			if lat > 0 {
				s.addTri(a, c, b)
			}
			if lat < latSegs-1 {
				s.addTri(a, d, c)
			}
		}
	}
}

// mflxAddTorus appends a circular torus centered at center whose hole axis is axis.
func mflxAddTorus(s *mflxSubmesh, center, axis mflxVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	right, forward, up := mflxBasis(axis)
	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := right.mul(ct).add(forward.mul(st))
		ringCenter := center.add(radial.mul(majorR))
		rings[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radial.mul(cp).add(up.mul(sp)).norm()
			rings[i][j] = s.addVert(ringCenter.add(n.mul(minorR)), n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			s.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

// mflxAddOvalLink appends a welded oval chain link centered at center, elongated along dir,
// lying in the plane spanned by (dir, widthDir) with hole axis planeNormal.
func mflxAddOvalLink(s *mflxSubmesh, center, dir, planeNormal mflxVec3, halfLen, halfWid, wireR float64, pathSegs, tubeSegs int) {
	if pathSegs < 12 {
		pathSegs = 12
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	d := dir.norm()
	pn := planeNormal.sub(d.mul(planeNormal.dot(d)))
	if pn.len() < 1e-8 {
		_, pn, _ = mflxBasis(d)
	} else {
		pn = pn.norm()
	}
	w := pn.cross(d).norm()

	straightHalf := halfLen - halfWid
	if straightHalf < 0 {
		straightHalf = 0
	}

	// Sample closed stadium curve in the (d, w) plane.
	pts := make([]mflxVec3, pathSegs)
	outward := make([]mflxVec3, pathSegs)
	for i := 0; i < pathSegs; i++ {
		t := float64(i) / float64(pathSegs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Super-ellipse / stadium blend gives clean straight flanks and rounded ends.
		sx := ca * halfWid
		sy := sa * halfWid
		if ca >= 0 {
			sx += straightHalf
		} else {
			sx -= straightHalf
		}
		pts[i] = center.add(d.mul(sx)).add(w.mul(sy))
		outward[i] = d.mul(ca).add(w.mul(sa)).norm()
	}

	rings := make([][]uint32, pathSegs+1)
	for i := 0; i <= pathSegs; i++ {
		idx := i % pathSegs
		u := float64(i) / float64(pathSegs)
		rad := outward[idx]
		p := pts[idx]
		rings[i] = make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			n := rad.mul(math.Cos(phi)).add(pn.mul(math.Sin(phi))).norm()
			rings[i][j] = s.addVert(p.add(n.mul(wireR)), n, u, v)
		}
	}
	for i := 0; i < pathSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			s.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

// mflxAddBox appends an oriented box with crisp per-face normals and UVs.
func mflxAddBox(s *mflxSubmesh, center, right, up, forward mflxVec3, hx, hy, hz float64) {
	r := right.norm()
	u := up.norm()
	f := forward.norm()
	rx := r.mul(hx)
	uy := u.mul(hy)
	fz := f.mul(hz)

	addFace := func(n, c0, c1, c2, c3 mflxVec3) {
		v0 := s.addVert(c0, n, 0, 0)
		v1 := s.addVert(c1, n, 1, 0)
		v2 := s.addVert(c2, n, 1, 1)
		v3 := s.addVert(c3, n, 0, 1)
		s.addQuad(v0, v1, v2, v3)
	}

	p000 := center.sub(rx).sub(uy).sub(fz)
	p100 := center.add(rx).sub(uy).sub(fz)
	p110 := center.add(rx).add(uy).sub(fz)
	p010 := center.sub(rx).add(uy).sub(fz)
	p001 := center.sub(rx).sub(uy).add(fz)
	p101 := center.add(rx).sub(uy).add(fz)
	p111 := center.add(rx).add(uy).add(fz)
	p011 := center.sub(rx).add(uy).add(fz)

	addFace(f, p001, p101, p111, p011)
	addFace(f.mul(-1), p100, p000, p010, p110)
	addFace(r, p101, p100, p110, p111)
	addFace(r.mul(-1), p000, p001, p011, p010)
	addFace(u, p011, p111, p110, p010)
	addFace(u.mul(-1), p000, p100, p101, p001)
}

// mflxAddSpike appends a forged tapered iron spike with a seated base collar.
func mflxAddSpike(s *mflxSubmesh, base, dir mflxVec3, baseR, length float64, sides int) {
	if sides < 4 {
		sides = 4
	}
	d := dir.norm()
	right, forward, up := mflxBasis(d)
	collarH := length * 0.14
	tip := base.add(up.mul(length))

	// Short flanged base collar.
	mflxAddCylinder(s, base.sub(up.mul(baseR*0.25)), base.add(up.mul(collarH)), baseR*1.12, baseR*0.92, sides, false, false)

	// Faceted pyramidal/conical spike tip.
	collarPos := base.add(up.mul(collarH))
	rBase := baseR * 0.92
	for i := 0; i < sides; i++ {
		a0 := (float64(i) / float64(sides)) * 2.0 * math.Pi
		a1 := (float64(i+1) / float64(sides)) * 2.0 * math.Pi
		p0 := collarPos.add(right.mul(math.Cos(a0) * rBase)).add(forward.mul(math.Sin(a0) * rBase))
		p1 := collarPos.add(right.mul(math.Cos(a1) * rBase)).add(forward.mul(math.Sin(a1) * rBase))
		faceN := p1.sub(p0).cross(tip.sub(p0)).norm()
		v0 := s.addVert(p0, faceN, float64(i)/float64(sides), 0)
		v1 := s.addVert(p1, faceN, float64(i+1)/float64(sides), 0)
		vt := s.addVert(tip, faceN, (float64(i)+0.5)/float64(sides), 1)
		s.addTri(v0, v1, vt)
	}
}

// mflxAddSpikedBall builds a forged spiked flail ball with a top swivel lug and Fibonacci-distributed spikes.
func mflxAddSpikedBall(sl *mflxSlots, center, attachDir mflxVec3, radius float64, spikes int, spikeLen float64, rng *mflxRNG) {
	mflxAddSphere(sl.head, center, radius, 14, 20)

	// Equatorial forged iron band around the ball.
	up := attachDir.norm()
	mflxAddTorus(sl.fittings, center, up, radius*0.98, radius*0.09, 20, 8)

	// Swivel lug / eye-ring on top of the ball.
	lugBase := center.add(up.mul(radius * 0.88))
	lugTop := center.add(up.mul(radius * 1.18))
	mflxAddCylinder(sl.fittings, lugBase, lugTop, radius*0.26, radius*0.18, 10, false, true)
	right, _, _ := mflxBasis(up)
	mflxAddTorus(sl.chain, lugTop.add(up.mul(radius*0.18)), right, radius*0.24, radius*0.065, 14, 8)

	// Distribute spikes evenly on the sphere, avoiding the attachment lug cap.
	golden := math.Pi * (3.0 - math.Sqrt(5.0))
	placed := 0
	for i := 0; placed < spikes && i < spikes*3; i++ {
		t := (float64(i) + 0.5) / float64(spikes+2)
		y := 1.0 - 2.0*t
		r := math.Sqrt(math.Max(0, 1.0-y*y))
		theta := golden * float64(i)
		dir := mflxV(math.Cos(theta)*r, y, math.Sin(theta)*r).norm()
		if dir.dot(up) > 0.78 {
			continue
		}
		lenVar := spikeLen * (1.0 + rng.signed(0.08))
		baseR := radius * 0.22 * (1.0 + rng.signed(0.06))
		if baseR < 0.006 {
			baseR = 0.006
		}
		base := center.add(dir.mul(radius * 0.94))
		mflxAddSpike(sl.head, base, dir, baseR, lenVar, 6)
		placed++
	}
}

// mflxAddChainLinks places interlocking oval links along an ordered list of link centers.
func mflxAddChainLinks(chain *mflxSubmesh, centers []mflxVec3, halfLen, halfWid, wireR float64, rng *mflxRNG) {
	if len(centers) < 2 {
		return
	}
	for i := 0; i < len(centers); i++ {
		var tangent mflxVec3
		switch {
		case i == 0:
			tangent = centers[1].sub(centers[0]).norm()
		case i == len(centers)-1:
			tangent = centers[i].sub(centers[i-1]).norm()
		default:
			tangent = centers[i+1].sub(centers[i-1]).norm()
		}
		right, forward, _ := mflxBasis(tangent)
		angle := float64(i%2)*(math.Pi*0.5) + rng.signed(0.12)
		planeNormal := right.mul(math.Cos(angle)).add(forward.mul(math.Sin(angle))).norm()
		mflxAddOvalLink(chain, centers[i], tangent, planeNormal, halfLen, halfWid, wireR, 16, 8)
	}
}

// mflxAddLeatherGrip adds a ribbed stitched leather grip wrap along a haft segment.
func mflxAddLeatherGrip(sl *mflxSlots, p0, p1 mflxVec3, radius float64, wraps int) {
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-6 || wraps < 2 {
		return
	}
	profile := make([][2]float64, 0, wraps*2+1)
	for i := 0; i <= wraps*2; i++ {
		t := float64(i) / float64(wraps*2)
		r := radius
		if i%2 == 1 {
			r = radius * 1.07
		}
		profile = append(profile, [2]float64{t * h, r})
	}
	mflxAddLathe(sl.grip, p0, axis, profile, 16, false, false)

	// Top and bottom metal grip ferrules.
	up := axis.norm()
	mflxAddCylinder(sl.fittings, p0.sub(up.mul(0.012)), p0.add(up.mul(0.010)), radius*1.12, radius*1.12, 16, true, true)
	mflxAddCylinder(sl.fittings, p1.sub(up.mul(0.010)), p1.add(up.mul(0.012)), radius*1.12, radius*1.12, 16, true, true)
}

// mflxAddKnightHaft builds a steel-shod hardwood handle with pommel, leather grip, and iron langets.
func mflxAddKnightHaft(sl *mflxSlots, base, axis mflxVec3, length, baseR float64, ornateGuard bool) mflxVec3 {
	up := axis.norm()
	right, forward, _ := mflxBasis(up)

	// Pommel cap and lanyard ring.
	pommelH := length * 0.085
	pommelProf := [][2]float64{
		{0, baseR * 0.45},
		{pommelH * 0.35, baseR * 1.48},
		{pommelH * 0.72, baseR * 1.38},
		{pommelH, baseR * 1.05},
	}
	mflxAddLathe(sl.fittings, base, up, pommelProf, 14, true, true)
	mflxAddTorus(sl.chain, base.sub(up.mul(baseR*0.65)), right, baseR*0.75, baseR*0.18, 14, 8)

	// Hardwood haft shaft.
	haftStart := base.add(up.mul(pommelH))
	haftLen := length * 0.82
	haftProf := [][2]float64{
		{0, baseR * 0.96},
		{haftLen * 0.35, baseR * 1.00},
		{haftLen * 0.70, baseR * 1.08},
		{haftLen, baseR * 1.18},
	}
	mflxAddLathe(sl.haft, haftStart, up, haftProf, 16, false, false)

	// Stitched leather grip wrap.
	gripStart := base.add(up.mul(length * 0.11))
	gripEnd := base.add(up.mul(length * 0.42))
	mflxAddLeatherGrip(sl, gripStart, gripEnd, baseR*1.04, 11)

	if ornateGuard {
		// Flared gothic bell handguard above the grip.
		guardStart := gripEnd.add(up.mul(0.008))
		guardProf := [][2]float64{
			{0, baseR * 1.16},
			{0.022, baseR * 1.85},
			{0.048, baseR * 2.85},
			{0.058, baseR * 2.55},
			{0.068, baseR * 1.35},
		}
		mflxAddLathe(sl.fittings, guardStart, up, guardProf, 18, true, true)
	}

	// Riveted steel langet strips along upper haft.
	langetStart := base.add(up.mul(length * 0.56))
	langetEnd := base.add(up.mul(length * 0.90))
	langetCenter := langetStart.add(langetEnd).mul(0.5)
	langetHalfH := langetEnd.sub(langetStart).len() * 0.5
	for _, side := range []mflxVec3{right, right.mul(-1), forward, forward.mul(-1)} {
		tan := up.cross(side).norm()
		mflxAddBox(sl.fittings, langetCenter.add(side.mul(baseR*1.12)), side, up, tan, baseR*0.14, langetHalfH, baseR*0.26)
	}

	// Decorative metal reinforcement bands along upper haft.
	for _, frac := range []float64{0.62, 0.78} {
		p := base.add(up.mul(length * frac))
		mflxAddCylinder(sl.fittings, p.sub(up.mul(0.010)), p.add(up.mul(0.010)), baseR*1.24, baseR*1.24, 16, true, true)
	}

	// Top iron ferrule & swivel socket cap.
	topStart := base.add(up.mul(length * 0.89))
	topEnd := base.add(up.mul(length))
	mflxAddCylinder(sl.fittings, topStart, topEnd, baseR*1.26, baseR*1.38, 16, true, true)

	// Top swivel eye-post and master swivel ring.
	eyeTop := topEnd.add(up.mul(baseR * 1.5))
	mflxAddCylinder(sl.fittings, topEnd, eyeTop, baseR*0.52, baseR*0.36, 12, false, true)
	swivelCenter := eyeTop.add(up.mul(baseR * 0.65))
	mflxAddTorus(sl.chain, swivelCenter, forward, baseR*1.05, baseR*0.24, 16, 8)
	return swivelCenter
}

// mflxBuildKnight builds the single-handed knight's war flail.
func mflxBuildKnight(sl *mflxSlots, opts mflxOptions, rng *mflxRNG) {
	haftLen := 0.56
	baseR := 0.019
	swivel := mflxAddKnightHaft(sl, mflxV(0, 0, 0), mflxV(0, 1, 0), haftLen, baseR, false)

	linkPitch := 0.036
	halfLen := 0.025
	halfWid := 0.013
	wireR := 0.0044

	for h := 0; h < opts.Heads; h++ {
		az := 0.0
		if opts.Heads > 1 {
			az = (float64(h) / float64(opts.Heads)) * 2.0 * math.Pi
		}
		outDir := mflxV(math.Cos(az), 0, math.Sin(az))
		centers := make([]mflxVec3, opts.Links)
		for i := 0; i < opts.Links; i++ {
			t := float64(i+1) / float64(opts.Links)
			// Graceful outward arch from swivel then hanging downward under gravity.
			archX := 0.035 + 0.105*math.Sin(t*math.Pi*0.62) + float64(i)*0.004
			dropY := -float64(i)*linkPitch*0.88 + 0.035*math.Sin(t*math.Pi)
			centers[i] = swivel.add(outDir.mul(archX)).add(mflxV(0, dropY, 0))
		}
		mflxAddChainLinks(sl.chain, centers, halfLen, halfWid, wireR, rng)

		ballR := 0.068
		if opts.Heads > 1 {
			ballR = 0.056
		}
		last := centers[len(centers)-1]
		prev := centers[len(centers)-2]
		endDir := last.sub(prev).norm()
		ballCenter := last.add(endDir.mul(ballR * 1.32))
		mflxAddSpikedBall(sl, ballCenter, endDir.mul(-1), ballR, opts.Spikes, ballR*0.44, rng)
	}
}

// mflxBuildTriple builds the heavy three-chained war flail with staggered spiked heads.
func mflxBuildTriple(sl *mflxSlots, opts mflxOptions, rng *mflxRNG) {
	haftLen := 0.64
	baseR := 0.021
	swivel := mflxAddKnightHaft(sl, mflxV(0, 0, 0), mflxV(0, 1, 0), haftLen, baseR, false)

	// Heavy iron yoke ring around the crown for mounting multiple chains.
	mflxAddTorus(sl.fittings, swivel, mflxV(0, 1, 0), 0.042, 0.0085, 18, 8)

	linkPitch := 0.034
	halfLen := 0.023
	halfWid := 0.012
	wireR := 0.0040

	for h := 0; h < opts.Heads; h++ {
		az := (float64(h) / float64(opts.Heads)) * 2.0 * math.Pi
		outDir := mflxV(math.Cos(az), 0, math.Sin(az))
		// Stagger link counts slightly so heads hang at distinct heights.
		nLinks := opts.Links + (h - opts.Heads/2)
		if nLinks < mflxMinLinks {
			nLinks = mflxMinLinks
		}
		if nLinks > mflxMaxLinks {
			nLinks = mflxMaxLinks
		}
		mountPt := swivel.add(outDir.mul(0.042))
		mflxAddTorus(sl.chain, mountPt, mflxV(-outDir.z, 0, outDir.x), 0.015, 0.0042, 12, 6)

		centers := make([]mflxVec3, nLinks)
		for i := 0; i < nLinks; i++ {
			t := float64(i+1) / float64(nLinks)
			reach := 0.045 + 0.085*math.Sin(t*math.Pi*0.65) + float64(h)*0.012
			dropY := -float64(i)*linkPitch*0.92 + 0.022*math.Sin(t*math.Pi)
			centers[i] = mountPt.add(outDir.mul(reach)).add(mflxV(0, dropY, 0))
		}
		mflxAddChainLinks(sl.chain, centers, halfLen, halfWid, wireR, rng)

		ballR := 0.050
		last := centers[len(centers)-1]
		prev := centers[len(centers)-2]
		endDir := last.sub(prev).norm()
		ballCenter := last.add(endDir.mul(ballR * 1.32))
		mflxAddSpikedBall(sl, ballCenter, endDir.mul(-1), ballR, opts.Spikes, ballR*0.46, rng)
	}
}

// mflxBuildTwoHand builds the long two-handed peasant war flail with hinged oak striking bar.
func mflxBuildTwoHand(sl *mflxSlots, opts mflxOptions, rng *mflxRNG) {
	haftLen := 1.48
	baseR := 0.022
	up := mflxV(0, 1, 0)

	// Iron butt-cap at the bottom of the pole.
	mflxAddCylinder(sl.fittings, mflxV(0, 0, 0), mflxV(0, 0.075, 0), baseR*0.90, baseR*1.06, 14, true, true)

	// Long ash polearm haft.
	haftProf := [][2]float64{
		{0.07, baseR * 0.98},
		{haftLen * 0.45, baseR * 1.04},
		{haftLen * 0.85, baseR * 1.10},
		{haftLen * 0.94, baseR * 1.15},
	}
	mflxAddLathe(sl.haft, mflxV(0, 0, 0), up, haftProf, 16, false, false)

	// Two-handed leather grip zones (lower + upper).
	mflxAddLeatherGrip(sl, mflxV(0, 0.14, 0), mflxV(0, 0.44, 0), baseR*1.06, 12)
	mflxAddLeatherGrip(sl, mflxV(0, 0.78, 0), mflxV(0, 1.02, 0), baseR*1.10, 10)

	// Reinforced iron hinge cap at the top of the pole.
	capStart := mflxV(0, haftLen*0.91, 0)
	capEnd := mflxV(0, haftLen, 0)
	mflxAddCylinder(sl.fittings, capStart, capEnd, baseR*1.22, baseR*1.30, 16, true, true)
	hingeTop := capEnd.add(mflxV(0, 0.032, 0))
	mflxAddCylinder(sl.fittings, capEnd, hingeTop, baseR*0.65, baseR*0.45, 12, false, true)
	mflxAddTorus(sl.chain, hingeTop.add(mflxV(0, 0.018, 0)), mflxV(0, 0, 1), 0.026, 0.0065, 16, 8)

	// Short iron hinge chain(s) and oak striking bar(s).
	for h := 0; h < opts.Heads; h++ {
		az := 0.0
		if opts.Heads > 1 {
			az = (float64(h) / float64(opts.Heads)) * 2.0 * math.Pi
		}
		outDir := mflxV(math.Cos(az), 0, math.Sin(az))
		centers := make([]mflxVec3, opts.Links)
		for i := 0; i < opts.Links; i++ {
			t := float64(i+1) / float64(opts.Links)
			reach := 0.040 + 0.075*t
			dropY := 0.015*math.Sin(t*math.Pi) - 0.034*float64(i)
			centers[i] = hingeTop.add(outDir.mul(reach)).add(mflxV(0, dropY, 0))
		}
		mflxAddChainLinks(sl.chain, centers, 0.024, 0.013, 0.0048, rng)

		// Hinged oak striking bar hanging down at a natural outward cant.
		barStart := centers[len(centers)-1].add(outDir.mul(0.025)).add(mflxV(0, -0.025, 0))
		barDir := outDir.mul(0.24).add(mflxV(0, -0.97, 0)).norm()
		barLen := 0.56
		if opts.Heads > 1 {
			barLen = 0.44
		}
		barEnd := barStart.add(barDir.mul(barLen))
		barRight, barFwd, _ := mflxBasis(barDir)

		// Top hinge ring on the striking bar.
		mflxAddTorus(sl.chain, barStart.sub(barDir.mul(0.014)), barRight, 0.020, 0.0052, 14, 8)
		// Tapered oak striking bar.
		mflxAddCylinder(sl.haft, barStart, barEnd, 0.024, 0.036, 14, true, true)

		// Forged iron reinforcement bands along the striking bar.
		for _, frac := range []float64{0.10, 0.48, 0.86} {
			p0 := barStart.add(barDir.mul(barLen * (frac - 0.045)))
			p1 := barStart.add(barDir.mul(barLen * (frac + 0.045)))
			r := 0.024 + (0.036-0.024)*frac
			mflxAddCylinder(sl.fittings, p0, p1, r*1.12, r*1.12, 14, true, true)
		}
		// Heavy iron end cap on striking bar.
		mflxAddCylinder(sl.head, barEnd.sub(barDir.mul(0.035)), barEnd.add(barDir.mul(0.018)), 0.038, 0.032, 14, true, true)
		mflxAddSpike(sl.head, barEnd.add(barDir.mul(0.014)), barDir, 0.016, 0.052, 6)

		// Forged iron studs/spikes distributed along the striking bar.
		for i := 0; i < opts.Spikes; i++ {
			t := 0.16 + 0.74*(float64(i)/math.Max(1, float64(opts.Spikes-1)))
			ang := float64(i) * 2.399963229728653 // golden angle around bar
			radial := barRight.mul(math.Cos(ang)).add(barFwd.mul(math.Sin(ang))).norm()
			r := 0.024 + (0.036-0.024)*t
			base := barStart.add(barDir.mul(barLen * t)).add(radial.mul(r * 0.96))
			mflxAddSpike(sl.head, base, radial, 0.0095, 0.028*(1.0+rng.signed(0.10)), 5)
		}
	}
}

// mflxBuildGothic builds the ornate dark-steel & brass inquisitor censer flail.
func mflxBuildGothic(sl *mflxSlots, opts mflxOptions, rng *mflxRNG) {
	haftLen := 0.60
	baseR := 0.018
	swivel := mflxAddKnightHaft(sl, mflxV(0, 0, 0), mflxV(0, 1, 0), haftLen, baseR, true)

	// Pointed gothic pommel spike below the base.
	mflxAddSpike(sl.fittings, mflxV(0, 0.005, 0), mflxV(0, -1, 0), baseR*0.65, 0.048, 6)

	// Ornate spire collar around the top swivel.
	mflxAddTorus(sl.fittings, swivel.sub(mflxV(0, 0.022, 0)), mflxV(0, 1, 0), 0.034, 0.006, 18, 8)

	for h := 0; h < opts.Heads; h++ {
		az := 0.0
		if opts.Heads > 1 {
			az = (float64(h) / float64(opts.Heads)) * 2.0 * math.Pi
		}
		outDir := mflxV(math.Cos(az), 0, math.Sin(az))
		centers := make([]mflxVec3, opts.Links)
		for i := 0; i < opts.Links; i++ {
			t := float64(i+1) / float64(opts.Links)
			reach := 0.038 + 0.098*math.Sin(t*math.Pi*0.60)
			dropY := -float64(i)*0.033 + 0.028*math.Sin(t*math.Pi)
			centers[i] = swivel.add(outDir.mul(reach)).add(mflxV(0, dropY, 0))
		}
		mflxAddChainLinks(sl.chain, centers, 0.023, 0.012, 0.0040, rng)

		// Gothic flanged censer head.
		last := centers[len(centers)-1]
		prev := centers[len(centers)-2]
		axis := last.sub(prev).norm()
		headTop := last.add(axis.mul(0.026))
		censerLen := 0.165
		censerProf := [][2]float64{
			{0, 0.016},
			{censerLen * 0.18, 0.034},
			{censerLen * 0.42, 0.062},
			{censerLen * 0.62, 0.058},
			{censerLen * 0.84, 0.032},
			{censerLen, 0.012},
		}
		mflxAddLathe(sl.head, headTop, axis, censerProf, 16, true, true)

		// Brass gothic filigree bands around the censer.
		for _, frac := range []float64{0.22, 0.50, 0.78} {
			rad := 0.060
			if frac != 0.50 {
				rad = 0.038
			}
			mflxAddTorus(sl.fittings, headTop.add(axis.mul(censerLen*frac)), axis, rad, 0.0055, 18, 8)
		}

		// Six gothic vertical blade flanges around the censer body.
		right, forward, _ := mflxBasis(axis)
		flangeCenter := headTop.add(axis.mul(censerLen * 0.50))
		for f := 0; f < 6; f++ {
			ang := (float64(f) / 6.0) * 2.0 * math.Pi
			radDir := right.mul(math.Cos(ang)).add(forward.mul(math.Sin(ang))).norm()
			tanDir := axis.cross(radDir).norm()
			mflxAddBox(sl.head, flangeCenter.add(radDir.mul(0.060)), radDir, axis, tanDir, 0.018, censerLen*0.30, 0.0045)
		}

		// Lower censer finial spike.
		mflxAddSpike(sl.head, headTop.add(axis.mul(censerLen*0.95)), axis, 0.014, 0.056, 6)

		// Spikes projecting radially around the gothic flanges.
		for i := 0; i < opts.Spikes; i++ {
			ring := i % 2
			ang := (float64(i) / float64(opts.Spikes)) * 2.0 * math.Pi
			radDir := right.mul(math.Cos(ang)).add(forward.mul(math.Sin(ang))).norm()
			frac := 0.36
			rad := 0.058
			if ring == 1 {
				frac = 0.64
				rad = 0.054
			}
			base := headTop.add(axis.mul(censerLen * frac)).add(radDir.mul(rad))
			mflxAddSpike(sl.head, base, radDir, 0.009, 0.036*(1.0+rng.signed(0.08)), 5)
		}
	}
}

// mflxBuildMeteor builds a martial-arts weighted chain meteor hammer coiled cleanly on the ground.
func mflxBuildMeteor(sl *mflxSlots, opts mflxOptions, rng *mflxRNG) {
	// Center grip baton wrapped in stitched leather resting on the ground.
	gripLen := 0.16
	gripR := 0.016
	mflxAddCylinder(sl.haft, mflxV(-gripLen*0.58, 0.025, 0), mflxV(gripLen*0.58, 0.025, 0), gripR*0.92, gripR*0.92, 14, true, true)
	mflxAddLeatherGrip(sl, mflxV(-gripLen*0.46, 0.025, 0), mflxV(gripLen*0.46, 0.025, 0), gripR*1.04, 8)

	// Center swivel ring hub.
	mflxAddTorus(sl.fittings, mflxV(0, 0.025, 0), mflxV(1, 0, 0), gripR*1.38, 0.0048, 16, 8)

	halfLen := 0.024
	halfWid := 0.012
	wireR := 0.0042

	for h := 0; h < opts.Heads; h++ {
		var sideSign float64
		var baseAz float64
		switch opts.Heads {
		case 1:
			sideSign = 1.0
			baseAz = 0.0
		case 2:
			if h == 0 {
				sideSign = 1.0
				baseAz = 0.0
			} else {
				sideSign = -1.0
				baseAz = math.Pi
			}
		default:
			sideSign = 1.0
			baseAz = (float64(h) / float64(opts.Heads)) * 2.0 * math.Pi
		}

		// Graceful S-curve / spiral coil draped flat along the ground plane.
		centers := make([]mflxVec3, opts.Links)
		for i := 0; i < opts.Links; i++ {
			t := float64(i+1) / float64(opts.Links)
			dist := 0.10 + t*float64(opts.Links)*0.028
			wave := 0.095 * math.Sin(t*math.Pi*1.35) * sideSign
			lx := math.Cos(baseAz)*dist - math.Sin(baseAz)*wave
			lz := math.Sin(baseAz)*dist + math.Cos(baseAz)*wave
			ly := 0.016 + 0.004*math.Sin(t*math.Pi*2.0)
			centers[i] = mflxV(lx, ly, lz)
		}
		mflxAddChainLinks(sl.chain, centers, halfLen, halfWid, wireR, rng)

		ballR := 0.056
		last := centers[len(centers)-1]
		prev := centers[len(centers)-2]
		endDir := last.sub(prev).norm()
		ballCenter := last.add(endDir.mul(ballR * 1.28))
		ballCenter.y = ballR + 0.016 // sit cleanly on ground plane
		attachDir := last.sub(ballCenter).norm()
		mflxAddSpikedBall(sl, ballCenter, attachDir, ballR, opts.Spikes, ballR*0.36, rng)
	}
}

// mflxBuildDisplay builds a knight's flail draped over a wooden armory display stand.
func mflxBuildDisplay(sl *mflxSlots, opts mflxOptions, rng *mflxRNG) {
	// Wooden armory display stand resting on y = 0.
	right := mflxV(1, 0, 0)
	up := mflxV(0, 1, 0)
	fwd := mflxV(0, 0, 1)

	// Wide beveled oak plinth base.
	mflxAddBox(sl.haft, mflxV(0, 0.022, 0), right, up, fwd, 0.34, 0.022, 0.14)
	mflxAddBox(sl.haft, mflxV(0, 0.052, 0), right, up, fwd, 0.29, 0.010, 0.11)

	// Corner iron brackets on plinth.
	for _, sx := range []float64{-0.33, 0.33} {
		for _, sz := range []float64{-0.13, 0.13} {
			mflxAddBox(sl.fittings, mflxV(sx, 0.024, sz), right, up, fwd, 0.016, 0.024, 0.016)
		}
	}

	// Two upright notched trestle posts.
	postH := 0.44
	for _, px := range []float64{-0.21, 0.21} {
		mflxAddBox(sl.haft, mflxV(px, 0.052+postH*0.5, 0), right, up, fwd, 0.024, postH*0.5, 0.026)
		// Cradle yoke ears at top of each post.
		mflxAddBox(sl.haft, mflxV(px, 0.052+postH+0.022, -0.024), right, up, fwd, 0.024, 0.024, 0.012)
		mflxAddBox(sl.haft, mflxV(px, 0.052+postH+0.022, 0.024), right, up, fwd, 0.024, 0.024, 0.012)
		// Iron band around post neck.
		mflxAddBox(sl.fittings, mflxV(px, 0.052+postH-0.02, 0), right, up, fwd, 0.028, 0.012, 0.030)
	}
	// Cross-stretcher bar between posts.
	mflxAddBox(sl.haft, mflxV(0, 0.19, 0), right, up, fwd, 0.21, 0.018, 0.016)
	mflxAddBox(sl.fittings, mflxV(0, 0.19, 0), right, up, fwd, 0.045, 0.022, 0.020)

	// Horizontal knight flail resting across the stand yokes.
	yokeY := 0.052 + postH + 0.018
	haftLen := 0.56
	swivel := mflxAddKnightHaft(sl, mflxV(-haftLen*0.52, yokeY, 0), right, haftLen, 0.019, false)

	// Chain(s) draping down off the right side of the stand.
	for h := 0; h < opts.Heads; h++ {
		zOff := (float64(h) - float64(opts.Heads-1)*0.5) * 0.065
		centers := make([]mflxVec3, opts.Links)
		for i := 0; i < opts.Links; i++ {
			t := float64(i+1) / float64(opts.Links)
			dx := 0.035 + 0.055*math.Sin(t*math.Pi*0.5)
			dy := -float64(i)*0.034 - 0.015
			dz := zOff * t * 1.4
			centers[i] = swivel.add(mflxV(dx, dy, dz))
		}
		mflxAddChainLinks(sl.chain, centers, 0.024, 0.013, 0.0043, rng)

		ballR := 0.064
		if opts.Heads > 1 {
			ballR = 0.050
		}
		last := centers[len(centers)-1]
		prev := centers[len(centers)-2]
		endDir := last.sub(prev).norm()
		ballCenter := last.add(endDir.mul(ballR * 1.30))
		mflxAddSpikedBall(sl, ballCenter, endDir.mul(-1), ballR, opts.Spikes, ballR*0.42, rng)
	}
}

// mflxMaterials returns the five PBR materials styled for the selected finish.
func mflxMaterials(finish string) map[string]scenemodel.Material {
	headCol := math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.27, W: 1.0}
	headMetal, headRough := float32(0.88), float32(0.42)

	chainCol := math3d.Vec4{X: 0.34, Y: 0.36, Z: 0.39, W: 1.0}
	chainMetal, chainRough := float32(0.86), float32(0.44)

	haftCol := math3d.Vec4{X: 0.36, Y: 0.23, Z: 0.13, W: 1.0}
	haftMetal, haftRough := float32(0.04), float32(0.72)

	gripCol := math3d.Vec4{X: 0.20, Y: 0.12, Z: 0.08, W: 1.0}
	gripMetal, gripRough := float32(0.02), float32(0.84)

	fitCol := math3d.Vec4{X: 0.56, Y: 0.44, Z: 0.24, W: 1.0}
	fitMetal, fitRough := float32(0.86), float32(0.36)

	switch finish {
	case "steel":
		headCol = math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.69, W: 1.0}
		headMetal, headRough = 0.94, 0.24
		chainCol = math3d.Vec4{X: 0.58, Y: 0.61, Z: 0.65, W: 1.0}
		chainMetal, chainRough = 0.92, 0.26
		haftCol = math3d.Vec4{X: 0.48, Y: 0.34, Z: 0.20, W: 1.0}
		haftRough = 0.68
		gripCol = math3d.Vec4{X: 0.28, Y: 0.16, Z: 0.09, W: 1.0}
		gripRough = 0.80
		fitCol = math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.77, W: 1.0}
		fitMetal, fitRough = 0.92, 0.25
	case "gilded":
		headCol = math3d.Vec4{X: 0.20, Y: 0.23, Z: 0.29, W: 1.0}
		headMetal, headRough = 0.90, 0.28
		chainCol = math3d.Vec4{X: 0.30, Y: 0.32, Z: 0.37, W: 1.0}
		chainMetal, chainRough = 0.88, 0.32
		haftCol = math3d.Vec4{X: 0.26, Y: 0.15, Z: 0.09, W: 1.0}
		haftRough = 0.62
		gripCol = math3d.Vec4{X: 0.34, Y: 0.11, Z: 0.10, W: 1.0}
		gripRough = 0.76
		fitCol = math3d.Vec4{X: 0.86, Y: 0.66, Z: 0.22, W: 1.0}
		fitMetal, fitRough = 0.95, 0.22
	case "weathered":
		headCol = math3d.Vec4{X: 0.34, Y: 0.24, Z: 0.18, W: 1.0}
		headMetal, headRough = 0.68, 0.68
		chainCol = math3d.Vec4{X: 0.38, Y: 0.29, Z: 0.22, W: 1.0}
		chainMetal, chainRough = 0.65, 0.72
		haftCol = math3d.Vec4{X: 0.42, Y: 0.37, Z: 0.30, W: 1.0}
		haftMetal, haftRough = 0.02, 0.85
		gripCol = math3d.Vec4{X: 0.24, Y: 0.19, Z: 0.14, W: 1.0}
		gripMetal, gripRough = 0.01, 0.92
		fitCol = math3d.Vec4{X: 0.38, Y: 0.44, Z: 0.36, W: 1.0}
		fitMetal, fitRough = 0.62, 0.66
	}

	return map[string]scenemodel.Material{
		"flail_head": {
			Name:      "flail_head",
			BaseColor: headCol,
			Metallic:  headMetal,
			Roughness: headRough,
		},
		"flail_chain": {
			Name:      "flail_chain",
			BaseColor: chainCol,
			Metallic:  chainMetal,
			Roughness: chainRough,
		},
		"flail_haft": {
			Name:      "flail_haft",
			BaseColor: haftCol,
			Metallic:  haftMetal,
			Roughness: haftRough,
		},
		"flail_grip": {
			Name:      "flail_grip",
			BaseColor: gripCol,
			Metallic:  gripMetal,
			Roughness: gripRough,
		},
		"flail_fittings": {
			Name:      "flail_fittings",
			BaseColor: fitCol,
			Metallic:  fitMetal,
			Roughness: fitRough,
		},
	}
}

func mflxCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mflxCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mflxCleanFloat(v[0]), mflxCleanFloat(v[1]), mflxCleanFloat(v[2])}
}

// mflxBuild constructs the procedural flail scene and summary report.
func mflxBuild(opts mflxOptions) (*scenemodel.Built, mflxReport, error) {
	rng := mflxNewRNG(opts.Seed)
	slots := mflxNewSlots()

	switch opts.Preset {
	case "knight":
		mflxBuildKnight(slots, opts, rng)
	case "triple":
		mflxBuildTriple(slots, opts, rng)
	case "twohand":
		mflxBuildTwoHand(slots, opts, rng)
	case "gothic":
		mflxBuildGothic(slots, opts, rng)
	case "meteor":
		mflxBuildMeteor(slots, opts, rng)
	case "display":
		mflxBuildDisplay(slots, opts, rng)
	default:
		return nil, mflxReport{}, fmt.Errorf("gen mesh flail: unsupported style %q", opts.Preset)
	}

	// Scale and ground cleanly on y = 0.
	scaleF := float32(opts.Scale)
	minY := float32(math.Inf(1))
	for _, sub := range slots.all() {
		for i := range sub.positions {
			sub.positions[i].X *= scaleF
			sub.positions[i].Y *= scaleF
			sub.positions[i].Z *= scaleF
			if sub.positions[i].Y < minY {
				minY = sub.positions[i].Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && minY != 0 {
		for _, sub := range slots.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	mats := mflxMaterials(opts.Finish)
	parts := make([]scenemodel.Part, 0, 5)
	matNames := make([]string, 0, 5)
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sub := range slots.all() {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := mats[sub.name]
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sub.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("flail")
	if err := root.AddChild(node); err != nil {
		return nil, mflxReport{}, fmt.Errorf("gen mesh flail: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"flail": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "flail",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mflxReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Heads:     opts.Heads,
		Links:     opts.Links,
		Spikes:    opts.Spikes,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mflxCleanVec3(bMin),
		BoundsMax: mflxCleanVec3(bMax),
	}
	return built, rep, nil
}

// mflxWriteGLB generates a procedural flail GLB and writes it to outPath.
func mflxWriteGLB(outPath string, opts mflxOptions) (mflxReport, error) {
	built, rep, err := mflxBuild(opts)
	if err != nil {
		return mflxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mflxReport{}, fmt.Errorf("gen mesh flail: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mflxReport{}, fmt.Errorf("gen mesh flail: mkdir: %w", err)
	}
	if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
		return mflxReport{}, fmt.Errorf("gen mesh flail: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}
