package meshai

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	madkDefaultStyle   = "steampunk"
	madkDefaultWidth   = 0.0
	madkDefaultDepth   = 0.0
	madkDefaultHeight  = 0.0
	madkDefaultGangway = true
	madkDefaultBeacons = true
	madkDefaultSeed    = int64(1)
)

var MeshairshipdockCommand = &clikit.Command{
	Name:    "meshairshipdock",
	Summary: "Generate procedural airship mooring dock and sky-port tower GLBs (steampunk, fantasy, dieselpunk)",
	Define:  madkDefine,
}

type madkOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Gangway bool
	Beacons bool
	Seed    int64
}

type madkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Gangway   bool       `json:"gangway"`
	Beacons   bool       `json:"beacons"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type madkResult struct {
	clikit.Result
	madkReport
}

type madkStyleSpec struct {
	defaultWidth  float64
	defaultDepth  float64
	defaultHeight float64
}

func madkStyleSpecFor(style string) (madkStyleSpec, bool) {
	switch style {
	case "steampunk":
		return madkStyleSpec{defaultWidth: 8.0, defaultDepth: 12.0, defaultHeight: 22.0}, true
	case "fantasy":
		return madkStyleSpec{defaultWidth: 9.0, defaultDepth: 14.0, defaultHeight: 12.0}, true
	case "dieselpunk":
		return madkStyleSpec{defaultWidth: 10.0, defaultDepth: 11.0, defaultHeight: 26.0}, true
	default:
		return madkStyleSpec{}, false
	}
}

func madkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		gangway bool
		beacons bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", madkDefaultStyle, "airship dock `style`: steampunk, fantasy, or dieselpunk")
	fs.Float64Var(&width, "width", madkDefaultWidth, "overall dock base or pier `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", madkDefaultDepth, "overall gangway or pier `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", madkDefaultHeight, "mooring mast or tower `height` in meters (0 uses style default)")
	fs.BoolVar(&gangway, "gangway", madkDefaultGangway, "include extendable boarding gangway bridge or ramp")
	fs.BoolVar(&beacons, "beacons", madkDefaultBeacons, "include glowing approach beacons or hanging sky-lanterns")
	fs.Int64Var(&seed, "seed", madkDefaultSeed, "deterministic PRNG `seed` for structural and wind variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh airshipdock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh airshipdock needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if _, ok := madkStyleSpecFor(style); !ok {
			return clikit.Usagef("-style must be steampunk, fantasy, or dieselpunk, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := madkOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Gangway: gangway,
			Beacons: beacons,
			Seed:    seed,
		}

		built, rep, err := madkBuildScene(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh airshipdock: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh airshipdock: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh airshipdock: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := madkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshairshipdock"},
			madkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, gangway=%t, beacons=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Gangway, rep.Beacons, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG & Vector Math ---

type madkRNG struct {
	state uint64
}

func madkNewRNG(seed int64) *madkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &madkRNG{state: s}
}

func (r *madkRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *madkRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *madkRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

type madkVec3 struct {
	x, y, z float64
}

func madkV3(x, y, z float64) madkVec3 { return madkVec3{x: x, y: y, z: z} }

func (v madkVec3) add(o madkVec3) madkVec3  { return madkVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v madkVec3) sub(o madkVec3) madkVec3  { return madkVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v madkVec3) scale(s float64) madkVec3 { return madkVec3{v.x * s, v.y * s, v.z * s} }
func (v madkVec3) dot(o madkVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v madkVec3) cross(o madkVec3) madkVec3 {
	return madkVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v madkVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v madkVec3) norm() madkVec3 {
	l := v.length()
	if l < 1e-9 {
		return madkVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func madkRotY(v madkVec3, yaw float64) madkVec3 {
	c, s := math.Cos(yaw), math.Sin(yaw)
	return madkVec3{
		x: v.x*c + v.z*s,
		y: v.y,
		z: -v.x*s + v.z*c,
	}
}

func madkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// --- Submesh & Primitive Builders ---

type madkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type madkGeom struct {
	iron   madkSubmesh
	brass  madkSubmesh
	wood   madkSubmesh
	stone  madkSubmesh
	cloth  madkSubmesh
	beacon madkSubmesh
}

func (g *madkGeom) allSubmeshes() []*madkSubmesh {
	return []*madkSubmesh{&g.iron, &g.brass, &g.wood, &g.stone, &g.cloth, &g.beacon}
}

func (sm *madkSubmesh) addVert(p, n madkVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	nn := n.norm()
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *madkSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *madkSubmesh) addQuad(p0, p1, p2, p3 madkVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.length() < 1e-9 {
		n = p2.sub(p0).cross(p3.sub(p0))
	}
	if n.length() < 1e-9 {
		return
	}
	n = n.norm()
	i0 := sm.addVert(p0, n, u0, v0)
	i1 := sm.addVert(p1, n, u1, v0)
	i2 := sm.addVert(p2, n, u1, v1)
	i3 := sm.addVert(p3, n, u0, v1)
	sm.addTri(i0, i1, i2)
	sm.addTri(i0, i2, i3)
}

func (sm *madkSubmesh) addBox(center, size madkVec3, yaw float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	local := [8]madkVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	var p [8]madkVec3
	for i, lp := range local {
		if yaw != 0 {
			lp = madkRotY(lp, yaw)
		}
		p[i] = center.add(lp)
	}
	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y)
	sm.addQuad(p[4], p[5], p[6], p[7], 0, 0, size.x, size.y)
	sm.addQuad(p[1], p[0], p[3], p[2], 0, 0, size.x, size.y)
	sm.addQuad(p[5], p[1], p[2], p[6], 0, 0, size.z, size.y)
	sm.addQuad(p[0], p[4], p[7], p[3], 0, 0, size.z, size.y)
	sm.addQuad(p[7], p[6], p[2], p[3], 0, 0, size.x, size.z)
	sm.addQuad(p[0], p[1], p[5], p[4], 0, 0, size.x, size.z)
}

func madkBasis(dir madkVec3) (madkVec3, madkVec3) {
	up := madkV3(0, 1, 0)
	if math.Abs(dir.dot(up)) > 0.95 {
		up = madkV3(1, 0, 0)
	}
	u := up.cross(dir).norm()
	v := dir.cross(u).norm()
	return u, v
}

func (sm *madkSubmesh) addBeam(a, b madkVec3, w, t float64) {
	d := b.sub(a)
	l := d.length()
	if l < 1e-6 || w <= 1e-6 || t <= 1e-6 {
		return
	}
	dir := d.scale(1.0 / l)
	u, v := madkBasis(dir)
	hw := u.scale(w * 0.5)
	ht := v.scale(t * 0.5)

	a0 := a.sub(hw).sub(ht)
	a1 := a.add(hw).sub(ht)
	a2 := a.add(hw).add(ht)
	a3 := a.sub(hw).add(ht)

	b0 := b.sub(hw).sub(ht)
	b1 := b.add(hw).sub(ht)
	b2 := b.add(hw).add(ht)
	b3 := b.sub(hw).add(ht)

	sm.addQuad(a0, a1, b1, b0, 0, 0, w, l)
	sm.addQuad(a1, a2, b2, b1, 0, 0, t, l)
	sm.addQuad(a2, a3, b3, b2, 0, 0, w, l)
	sm.addQuad(a3, a0, b0, b3, 0, 0, t, l)
	sm.addQuad(a3, a2, a1, a0, 0, 0, w, t)
	sm.addQuad(b0, b1, b2, b3, 0, 0, w, t)
}

func (sm *madkSubmesh) addCylinder(a, b madkVec3, rBot, rTop float64, segs int, capBot, capTop bool) {
	d := b.sub(a)
	l := d.length()
	if l < 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	dir := d.scale(1.0 / l)
	u, v := madkBasis(dir)

	slope := (rBot - rTop) / l
	ringBot := make([]uint32, segs+1)
	ringTop := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(dir.scale(slope)).norm()
		pBot := a.add(radial.scale(rBot))
		pTop := b.add(radial.scale(rTop))
		ringBot[i] = sm.addVert(pBot, n, frac, 0)
		ringTop[i] = sm.addVert(pTop, n, frac, l)
	}
	for i := 0; i < segs; i++ {
		sm.addTri(ringBot[i], ringBot[i+1], ringTop[i+1])
		sm.addTri(ringBot[i], ringTop[i+1], ringTop[i])
	}

	if capBot && rBot > 1e-6 {
		nBot := dir.scale(-1)
		cIdx := sm.addVert(a, nBot, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[i] = sm.addVert(a.add(radial.scale(rBot)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, capRing[(i+1)%segs], capRing[i])
		}
	}

	if capTop && rTop > 1e-6 {
		nTop := dir
		cIdx := sm.addVert(b, nTop, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[i] = sm.addVert(b.add(radial.scale(rTop)), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, capRing[i], capRing[(i+1)%segs])
		}
	}
}

func (sm *madkSubmesh) addPrism(centerXZ madkVec3, yBot, yTop, rBot, rTop float64, sides int, yawOffset float64) {
	if sides < 3 || yTop <= yBot+1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	botPts := make([]madkVec3, sides)
	topPts := make([]madkVec3, sides)
	for i := 0; i < sides; i++ {
		ang := yawOffset + float64(i)/float64(sides)*2.0*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		botPts[i] = madkV3(centerXZ.x+ca*rBot, yBot, centerXZ.z+sa*rBot)
		topPts[i] = madkV3(centerXZ.x+ca*rTop, yTop, centerXZ.z+sa*rTop)
	}
	h := yTop - yBot
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		sm.addQuad(botPts[j], botPts[i], topPts[i], topPts[j], 0, 0, 1.0, h)
	}
	if rBot > 1e-6 {
		nBot := madkV3(0, -1, 0)
		cIdx := sm.addVert(madkV3(centerXZ.x, yBot, centerXZ.z), nBot, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			ang := yawOffset + float64(i)/float64(sides)*2.0*math.Pi
			ring[i] = sm.addVert(botPts[i], nBot, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < sides; i++ {
			sm.addTri(cIdx, ring[i], ring[(i+1)%sides])
		}
	}
	if rTop > 1e-6 {
		nTop := madkV3(0, 1, 0)
		cIdx := sm.addVert(madkV3(centerXZ.x, yTop, centerXZ.z), nTop, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			ang := yawOffset + float64(i)/float64(sides)*2.0*math.Pi
			ring[i] = sm.addVert(topPts[i], nTop, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < sides; i++ {
			sm.addTri(cIdx, ring[(i+1)%sides], ring[i])
		}
	}
}

func (sm *madkSubmesh) addTorus(center madkVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ringCenter := madkV3(center.x+ct*majorR, center.y, center.z+st*majorR)
		radDir := madkV3(ct, 0, st)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radDir.scale(cp).add(madkV3(0, sp, 0)).norm()
			p := ringCenter.add(n.scale(minorR))
			grid[i][j] = sm.addVert(p, n, u*4.0, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sm.addTri(grid[i][j], grid[i][j+1], grid[i+1][j+1])
			sm.addTri(grid[i][j], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

func (sm *madkSubmesh) addSphere(center madkVec3, radius float64, stacks, slices int) {
	if radius <= 1e-6 || stacks < 3 || slices < 4 {
		return
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := madkV3(cp*ct, sp, cp*st).norm()
			p := center.add(n.scale(radius))
			grid[i][j] = sm.addVert(p, n, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			sm.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
			sm.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
		}
	}
}

func (sm *madkSubmesh) addCatenaryRope(a, b madkVec3, sag, radius float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	pts := make([]madkVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		p := a.add(b.sub(a).scale(t))
		p.y -= 4.0 * sag * t * (1.0 - t)
		pts[i] = p
	}
	for i := 0; i < segs; i++ {
		sm.addCylinder(pts[i], pts[i+1], radius, radius, 6, false, false)
	}
}

// --- Style 1: Steampunk Sky-Port Mooring Mast Tower ---

func madkBuildSteampunk(g *madkGeom, w, d, h float64, gangway, beacons bool, rng *madkRNG) {
	origin := madkV3(0, 0, 0)
	baseH := math.Max(1.6, h*0.10)
	galleryY := h * 0.62
	crownY := h * 0.78

	// 1. Stepped octagonal carved stone plinth & corner buttresses.
	plinthR := w * 0.52
	g.stone.addPrism(origin, 0, baseH*0.55, plinthR, plinthR*0.92, 8, math.Pi/8)
	g.stone.addPrism(origin, baseH*0.55, baseH, plinthR*0.86, plinthR*0.78, 8, math.Pi/8)
	// Iron base curb ring and anchor buttresses.
	g.iron.addPrism(origin, baseH, baseH+0.22, plinthR*0.80, plinthR*0.78, 8, math.Pi/8)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		buttPos := madkV3(ca*plinthR*0.76, baseH*0.5, sa*plinthR*0.76)
		g.stone.addBox(buttPos, madkV3(w*0.14, baseH*1.05, w*0.18), -ang+math.Pi*0.5)
		// Brass anchor bolt cap on each buttress.
		g.brass.addCylinder(
			madkV3(ca*plinthR*0.76, baseH*1.02, sa*plinthR*0.76),
			madkV3(ca*plinthR*0.76, baseH*1.16, sa*plinthR*0.76),
			w*0.045, w*0.035, 8, true, true,
		)
	}

	// Ground entry arch frame on +Z face.
	archW := w * 0.24
	archH := math.Min(baseH*1.45, h*0.16)
	g.iron.addBox(madkV3(-archW*0.5, baseH+archH*0.45, plinthR*0.62), madkV3(0.22, archH*0.9, 0.28), 0)
	g.iron.addBox(madkV3(+archW*0.5, baseH+archH*0.45, plinthR*0.62), madkV3(0.22, archH*0.9, 0.28), 0)
	g.brass.addBox(madkV3(0, baseH+archH*0.92, plinthR*0.62), madkV3(archW+0.42, 0.24, 0.34), 0)

	// 2. Tapered 4-leg riveted iron lattice mast.
	legBaseOff := w * 0.31
	legTopOff := w * 0.13
	legW := math.Max(0.22, w*0.035)
	bays := 6
	if h < 14 {
		bays = 4
	}

	cornerSigns := [4][2]float64{{-1, -1}, {+1, -1}, {+1, +1}, {-1, +1}}
	legPoint := func(corner int, y float64) madkVec3 {
		t := (y - baseH) / math.Max(0.1, crownY-baseH)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		off := legBaseOff*(1.0-t) + legTopOff*t
		return madkV3(cornerSigns[corner][0]*off, y, cornerSigns[corner][1]*off)
	}

	for c := 0; c < 4; c++ {
		pBot := legPoint(c, baseH)
		pTop := legPoint(c, crownY)
		g.iron.addBeam(pBot, pTop, legW, legW)
	}

	for b := 0; b < bays; b++ {
		y0 := baseH + (crownY-baseH)*float64(b)/float64(bays)
		y1 := baseH + (crownY-baseH)*float64(b+1)/float64(bays)
		braceW := legW * 0.55
		for c := 0; c < 4; c++ {
			nc := (c + 1) % 4
			a0, a1 := legPoint(c, y0), legPoint(nc, y0)
			b0, b1 := legPoint(c, y1), legPoint(nc, y1)
			// Horizontal girth beam.
			g.iron.addBeam(b0, b1, legW*0.75, legW*0.65)
			// Diagonal X-bracing.
			g.iron.addBeam(a0, b1, braceW, braceW)
			g.iron.addBeam(a1, b0, braceW, braceW)
			// Brass riveted gusset collars at bay corners.
			g.brass.addBox(b0, madkV3(legW*1.45, legW*1.2, legW*1.45), 0)
		}
	}

	// Twin copper/brass steam vent pipes rising along -X and +X flanks.
	for _, side := range []float64{-1, 1} {
		pipeR := math.Max(0.11, w*0.018)
		p0 := madkV3(side*(legBaseOff+0.32), baseH, 0)
		p1 := madkV3(side*(legTopOff+0.38), galleryY-0.4, 0)
		g.brass.addCylinder(p0, p1, pipeR, pipeR*0.92, 10, true, true)
		// Steam exhaust elbow & flared nozzle cowl.
		pOut := madkV3(side*(legTopOff+0.88), galleryY-0.1, 0)
		g.brass.addCylinder(p1, pOut, pipeR*0.92, pipeR*1.45, 10, false, true)
		// Flange rings along the pipe.
		for f := 1; f <= 4; f++ {
			ft := float64(f) / 5.0
			fp := p0.add(p1.sub(p0).scale(ft))
			g.iron.addTorus(fp, pipeR*1.22, pipeR*0.26, 10, 6)
		}
	}

	// 3. Central braced spiral stair shaft from base to boarding gallery.
	spineR := math.Max(0.24, w*0.036)
	g.iron.addCylinder(madkV3(0, baseH, 0), madkV3(0, galleryY, 0), spineR, spineR, 12, true, true)
	stepCount := int(math.Max(14, (galleryY-baseH)*2.4))
	stairR := math.Max(0.95, w*0.14)
	var prevRail madkVec3
	for s := 0; s < stepCount; s++ {
		t := float64(s) / float64(stepCount)
		sy := baseH + 0.25 + t*(galleryY-baseH-0.45)
		ang := t * 4.5 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		treadCenter := madkV3(ca*(stairR*0.55), sy, sa*(stairR*0.55))
		g.wood.addBox(treadCenter, madkV3(stairR*0.85, 0.08, 0.34), -ang)
		postBot := madkV3(ca*stairR, sy, sa*stairR)
		postTop := madkV3(ca*stairR, sy+0.85, sa*stairR)
		g.brass.addCylinder(postBot, postTop, 0.03, 0.03, 6, false, true)
		if s > 0 {
			g.brass.addBeam(prevRail, postTop, 0.055, 0.055)
		}
		prevRail = postTop
	}

	// 4. Circular elevated passenger boarding gallery.
	galR := w * 0.48
	deckThick := 0.28
	g.wood.addPrism(origin, galleryY, galleryY+deckThick, galR*0.97, galR*0.97, 16, 0)
	g.iron.addTorus(madkV3(0, galleryY+deckThick*0.5, 0), galR, 0.16, 20, 8)
	// Cantilever support brackets under gallery.
	for i := 0; i < 8; i++ {
		ang := float64(i) / 8.0 * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		inner := madkV3(ca*legTopOff*1.15, galleryY-w*0.24, sa*legTopOff*1.15)
		outer := madkV3(ca*galR*0.92, galleryY-0.05, sa*galR*0.92)
		g.iron.addBeam(inner, outer, 0.16, 0.20)
		// Ornate brass strut scroll bar.
		mid := madkV3(ca*galR*0.55, galleryY-w*0.14, sa*galR*0.55)
		g.brass.addBeam(mid, madkV3(ca*galR*0.55, galleryY-0.02, sa*galR*0.55), 0.08, 0.08)
	}
	// Victorian balustrade & canopy ribs.
	railH := 1.15
	g.brass.addTorus(madkV3(0, galleryY+deckThick+railH, 0), galR*0.96, 0.055, 24, 8)
	g.iron.addTorus(madkV3(0, galleryY+deckThick+railH*0.5, 0), galR*0.96, 0.035, 24, 6)
	for i := 0; i < 16; i++ {
		ang := float64(i) / 16.0 * 2.0 * math.Pi
		// Leave opening at +Z when gangway is enabled.
		if gangway && math.Abs(ang-math.Pi*0.5) < 0.28 {
			continue
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := madkV3(ca*galR*0.96, galleryY+deckThick, sa*galR*0.96)
		p1 := madkV3(ca*galR*0.96, galleryY+deckThick+railH, sa*galR*0.96)
		g.iron.addCylinder(p0, p1, 0.04, 0.035, 6, false, true)
		if i%4 == 0 {
			g.brass.addSphere(p1.add(madkV3(0, 0.09, 0)), 0.09, 6, 8)
		}
	}

	// 5. Extendable brass boarding gangway bridge along +Z.
	if gangway {
		gwLen := math.Max(3.5, d*0.58)
		gwW := math.Max(1.6, w*0.24)
		gwZ0 := galR * 0.90
		gwZ1 := gwZ0 + gwLen
		gwY := galleryY + deckThick*0.5

		// Planked oak walkway deck.
		plankCount := int(math.Max(8, gwLen*2.6))
		plankStep := gwLen / float64(plankCount)
		for p := 0; p < plankCount; p++ {
			pz := gwZ0 + (float64(p)+0.5)*plankStep
			g.wood.addBox(madkV3(0, gwY, pz), madkV3(gwW*0.92, 0.12, plankStep*0.86), 0)
		}
		// Side iron deck stringers and brass Warren-truss railings.
		trussH := 1.25
		trussBays := 5
		for _, side := range []float64{-1, 1} {
			sx := side * gwW * 0.5
			g.iron.addBeam(madkV3(sx, gwY-0.06, gwZ0), madkV3(sx, gwY-0.06, gwZ1), 0.14, 0.18)
			g.brass.addBeam(madkV3(sx, gwY+trussH, gwZ0), madkV3(sx, gwY+trussH, gwZ1), 0.09, 0.09)
			for b := 0; b <= trussBays; b++ {
				bz := gwZ0 + gwLen*float64(b)/float64(trussBays)
				g.brass.addBeam(madkV3(sx, gwY, bz), madkV3(sx, gwY+trussH, bz), 0.07, 0.07)
				if b < trussBays {
					bzNext := gwZ0 + gwLen*float64(b+1)/float64(trussBays)
					if b%2 == 0 {
						g.brass.addBeam(madkV3(sx, gwY, bz), madkV3(sx, gwY+trussH, bzNext), 0.055, 0.055)
					} else {
						g.brass.addBeam(madkV3(sx, gwY+trussH, bz), madkV3(sx, gwY, bzNext), 0.055, 0.055)
					}
				}
			}
			// Diagonal suspension cable back to upper mast.
			anchorTop := madkV3(side*legTopOff*1.05, crownY-0.3, legTopOff*1.05)
			anchorTip := madkV3(sx, gwY+trussH, gwZ1-0.25)
			g.iron.addCylinder(anchorTop, anchorTip, 0.035, 0.035, 6, false, false)
		}
		// Brass boarding portal arch at outer lip.
		portalH := 2.4
		g.brass.addBeam(madkV3(-gwW*0.5, gwY, gwZ1), madkV3(-gwW*0.5, gwY+portalH, gwZ1), 0.12, 0.12)
		g.brass.addBeam(madkV3(+gwW*0.5, gwY, gwZ1), madkV3(+gwW*0.5, gwY+portalH, gwZ1), 0.12, 0.12)
		g.brass.addBeam(madkV3(-gwW*0.56, gwY+portalH, gwZ1), madkV3(+gwW*0.56, gwY+portalH, gwZ1), 0.15, 0.15)
	}

	// 6. Rotating nose-cone mooring grapple crown at top of mast.
	crownYaw := rng.rangeF(0, math.Pi*2.0)
	crownH := h - crownY
	g.iron.addPrism(origin, crownY, crownY+crownH*0.32, legTopOff*1.55, legTopOff*1.25, 12, 0)
	g.brass.addTorus(madkV3(0, crownY+crownH*0.32, 0), legTopOff*1.38, 0.14, 16, 8)
	// Conical docking receiver cup.
	cupY0 := crownY + crownH*0.34
	cupY1 := crownY + crownH*0.76
	g.brass.addCylinder(madkV3(0, cupY0, 0), madkV3(0, cupY1, 0), legTopOff*0.62, legTopOff*1.12, 16, true, true)
	g.iron.addCylinder(madkV3(0, cupY1, 0), madkV3(0, h-0.35, 0), legTopOff*0.32, legTopOff*0.14, 12, true, true)
	// 4 articulated grapple jaws around the docking cup.
	for j := 0; j < 4; j++ {
		ang := crownYaw + float64(j)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		hinge := madkV3(ca*legTopOff*1.10, cupY0+0.12, sa*legTopOff*1.10)
		elbow := madkV3(ca*legTopOff*1.85, cupY0+crownH*0.28, sa*legTopOff*1.85)
		tip := madkV3(ca*legTopOff*1.32, cupY1+crownH*0.14, sa*legTopOff*1.32)
		g.brass.addSphere(hinge, 0.14, 6, 8)
		g.iron.addBeam(hinge, elbow, 0.16, 0.18)
		g.brass.addBeam(elbow, tip, 0.13, 0.15)
	}

	// 7. Windsock pole & billowing windsock on -X gallery rim.
	wsBase := madkV3(-galR*0.92, galleryY+deckThick, 0)
	wsTop := madkV3(-galR*1.12, galleryY+deckThick+3.2, 0)
	g.iron.addCylinder(wsBase, wsTop, 0.05, 0.035, 8, true, true)
	windYaw := rng.rangeF(-0.45, 0.45)
	windDir := madkV3(-math.Cos(windYaw), -0.14, math.Sin(windYaw)).norm()
	sockMouth := wsTop.add(windDir.scale(0.18))
	g.brass.addTorus(sockMouth, 0.24, 0.025, 12, 6)
	sockSegs := 4
	sockLen := 2.1
	for s := 0; s < sockSegs; s++ {
		t0 := float64(s) / float64(sockSegs)
		t1 := float64(s+1) / float64(sockSegs)
		p0 := sockMouth.add(windDir.scale(t0 * sockLen)).add(madkV3(0, -0.12*t0*t0, 0))
		p1 := sockMouth.add(windDir.scale(t1 * sockLen)).add(madkV3(0, -0.12*t1*t1, 0))
		r0 := 0.24 * (1.0 - 0.58*t0)
		r1 := 0.24 * (1.0 - 0.58*t1)
		g.cloth.addCylinder(p0, p1, r0, r1, 10, false, false)
	}

	// 8. Glowing amber approach beacons around gallery & masthead.
	if beacons {
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			ca, sa := math.Cos(ang), math.Sin(ang)
			postBot := madkV3(ca*galR*0.95, galleryY+deckThick+railH, sa*galR*0.95)
			postTop := postBot.add(madkV3(0, 0.65, 0))
			g.brass.addCylinder(postBot, postTop, 0.045, 0.04, 8, false, true)
			g.beacon.addSphere(postTop.add(madkV3(0, 0.16, 0)), 0.18, 8, 10)
			g.brass.addCylinder(postTop.add(madkV3(0, 0.32, 0)), postTop.add(madkV3(0, 0.44, 0)), 0.22, 0.04, 8, true, true)
		}
		// Masthead approach beacon orb.
		g.beacon.addSphere(madkV3(0, h-0.12, 0), 0.26, 8, 12)
	}
}

// --- Style 2: Fantasy Timber Sky-Pier Gangway ---

func madkBuildFantasy(g *madkGeom, w, d, h float64, gangway, beacons bool, rng *madkRNG) {
	deckY := h * 0.54
	pierW := w * 0.56
	pierZ0 := -d * 0.45
	pierZ1 := +d * 0.45
	pierLen := pierZ1 - pierZ0

	// 1. Carved stone harbor abutment at -Z and stepped footing piers.
	abutDepth := d * 0.24
	g.stone.addBox(madkV3(0, deckY*0.5, pierZ0+abutDepth*0.5), madkV3(pierW*1.28, deckY, abutDepth), 0)
	g.stone.addBox(madkV3(0, deckY+0.18, pierZ0+abutDepth*0.5), madkV3(pierW*1.34, 0.36, abutDepth+0.24), 0)
	// Stone parapet coping along abutment edges.
	for _, side := range []float64{-1, 1} {
		g.stone.addBox(madkV3(side*pierW*0.60, deckY+0.78, pierZ0+abutDepth*0.5), madkV3(0.45, 0.92, abutDepth), 0)
	}

	// 2. Timber A-frame trestle bents on stone footings.
	bents := 4
	trestleZ0 := pierZ0 + abutDepth + 0.8
	trestleZ1 := pierZ1 - 0.8
	for b := 0; b < bents; b++ {
		t := float64(b) / float64(bents-1)
		bz := trestleZ0 + t*(trestleZ1-trestleZ0)
		// Stone footing blocks.
		for _, side := range []float64{-1, 1} {
			footX := side * (pierW*0.44 + 0.35)
			g.stone.addPrism(madkV3(footX, 0, bz), 0, deckY*0.24, 0.65, 0.52, 6, 0)
			// Sloped heavy timber trestle leg.
			legBot := madkV3(footX, deckY*0.20, bz)
			legTop := madkV3(side*pierW*0.40, deckY-0.18, bz)
			g.wood.addBeam(legBot, legTop, 0.34, 0.34)
			// Iron strap brackets at top & bottom of leg.
			g.iron.addBox(legTop, madkV3(0.42, 0.24, 0.42), 0)
		}
		// Horizontal cap beam & X-bracing between trestle legs.
		g.wood.addBeam(madkV3(-pierW*0.52, deckY-0.18, bz), madkV3(+pierW*0.52, deckY-0.18, bz), 0.32, 0.36)
		g.wood.addBeam(madkV3(-pierW*0.42, deckY*0.26, bz), madkV3(+pierW*0.38, deckY-0.25, bz), 0.18, 0.18)
		g.wood.addBeam(madkV3(+pierW*0.42, deckY*0.26, bz), madkV3(-pierW*0.38, deckY-0.25, bz), 0.18, 0.18)
	}

	// Longitudinal heavy timber stringers & spaced weathered oak deck planks.
	for _, sx := range []float64{-pierW * 0.40, 0, +pierW * 0.40} {
		g.wood.addBeam(madkV3(sx, deckY-0.12, pierZ0+abutDepth*0.7), madkV3(sx, deckY-0.12, pierZ1), 0.26, 0.28)
	}
	plankCount := int(math.Max(18, pierLen*2.4))
	plankStep := pierLen / float64(plankCount)
	for p := 0; p < plankCount; p++ {
		pz := pierZ0 + (float64(p)+0.5)*plankStep
		jitter := rng.rangeF(-0.04, 0.04)
		g.wood.addBox(madkV3(jitter, deckY+0.08, pz), madkV3(pierW+0.12, 0.14, plankStep*0.86), 0)
	}
	// Heavy timber deck edge curbs.
	for _, side := range []float64{-1, 1} {
		g.wood.addBox(madkV3(side*pierW*0.50, deckY+0.20, (pierZ0+pierZ1)*0.5), madkV3(0.24, 0.22, pierLen), 0)
	}

	// Side cargo loading platform cantilevered on -X.
	platW := w * 0.32
	platD := d * 0.30
	platZ := 0.0
	platX := -pierW*0.5 - platW*0.5
	g.wood.addBox(madkV3(platX, deckY+0.06, platZ), madkV3(platW, 0.18, platD), 0)
	// Diagonal timber knee braces under cargo platform.
	for _, dz := range []float64{-platD * 0.36, +platD * 0.36} {
		g.wood.addBeam(madkV3(-pierW*0.44, deckY-2.2, platZ+dz), madkV3(platX-platW*0.35, deckY-0.06, platZ+dz), 0.24, 0.24)
	}

	// 3. Cast-iron mooring bollards with coiled ropes & timber cargo winch.
	for _, side := range []float64{-1, 1} {
		for _, frac := range []float64{0.35, 0.65, 0.90} {
			bz := pierZ0 + pierLen*frac
			bx := side * (pierW * 0.46)
			g.iron.addCylinder(madkV3(bx, deckY+0.18, bz), madkV3(bx, deckY+0.78, bz), 0.16, 0.14, 10, true, true)
			g.iron.addCylinder(madkV3(bx, deckY+0.74, bz), madkV3(bx, deckY+0.88, bz), 0.22, 0.20, 10, true, true)
			g.iron.addBeam(madkV3(bx-0.28, deckY+0.62, bz), madkV3(bx+0.28, deckY+0.62, bz), 0.09, 0.09)
			// Coiled rope collar at bollard base.
			g.cloth.addTorus(madkV3(bx, deckY+0.30, bz), 0.21, 0.055, 12, 6)
			g.cloth.addTorus(madkV3(bx, deckY+0.40, bz), 0.19, 0.050, 12, 6)
		}
	}

	// Cargo winch derrick on the -X loading platform.
	wx := platX
	wz := platZ
	g.wood.addBeam(madkV3(wx, deckY+0.15, wz-0.75), madkV3(wx, deckY+2.6, wz-0.25), 0.20, 0.20)
	g.wood.addBeam(madkV3(wx, deckY+0.15, wz+0.75), madkV3(wx, deckY+2.6, wz+0.25), 0.20, 0.20)
	// Winch drum & brass crank.
	g.brass.addCylinder(madkV3(wx, deckY+1.15, wz-0.55), madkV3(wx, deckY+1.15, wz+0.55), 0.24, 0.24, 12, true, true)
	g.iron.addBeam(madkV3(wx, deckY+1.15, wz+0.62), madkV3(wx+0.42, deckY+1.45, wz+0.62), 0.06, 0.06)
	// Slanted timber crane boom & hanging hoist rope + iron hook.
	boomTip := madkV3(wx-platW*0.72, deckY+3.8, wz)
	g.wood.addBeam(madkV3(wx, deckY+1.6, wz), boomTip, 0.18, 0.18)
	g.cloth.addCylinder(boomTip, boomTip.add(madkV3(0, -1.9, 0)), 0.035, 0.035, 6, false, false)
	g.iron.addTorus(boomTip.add(madkV3(0, -2.02, 0)), 0.14, 0.04, 10, 6)

	// 4. Curved rope-railed boarding ramp extending off +X edge.
	if gangway {
		rampLen := math.Max(3.6, w*0.52)
		rampW := math.Max(1.5, pierW*0.36)
		rampZ := pierZ1 - d*0.24
		rampX0 := pierW * 0.48
		rampSegs := 10
		archRise := 0.55
		prevPosts := [2]madkVec3{}
		hasPrev := false

		for i := 0; i < rampSegs; i++ {
			t0 := float64(i) / float64(rampSegs)
			t1 := float64(i+1) / float64(rampSegs)
			tm := (t0 + t1) * 0.5
			x0 := rampX0 + t0*rampLen
			x1 := rampX0 + t1*rampLen
			xm := rampX0 + tm*rampLen
			y0 := deckY + 0.10 + math.Sin(t0*math.Pi)*archRise
			y1 := deckY + 0.10 + math.Sin(t1*math.Pi)*archRise
			ym := deckY + 0.10 + math.Sin(tm*math.Pi)*archRise

			// Ramp deck plank & cleat.
			g.wood.addBox(madkV3(xm, ym, rampZ), madkV3((x1-x0)*0.94, 0.12, rampW), 0)
			g.wood.addBox(madkV3(xm, ym+0.08, rampZ), madkV3(0.08, 0.05, rampW*0.88), 0)
			// Curved side stringers.
			for _, side := range []float64{-1, 1} {
				sz := rampZ + side*rampW*0.48
				g.wood.addBeam(madkV3(x0, y0-0.08, sz), madkV3(x1, y1-0.08, sz), 0.12, 0.16)
			}
			// Stanchion posts & sagging rope railings at every other segment.
			if i%2 == 0 || i == rampSegs-1 {
				curPosts := [2]madkVec3{}
				for idx, side := range []float64{-1, 1} {
					sz := rampZ + side*rampW*0.48
					pBot := madkV3(x1, y1, sz)
					pTop := madkV3(x1, y1+1.05, sz)
					g.wood.addCylinder(pBot, pTop, 0.055, 0.045, 8, false, true)
					g.brass.addSphere(pTop.add(madkV3(0, 0.06, 0)), 0.065, 6, 8)
					curPosts[idx] = pTop
					if hasPrev {
						g.cloth.addCatenaryRope(prevPosts[idx], pTop, 0.14, 0.032, 6)
					}
				}
				prevPosts = curPosts
				hasPrev = true
			}
		}
	}

	// 5. Tall harbor signal mast & billowing pennant banner at pier head.
	mastPos := madkV3(-pierW*0.36, 0, pierZ1-0.65)
	mastTopY := h
	g.wood.addCylinder(madkV3(mastPos.x, deckY+0.12, mastPos.z), madkV3(mastPos.x, mastTopY-0.25, mastPos.z), 0.22, 0.09, 10, true, true)
	g.brass.addSphere(madkV3(mastPos.x, mastTopY-0.12, mastPos.z), 0.18, 8, 10)
	// Cross yardarm.
	yardY := deckY + (mastTopY-deckY)*0.68
	g.wood.addBeam(madkV3(mastPos.x-1.6, yardY, mastPos.z), madkV3(mastPos.x+1.6, yardY, mastPos.z), 0.10, 0.10)
	// Billowing swallowtail pennant banner.
	penYaw := rng.rangeF(-0.5, 0.5)
	penDir := madkV3(math.Sin(penYaw), 0, math.Cos(penYaw)).norm()
	penSide := madkV3(penDir.z, 0, -penDir.x)
	penLen := math.Max(2.6, d*0.24)
	penH0 := 0.95
	penSegs := 7
	penBaseY := mastTopY - 0.75
	for s := 0; s < penSegs; s++ {
		t0 := float64(s) / float64(penSegs)
		t1 := float64(s+1) / float64(penSegs)
		wave0 := math.Sin(t0*math.Pi*2.2+rng.rangeF(0, 0.01)) * 0.22 * t0
		wave1 := math.Sin(t1*math.Pi*2.2) * 0.22 * t1
		h0 := penH0 * (1.0 - 0.72*t0)
		h1 := penH0 * (1.0 - 0.72*t1)
		c0 := madkV3(mastPos.x, penBaseY, mastPos.z).add(penDir.scale(0.12 + t0*penLen)).add(penSide.scale(wave0))
		c1 := madkV3(mastPos.x, penBaseY, mastPos.z).add(penDir.scale(0.12 + t1*penLen)).add(penSide.scale(wave1))
		// Double-sided banner ribbon.
		p00 := c0.add(madkV3(0, -h0*0.5, 0))
		p01 := c0.add(madkV3(0, +h0*0.5, 0))
		p10 := c1.add(madkV3(0, -h1*0.5, 0))
		p11 := c1.add(madkV3(0, +h1*0.5, 0))
		g.cloth.addQuad(p00, p10, p11, p01, t0, 0, t1, 1)
		g.cloth.addQuad(p10, p00, p01, p11, t0, 0, t1, 1)
	}

	// 6. Hanging iron sky-lanterns along both pier edges.
	if beacons {
		for _, side := range []float64{-1, 1} {
			for _, frac := range []float64{0.32, 0.62, 0.92} {
				lz := pierZ0 + pierLen*frac
				lx := side * (pierW * 0.48)
				postBot := madkV3(lx, deckY+0.18, lz)
				postTop := madkV3(lx, deckY+2.55, lz)
				hookTip := madkV3(lx+side*0.52, deckY+2.38, lz)
				g.iron.addCylinder(postBot, postTop, 0.055, 0.04, 8, false, true)
				g.iron.addBeam(postTop, hookTip, 0.05, 0.05)
				// Hanging chain & glowing amber lantern globe.
				lanCenter := hookTip.add(madkV3(0, -0.34, 0))
				g.iron.addCylinder(hookTip, lanCenter.add(madkV3(0, 0.16, 0)), 0.02, 0.02, 6, false, false)
				g.iron.addCylinder(lanCenter.add(madkV3(0, 0.14, 0)), lanCenter.add(madkV3(0, 0.24, 0)), 0.20, 0.05, 6, true, true)
				g.beacon.addPrism(madkV3(lanCenter.x, 0, lanCenter.z), lanCenter.y-0.16, lanCenter.y+0.14, 0.14, 0.16, 6, 0)
				g.iron.addCylinder(lanCenter.add(madkV3(0, -0.22, 0)), lanCenter.add(madkV3(0, -0.16, 0)), 0.08, 0.15, 6, true, true)
			}
		}
	}
}

// --- Style 3: Dieselpunk Zeppelin Hangar Mooring Pylon ---

func madkBuildDieselpunk(g *madkGeom, w, d, h float64, gangway, beacons bool, rng *madkRNG) {
	origin := madkV3(0, 0, 0)
	baseH := math.Max(2.6, h*0.14)
	cabY := h * 0.68
	dockY := h * 0.87

	// 1. Monumental stepped octagonal concrete bunker base.
	baseR := w * 0.50
	g.stone.addPrism(origin, 0, baseH*0.48, baseR, baseR*0.92, 8, math.Pi/8)
	g.stone.addPrism(origin, baseH*0.48, baseH, baseR*0.84, baseR*0.72, 8, math.Pi/8)
	// Heavy corner pilasters & steel blast doors on -Z and +Z faces.
	for i := 0; i < 8; i++ {
		ang := math.Pi/8 + float64(i)*math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p := madkV3(ca*baseR*0.82, baseH*0.48, sa*baseR*0.82)
		g.stone.addBox(p, madkV3(w*0.09, baseH*0.96, w*0.14), -ang+math.Pi*0.5)
	}
	for _, zSide := range []float64{-1, 1} {
		g.iron.addBox(madkV3(0, baseH*0.42, zSide*baseR*0.80), madkV3(w*0.22, baseH*0.72, 0.24), 0)
		// Timber bumper fender at bunker apron.
		g.wood.addBox(madkV3(0, 0.22, zSide*baseR*0.96), madkV3(w*0.30, 0.26, 0.22), 0)
	}

	// 2. Towering Art-Deco ribbed steel mooring pylon.
	coreBotR := w * 0.24
	coreTopR := w * 0.11
	g.iron.addPrism(origin, baseH, dockY, coreBotR, coreTopR, 8, math.Pi/8)

	// 8 vertical Art-Deco stepped fin ribs radiating around the shaft.
	ribSteps := 3
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		for st := 0; st < ribSteps; st++ {
			t0 := float64(st) / float64(ribSteps)
			t1 := float64(st+1) / float64(ribSteps)
			y0 := baseH + (dockY-baseH)*t0*0.92
			y1 := baseH + (dockY-baseH)*t1*0.92
			rCore := coreBotR*(1.0-t0) + coreTopR*t0
			finDepth := (w*0.13)*(1.0-0.45*t0) + 0.12
			finCenter := madkV3(ca*(rCore+finDepth*0.45), (y0+y1)*0.5, sa*(rCore+finDepth*0.45))
			g.iron.addBox(finCenter, madkV3(0.22, y1-y0, finDepth), -ang+math.Pi*0.5)
			// Brass art-deco shoulder trim cap.
			capCenter := madkV3(ca*(rCore+finDepth*0.55), y1, sa*(rCore+finDepth*0.55))
			g.brass.addBox(capCenter, madkV3(0.28, 0.14, finDepth*0.92), -ang+math.Pi*0.5)
		}
	}
	// Structural horizontal steel collar rings.
	for r := 1; r <= 5; r++ {
		frac := float64(r) / 6.0
		ry := baseH + (dockY-baseH)*frac
		rr := coreBotR*(1.0-frac) + coreTopR*frac + 0.16
		g.iron.addTorus(madkV3(0, ry, 0), rr, 0.11, 16, 6)
	}

	// 3. Streamlined circular observation cab & exterior catwalk.
	cabR := w * 0.34
	cabH := math.Max(2.2, h*0.095)
	// Fluted under-skirt.
	g.iron.addPrism(origin, cabY-cabH*0.55, cabY, coreTopR*1.55, cabR*0.96, 16, 0)
	// Lower cab hull wall.
	g.iron.addPrism(origin, cabY, cabY+cabH*0.42, cabR*0.98, cabR*1.02, 16, 0)
	// Panoramic window band (emissive warm glow if beacons enabled, dark iron trim otherwise).
	if beacons {
		g.beacon.addPrism(origin, cabY+cabH*0.42, cabY+cabH*0.84, cabR*0.97, cabR*0.94, 16, 0)
	} else {
		g.iron.addPrism(origin, cabY+cabH*0.42, cabY+cabH*0.84, cabR*0.97, cabR*0.94, 16, 0)
	}
	// Window mullions in brass.
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		g.brass.addBeam(
			madkV3(ca*cabR*0.99, cabY+cabH*0.40, sa*cabR*0.99),
			madkV3(ca*cabR*0.96, cabY+cabH*0.86, sa*cabR*0.96),
			0.08, 0.08,
		)
	}
	// Stepped conical art-deco cab roof.
	g.iron.addPrism(origin, cabY+cabH*0.84, cabY+cabH*1.12, cabR*1.04, cabR*0.62, 16, 0)
	g.brass.addTorus(madkV3(0, cabY+cabH*0.85, 0), cabR*1.04, 0.09, 20, 6)

	// Exterior industrial catwalk around the cab.
	catR := cabR + 0.85
	g.iron.addPrism(origin, cabY-0.14, cabY+0.06, catR, catR, 16, 0)
	g.iron.addTorus(madkV3(0, cabY+1.05, 0), catR*0.98, 0.045, 20, 6)
	g.iron.addTorus(madkV3(0, cabY+0.55, 0), catR*0.98, 0.035, 20, 6)
	for i := 0; i < 16; i++ {
		ang := float64(i) / 16.0 * 2.0 * math.Pi
		if gangway && math.Abs(ang-math.Pi*0.5) < 0.25 {
			continue
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		g.iron.addCylinder(
			madkV3(ca*catR*0.98, cabY+0.06, sa*catR*0.98),
			madkV3(ca*catR*0.98, cabY+1.05, sa*catR*0.98),
			0.038, 0.038, 6, false, true,
		)
	}

	// 4. Articulated industrial steel boarding gangway along +Z.
	if gangway {
		gwLen := math.Max(3.8, d*0.56)
		gwW := math.Max(1.8, w*0.22)
		gwZ0 := catR * 0.94
		gwZ1 := gwZ0 + gwLen
		// Planked deck & boxed steel side girders.
		g.wood.addBox(madkV3(0, cabY+0.02, (gwZ0+gwZ1)*0.5), madkV3(gwW*0.88, 0.14, gwLen), 0)
		for _, side := range []float64{-1, 1} {
			sx := side * gwW * 0.5
			g.iron.addBox(madkV3(sx, cabY+0.55, (gwZ0+gwZ1)*0.5), madkV3(0.16, 1.15, gwLen), 0)
			g.brass.addBeam(madkV3(sx, cabY+1.16, gwZ0), madkV3(sx, cabY+1.16, gwZ1), 0.09, 0.09)
			// Under-truss diagonal strut back to main pylon.
			g.iron.addBeam(madkV3(sx*0.85, cabY-2.4, coreBotR*0.75), madkV3(sx, cabY-0.08, gwZ0+gwLen*0.65), 0.16, 0.16)
		}
		// Overhead gantry frames along gangway.
		for f := 1; f <= 3; f++ {
			fz := gwZ0 + gwLen*float64(f)/3.2
			g.iron.addBeam(madkV3(-gwW*0.5, cabY+1.12, fz), madkV3(-gwW*0.5, cabY+2.35, fz), 0.12, 0.12)
			g.iron.addBeam(madkV3(+gwW*0.5, cabY+1.12, fz), madkV3(+gwW*0.5, cabY+2.35, fz), 0.12, 0.12)
			g.iron.addBeam(madkV3(-gwW*0.56, cabY+2.35, fz), madkV3(+gwW*0.56, cabY+2.35, fz), 0.14, 0.14)
		}
		// Telescoping nose bumper pad at tip.
		g.brass.addBox(madkV3(0, cabY+0.20, gwZ1+0.14), madkV3(gwW*1.08, 0.42, 0.24), 0)
	}

	// 5. Hydrogen refueling hose manifold, storage tanks & supply risers.
	tankX := -baseR * 0.72
	for _, dz := range []float64{-0.72, +0.72} {
		g.brass.addCylinder(madkV3(tankX, baseH*0.52, dz-0.9), madkV3(tankX, baseH*0.52, dz+0.9), 0.34, 0.34, 12, true, true)
		g.iron.addTorus(madkV3(tankX, baseH*0.52, dz-0.45), 0.36, 0.04, 12, 6)
		g.iron.addTorus(madkV3(tankX, baseH*0.52, dz+0.45), 0.36, 0.04, 12, 6)
	}
	// Twin vertical hydrogen riser pipes & valve manifold at cab level.
	for _, oz := range []float64{-0.22, +0.22} {
		rBot := madkV3(-coreBotR-0.25, baseH*0.75, oz)
		rTop := madkV3(-coreTopR-0.30, dockY-0.3, oz)
		g.brass.addCylinder(rBot, rTop, 0.09, 0.09, 8, true, true)
	}
	// Draped catenary refueling hoses looped at the upper docking manifold.
	hoseSag := rng.rangeF(0.45, 0.75)
	g.cloth.addCatenaryRope(madkV3(-coreTopR-0.30, dockY-0.5, -0.22), madkV3(-catR*0.88, cabY+0.95, -0.55), hoseSag, 0.065, 10)
	g.cloth.addCatenaryRope(madkV3(-coreTopR-0.30, dockY-0.5, +0.22), madkV3(-catR*0.88, cabY+0.95, +0.55), hoseSag*0.85, 0.065, 10)
	// Brass manifold valve wheels at cab catwalk.
	g.brass.addTorus(madkV3(-catR*0.92, cabY+1.05, -0.55), 0.20, 0.035, 12, 6)
	g.brass.addTorus(madkV3(-catR*0.92, cabY+1.05, +0.55), 0.20, 0.035, 12, 6)

	// 6. Zeppelin nose-cone docking cup, hydraulic struts & red aviation beacons.
	g.iron.addPrism(origin, dockY, dockY+0.65, coreTopR*1.45, coreTopR*1.35, 12, 0)
	g.brass.addCylinder(madkV3(0, dockY+0.65, 0), madkV3(0, dockY+1.45, 0), coreTopR*0.70, coreTopR*1.15, 16, true, true)
	// Hydraulic shock-absorber struts around the docking cup.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		g.brass.addCylinder(
			madkV3(ca*coreTopR*1.25, dockY+0.10, sa*coreTopR*1.25),
			madkV3(ca*coreTopR*0.95, dockY+1.35, sa*coreTopR*0.95),
			0.08, 0.06, 8, true, true,
		)
	}
	// Tall lightning spire finial reaching h.
	spireY0 := dockY + 1.45
	spireY1 := h - 0.28
	if spireY1 > spireY0+0.2 {
		g.iron.addCylinder(madkV3(0, spireY0, 0), madkV3(0, spireY1, 0), coreTopR*0.36, 0.06, 10, true, true)
	}

	if beacons {
		// Top red aviation warning beacon.
		g.beacon.addSphere(madkV3(0, h-0.16, 0), 0.24, 8, 12)
		// 4 perimeter obstruction beacons on cab roof.
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			ca, sa := math.Cos(ang), math.Sin(ang)
			bp := madkV3(ca*cabR*0.92, cabY+cabH*1.04, sa*cabR*0.92)
			g.iron.addCylinder(bp, bp.add(madkV3(0, 0.35, 0)), 0.04, 0.04, 6, false, true)
			g.beacon.addSphere(bp.add(madkV3(0, 0.45, 0)), 0.13, 6, 8)
		}
	}
}

// --- Scene & Material Assembly ---

func madkBuildScene(opts madkOptions) (*scenemodel.Built, madkReport, error) {
	spec, ok := madkStyleSpecFor(opts.Style)
	if !ok {
		return nil, madkReport{}, fmt.Errorf("gen mesh airshipdock: unknown style %q", opts.Style)
	}

	w := opts.Width
	if w <= 0 {
		w = spec.defaultWidth
	}
	d := opts.Depth
	if d <= 0 {
		d = spec.defaultDepth
	}
	h := opts.Height
	if h <= 0 {
		h = spec.defaultHeight
	}

	rng := madkNewRNG(opts.Seed)
	var geom madkGeom

	switch opts.Style {
	case "steampunk":
		madkBuildSteampunk(&geom, w, d, h, opts.Gangway, opts.Beacons, rng)
	case "fantasy":
		madkBuildFantasy(&geom, w, d, h, opts.Gangway, opts.Beacons, rng)
	case "dieselpunk":
		madkBuildDieselpunk(&geom, w, d, h, opts.Gangway, opts.Beacons, rng)
	}

	// Ground mesh so minimum Y is exactly 0.
	minY := math.Inf(1)
	for _, sm := range geom.allSubmeshes() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, madkReport{}, fmt.Errorf("gen mesh airshipdock: generated empty geometry for style %q", opts.Style)
	}
	for _, sm := range geom.allSubmeshes() {
		for i := range sm.positions {
			sm.positions[i].Y = float32(float64(sm.positions[i].Y) - minY)
		}
	}

	// Style-tuned beacon & cloth materials.
	beaconColor := math3d.Vec4{X: 1.0, Y: 0.72, Z: 0.24, W: 1.0}
	beaconEmit := math3d.Vec3{X: 1.85, Y: 1.15, Z: 0.28}
	clothColor := math3d.Vec4{X: 0.76, Y: 0.20, Z: 0.16, W: 1.0}
	if opts.Style == "dieselpunk" {
		beaconColor = math3d.Vec4{X: 0.98, Y: 0.18, Z: 0.14, W: 1.0}
		beaconEmit = math3d.Vec3{X: 2.10, Y: 0.24, Z: 0.18}
		clothColor = math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0}
	} else if opts.Style == "fantasy" {
		clothColor = math3d.Vec4{X: 0.64, Y: 0.16, Z: 0.22, W: 1.0}
	}

	type madkSlot struct {
		name string
		mesh *madkSubmesh
		mat  scenemodel.Material
	}

	slots := []madkSlot{
		{
			name: "airshipdock_iron",
			mesh: &geom.iron,
			mat: scenemodel.Material{
				Name:      "airshipdock_iron",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.82,
			},
		},
		{
			name: "airshipdock_brass",
			mesh: &geom.brass,
			mat: scenemodel.Material{
				Name:      "airshipdock_brass",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.56, Z: 0.24, W: 1.0},
				Roughness: 0.30,
				Metallic:  0.88,
			},
		},
		{
			name: "airshipdock_wood",
			mesh: &geom.wood,
			mat: scenemodel.Material{
				Name:      "airshipdock_wood",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.28, Z: 0.17, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.04,
			},
		},
		{
			name: "airshipdock_stone",
			mesh: &geom.stone,
			mat: scenemodel.Material{
				Name:      "airshipdock_stone",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.51, Z: 0.48, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.03,
			},
		},
		{
			name: "airshipdock_cloth",
			mesh: &geom.cloth,
			mat: scenemodel.Material{
				Name:      "airshipdock_cloth",
				BaseColor: clothColor,
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			name: "airshipdock_beacon",
			mesh: &geom.beacon,
			mat: scenemodel.Material{
				Name:      "airshipdock_beacon",
				BaseColor: beaconColor,
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  beaconEmit,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.WithArea(sl.mesh.positions, sl.mesh.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		nextID++

		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sl.mesh.positions {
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
	node := scene3d.NewNode("airshipdock")
	if err := root.AddChild(node); err != nil {
		return nil, madkReport{}, fmt.Errorf("gen mesh airshipdock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"airshipdock": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "airshipdock",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := madkReport{
		Style:     opts.Style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Gangway:   opts.Gangway,
		Beacons:   opts.Beacons,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: madkCleanVec3(bMin),
		BoundsMax: madkCleanVec3(bMax),
	}
	return built, rep, nil
}
