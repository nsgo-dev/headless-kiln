package meshpo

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshpodiumCommand = &clikit.Command{
	Name:    "meshpodium",
	Summary: "Generate procedural winners podium, trophy plinth, press lectern, and ceremony stage GLBs (olympic, motorsport, lectern, esports, award, marble)",
	Define:  mpdmDefine,
}

const (
	mpdmDefaultPreset = "olympic"
	mpdmDefaultScale  = 1.0
	mpdmDefaultSeed   = int64(1)
	mpdmMinMics       = 0
	mpdmMaxMics       = 3
)

type mpdmOptions struct {
	preset   string
	scale    float64
	trophy   bool
	backdrop bool
	mics     int
	finish   string
	seed     int64
}

type mpdmReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Trophy    bool       `json:"trophy"`
	Backdrop  bool       `json:"backdrop"`
	Mics      int        `json:"mics"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpdmResult struct {
	clikit.Result
	mpdmReport
}

func mpdmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		trophy   bool
		backdrop bool
		mics     int
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpdmDefaultPreset, "podium `style`: olympic, motorsport, lectern, esports, award, or marble; kiln gen mesh pulpit makes church pulpits")
	fs.Float64Var(&scale, "scale", mpdmDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&trophy, "trophy", true, "include championship trophy cup (style default applies if omitted)")
	fs.BoolVar(&backdrop, "backdrop", false, "include sponsor or ceremony backdrop wall (style default applies if omitted)")
	fs.IntVar(&mics, "mics", 0, "number of gooseneck microphones (0..3; lectern defaults to 2 if omitted)")
	fs.StringVar(&finish, "finish", "", "material `finish`: classic, racing, wood, esports, or marble (empty uses style default)")
	fs.Int64Var(&seed, "seed", mpdmDefaultSeed, "deterministic PRNG `seed` for procedural detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh podium takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh podium needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "olympic", "motorsport", "lectern", "esports", "award", "marble":
		default:
			return clikit.Usagef("-style must be olympic, motorsport, lectern, esports, award, or marble, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if mics < mpdmMinMics || mics > mpdmMaxMics {
			return clikit.Usagef("-mics must be in [%d, %d], got %d", mpdmMinMics, mpdmMaxMics, mics)
		}

		explicit := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			explicit[f.Name] = true
		})

		resolvedTrophy := trophy
		if !explicit["trophy"] {
			resolvedTrophy = preset != "lectern"
		}
		resolvedBackdrop := backdrop
		if !explicit["backdrop"] {
			resolvedBackdrop = preset == "motorsport" || preset == "award"
		}
		resolvedMics := mics
		if !explicit["mics"] {
			if preset == "lectern" {
				resolvedMics = 2
			} else {
				resolvedMics = 0
			}
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mpdmDefaultFinishForPreset(preset)
		} else {
			switch finish {
			case "classic", "racing", "wood", "esports", "marble":
			default:
				return clikit.Usagef("-finish must be classic, racing, wood, esports, or marble, got %q", finish)
			}
		}

		opts := mpdmOptions{
			preset:   preset,
			scale:    scale,
			trophy:   resolvedTrophy,
			backdrop: resolvedBackdrop,
			mics:     resolvedMics,
			finish:   finish,
			seed:     seed,
		}

		rep, err := mpdmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpdmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpodium"},
			mpdmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, trophy=%t, backdrop=%t, mics=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Trophy, rep.Backdrop, rep.Mics, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mpdmDefaultFinishForPreset(preset string) string {
	switch preset {
	case "motorsport":
		return "racing"
	case "lectern":
		return "wood"
	case "esports":
		return "esports"
	case "marble":
		return "marble"
	default:
		return "classic"
	}
}

type mpdmPalette struct {
	bodyColor     [3]float64
	bodyRough     float32
	bodyMetal     float32
	topColor      [3]float64
	topRough      float32
	topMetal      float32
	backdropColor [3]float64
	backdropRough float32
	backdropMetal float32
	accentColor   [3]float64
	accentRough   float32
	accentMetal   float32
	emissiveColor [3]float64
	emissiveGain  float64
}

func mpdmPaletteForFinish(finish string, preset string) mpdmPalette {
	switch finish {
	case "racing":
		return mpdmPalette{
			bodyColor:     [3]float64{0.14, 0.15, 0.17},
			bodyRough:     0.42,
			bodyMetal:     0.35,
			topColor:      [3]float64{0.09, 0.09, 0.10},
			topRough:      0.78,
			topMetal:      0.05,
			backdropColor: [3]float64{0.10, 0.14, 0.24},
			backdropRough: 0.45,
			backdropMetal: 0.12,
			accentColor:   [3]float64{0.82, 0.10, 0.12},
			accentRough:   0.32,
			accentMetal:   0.18,
			emissiveColor: [3]float64{0.95, 0.98, 1.0},
			emissiveGain:  1.7,
		}
	case "wood":
		return mpdmPalette{
			bodyColor:     [3]float64{0.28, 0.16, 0.09},
			bodyRough:     0.48,
			bodyMetal:     0.04,
			topColor:      [3]float64{0.20, 0.11, 0.06},
			topRough:      0.34,
			topMetal:      0.06,
			backdropColor: [3]float64{0.12, 0.18, 0.30},
			backdropRough: 0.72,
			backdropMetal: 0.02,
			accentColor:   [3]float64{0.10, 0.10, 0.11},
			accentRough:   0.85,
			accentMetal:   0.02,
			emissiveColor: [3]float64{1.0, 0.88, 0.68},
			emissiveGain:  1.3,
		}
	case "esports":
		return mpdmPalette{
			bodyColor:     [3]float64{0.10, 0.11, 0.14},
			bodyRough:     0.30,
			bodyMetal:     0.72,
			topColor:      [3]float64{0.16, 0.17, 0.21},
			topRough:      0.38,
			topMetal:      0.55,
			backdropColor: [3]float64{0.07, 0.08, 0.12},
			backdropRough: 0.35,
			backdropMetal: 0.45,
			accentColor:   [3]float64{0.18, 0.20, 0.28},
			accentRough:   0.26,
			accentMetal:   0.65,
			emissiveColor: [3]float64{0.08, 0.86, 1.0},
			emissiveGain:  2.2,
		}
	case "marble":
		return mpdmPalette{
			bodyColor:     [3]float64{0.89, 0.87, 0.83},
			bodyRough:     0.28,
			bodyMetal:     0.04,
			topColor:      [3]float64{0.80, 0.77, 0.72},
			topRough:      0.32,
			topMetal:      0.04,
			backdropColor: [3]float64{0.84, 0.81, 0.76},
			backdropRough: 0.34,
			backdropMetal: 0.03,
			accentColor:   [3]float64{0.58, 0.12, 0.14},
			accentRough:   0.62,
			accentMetal:   0.05,
			emissiveColor: [3]float64{1.0, 0.92, 0.76},
			emissiveGain:  1.4,
		}
	default: // classic
		topCol := [3]float64{0.12, 0.24, 0.54}
		if preset == "award" {
			topCol = [3]float64{0.66, 0.08, 0.10}
		}
		return mpdmPalette{
			bodyColor:     [3]float64{0.93, 0.93, 0.94},
			bodyRough:     0.42,
			bodyMetal:     0.05,
			topColor:      topCol,
			topRough:      0.86,
			topMetal:      0.02,
			backdropColor: [3]float64{0.11, 0.16, 0.32},
			backdropRough: 0.65,
			backdropMetal: 0.05,
			accentColor:   [3]float64{0.68, 0.09, 0.11},
			accentRough:   0.78,
			accentMetal:   0.04,
			emissiveColor: [3]float64{1.0, 0.94, 0.82},
			emissiveGain:  1.5,
		}
	}
}

type mpdmRNG struct {
	state uint64
}

func mpdmNewRNG(seed int64) *mpdmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mpdmRNG{state: s}
}

func (r *mpdmRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mpdmRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mpdmRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mpdmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mpdmMats struct {
	body     *mpdmSubmesh
	top      *mpdmSubmesh
	gold     *mpdmSubmesh
	silver   *mpdmSubmesh
	bronze   *mpdmSubmesh
	backdrop *mpdmSubmesh
	accent   *mpdmSubmesh
	emissive *mpdmSubmesh
}

func mpdmNewMats() *mpdmMats {
	return &mpdmMats{
		body:     &mpdmSubmesh{},
		top:      &mpdmSubmesh{},
		gold:     &mpdmSubmesh{},
		silver:   &mpdmSubmesh{},
		bronze:   &mpdmSubmesh{},
		backdrop: &mpdmSubmesh{},
		accent:   &mpdmSubmesh{},
		emissive: &mpdmSubmesh{},
	}
}

func mpdmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mpdmCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func (m *mpdmSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpdmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpdmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuad emits a CCW quad (p0, p1, p2, p3) with computed flat outward normal.
func (m *mpdmSubmesh) addQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mpdmCross3(e1x, e1y, e1z, e2x, e2y, e2z)
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uScale, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uScale, vScale)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vScale)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

// addBox emits an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (m *mpdmSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	w, h, d := x1-x0, y1-y0, z1-z0
	if w < 1e-6 || h < 1e-6 || d < 1e-6 {
		return
	}
	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, w, h)
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, w, h)
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, d, h)
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, d, h)
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, w, d)
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, w, d)
}

// addBoxCenter emits an axis-aligned box centered in X/Z resting on y0 with height h.
func (m *mpdmSubmesh) addBoxCenter(cx, y0, cz, w, h, d float64) {
	m.addBox(cx-w*0.5, y0, cz-d*0.5, cx+w*0.5, y0+h, cz+d*0.5)
}

// addOctagonPrism emits a chamfered/beveled vertical prism (8-sided) resting on y0.
func (m *mpdmSubmesh) addOctagonPrism(cx, y0, cz, w, h, d, chamfer float64) {
	hw, hd := w*0.5, d*0.5
	c := math.Min(chamfer, math.Min(hw*0.45, hd*0.45))
	if c < 1e-5 {
		m.addBoxCenter(cx, y0, cz, w, h, d)
		return
	}
	pts := [8][2]float64{
		{cx - hw + c, cz + hd},
		{cx + hw - c, cz + hd},
		{cx + hw, cz + hd - c},
		{cx + hw, cz - hd + c},
		{cx + hw - c, cz - hd},
		{cx - hw + c, cz - hd},
		{cx - hw, cz - hd + c},
		{cx - hw, cz + hd - c},
	}
	y1 := y0 + h
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		p0 := [3]float64{pts[i][0], y0, pts[i][1]}
		p1 := [3]float64{pts[j][0], y0, pts[j][1]}
		p2 := [3]float64{pts[j][0], y1, pts[j][1]}
		p3 := [3]float64{pts[i][0], y1, pts[i][1]}
		segLen := math.Hypot(pts[j][0]-pts[i][0], pts[j][1]-pts[i][1])
		m.addQuad(p0, p1, p2, p3, segLen, h)
	}
	// Top cap
	topCenter := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	topRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := (pts[i][0] - (cx - hw)) / w
		v := (pts[i][1] - (cz - hd)) / d
		topRing[i] = m.addVertex(pts[i][0], y1, pts[i][1], 0, 1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		m.addTri(topCenter, topRing[i], topRing[(i+1)%8])
	}
	// Bottom cap
	botCenter := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	botRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := (pts[i][0] - (cx - hw)) / w
		v := (pts[i][1] - (cz - hd)) / d
		botRing[i] = m.addVertex(pts[i][0], y0, pts[i][1], 0, -1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		m.addTri(botCenter, botRing[(i+1)%8], botRing[i])
	}
}

// addCylinder emits a tapered cylinder resting on y0 with height h and caps.
func (m *mpdmSubmesh) addCylinder(cx, y0, cz, rBot, rTop, h float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + h
	dr := rBot - rTop
	botSide := make([]uint32, segs+1)
	topSide := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mpdmNormalize3(ca*h, dr, sa*h)
		botSide[i] = m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, nx, ny, nz, t, 0)
		topSide[i] = m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, nx, ny, nz, t, h)
	}
	for i := 0; i < segs; i++ {
		m.addTri(botSide[i], topSide[i], topSide[i+1])
		m.addTri(botSide[i], topSide[i+1], botSide[i+1])
	}
	if rTop > 1e-5 {
		tc := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(tc, ring[(i+1)%segs], ring[i])
		}
	}
	if rBot > 1e-5 {
		bc := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(bc, ring[i], ring[(i+1)%segs])
		}
	}
}

// addFlutedColumn emits a classical fluted column resting on y0.
func (m *mpdmSubmesh) addFlutedColumn(cx, y0, cz, r, h float64, flutes int) {
	if flutes < 8 {
		flutes = 8
	}
	segs := flutes * 2
	y1 := y0 + h
	botSide := make([]uint32, segs+1)
	topSide := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		fluteDepth := 1.0
		if i%2 == 1 {
			fluteDepth = 0.88
		}
		rad := r * fluteDepth
		ca, sa := math.Cos(ang), math.Sin(ang)
		botSide[i] = m.addVertex(cx+ca*rad, y0, cz+sa*rad, ca, 0, sa, t, 0)
		topSide[i] = m.addVertex(cx+ca*rad, y1, cz+sa*rad, ca, 0, sa, t, h)
	}
	for i := 0; i < segs; i++ {
		m.addTri(botSide[i], topSide[i], topSide[i+1])
		m.addTri(botSide[i], topSide[i+1], botSide[i+1])
	}
	tc := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	bc := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	topCap := make([]uint32, segs)
	botCap := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		fluteDepth := 1.0
		if i%2 == 1 {
			fluteDepth = 0.88
		}
		rad := r * fluteDepth
		ca, sa := math.Cos(ang), math.Sin(ang)
		topCap[i] = m.addVertex(cx+ca*rad, y1, cz+sa*rad, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		botCap[i] = m.addVertex(cx+ca*rad, y0, cz+sa*rad, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		m.addTri(tc, topCap[(i+1)%segs], topCap[i])
		m.addTri(bc, botCap[i], botCap[(i+1)%segs])
	}
}

// addLathe revolves a (radius, yOffset) profile around vertical axis (cx, cz) starting at y0.
func (m *mpdmSubmesh) addLathe(cx, y0, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rings := make([][]uint32, len(profile))
	for ri, pt := range profile {
		r, py := pt[0], y0+pt[1]
		var nr, ny float64
		if ri == 0 {
			dr := profile[1][0] - profile[0][0]
			dy := profile[1][1] - profile[0][1]
			nr, ny = dy, -dr
		} else if ri == len(profile)-1 {
			dr := profile[ri][0] - profile[ri-1][0]
			dy := profile[ri][1] - profile[ri-1][1]
			nr, ny = dy, -dr
		} else {
			dr := profile[ri+1][0] - profile[ri-1][0]
			dy := profile[ri+1][1] - profile[ri-1][1]
			nr, ny = dy, -dr
		}
		vCoord := float64(ri) / float64(len(profile)-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = m.addVertex(cx+ca*r, py, cz+sa*r, ca*nr, ny, sa*nr, t, vCoord)
		}
		rings[ri] = ring
	}
	for ri := 0; ri < len(profile)-1; ri++ {
		for i := 0; i < segs; i++ {
			a := rings[ri][i]
			b := rings[ri+1][i]
			c := rings[ri+1][i+1]
			d := rings[ri][i+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
	// Close bottom and top if open
	if first := profile[0]; first[0] > 1e-5 {
		bc := m.addVertex(cx, y0+first[1], cz, 0, -1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = m.addVertex(cx+ca*first[0], y0+first[1], cz+sa*first[0], 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(bc, capRing[i], capRing[(i+1)%segs])
		}
	}
	if last := profile[len(profile)-1]; last[0] > 1e-5 {
		tc := m.addVertex(cx, y0+last[1], cz, 0, 1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = m.addVertex(cx+ca*last[0], y0+last[1], cz+sa*last[0], 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(tc, capRing[(i+1)%segs], capRing[i])
		}
	}
}

// addTubePath sweeps a circular tube of radius r along points.
func (m *mpdmSubmesh) addTubePath(points [][3]float64, r float64, segs int) {
	if len(points) < 2 || r <= 1e-6 {
		return
	}
	if segs < 5 {
		segs = 5
	}
	rings := make([][]uint32, len(points))
	for pi, pt := range points {
		var tx, ty, tz float64
		if pi == 0 {
			tx, ty, tz = points[1][0]-pt[0], points[1][1]-pt[1], points[1][2]-pt[2]
		} else if pi == len(points)-1 {
			tx, ty, tz = pt[0]-points[pi-1][0], pt[1]-points[pi-1][1], pt[2]-points[pi-1][2]
		} else {
			tx, ty, tz = points[pi+1][0]-points[pi-1][0], points[pi+1][1]-points[pi-1][1], points[pi+1][2]-points[pi-1][2]
		}
		tx, ty, tz = mpdmNormalize3(tx, ty, tz)
		// Choose a stable up vector not parallel to tangent.
		ux, uy, uz := 0.0, 1.0, 0.0
		if math.Abs(ty) > 0.92 {
			ux, uy, uz = 1.0, 0.0, 0.0
		}
		bx, by, bz := mpdmCross3(tx, ty, tz, ux, uy, uz)
		bx, by, bz = mpdmNormalize3(bx, by, bz)
		nx, ny, nz := mpdmCross3(bx, by, bz, tx, ty, tz)
		nx, ny, nz = mpdmNormalize3(nx, ny, nz)

		vCoord := float64(pi) / float64(len(points)-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dx := bx*ca + nx*sa
			dy := by*ca + ny*sa
			dz := bz*ca + nz*sa
			ring[i] = m.addVertex(pt[0]+dx*r, pt[1]+dy*r, pt[2]+dz*r, dx, dy, dz, t, vCoord)
		}
		rings[pi] = ring
	}
	for pi := 0; pi < len(points)-1; pi++ {
		for i := 0; i < segs; i++ {
			a := rings[pi][i]
			b := rings[pi+1][i]
			c := rings[pi+1][i+1]
			d := rings[pi][i+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// addRing emits a flat glowing/metallic ring on a horizontal plane at y.
func (m *mpdmSubmesh) addRing(cx, y0, cz, rInner, rOuter, h float64, segs int) {
	if segs < 8 || rOuter <= rInner {
		return
	}
	y1 := y0 + h
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		o0b := [3]float64{cx + c0*rOuter, y0, cz + s0*rOuter}
		o1b := [3]float64{cx + c1*rOuter, y0, cz + s1*rOuter}
		o1t := [3]float64{cx + c1*rOuter, y1, cz + s1*rOuter}
		o0t := [3]float64{cx + c0*rOuter, y1, cz + s0*rOuter}
		i0b := [3]float64{cx + c0*rInner, y0, cz + s0*rInner}
		i1b := [3]float64{cx + c1*rInner, y0, cz + s1*rInner}
		i1t := [3]float64{cx + c1*rInner, y1, cz + s1*rInner}
		i0t := [3]float64{cx + c0*rInner, y1, cz + s0*rInner}
		// Outer wall
		m.addQuad(o0b, o0t, o1t, o1b, h, 0.2)
		// Inner wall
		m.addQuad(i0b, i1b, i1t, i0t, 0.2, h)
		// Top face
		m.addQuad(o0t, i0t, i1t, o1t, rOuter-rInner, 0.2)
		// Bottom face
		m.addQuad(i1b, i0b, o0b, o1b, 0.2, rOuter-rInner)
	}
}

// mpdmAddDigitRelief places a 3D raised numeral ("1", "2", or "3") on a +Z facing plaque.
func mpdmAddDigitRelief(sub *mpdmSubmesh, cx, cy, zFront float64, digit int, s float64) {
	t := 0.024 * s
	d := 0.018 * s
	z0, z1 := zFront, zFront+d
	switch digit {
	case 1:
		// Vertical stem + base serif + top flag
		sub.addBox(cx-t*0.7, cy-0.11*s, z0, cx+t*0.7, cy+0.11*s, z1)
		sub.addBox(cx-0.055*s, cy-0.11*s, z0, cx+0.055*s, cy-0.11*s+t, z1)
		sub.addBox(cx-0.048*s, cy+0.065*s, z0, cx, cy+0.11*s, z1)
	case 2:
		w := 0.068 * s
		h := 0.11 * s
		// Top, mid, bottom bars
		sub.addBox(cx-w, cy+h-t, z0, cx+w, cy+h, z1)
		sub.addBox(cx-w, cy-t*0.5, z0, cx+w, cy+t*0.5, z1)
		sub.addBox(cx-w, cy-h, z0, cx+w, cy-h+t, z1)
		// Right-upper vertical, left-lower vertical
		sub.addBox(cx+w-t, cy, z0, cx+w, cy+h, z1)
		sub.addBox(cx-w, cy-h, z0, cx-w+t, cy, z1)
	case 3:
		w := 0.068 * s
		h := 0.11 * s
		// Top, mid, bottom bars
		sub.addBox(cx-w, cy+h-t, z0, cx+w, cy+h, z1)
		sub.addBox(cx-w*0.7, cy-t*0.5, z0, cx+w, cy+t*0.5, z1)
		sub.addBox(cx-w, cy-h, z0, cx+w, cy-h+t, z1)
		// Full right vertical bar
		sub.addBox(cx+w-t, cy-h, z0, cx+w, cy+h, z1)
	}
}

// mpdmAddTrophyCup builds a championship trophy cup grounded at y0.
func mpdmAddTrophyCup(mats *mpdmMats, cx, y0, cz, scale float64) {
	// Dark/body stepped pedestal base
	baseH := 0.12 * scale
	mats.body.addOctagonPrism(cx, y0, cz, 0.24*scale, baseH*0.55, 0.24*scale, 0.03*scale)
	mats.body.addOctagonPrism(cx, y0+baseH*0.55, cz, 0.19*scale, baseH*0.45, 0.19*scale, 0.025*scale)
	// Nameplate on trophy base
	mats.gold.addBoxCenter(cx, y0+baseH*0.18, cz+0.122*scale, 0.11*scale, 0.045*scale, 0.008*scale)

	// Gold chalice lathe profile (radius, yOffset)
	cupY := y0 + baseH
	profile := [][2]float64{
		{0.085 * scale, 0.00 * scale},
		{0.075 * scale, 0.025 * scale},
		{0.035 * scale, 0.06 * scale},
		{0.024 * scale, 0.13 * scale},
		{0.038 * scale, 0.17 * scale},
		{0.028 * scale, 0.20 * scale},
		{0.095 * scale, 0.27 * scale},
		{0.135 * scale, 0.38 * scale},
		{0.148 * scale, 0.48 * scale},
		{0.162 * scale, 0.51 * scale},
		{0.140 * scale, 0.51 * scale},
		{0.110 * scale, 0.37 * scale},
		{0.025 * scale, 0.27 * scale},
	}
	mats.gold.addLathe(cx, cupY, cz, profile, 20)

	// Dual curved handles on -X and +X sides
	for _, sign := range []float64{-1.0, 1.0} {
		pts := [][3]float64{
			{cx + sign*0.142*scale, cupY + 0.46*scale, cz},
			{cx + sign*0.215*scale, cupY + 0.45*scale, cz},
			{cx + sign*0.232*scale, cupY + 0.37*scale, cz},
			{cx + sign*0.195*scale, cupY + 0.28*scale, cz},
			{cx + sign*0.105*scale, cupY + 0.25*scale, cz},
		}
		mats.gold.addTubePath(pts, 0.014*scale, 8)
	}
}

// mpdmAddChampagneBottle builds a racing podium champagne bottle resting on y0.
func mpdmAddChampagneBottle(mats *mpdmMats, cx, y0, cz, scale float64) {
	bodyProfile := [][2]float64{
		{0.048 * scale, 0.00 * scale},
		{0.050 * scale, 0.18 * scale},
		{0.046 * scale, 0.23 * scale},
		{0.022 * scale, 0.29 * scale},
		{0.017 * scale, 0.33 * scale},
	}
	mats.accent.addLathe(cx, y0, cz, bodyProfile, 12)
	foilProfile := [][2]float64{
		{0.018 * scale, 0.31 * scale},
		{0.017 * scale, 0.38 * scale},
		{0.020 * scale, 0.39 * scale},
		{0.016 * scale, 0.40 * scale},
	}
	mats.gold.addLathe(cx, y0, cz, foilProfile, 12)
	// Label band
	mats.silver.addCylinder(cx, y0+0.09*scale, cz, 0.0515*scale, 0.0515*scale, 0.075*scale, 12)
}

// mpdmAddGooseneckMic places a chrome gooseneck microphone with windscreen capsule.
func mpdmAddGooseneckMic(mats *mpdmMats, bx, by, bz, tiltX float64) {
	// Chrome mounting flange
	mats.silver.addCylinder(bx, by, bz, 0.024, 0.018, 0.018, 10)
	// Curved gooseneck arching up and toward speaker (-Z)
	pts := [][3]float64{
		{bx, by + 0.016, bz},
		{bx + tiltX*0.02, by + 0.10, bz - 0.01},
		{bx + tiltX*0.05, by + 0.20, bz - 0.05},
		{bx + tiltX*0.06, by + 0.27, bz - 0.12},
		{bx + tiltX*0.05, by + 0.30, bz - 0.20},
	}
	mats.silver.addTubePath(pts, 0.0065, 8)
	// Capsule & dark foam windscreen
	tip := pts[len(pts)-1]
	mats.silver.addCylinder(tip[0], tip[1]-0.012, tip[2]-0.012, 0.011, 0.012, 0.024, 10)
	mats.accent.addLathe(tip[0], tip[1]-0.02, tip[2]-0.032, [][2]float64{
		{0.008, 0.000},
		{0.019, 0.012},
		{0.021, 0.026},
		{0.016, 0.042},
		{0.004, 0.048},
	}, 10)
}

// mpdmAddPressMicStand builds a compact floor mic stand in front of a podium when -mics > 0 on non-lectern presets.
func mpdmAddPressMicStand(mats *mpdmMats, cx, y0, cz float64, mics int) {
	if mics <= 0 {
		return
	}
	mats.body.addCylinder(cx, y0, cz, 0.16, 0.13, 0.03, 14)
	mats.silver.addCylinder(cx, y0+0.03, cz, 0.016, 0.014, 1.05, 10)
	barW := 0.14 * float64(mics)
	if barW < 0.16 {
		barW = 0.16
	}
	mats.silver.addBoxCenter(cx, y0+1.06, cz, barW, 0.022, 0.028)
	for i := 0; i < mics; i++ {
		offX := 0.0
		if mics > 1 {
			offX = (float64(i)/float64(mics-1) - 0.5) * (barW - 0.06)
		}
		mpdmAddGooseneckMic(mats, cx+offX, y0+1.08, cz, offX*0.4)
	}
}

// mpdmAddBackdropWall adds a sponsor / ceremony backdrop wall behind the podium.
func mpdmAddBackdropWall(mats *mpdmMats, y0, zBack, width, height float64, racingStyle bool) {
	// Base ballast feet
	mats.body.addBoxCenter(-width*0.42, y0, zBack, 0.36, 0.08, 0.52)
	mats.body.addBoxCenter(width*0.42, y0, zBack, 0.36, 0.08, 0.52)
	// Main backdrop panel
	mats.backdrop.addBoxCenter(0, y0+0.08, zBack, width, height-0.08, 0.12)
	// Outer structural frame
	frameT := 0.09
	mats.body.addBoxCenter(-width*0.5-frameT*0.5, y0, zBack, frameT, height+0.08, 0.18)
	mats.body.addBoxCenter(width*0.5+frameT*0.5, y0, zBack, frameT, height+0.08, 0.18)
	mats.body.addBoxCenter(0, y0+height, zBack, width+frameT*2, 0.14, 0.22)

	// Header accent fascia
	mats.accent.addBoxCenter(0, y0+height-0.36, zBack+0.065, width-0.16, 0.24, 0.03)
	// Overhead light bar
	mats.emissive.addBoxCenter(0, y0+height-0.02, zBack+0.10, width*0.86, 0.05, 0.05)

	if racingStyle {
		// Angled sponsor side wings
		for _, sign := range []float64{-1.0, 1.0} {
			wx := sign * (width*0.5 + 0.26)
			mats.backdrop.addBoxCenter(wx, y0+0.08, zBack+0.26, 0.10, height-0.20, 0.56)
			mats.accent.addBoxCenter(wx-sign*0.055, y0+height*0.55, zBack+0.26, 0.02, 0.18, 0.46)
		}
		// Sponsor grid bars on wall
		for row := 0; row < 3; row++ {
			ry := y0 + 0.55 + float64(row)*0.58
			if ry < y0+height-0.55 {
				mats.silver.addBoxCenter(0, ry, zBack+0.065, width*0.82, 0.035, 0.015)
			}
		}
	} else {
		// Ceremonial gold medallion trim on backdrop
		mats.gold.addRing(0, y0+height*0.58, zBack+0.075, 0.22, 0.28, 0.02, 18)
		mats.gold.addBoxCenter(0, y0+0.22, zBack+0.068, width*0.88, 0.04, 0.02)
	}
}

func mpdmBuildOlympic(mats *mpdmMats, opts mpdmOptions, rng *mpdmRNG) {
	// Continuous low plinth grounded at y=0
	baseH := 0.08
	mats.body.addBoxCenter(0, 0, 0, 3.64, baseH, 1.24)
	mats.gold.addBoxCenter(0, baseH-0.02, 0.625, 3.66, 0.02, 0.015)

	// 3-tier winners podium: 2nd (left), 1st (center), 3rd (right)
	type tierSpec struct {
		rank   int
		cx     float64
		h      float64
		plaque *mpdmSubmesh
	}
	tiers := []tierSpec{
		{rank: 2, cx: -1.16, h: 0.72, plaque: mats.silver},
		{rank: 1, cx: 0.00, h: 1.00, plaque: mats.gold},
		{rank: 3, cx: 1.16, h: 0.50, plaque: mats.bronze},
	}

	tw, td := 1.14, 1.06
	for _, t := range tiers {
		// Slight deterministic molding variation
		lip := 0.025 + rng.rangeFloat(-0.002, 0.002)
		bodyH := t.h - baseH - 0.04
		mats.body.addBoxCenter(t.cx, baseH, 0, tw, bodyH, td)
		// Top overhanging cornice trim
		mats.body.addBoxCenter(t.cx, t.h-0.04, 0, tw+lip*2, 0.025, td+lip*2)
		// Carpeted top deck
		mats.top.addBoxCenter(t.cx, t.h-0.015, 0, tw-0.02, 0.015, td-0.02)
		// Recessed front molding border
		mats.body.addBoxCenter(t.cx, baseH+0.05, td*0.5+0.008, tw-0.14, bodyH-0.10, 0.016)
		// Metallic rank plaque & raised 3D numeral
		plaqueY := baseH + bodyH*0.52
		mats.body.addBoxCenter(t.cx, plaqueY-0.17, td*0.5+0.016, 0.38, 0.34, 0.014)
		t.plaque.addBoxCenter(t.cx, plaqueY-0.15, td*0.5+0.024, 0.34, 0.30, 0.014)
		mpdmAddDigitRelief(t.plaque, t.cx, plaqueY, td*0.5+0.032, t.rank, 0.85)
	}

	if opts.trophy {
		mpdmAddTrophyCup(mats, 0, 1.00, -0.10, 1.0)
	}
	if opts.backdrop {
		mpdmAddBackdropWall(mats, 0, -0.92, 4.10, 2.75, false)
	}
	if opts.mics > 0 {
		mpdmAddPressMicStand(mats, 0, 0, 0.96, opts.mics)
	}
}

func mpdmBuildMotorsport(mats *mpdmMats, opts mpdmOptions, rng *mpdmRNG) {
	// Pit-lane cantilevered gantry base pillars grounded at y=0
	deckY := 0.56
	mats.body.addBoxCenter(-1.32, 0, -0.20, 0.34, deckY, 0.56)
	mats.body.addBoxCenter(0.00, 0, -0.20, 0.42, deckY, 0.62)
	mats.body.addBoxCenter(1.32, 0, -0.20, 0.34, deckY, 0.56)
	// Base footplates
	mats.silver.addBoxCenter(-1.32, 0, -0.20, 0.44, 0.04, 0.68)
	mats.silver.addBoxCenter(0.00, 0, -0.20, 0.52, 0.04, 0.74)
	mats.silver.addBoxCenter(1.32, 0, -0.20, 0.44, 0.04, 0.68)

	// Cantilevered main platform deck overhanging forward (+Z)
	mats.body.addBoxCenter(0, deckY, 0.14, 4.10, 0.16, 1.48)
	mats.top.addBoxCenter(0, deckY+0.16, 0.14, 4.02, 0.02, 1.40)

	// Checkered-flag trim along front cantilevered fascia
	tiles := 20
	tileW := 4.00 / float64(tiles)
	for i := 0; i < tiles; i++ {
		tx := -2.00 + (float64(i)+0.5)*tileW
		for row := 0; row < 2; row++ {
			ty := deckY + 0.02 + float64(row)*0.065
			if (i+row)%2 == 0 {
				mats.silver.addBoxCenter(tx, ty, 0.89, tileW-0.004, 0.06, 0.02)
			} else {
				mats.accent.addBoxCenter(tx, ty, 0.89, tileW-0.004, 0.06, 0.02)
			}
		}
	}

	// Side racing safety railings
	for _, sign := range []float64{-1.0, 1.0} {
		rx := sign * 1.96
		mats.silver.addCylinder(rx, deckY+0.18, -0.45, 0.022, 0.022, 0.88, 10)
		mats.silver.addCylinder(rx, deckY+0.18, 0.72, 0.022, 0.022, 0.88, 10)
		mats.accent.addBoxCenter(rx, deckY+1.02, 0.14, 0.045, 0.045, 1.24)
		mats.silver.addBoxCenter(rx, deckY+0.62, 0.14, 0.03, 0.03, 1.20)
	}

	// 3 stepped racing winner risers on top of gantry deck
	type racerTier struct {
		rank   int
		cx     float64
		h      float64
		plaque *mpdmSubmesh
	}
	tiers := []racerTier{
		{rank: 2, cx: -1.12, h: 0.36, plaque: mats.silver},
		{rank: 1, cx: 0.00, h: 0.56, plaque: mats.gold},
		{rank: 3, cx: 1.12, h: 0.24, plaque: mats.bronze},
	}
	deckTop := deckY + 0.18
	for _, t := range tiers {
		mats.body.addBoxCenter(t.cx, deckTop, 0.10, 1.04, t.h, 0.96)
		mats.top.addBoxCenter(t.cx, deckTop+t.h, 0.10, 0.98, 0.02, 0.90)
		// Glowing edge strip under lip
		mats.emissive.addBoxCenter(t.cx, deckTop+t.h-0.025, 0.59, 0.96, 0.022, 0.015)
		// Metallic rank plaque + 3D numeral
		py := deckTop + t.h*0.50
		t.plaque.addBoxCenter(t.cx, py-0.09, 0.59, 0.28, 0.18, 0.016)
		mpdmAddDigitRelief(t.plaque, t.cx, py, 0.598, t.rank, 0.65)
		// Champagne bottle on each winner step
		jitterX := rng.rangeFloat(-0.04, 0.04)
		mpdmAddChampagneBottle(mats, t.cx+0.30+jitterX, deckTop+t.h+0.02, 0.32, 1.0)
	}

	if opts.trophy {
		mpdmAddTrophyCup(mats, 0, deckTop+0.58, -0.06, 0.95)
	}
	if opts.backdrop {
		mpdmAddBackdropWall(mats, 0, -0.68, 4.30, 3.05, true)
	}
	if opts.mics > 0 {
		mpdmAddPressMicStand(mats, 0, 0, 1.16, opts.mics)
	}
}

func mpdmBuildLectern(mats *mpdmMats, opts mpdmOptions, rng *mpdmRNG) {
	// Stepped base plinth grounded at y=0
	mats.body.addBoxCenter(0, 0, 0, 0.88, 0.06, 0.72)
	mats.gold.addBoxCenter(0, 0.06, 0, 0.82, 0.018, 0.66)
	mats.body.addBoxCenter(0, 0.078, 0, 0.76, 0.052, 0.60)

	// Main lectern cabinet/column
	colY0 := 0.13
	colH := 0.96
	mats.body.addBoxCenter(0, colY0, 0.04, 0.58, colH, 0.42)
	// Front decorative recessed frame + vertical brass trim strips
	mats.body.addBoxCenter(0, colY0+0.08, 0.26, 0.46, colH-0.16, 0.022)
	mats.gold.addBoxCenter(-0.26, colY0+0.04, 0.255, 0.024, colH-0.08, 0.024)
	mats.gold.addBoxCenter(0.26, colY0+0.04, 0.255, 0.024, colH-0.08, 0.024)

	// Circular brass presidential/press seal medallion on front face
	sealY := colY0 + colH*0.60
	sealZ := 0.275
	mats.gold.addBoxCenter(0, sealY-0.11, sealZ, 0.22, 0.22, 0.014)
	mats.body.addBoxCenter(0, sealY-0.09, sealZ+0.012, 0.17, 0.17, 0.010)
	mats.gold.addBoxCenter(0, sealY-0.05, sealZ+0.020, 0.09, 0.09, 0.012)

	// Slanted reading desk (higher at front +Z audience side, lower at -Z speaker side)
	deskY := colY0 + colH
	w, d := 0.84, 0.56
	hFront := 0.15
	hBack := 0.05
	x0, x1 := -w*0.5, w*0.5
	z0, z1 := -d*0.5, d*0.5
	// Desk support collar
	mats.body.addBoxCenter(0, deskY-0.04, 0, 0.68, 0.06, 0.48)
	// Slanted wedge desk box (top surface in podium_top, body in podium_body)
	// Bottom
	mats.body.addQuad([3]float64{x0, deskY, z0}, [3]float64{x1, deskY, z0}, [3]float64{x1, deskY, z1}, [3]float64{x0, deskY, z1}, w, d)
	// Front (+Z)
	mats.body.addQuad([3]float64{x0, deskY, z1}, [3]float64{x1, deskY, z1}, [3]float64{x1, deskY + hFront, z1}, [3]float64{x0, deskY + hFront, z1}, w, hFront)
	// Back (-Z)
	mats.body.addQuad([3]float64{x1, deskY, z0}, [3]float64{x0, deskY, z0}, [3]float64{x0, deskY + hBack, z0}, [3]float64{x1, deskY + hBack, z0}, w, hBack)
	// Right (+X)
	mats.body.addQuad([3]float64{x1, deskY, z1}, [3]float64{x1, deskY, z0}, [3]float64{x1, deskY + hBack, z0}, [3]float64{x1, deskY + hFront, z1}, d, hFront)
	// Left (-X)
	mats.body.addQuad([3]float64{x0, deskY, z0}, [3]float64{x0, deskY, z1}, [3]float64{x0, deskY + hFront, z1}, [3]float64{x0, deskY + hBack, z0}, d, hFront)
	// Slanted reading surface (+Y tilted toward -Z)
	mats.top.addQuad(
		[3]float64{x0, deskY + hFront + 0.002, z1},
		[3]float64{x1, deskY + hFront + 0.002, z1},
		[3]float64{x1, deskY + hBack + 0.002, z0},
		[3]float64{x0, deskY + hBack + 0.002, z0},
		w, d,
	)
	// Paper stop lip on speaker side (-Z)
	mats.gold.addBoxCenter(0, deskY+hBack, z0+0.015, w-0.04, 0.032, 0.025)
	// Front desk brass trim bar
	mats.gold.addBoxCenter(0, deskY+hFront-0.025, z1+0.008, w+0.01, 0.025, 0.016)

	// Gooseneck microphones mounted near front edge of desk
	if opts.mics > 0 {
		micY := deskY + hFront - 0.015
		micZ := z1 - 0.07
		for i := 0; i < opts.mics; i++ {
			offX := 0.0
			if opts.mics > 1 {
				offX = (float64(i)/float64(opts.mics-1) - 0.5) * 0.34
			}
			jitter := rng.rangeFloat(-0.008, 0.008)
			mpdmAddGooseneckMic(mats, offX+jitter, micY, micZ, -offX*0.6)
		}
	}

	if opts.trophy {
		// Companion trophy plinth beside the lectern
		mats.body.addBoxCenter(0.76, 0, 0, 0.42, 0.86, 0.42)
		mats.top.addBoxCenter(0.76, 0.86, 0, 0.38, 0.02, 0.38)
		mpdmAddTrophyCup(mats, 0.76, 0.88, 0, 0.85)
	}
	if opts.backdrop {
		mpdmAddBackdropWall(mats, 0, -0.95, 3.20, 2.55, false)
	}
}

func mpdmBuildEsports(mats *mpdmMats, opts mpdmOptions, rng *mpdmRNG) {
	// Multi-tiered beveled octagonal dark-metal champion stage grounded at y=0
	mats.body.addOctagonPrism(0, 0, 0, 2.60, 0.14, 2.20, 0.42)
	// Glowing RGB edge ring around base
	mats.emissive.addOctagonPrism(0, 0.14, 0, 2.48, 0.032, 2.08, 0.40)

	// Second beveled tier
	mats.body.addOctagonPrism(0, 0.172, 0, 1.96, 0.22, 1.66, 0.32)
	mats.top.addOctagonPrism(0, 0.392, 0, 1.88, 0.022, 1.58, 0.30)
	mats.emissive.addOctagonPrism(0, 0.414, 0, 1.82, 0.026, 1.52, 0.29)

	// Central illuminated trophy pedestal plinth
	mats.body.addOctagonPrism(0, 0.44, 0, 0.96, 0.68, 0.96, 0.18)
	mats.top.addOctagonPrism(0, 1.12, 0, 0.88, 0.028, 0.88, 0.16)
	// Illuminated top halo ring
	mats.emissive.addRing(0, 1.148, 0, 0.26, 0.34, 0.018, 24)

	// Angular side wing fins with glowing vertical accent blades
	for _, sign := range []float64{-1.0, 1.0} {
		fx := sign * 0.78
		mats.accent.addBoxCenter(fx, 0.44, -0.05, 0.16, 0.56, 0.64)
		mats.emissive.addBoxCenter(fx+sign*0.085, 0.48, 0.02, 0.022, 0.48, 0.05)
		// Side satellite podium pads (2nd / 3rd display wings)
		sx := sign * 1.15
		mats.body.addOctagonPrism(sx, 0.172, 0.10, 0.66, 0.38, 0.66, 0.12)
		mats.emissive.addBoxCenter(sx, 0.552, 0.42, 0.38, 0.022, 0.02)
	}

	// Vertical glowing front chevrons on central plinth
	for i := 0; i < 3; i++ {
		cy := 0.56 + float64(i)*0.16 + rng.rangeFloat(-0.004, 0.004)
		mats.emissive.addBoxCenter(0, cy, 0.49, 0.36-float64(i)*0.06, 0.024, 0.018)
	}

	if opts.trophy {
		mpdmAddTrophyCup(mats, 0, 1.148, 0, 1.25)
	}
	if opts.backdrop {
		// Futuristic esports light-blade backdrop frame
		zB := -1.18
		mats.backdrop.addBoxCenter(0, 0, zB, 3.60, 2.75, 0.14)
		mats.body.addBoxCenter(-1.86, 0, zB+0.04, 0.18, 2.90, 0.24)
		mats.body.addBoxCenter(1.86, 0, zB+0.04, 0.18, 2.90, 0.24)
		mats.body.addBoxCenter(0, 2.75, zB+0.04, 3.90, 0.18, 0.26)
		mats.emissive.addBoxCenter(-1.68, 0.16, zB+0.09, 0.045, 2.45, 0.04)
		mats.emissive.addBoxCenter(1.68, 0.16, zB+0.09, 0.045, 2.45, 0.04)
		mats.emissive.addBoxCenter(0, 2.66, zB+0.09, 3.20, 0.045, 0.04)
	}
	if opts.mics > 0 {
		mpdmAddPressMicStand(mats, 0, 0, 1.28, opts.mics)
	}
}

func mpdmBuildAward(mats *mpdmMats, opts mpdmOptions, rng *mpdmRNG) {
	// Broad red-carpet ceremony dais grounded at y=0
	daisH := 0.14
	mats.body.addBoxCenter(0, 0, 0.15, 4.70, daisH-0.02, 2.50)
	mats.top.addBoxCenter(0, daisH-0.02, 0.15, 4.62, 0.02, 2.42)
	// Front red-carpet runner extending forward
	mats.top.addBoxCenter(0, 0, 1.80, 1.56, 0.018, 0.90)
	mats.gold.addBoxCenter(-0.80, 0, 1.80, 0.035, 0.022, 0.90)
	mats.gold.addBoxCenter(0.80, 0, 1.80, 0.035, 0.022, 0.90)
	// Gold fascia trim around dais
	mats.gold.addBoxCenter(0, daisH-0.03, 1.405, 4.72, 0.03, 0.015)

	// Centered 3-tier winners podium on dais
	type awardTier struct {
		rank   int
		cx     float64
		h      float64
		plaque *mpdmSubmesh
	}
	tiers := []awardTier{
		{rank: 2, cx: -1.08, h: 0.56, plaque: mats.silver},
		{rank: 1, cx: 0.00, h: 0.82, plaque: mats.gold},
		{rank: 3, cx: 1.08, h: 0.40, plaque: mats.bronze},
	}
	for _, t := range tiers {
		mats.body.addBoxCenter(t.cx, daisH, -0.05, 1.04, t.h, 0.94)
		mats.top.addBoxCenter(t.cx, daisH+t.h, -0.05, 0.98, 0.02, 0.88)
		mats.gold.addBoxCenter(t.cx, daisH+t.h-0.02, 0.425, 1.05, 0.024, 0.016)
		py := daisH + t.h*0.50
		t.plaque.addBoxCenter(t.cx, py-0.12, 0.425, 0.30, 0.24, 0.016)
		mpdmAddDigitRelief(t.plaque, t.cx, py, 0.434, t.rank, 0.72)
	}

	// 4 brass velvet stanchion posts + catenary velvet ropes along front wings
	stanchionZ := 1.24
	stanchionXs := []float64{-2.10, -1.05, 1.05, 2.10}
	for _, sx := range stanchionXs {
		// Weighted base
		mats.gold.addCylinder(sx, daisH, stanchionZ, 0.13, 0.11, 0.04, 14)
		// Vertical brass pole
		mats.gold.addCylinder(sx, daisH+0.04, stanchionZ, 0.022, 0.022, 0.86, 12)
		// Ball finial
		mats.gold.addLathe(sx, daisH+0.90, stanchionZ, [][2]float64{
			{0.022, 0.00},
			{0.042, 0.025},
			{0.044, 0.045},
			{0.032, 0.068},
			{0.006, 0.080},
		}, 12)
	}
	// Draped velvet ropes between (-2.10..-1.05) and (1.05..2.10)
	ropePairs := [][2]float64{{-2.10, -1.05}, {1.05, 2.10}}
	for _, pair := range ropePairs {
		sag := 0.20 + rng.rangeFloat(-0.015, 0.015)
		pts := make([][3]float64, 9)
		for i := 0; i < 9; i++ {
			u := float64(i) / 8.0
			rx := pair[0] + (pair[1]-pair[0])*u
			ry := daisH + 0.84 - sag*math.Sin(u*math.Pi)
			pts[i] = [3]float64{rx, ry, stanchionZ}
		}
		mats.accent.addTubePath(pts, 0.020, 8)
	}

	if opts.trophy {
		mpdmAddTrophyCup(mats, 0, daisH+0.84, -0.05, 1.05)
	}

	if opts.backdrop {
		// Tall ceremonial backdrop arch behind the podium
		zB := -0.92
		mats.backdrop.addBoxCenter(0, daisH, zB, 3.80, 2.40, 0.14)
		// Twin ceremonial pillars
		mats.body.addBoxCenter(-1.96, daisH, zB+0.04, 0.34, 2.55, 0.32)
		mats.body.addBoxCenter(1.96, daisH, zB+0.04, 0.34, 2.55, 0.32)
		// Crown arch tube sweeping across the top
		archPts := make([][3]float64, 15)
		for i := 0; i < 15; i++ {
			ang := math.Pi * float64(i) / 14.0
			ax := -1.96 * math.Cos(ang)
			ay := daisH + 2.50 + 0.72*math.Sin(ang)
			archPts[i] = [3]float64{ax, ay, zB + 0.04}
		}
		mats.gold.addTubePath(archPts, 0.11, 10)
		// Emissive uplight bars
		mats.emissive.addBoxCenter(-1.45, daisH+0.04, zB+0.12, 0.45, 0.04, 0.05)
		mats.emissive.addBoxCenter(1.45, daisH+0.04, zB+0.12, 0.45, 0.04, 0.05)
		mats.emissive.addBoxCenter(0, daisH+2.36, zB+0.10, 3.20, 0.045, 0.045)
	}
	if opts.mics > 0 {
		mpdmAddPressMicStand(mats, 0, daisH, 0.96, opts.mics)
	}
}

func mpdmBuildMarble(mats *mpdmMats, opts mpdmOptions, rng *mpdmRNG) {
	// Two-step classical marble crepidoma grounded at y=0
	mats.body.addBoxCenter(0, 0, 0, 4.10, 0.12, 1.72)
	mats.body.addBoxCenter(0, 0.12, 0, 3.82, 0.12, 1.48)
	daisY := 0.24

	type marbleTier struct {
		rank   int
		cx     float64
		h      float64
		plaque *mpdmSubmesh
	}
	tiers := []marbleTier{
		{rank: 2, cx: -1.16, h: 0.68, plaque: mats.silver},
		{rank: 1, cx: 0.00, h: 0.94, plaque: mats.gold},
		{rank: 3, cx: 1.16, h: 0.48, plaque: mats.bronze},
	}

	for _, t := range tiers {
		w, d := 1.08, 1.06
		// Molded plinth base
		mats.body.addBoxCenter(t.cx, daisY, 0, w+0.08, 0.08, d+0.08)
		// Core marble block
		coreH := t.h - 0.16
		mats.body.addBoxCenter(t.cx, daisY+0.08, 0, w-0.06, coreH, d-0.06)
		// Four corner fluted pilasters
		for _, sx := range []float64{-1.0, 1.0} {
			for _, sz := range []float64{-1.0, 1.0} {
				px := t.cx + sx*(w*0.5-0.06)
				pz := sz * (d*0.5 - 0.06)
				mats.body.addFlutedColumn(px, daisY+0.08, pz, 0.075, coreH, 10)
			}
		}
		// Cornice capital + honed top slab
		mats.body.addBoxCenter(t.cx, daisY+t.h-0.08, 0, w+0.10, 0.06, d+0.10)
		mats.top.addBoxCenter(t.cx, daisY+t.h-0.02, 0, w+0.02, 0.02, d+0.02)

		// Gold laurel wreath ring + rank numeral on front face
		wy := daisY + 0.08 + coreH*0.52
		wz := d*0.5 - 0.01
		wreathR := 0.17 + rng.rangeFloat(-0.005, 0.005)
		// Build laurel wreath as a vertical ring in XY plane
		wreathPts := make([][3]float64, 17)
		for i := 0; i < 17; i++ {
			ang := float64(i) / 16.0 * 2 * math.Pi
			wreathPts[i] = [3]float64{
				t.cx + math.Cos(ang)*wreathR,
				wy + math.Sin(ang)*wreathR,
				wz,
			}
		}
		mats.gold.addTubePath(wreathPts, 0.018, 6)
		mpdmAddDigitRelief(t.plaque, t.cx, wy, wz, t.rank, 0.72)
	}

	if opts.trophy {
		mpdmAddTrophyCup(mats, 0, daisY+0.94, -0.06, 1.05)
	}

	if opts.backdrop {
		// Classical fluted colonnade backdrop with entablature
		zB := -0.96
		mats.body.addBoxCenter(0, 0, zB, 4.20, 0.24, 0.56)
		colXs := []float64{-1.80, -0.90, 0.90, 1.80}
		for _, cx := range colXs {
			mats.body.addBoxCenter(cx, 0.24, zB, 0.34, 0.12, 0.34)
			mats.body.addFlutedColumn(cx, 0.36, zB, 0.13, 2.24, 12)
			mats.body.addBoxCenter(cx, 2.60, zB, 0.36, 0.12, 0.36)
		}
		// Recessed marble wall panel + entablature lintel
		mats.backdrop.addBoxCenter(0, 0.24, zB-0.14, 3.80, 2.36, 0.10)
		mats.body.addBoxCenter(0, 2.72, zB, 4.36, 0.28, 0.52)
		mats.gold.addBoxCenter(0, 2.76, zB+0.265, 4.10, 0.05, 0.02)
	}
	if opts.mics > 0 {
		mpdmAddPressMicStand(mats, 0, 0, 1.08, opts.mics)
	}
}

func mpdmBuildScene(opts mpdmOptions) (*scenemodel.Built, mpdmReport, error) {
	mats := mpdmNewMats()
	rng := mpdmNewRNG(opts.seed)

	switch opts.preset {
	case "olympic":
		mpdmBuildOlympic(mats, opts, rng)
	case "motorsport":
		mpdmBuildMotorsport(mats, opts, rng)
	case "lectern":
		mpdmBuildLectern(mats, opts, rng)
	case "esports":
		mpdmBuildEsports(mats, opts, rng)
	case "award":
		mpdmBuildAward(mats, opts, rng)
	case "marble":
		mpdmBuildMarble(mats, opts, rng)
	default:
		return nil, mpdmReport{}, fmt.Errorf("gen mesh podium: unknown style %q", opts.preset)
	}

	pal := mpdmPaletteForFinish(opts.finish, opts.preset)

	type matEntry struct {
		sub *mpdmSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "podium_body",
				BaseColor: math3d.Vec4{X: float32(pal.bodyColor[0]), Y: float32(pal.bodyColor[1]), Z: float32(pal.bodyColor[2]), W: 1},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			sub: mats.top,
			mat: scenemodel.Material{
				Name:      "podium_top",
				BaseColor: math3d.Vec4{X: float32(pal.topColor[0]), Y: float32(pal.topColor[1]), Z: float32(pal.topColor[2]), W: 1},
				Roughness: pal.topRough,
				Metallic:  pal.topMetal,
			},
		},
		{
			sub: mats.gold,
			mat: scenemodel.Material{
				Name:      "podium_gold",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.72, Z: 0.24, W: 1},
				Roughness: 0.18,
				Metallic:  0.92,
			},
		},
		{
			sub: mats.silver,
			mat: scenemodel.Material{
				Name:      "podium_silver",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1},
				Roughness: 0.20,
				Metallic:  0.90,
			},
		},
		{
			sub: mats.bronze,
			mat: scenemodel.Material{
				Name:      "podium_bronze",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.46, Z: 0.24, W: 1},
				Roughness: 0.26,
				Metallic:  0.88,
			},
		},
		{
			sub: mats.backdrop,
			mat: scenemodel.Material{
				Name:      "podium_backdrop",
				BaseColor: math3d.Vec4{X: float32(pal.backdropColor[0]), Y: float32(pal.backdropColor[1]), Z: float32(pal.backdropColor[2]), W: 1},
				Roughness: pal.backdropRough,
				Metallic:  pal.backdropMetal,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "podium_accent",
				BaseColor: math3d.Vec4{X: float32(pal.accentColor[0]), Y: float32(pal.accentColor[1]), Z: float32(pal.accentColor[2]), W: 1},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:        "podium_emissive",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.emissiveColor[0]), Y: float32(pal.emissiveColor[1]), Z: float32(pal.emissiveColor[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.emissiveColor[0] * pal.emissiveGain),
					Y: float32(pal.emissiveColor[1] * pal.emissiveGain),
					Z: float32(pal.emissiveColor[2] * pal.emissiveGain),
				},
				Roughness: 0.16,
				Metallic:  0.08,
			},
		},
	}

	// Apply uniform scale and ground cleanly at y = 0.
	sc := float32(opts.scale)
	minY := float32(math.Inf(1))
	for _, e := range entries {
		for i := range e.sub.positions {
			e.sub.positions[i].X *= sc
			e.sub.positions[i].Y *= sc
			e.sub.positions[i].Z *= sc
			if e.sub.positions[i].Y < minY {
				minY = e.sub.positions[i].Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && math.Abs(float64(minY)) > 1e-6 {
		for _, e := range entries {
			for i := range e.sub.positions {
				e.sub.positions[i].Y -= minY
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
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
	node := scene3d.NewNode("podium")
	if err := root.AddChild(node); err != nil {
		return nil, mpdmReport{}, fmt.Errorf("gen mesh podium: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"podium": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "podium",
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

	rep := mpdmReport{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Trophy:    opts.trophy,
		Backdrop:  opts.backdrop,
		Mics:      opts.mics,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpdmCleanVec3(bMin),
		BoundsMax: mpdmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpdmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = math.Round(v[i]*1e4) / 1e4
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mpdmWriteGLB(outPath string, opts mpdmOptions) (mpdmReport, error) {
	built, rep, err := mpdmBuildScene(opts)
	if err != nil {
		return mpdmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpdmReport{}, fmt.Errorf("gen mesh podium: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpdmReport{}, fmt.Errorf("gen mesh podium: mkdir: %w", err)
	}
	if err := mpdmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpdmReport{}, fmt.Errorf("gen mesh podium: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mpdmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpodium-*.tmp")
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
