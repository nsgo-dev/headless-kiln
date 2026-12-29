package meshho

import (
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mhltPresetPlanet   = "planet"
	mhltPresetTactical = "tactical"
	mhltPresetFleet    = "fleet"
	mhltPresetCity     = "city"
	mhltPresetRelic    = "relic"
	mhltPresetOff      = "off"

	mhltColorCyan    = "cyan"
	mhltColorAmber   = "amber"
	mhltColorEmerald = "emerald"
	mhltColorCrimson = "crimson"
	mhltColorViolet  = "violet"

	mhltFinishTitanium = "titanium"
	mhltFinishDark     = "dark"
	mhltFinishWhite    = "white"
	mhltFinishMilitary = "military"
	mhltFinishGold     = "gold"

	mhltMinScale = 0.05
	mhltMaxScale = 20.0
	mhltEps      = 1e-12
)

var MeshholotableCommand = &clikit.Command{
	Name:    "meshholotable",
	Summary: "Generate procedural sci-fi bridge and war-room holographic projection table GLBs",
	Define:  mhltDefine,
}

type mhltOptions struct {
	Preset    string
	Scale     float64
	HoloColor string
	Lit       bool
	Rings     bool
	Finish    string
	Seed      int64
}

type mhltReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	HoloColor string     `json:"holoColor"`
	Lit       bool       `json:"lit"`
	Rings     bool       `json:"rings"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhltResult struct {
	clikit.Result
	mhltReport
}

func mhltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		holoColor string
		lit       bool
		rings     bool
		finish    string
		seed      int64
		asJSON    bool
		hologram  mhlgtFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mhltPresetPlanet, "holo-table `style`: planet, tactical, fleet, city, relic, or off, or starmap, terrain or citygrid for the war-room hologram tables, which take -width, -depth and -height, -finish titanium, obsidian, military, cyber or brass, and default to each style's own size and chassis")
	fs.Float64Var(&scale, "scale", 1.0, "uniform `scale` factor (0.05..20.0)")
	fs.StringVar(&holoColor, "holo-color", mhltColorCyan, "hologram emission `color`: cyan, amber, emerald, crimson, or violet")
	fs.BoolVar(&lit, "lit", true, "include glowing holographic projection and illuminated perimeter UI pads")
	fs.BoolVar(&rings, "rings", true, "include floating orbital or grid calibration rings")
	fs.StringVar(&finish, "finish", mhltFinishTitanium, "console chassis `finish`: titanium, dark, white, military, or gold")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for projection layout and cable variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	hologram.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh holotable takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh holotable needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if mhlgtValidStyle(preset) {
			return mhlgtRun(a, set, mhlgtArgs{preset: preset, finish: finish, lit: lit, seed: seed, out: outPath, asJSON: asJSON, flags: hologram})
		}
		if !mhltValidPreset(preset) {
			return clikit.Usagef("-style must be planet, tactical, fleet, city, relic, off, starmap, terrain, or citygrid, got %q", preset)
		}
		for _, name := range mhlgtOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style starmap, terrain, or citygrid only", name)
			}
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mhltMinScale || scale > mhltMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.2f, %.1f], got %v", mhltMinScale, mhltMaxScale, scale)
		}

		holoColor = strings.ToLower(strings.TrimSpace(holoColor))
		if !mhltValidHoloColor(holoColor) {
			return clikit.Usagef("-holo-color must be cyan, amber, emerald, crimson, or violet, got %q", holoColor)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mhltValidFinish(finish) {
			return clikit.Usagef("-finish must be titanium, dark, white, military, or gold, got %q", finish)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		// Apply preset-idiomatic defaults when the user did not explicitly override them.
		if !visited["holo-color"] && preset == mhltPresetRelic {
			holoColor = mhltColorAmber
		}
		if !visited["finish"] {
			switch preset {
			case mhltPresetTactical:
				finish = mhltFinishMilitary
			case mhltPresetRelic:
				finish = mhltFinishGold
			case mhltPresetOff:
				finish = mhltFinishDark
			}
		}
		if !visited["lit"] && preset == mhltPresetOff {
			lit = false
		}

		opts := mhltOptions{
			Preset:    preset,
			Scale:     scale,
			HoloColor: holoColor,
			Lit:       lit,
			Rings:     rings,
			Finish:    finish,
			Seed:      seed,
		}

		rep, err := mhltWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhltResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshholotable"},
			mhltReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, holoColor=%s, lit=%t, rings=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.HoloColor, rep.Lit, rep.Rings,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhltValidPreset(p string) bool {
	switch p {
	case mhltPresetPlanet, mhltPresetTactical, mhltPresetFleet, mhltPresetCity, mhltPresetRelic, mhltPresetOff:
		return true
	default:
		return false
	}
}

func mhltValidHoloColor(c string) bool {
	switch c {
	case mhltColorCyan, mhltColorAmber, mhltColorEmerald, mhltColorCrimson, mhltColorViolet:
		return true
	default:
		return false
	}
}

func mhltValidFinish(f string) bool {
	switch f {
	case mhltFinishTitanium, mhltFinishDark, mhltFinishWhite, mhltFinishMilitary, mhltFinishGold:
		return true
	default:
		return false
	}
}

// --- Math and Geometry Buffer ---

type mhltVec3 struct {
	x, y, z float64
}

func (v mhltVec3) add(o mhltVec3) mhltVec3 { return mhltVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mhltVec3) sub(o mhltVec3) mhltVec3 { return mhltVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mhltVec3) mul(s float64) mhltVec3  { return mhltVec3{v.x * s, v.y * s, v.z * s} }
func (v mhltVec3) dot(o mhltVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mhltVec3) cross(o mhltVec3) mhltVec3 {
	return mhltVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mhltVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mhltVec3) norm() mhltVec3 {
	l := v.len()
	if l < mhltEps {
		return mhltVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}
func (v mhltVec3) rotX(a float64) mhltVec3 {
	c, s := math.Cos(a), math.Sin(a)
	return mhltVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}
func (v mhltVec3) rotY(a float64) mhltVec3 {
	c, s := math.Cos(a), math.Sin(a)
	return mhltVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}
func (v mhltVec3) rotZ(a float64) mhltVec3 {
	c, s := math.Cos(a), math.Sin(a)
	return mhltVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}
func (v mhltVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mhltMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mhltMeshBuf) addVertex(p, n mhltVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p.to32())
	b.normals = append(b.normals, n.norm().to32())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mhltMeshBuf) addTri(p0, p1, p2 mhltVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := b.addVertex(p0, n, 0, 0)
	i1 := b.addVertex(p1, n, 1, 0)
	i2 := b.addVertex(p2, n, 0.5, 1)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mhltMeshBuf) addQuad(p0, p1, p2, p3 mhltVec3) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < mhltEps {
		n = p2.sub(p0).cross(p3.sub(p0))
	}
	n = n.norm()
	i0 := b.addVertex(p0, n, 0, 0)
	i1 := b.addVertex(p1, n, 1, 0)
	i2 := b.addVertex(p2, n, 1, 1)
	i3 := b.addVertex(p3, n, 0, 1)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

// addBox adds an axis-aligned box centered at c with full dimensions (sx, sy, sz).
func (b *mhltMeshBuf) addBox(c mhltVec3, sx, sy, sz float64) {
	b.addOrientedBox(c, sx, sy, sz, 0, 0, 0)
}

// addOrientedBox adds a box centered at c, rotated by rx, ry, rz (applied X -> Z -> Y).
func (b *mhltMeshBuf) addOrientedBox(c mhltVec3, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]mhltVec3{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	for i := range corners {
		v := corners[i]
		if rx != 0 {
			v = v.rotX(rx)
		}
		if rz != 0 {
			v = v.rotZ(rz)
		}
		if ry != 0 {
			v = v.rotY(ry)
		}
		corners[i] = v.add(c)
	}
	// +Z, -Z, +X, -X, +Y, -Y (CCW outward)
	b.addQuad(corners[4], corners[5], corners[6], corners[7])
	b.addQuad(corners[1], corners[0], corners[3], corners[2])
	b.addQuad(corners[5], corners[1], corners[2], corners[6])
	b.addQuad(corners[0], corners[4], corners[7], corners[3])
	b.addQuad(corners[7], corners[6], corners[2], corners[3])
	b.addQuad(corners[0], corners[1], corners[5], corners[4])
}

// addFrustum adds a vertical regular n-gon prism/frustum from y0 (radius r0) to y1 (radius r1).
func (b *mhltMeshBuf) addFrustum(cx, cz, y0, y1, r0, r1 float64, sides int, angleOffset float64, capBottom, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	bot := make([]mhltVec3, sides)
	top := make([]mhltVec3, sides)
	for i := range sides {
		ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = mhltVec3{cx + r0*ca, y0, cz + r0*sa}
		top[i] = mhltVec3{cx + r1*ca, y1, cz + r1*sa}
	}
	for i := range sides {
		j := (i + 1) % sides
		// Note: +X is cos, +Z is sin, so increasing angle goes clockwise from +Y;
		// use (bot[j], bot[i], top[i], top[j]) for outward CCW normals.
		b.addQuad(bot[j], bot[i], top[i], top[j])
	}
	if capBottom && r0 > mhltEps {
		center := mhltVec3{cx, y0, cz}
		n := mhltVec3{0, -1, 0}
		cIdx := b.addVertex(center, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := range sides {
			ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
			ring[i] = b.addVertex(bot[i], n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range sides {
			j := (i + 1) % sides
			b.indices = append(b.indices, cIdx, ring[i], ring[j])
		}
	}
	if capTop && r1 > mhltEps {
		center := mhltVec3{cx, y1, cz}
		n := mhltVec3{0, 1, 0}
		cIdx := b.addVertex(center, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := range sides {
			ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
			ring[i] = b.addVertex(top[i], n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range sides {
			j := (i + 1) % sides
			b.indices = append(b.indices, cIdx, ring[j], ring[i])
		}
	}
}

// addAnnulus adds a hollow flat-topped ring from y0 to y1 between rInner and rOuter.
func (b *mhltMeshBuf) addAnnulus(cx, cz, y0, y1, rInner, rOuter float64, sides int, angleOffset float64) {
	if sides < 3 || rOuter <= rInner {
		return
	}
	bo := make([]mhltVec3, sides)
	to := make([]mhltVec3, sides)
	bi := make([]mhltVec3, sides)
	ti := make([]mhltVec3, sides)
	for i := range sides {
		ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bo[i] = mhltVec3{cx + rOuter*ca, y0, cz + rOuter*sa}
		to[i] = mhltVec3{cx + rOuter*ca, y1, cz + rOuter*sa}
		bi[i] = mhltVec3{cx + rInner*ca, y0, cz + rInner*sa}
		ti[i] = mhltVec3{cx + rInner*ca, y1, cz + rInner*sa}
	}
	for i := range sides {
		j := (i + 1) % sides
		// Outer wall
		b.addQuad(bo[j], bo[i], to[i], to[j])
		// Inner wall (facing inward)
		b.addQuad(bi[i], bi[j], ti[j], ti[i])
		// Top rim
		b.addQuad(to[j], to[i], ti[i], ti[j])
		// Bottom rim
		b.addQuad(bo[i], bo[j], bi[j], bi[i])
	}
}

// addChamferedRectPrism adds a vertical rectangular prism with 45-degree chamfered corners.
func (b *mhltMeshBuf) addChamferedRectPrism(cx, cz, y0, y1, w0, d0, ch0, w1, d1, ch1 float64, capBottom, capTop bool) {
	ringPts := func(y, w, d, ch float64) [8]mhltVec3 {
		hw, hd := w*0.5, d*0.5
		c := math.Min(ch, math.Min(hw*0.45, hd*0.45))
		return [8]mhltVec3{
			{cx + hw - c, y, cz + hd},
			{cx + hw, y, cz + hd - c},
			{cx + hw, y, cz - hd + c},
			{cx + hw - c, y, cz - hd},
			{cx - hw + c, y, cz - hd},
			{cx - hw, y, cz - hd + c},
			{cx - hw, y, cz + hd - c},
			{cx - hw + c, y, cz + hd},
		}
	}
	bot := ringPts(y0, w0, d0, ch0)
	top := ringPts(y1, w1, d1, ch1)
	for i := range 8 {
		j := (i + 1) % 8
		b.addQuad(bot[i], bot[j], top[j], top[i])
	}
	if capBottom {
		center := mhltVec3{cx, y0, cz}
		n := mhltVec3{0, -1, 0}
		cIdx := b.addVertex(center, n, 0.5, 0.5)
		var ring [8]uint32
		for i := range 8 {
			ring[i] = b.addVertex(bot[i], n, 0.5+(bot[i].x-cx)/math.Max(w0, mhltEps), 0.5+(bot[i].z-cz)/math.Max(d0, mhltEps))
		}
		for i := range 8 {
			j := (i + 1) % 8
			b.indices = append(b.indices, cIdx, ring[j], ring[i])
		}
	}
	if capTop {
		center := mhltVec3{cx, y1, cz}
		n := mhltVec3{0, 1, 0}
		cIdx := b.addVertex(center, n, 0.5, 0.5)
		var ring [8]uint32
		for i := range 8 {
			ring[i] = b.addVertex(top[i], n, 0.5+(top[i].x-cx)/math.Max(w1, mhltEps), 0.5+(top[i].z-cz)/math.Max(d1, mhltEps))
		}
		for i := range 8 {
			j := (i + 1) % 8
			b.indices = append(b.indices, cIdx, ring[i], ring[j])
		}
	}
}

// addTorus adds a 3D torus centered at center, tilted by rx, ry, rz.
func (b *mhltMeshBuf) addTorus(center mhltVec3, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	xform := func(v mhltVec3) mhltVec3 {
		if rx != 0 {
			v = v.rotX(rx)
		}
		if rz != 0 {
			v = v.rotZ(rz)
		}
		if ry != 0 {
			v = v.rotY(ry)
		}
		return v
	}

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			localP := mhltVec3{r * ct, minorR * sp, r * st}
			localN := mhltVec3{cp * ct, sp, cp * st}
			p := xform(localP).add(center)
			n := xform(localN).norm()
			row[j] = b.addVertex(p, n, u, v)
		}
		grid[i] = row
	}
	for i := range majorSegs {
		for j := range minorSegs {
			a := grid[i][j]
			bIdx := grid[i+1][j]
			cIdx := grid[i+1][j+1]
			d := grid[i][j+1]
			b.indices = append(b.indices, a, cIdx, bIdx, a, d, cIdx)
		}
	}
}

// addSphere adds a smooth UV sphere with optional deterministic surface displacement for continents.
func (b *mhltMeshBuf) addSphere(center mhltVec3, radius float64, stacks, slices int, displace func(dir mhltVec3) float64) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			dir := mhltVec3{sp * ct, cp, sp * st}
			r := radius
			if displace != nil {
				r += displace(dir)
			}
			p := center.add(dir.mul(r))
			row[j] = b.addVertex(p, dir, u, v)
		}
		grid[i] = row
	}
	for i := range stacks {
		for j := range slices {
			a := grid[i][j]
			bIdx := grid[i+1][j]
			cIdx := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				b.indices = append(b.indices, a, cIdx, bIdx)
			}
			if i < stacks-1 {
				b.indices = append(b.indices, a, d, cIdx)
			}
		}
	}
}

// addOctahedron adds a sharp-faceted diamond/octahedron centered at c.
func (b *mhltMeshBuf) addOctahedron(c mhltVec3, rx, ry, rz, rotX, rotY, rotZ float64) {
	verts := [6]mhltVec3{
		{0, ry, 0},
		{rx, 0, 0},
		{0, 0, rz},
		{-rx, 0, 0},
		{0, 0, -rz},
		{0, -ry, 0},
	}
	for i := range verts {
		v := verts[i]
		if rotX != 0 {
			v = v.rotX(rotX)
		}
		if rotZ != 0 {
			v = v.rotZ(rotZ)
		}
		if rotY != 0 {
			v = v.rotY(rotY)
		}
		verts[i] = v.add(c)
	}
	faces := [8][3]int{
		{0, 2, 1}, {0, 3, 2}, {0, 4, 3}, {0, 1, 4},
		{5, 1, 2}, {5, 2, 3}, {5, 3, 4}, {5, 4, 1},
	}
	for _, f := range faces {
		b.addTri(verts[f[0]], verts[f[1]], verts[f[2]])
	}
}

// addTubePath sweeps a circular cross-section along a polyline for floor cables.
func (b *mhltMeshBuf) addTubePath(pts []mhltVec3, radius float64, segs int) {
	if len(pts) < 2 || segs < 4 {
		return
	}
	rings := make([][]mhltVec3, len(pts))
	for i, p := range pts {
		var tangent mhltVec3
		switch i {
		case 0:
			tangent = pts[1].sub(pts[0]).norm()
		case len(pts) - 1:
			tangent = pts[i].sub(pts[i-1]).norm()
		default:
			tangent = pts[i+1].sub(pts[i-1]).norm()
		}
		up := mhltVec3{0, 1, 0}
		if math.Abs(tangent.dot(up)) > 0.95 {
			up = mhltVec3{1, 0, 0}
		}
		right := tangent.cross(up).norm()
		binorm := right.cross(tangent).norm()
		ring := make([]mhltVec3, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			off := right.mul(math.Cos(ang) * radius).add(binorm.mul(math.Sin(ang) * radius))
			ring[s] = p.add(off)
		}
		rings[i] = ring
	}
	for i := 0; i < len(rings)-1; i++ {
		for s := range segs {
			ns := (s + 1) % segs
			b.addQuad(rings[i][s], rings[i+1][s], rings[i+1][ns], rings[i][ns])
		}
	}
	// End caps
	startCenter := pts[0]
	endCenter := pts[len(pts)-1]
	for s := range segs {
		ns := (s + 1) % segs
		b.addTri(startCenter, rings[0][s], rings[0][ns])
		b.addTri(endCenter, rings[len(rings)-1][ns], rings[len(rings)-1][s])
	}
}

func (b *mhltMeshBuf) scaleAndTranslate(scale float64, offset mhltVec3) {
	for i := range b.positions {
		p := b.positions[i]
		b.positions[i] = math3d.Vec3{
			X: float32(float64(p.X)*scale + offset.x),
			Y: float32(float64(p.Y)*scale + offset.y),
			Z: float32(float64(p.Z)*scale + offset.z),
		}
	}
}

func (b *mhltMeshBuf) mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.WithArea(b.positions, b.indices),
	})
}

// --- Material Buffers and Palettes ---

type mhltBuffers struct {
	chassis  mhltMeshBuf
	bezel    mhltMeshBuf
	emitter  mhltMeshBuf
	hologram mhltMeshBuf
	ui       mhltMeshBuf
	cable    mhltMeshBuf
}

func (bs *mhltBuffers) allBufs() []*mhltMeshBuf {
	return []*mhltMeshBuf{&bs.chassis, &bs.bezel, &bs.emitter, &bs.hologram, &bs.ui, &bs.cable}
}

type mhltFinishPal struct {
	chassisRGB   [3]float64
	chassisMetal float32
	chassisRough float32
	bezelRGB     [3]float64
	bezelMetal   float32
	bezelRough   float32
}

func mhltFinishPalette(finish string) mhltFinishPal {
	switch finish {
	case mhltFinishDark:
		return mhltFinishPal{
			chassisRGB:   [3]float64{0.17, 0.19, 0.23},
			chassisMetal: 0.72,
			chassisRough: 0.38,
			bezelRGB:     [3]float64{0.09, 0.10, 0.13},
			bezelMetal:   0.55,
			bezelRough:   0.35,
		}
	case mhltFinishWhite:
		return mhltFinishPal{
			chassisRGB:   [3]float64{0.84, 0.87, 0.90},
			chassisMetal: 0.18,
			chassisRough: 0.32,
			bezelRGB:     [3]float64{0.20, 0.23, 0.27},
			bezelMetal:   0.45,
			bezelRough:   0.36,
		}
	case mhltFinishMilitary:
		return mhltFinishPal{
			chassisRGB:   [3]float64{0.29, 0.33, 0.25},
			chassisMetal: 0.35,
			chassisRough: 0.56,
			bezelRGB:     [3]float64{0.14, 0.16, 0.13},
			bezelMetal:   0.45,
			bezelRough:   0.48,
		}
	case mhltFinishGold:
		return mhltFinishPal{
			chassisRGB:   [3]float64{0.62, 0.49, 0.27},
			chassisMetal: 0.82,
			chassisRough: 0.34,
			bezelRGB:     [3]float64{0.18, 0.15, 0.11},
			bezelMetal:   0.65,
			bezelRough:   0.38,
		}
	default: // mhltFinishTitanium
		return mhltFinishPal{
			chassisRGB:   [3]float64{0.36, 0.40, 0.46},
			chassisMetal: 0.68,
			chassisRough: 0.42,
			bezelRGB:     [3]float64{0.15, 0.17, 0.21},
			bezelMetal:   0.55,
			bezelRough:   0.36,
		}
	}
}

func mhltHoloColorRGB(name string) [3]float64 {
	switch name {
	case mhltColorAmber:
		return [3]float64{1.00, 0.68, 0.18}
	case mhltColorEmerald:
		return [3]float64{0.18, 0.94, 0.55}
	case mhltColorCrimson:
		return [3]float64{0.98, 0.22, 0.30}
	case mhltColorViolet:
		return [3]float64{0.70, 0.30, 1.00}
	default: // mhltColorCyan
		return [3]float64{0.18, 0.90, 1.00}
	}
}

func mhltSRGBChannel(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mhltSRGBToLinear(rgb [3]float64, alpha float32) math3d.Vec4 {
	return math3d.Vec4{
		X: mhltSRGBChannel(rgb[0]),
		Y: mhltSRGBChannel(rgb[1]),
		Z: mhltSRGBChannel(rgb[2]),
		W: alpha,
	}
}

func mhltCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

// --- Console Base Builders ---

// mhltBuildOctagonalConsole builds the heavy beveled octagonal starship-bridge holo-table.
func mhltBuildOctagonalConsole(bs *mhltBuffers, lit bool, rng *rand.Rand) float64 {
	const (
		sides    = 8
		angOff   = math.Pi / 8.0
		deckTopY = 0.92
	)

	// 1. Beveled octagonal floor plinth and armored foot pads
	bs.chassis.addFrustum(0, 0, 0.0, 0.05, 0.95, 0.92, sides, angOff, true, false)
	bs.chassis.addFrustum(0, 0, 0.05, 0.12, 0.92, 0.78, sides, angOff, false, true)
	for i := range sides {
		ang := angOff + 2*math.Pi*float64(i)/float64(sides)
		fx := math.Cos(ang) * 0.90
		fz := math.Sin(ang) * 0.90
		bs.bezel.addOrientedBox(mhltVec3{fx, 0.035, fz}, 0.16, 0.07, 0.14, 0, -ang, 0)
	}

	// 2. Central tapered octagonal pedestal column + 8 vertical armor ribs + 4 angled buttresses
	bs.chassis.addFrustum(0, 0, 0.12, 0.64, 0.54, 0.64, sides, angOff, false, false)
	bs.bezel.addFrustum(0, 0, 0.36, 0.42, 0.61, 0.61, sides, angOff, true, true)
	for i := range sides {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		rx := math.Cos(ang) * 0.59
		rz := math.Sin(ang) * 0.59
		bs.chassis.addOrientedBox(mhltVec3{rx, 0.38, rz}, 0.07, 0.48, 0.12, 0, -ang, 0)
	}
	for i := range 4 {
		ang := angOff + float64(i)*math.Pi*0.5
		bx := math.Cos(ang) * 0.69
		bz := math.Sin(ang) * 0.69
		bs.chassis.addOrientedBox(mhltVec3{bx, 0.40, bz}, 0.22, 0.56, 0.10, 0, -ang, -0.34)
	}

	// 3. Overhanging beveled octagonal table deck
	bs.chassis.addFrustum(0, 0, 0.64, 0.76, 0.68, 1.15, sides, angOff, true, false)
	bs.chassis.addFrustum(0, 0, 0.76, 0.87, 1.15, 1.15, sides, angOff, false, false)
	bs.chassis.addFrustum(0, 0, 0.87, deckTopY, 1.15, 1.07, sides, angOff, false, false)
	// Top deck annulus surrounding the recessed emitter well
	bs.chassis.addAnnulus(0, 0, 0.85, deckTopY, 0.72, 1.07, sides, angOff)

	// 4. Angled perimeter control touchpads on all 8 faces
	for i := range sides {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		// Face normal points along (cos(ang), 0, sin(ang))
		padR := 0.95
		px := math.Cos(ang) * padR
		pz := math.Sin(ang) * padR
		// Bezel housing tilted outward toward operator
		bs.bezel.addOrientedBox(mhltVec3{px, 0.905, pz}, 0.19, 0.055, 0.44, 0, -ang, -0.32)
		if lit {
			// Glowing UI screen + 3 tactile indicator bars
			sx := math.Cos(ang) * (padR + 0.012)
			sz := math.Sin(ang) * (padR + 0.012)
			bs.ui.addOrientedBox(mhltVec3{sx, 0.928, sz}, 0.13, 0.012, 0.34, 0, -ang, -0.32)
			for k := -1; k <= 1; k++ {
				tx := -math.Sin(ang) * float64(k) * 0.12
				tz := math.Cos(ang) * float64(k) * 0.12
				bs.ui.addOrientedBox(mhltVec3{
					math.Cos(ang)*(padR+0.072) + tx,
					0.908,
					math.Sin(ang)*(padR+0.072) + tz,
				}, 0.025, 0.012, 0.06, 0, -ang, -0.32)
			}
		} else {
			// Powered-down standby amber LED pips
			lx := math.Cos(ang) * (padR + 0.055)
			lz := math.Sin(ang) * (padR + 0.055)
			bs.ui.addOrientedBox(mhltVec3{lx, 0.916, lz}, 0.022, 0.012, 0.055, 0, -ang, -0.32)
		}
	}

	// 5. Recessed dark optical emitter well & central projector lens
	bs.bezel.addAnnulus(0, 0, 0.85, 0.925, 0.67, 0.73, 24, 0)
	bs.emitter.addFrustum(0, 0, 0.84, 0.855, 0.72, 0.72, 24, 0, false, true)
	bs.bezel.addAnnulus(0, 0, 0.855, 0.875, 0.38, 0.44, 24, 0)
	bs.bezel.addAnnulus(0, 0, 0.855, 0.885, 0.16, 0.21, 20, 0)
	// Central projector lens dome
	bs.emitter.addFrustum(0, 0, 0.855, 0.892, 0.16, 0.11, 20, 0, false, true)
	// Flush smoked glass emitter cover
	bs.emitter.addFrustum(0, 0, 0.902, 0.914, 0.675, 0.675, 24, 0, true, true)
	if !lit {
		// Subtle standby amber ring inside the dark glass emitter well
		bs.ui.addTorus(mhltVec3{0, 0.896, 0}, 0.20, 0.008, 24, 6, 0, 0, 0)
	}

	// 6. Floor cable trim emerging from 4 plinth conduit ports
	mhltBuildFloorCables(bs, 4, 0.86, 1.38, angOff+0.35, rng)

	return deckTopY
}

// mhltBuildRectangularConsole builds the wide rectangular war-room / architectural holo-table.
func mhltBuildRectangularConsole(bs *mhltBuffers, lit bool, rng *rand.Rand) float64 {
	const (
		tableW   = 2.56
		tableD   = 1.62
		chamfer  = 0.24
		deckTopY = 0.92
	)

	// 1. Twin armored pedestal legs + lower floor plinths + central crossbeam
	for _, side := range []float64{-0.76, 0.76} {
		bs.chassis.addChamferedRectPrism(side, 0, 0.0, 0.08, 0.64, 1.24, 0.10, 0.56, 1.16, 0.09, true, true)
		bs.chassis.addChamferedRectPrism(side, 0, 0.08, 0.66, 0.42, 0.86, 0.07, 0.48, 0.98, 0.08, false, true)
		// Vertical armor ribs on legs
		for _, dz := range []float64{-0.32, 0.0, 0.32} {
			bs.bezel.addBox(mhltVec3{side, 0.37, dz}, 0.50, 0.48, 0.06)
		}
	}
	// Central power spine & diagonal struts connecting legs
	bs.chassis.addBox(mhltVec3{0, 0.22, 0}, 1.24, 0.16, 0.30)
	bs.bezel.addBox(mhltVec3{0, 0.22, 0}, 1.10, 0.08, 0.34)
	bs.chassis.addOrientedBox(mhltVec3{-0.42, 0.46, 0}, 0.12, 0.56, 0.18, 0, 0, -0.45)
	bs.chassis.addOrientedBox(mhltVec3{0.42, 0.46, 0}, 0.12, 0.56, 0.18, 0, 0, 0.45)

	// 2. Beveled rectangular table deck with chamfered corners
	bs.chassis.addChamferedRectPrism(0, 0, 0.66, 0.78, 2.08, 1.24, 0.18, tableW, tableD, chamfer, true, false)
	bs.chassis.addChamferedRectPrism(0, 0, 0.78, 0.88, tableW, tableD, chamfer, tableW, tableD, chamfer, false, false)
	// Outer perimeter frame rails around the recessed 2.04m x 1.14m emitter well
	const wellW, wellD = 2.04, 1.14
	railZ := (tableD - wellD) * 0.5
	railX := (tableW - wellW) * 0.5
	bs.chassis.addBox(mhltVec3{0, 0.90, (wellD + railZ) * 0.5}, tableW-0.30, 0.04, railZ)
	bs.chassis.addBox(mhltVec3{0, 0.90, -(wellD + railZ) * 0.5}, tableW-0.30, 0.04, railZ)
	bs.chassis.addBox(mhltVec3{(wellW + railX) * 0.5, 0.90, 0}, railX, 0.04, tableD-0.30)
	bs.chassis.addBox(mhltVec3{-(wellW + railX) * 0.5, 0.90, 0}, railX, 0.04, tableD-0.30)
	// Corner bumper caps
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.bezel.addOrientedBox(mhltVec3{sx * 1.13, 0.85, sz * 0.67}, 0.24, 0.14, 0.12, 0, sx*sz*math.Pi*0.25, 0)
		}
	}

	// 3. Operator touch-console stations (3 along +Z, 3 along -Z, 1 at +X, 1 at -X)
	for _, sz := range []float64{-1, 1} {
		for _, cx := range []float64{-0.72, 0.0, 0.72} {
			bs.bezel.addOrientedBox(mhltVec3{cx, 0.905, sz * 0.72}, 0.48, 0.05, 0.18, sz*0.28, 0, 0)
			if lit {
				bs.ui.addOrientedBox(mhltVec3{cx, 0.928, sz * 0.728}, 0.38, 0.012, 0.12, sz*0.28, 0, 0)
			} else {
				bs.ui.addOrientedBox(mhltVec3{cx, 0.918, sz * 0.76}, 0.06, 0.012, 0.025, sz*0.28, 0, 0)
			}
		}
	}
	for _, sx := range []float64{-1, 1} {
		bs.bezel.addOrientedBox(mhltVec3{sx * 1.18, 0.905, 0}, 0.18, 0.05, 0.52, 0, 0, -sx*0.28)
		if lit {
			bs.ui.addOrientedBox(mhltVec3{sx * 1.19, 0.928, 0}, 0.12, 0.012, 0.42, 0, 0, -sx*0.28)
		} else {
			bs.ui.addOrientedBox(mhltVec3{sx * 1.22, 0.918, 0}, 0.025, 0.012, 0.06, 0, 0, -sx*0.28)
		}
	}

	// 4. Recessed dark optical emitter well & smoked glass tactical surface
	bs.emitter.addBox(mhltVec3{0, 0.855, 0}, wellW+0.04, 0.02, wellD+0.04)
	bs.emitter.addBox(mhltVec3{0, 0.905, 0}, wellW, 0.014, wellD)
	// Inner bezel rim framing the map well
	bs.bezel.addBox(mhltVec3{0, 0.918, wellD*0.5 + 0.02}, wellW+0.08, 0.024, 0.04)
	bs.bezel.addBox(mhltVec3{0, 0.918, -wellD*0.5 - 0.02}, wellW+0.08, 0.024, 0.04)
	bs.bezel.addBox(mhltVec3{wellW*0.5 + 0.02, 0.918, 0}, 0.04, 0.024, wellD)
	bs.bezel.addBox(mhltVec3{-wellW*0.5 - 0.02, 0.918, 0}, 0.04, 0.024, wellD)
	// 4 corner optical projector pods inside the well
	for _, sx := range []float64{-0.88, 0.88} {
		for _, sz := range []float64{-0.44, 0.44} {
			bs.bezel.addFrustum(sx, sz, 0.865, 0.892, 0.08, 0.06, 12, 0, false, true)
		}
	}

	// 5. Floor cable trim from twin pedestal bases
	mhltBuildFloorCables(bs, 4, 1.02, 1.56, 0.45, rng)

	return deckTopY
}

// mhltBuildCircularRelicConsole builds the circular ancient-precursor / sci-fi ring pedestal.
func mhltBuildCircularRelicConsole(bs *mhltBuffers, lit bool, rng *rand.Rand) float64 {
	const (
		segs     = 32
		deckTopY = 0.95
	)

	// 1. Stepped circular dais (3 concentric tiers)
	bs.chassis.addFrustum(0, 0, 0.0, 0.05, 1.02, 0.98, segs, 0, true, true)
	bs.chassis.addFrustum(0, 0, 0.05, 0.11, 0.88, 0.84, segs, 0, false, true)
	bs.chassis.addFrustum(0, 0, 0.11, 0.17, 0.72, 0.66, segs, 0, false, true)

	// 2. Fluted central column + 6 curved-profile pylon fins
	bs.chassis.addFrustum(0, 0, 0.17, 0.74, 0.42, 0.48, segs, 0, false, false)
	bs.bezel.addAnnulus(0, 0, 0.42, 0.48, 0.44, 0.52, segs, 0)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		fx := math.Cos(ang) * 0.56
		fz := math.Sin(ang) * 0.56
		bs.chassis.addOrientedBox(mhltVec3{fx, 0.46, fz}, 0.24, 0.58, 0.09, 0, -ang, -0.22)
		// Decorative bezel accent spine on each fin
		ax := math.Cos(ang) * 0.68
		az := math.Sin(ang) * 0.68
		bs.bezel.addOrientedBox(mhltVec3{ax, 0.48, az}, 0.05, 0.50, 0.05, 0, -ang, -0.22)
	}

	// 3. Wide circular ring-emitter deck
	bs.chassis.addFrustum(0, 0, 0.72, 0.84, 0.54, 1.06, segs, 0, true, false)
	bs.chassis.addAnnulus(0, 0, 0.84, deckTopY, 0.68, 1.06, segs, 0)
	bs.bezel.addAnnulus(0, 0, 0.91, 0.96, 0.64, 0.71, segs, 0)

	// 4. 6 angled perimeter control/rune tablets
	for i := range 6 {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		px := math.Cos(ang) * 0.90
		pz := math.Sin(ang) * 0.90
		bs.bezel.addOrientedBox(mhltVec3{px, 0.945, pz}, 0.18, 0.045, 0.36, 0, -ang, -0.28)
		if lit {
			sx := math.Cos(ang) * 0.91
			sz := math.Sin(ang) * 0.91
			bs.ui.addOrientedBox(mhltVec3{sx, 0.965, sz}, 0.12, 0.012, 0.26, 0, -ang, -0.28)
		} else {
			sx := math.Cos(ang) * 0.95
			sz := math.Sin(ang) * 0.95
			bs.ui.addOrientedBox(mhltVec3{sx, 0.952, sz}, 0.025, 0.012, 0.05, 0, -ang, -0.28)
		}
		// Inward emitter nozzle pointing toward artifact center
		nx := math.Cos(ang) * 0.60
		nz := math.Sin(ang) * 0.60
		bs.bezel.addOrientedBox(mhltVec3{nx, 0.925, nz}, 0.12, 0.04, 0.06, 0, -ang, 0.35)
	}

	// 5. Deep optical emitter aperture & dark glass lens
	bs.emitter.addFrustum(0, 0, 0.84, 0.87, 0.66, 0.66, segs, 0, false, true)
	bs.bezel.addAnnulus(0, 0, 0.87, 0.895, 0.28, 0.35, segs, 0)
	bs.emitter.addFrustum(0, 0, 0.915, 0.928, 0.65, 0.65, segs, 0, true, true)

	// 6. 3 radial floor conduit cables
	mhltBuildFloorCables(bs, 3, 0.94, 1.44, 0.20, rng)

	return deckTopY
}

// mhltBuildFloorCables generates ribbed floor power/data cables with clamp collars.
func mhltBuildFloorCables(bs *mhltBuffers, count int, rStart, rEnd, angleOffset float64, rng *rand.Rand) {
	for i := range count {
		baseAng := angleOffset + 2*math.Pi*float64(i)/float64(count)
		bend := (rng.Float64() - 0.5) * 0.32
		pts := make([]mhltVec3, 6)
		for k := range 6 {
			t := float64(k) / 5.0
			r := rStart + (rEnd-rStart)*t
			ang := baseAng + bend*math.Sin(t*math.Pi)
			y := 0.024
			if k == 0 {
				y = 0.042
			}
			pts[k] = mhltVec3{math.Cos(ang) * r, y, math.Sin(ang) * r}
		}
		bs.cable.addTubePath(pts, 0.022, 8)
		// Conduit exit collar and floor clamp
		bs.cable.addOrientedBox(pts[1], 0.07, 0.055, 0.075, 0, -baseAng, 0)
		bs.cable.addOrientedBox(pts[4], 0.06, 0.048, 0.07, 0, -baseAng, 0)
	}
}

// --- Holographic Projection Builders ---

// mhltAddProjectionBase adds the glowing upward projection rings above the emitter well.
func mhltAddProjectionBase(bs *mhltBuffers, deckTopY float64, radius float64) {
	bs.hologram.addTorus(mhltVec3{0, deckTopY + 0.03, 0}, radius*0.42, 0.008, 28, 6, 0, 0, 0)
	bs.hologram.addTorus(mhltVec3{0, deckTopY + 0.08, 0}, radius*0.58, 0.006, 32, 6, 0, 0, 0)
}

// mhltBuildPlanetHologram builds the floating sci-fi holographic planet, orbital rings, and satellite pips.
func mhltBuildPlanetHologram(bs *mhltBuffers, deckTopY float64, rings bool, rng *rand.Rand) {
	mhltAddProjectionBase(bs, deckTopY, 0.62)

	center := mhltVec3{0, deckTopY + 0.52, 0}
	phase := rng.Float64() * 2 * math.Pi

	// Floating holographic planet with stylized continental relief
	bs.hologram.addSphere(center, 0.31, 18, 28, func(d mhltVec3) float64 {
		lon := math.Atan2(d.z, d.x) + phase
		lat := math.Asin(math.Max(-1, math.Min(1, d.y)))
		n := math.Sin(lon*2.0)*math.Cos(lat*2.5) + 0.5*math.Sin(lon*4.0-lat*3.0)
		if n > 0.25 {
			return 0.016
		}
		return 0
	})

	// Equatorial and meridian holographic grid rings closely hugging the planet
	bs.hologram.addTorus(center, 0.335, 0.005, 36, 6, 0, 0, 0)
	bs.hologram.addTorus(center, 0.335, 0.004, 36, 6, math.Pi*0.5, 0.3, 0)

	// Polar axis beacons
	bs.hologram.addOctahedron(center.add(mhltVec3{0, 0.38, 0}), 0.018, 0.036, 0.018, 0, 0, 0)
	bs.hologram.addOctahedron(center.add(mhltVec3{0, -0.38, 0}), 0.018, 0.036, 0.018, 0, 0, 0)

	if rings {
		// Outer tilted orbital ring
		bs.hologram.addTorus(center, 0.56, 0.010, 44, 8, 0.36, 0.25, 0.14)
		// Inner counter-tilted calibration ring
		bs.hologram.addTorus(center, 0.45, 0.007, 40, 6, -0.44, -0.40, 0.18)
		// 3 orbiting satellite pips with miniature solar fins
		for i := range 3 {
			ang := phase + float64(i)*2*math.Pi/3.0
			orbitR := 0.56
			if i == 1 {
				orbitR = 0.45
			}
			localP := mhltVec3{math.Cos(ang) * orbitR, 0, math.Sin(ang) * orbitR}
			if i == 1 {
				localP = localP.rotX(-0.44).rotZ(0.18).rotY(-0.40)
			} else {
				localP = localP.rotX(0.36).rotZ(0.14).rotY(0.25)
			}
			satPos := center.add(localP)
			bs.hologram.addOctahedron(satPos, 0.028, 0.022, 0.028, 0, ang, 0)
			bs.hologram.addOrientedBox(satPos, 0.09, 0.006, 0.022, 0, -ang, 0)
		}
	}
}

// mhltBuildTacticalHologram builds the topographic terrain ridge map and tactical unit markers.
func mhltBuildTacticalHologram(bs *mhltBuffers, deckTopY float64, rings bool, rng *rand.Rand) {
	const (
		cols = 24
		rows = 14
		mapW = 1.84
		mapD = 0.98
	)
	baseY := deckTopY + 0.06
	phaseX := rng.Float64() * 3.0
	phaseZ := rng.Float64() * 3.0

	heightAt := func(nx, nz float64) float64 {
		// Edge falloff so terrain sits cleanly inside the tactical well
		edgeX := 1.0 - math.Pow(math.Abs(nx*2-1), 4)
		edgeZ := 1.0 - math.Pow(math.Abs(nz*2-1), 4)
		env := math.Max(0, edgeX*edgeZ)
		x := nx*4.2 + phaseX
		z := nz*2.8 + phaseZ
		ridge1 := 1.0 - math.Abs(math.Sin(x*1.1+math.Cos(z*0.9)))
		ridge2 := 0.5 * (1.0 - math.Abs(math.Sin(x*2.1-z*1.7)))
		peak := math.Exp(-((nx-0.55)*(nx-0.55)*9.0 + (nz-0.45)*(nz-0.45)*9.0)) * 0.75
		h := (ridge1*0.20 + ridge2*0.12 + peak*0.24) * env
		// Subtle terraced contour stepping
		steps := math.Floor(h*14.0) / 14.0
		return baseY + 0.02 + 0.65*h + 0.35*steps
	}

	grid := make([][]mhltVec3, rows+1)
	for r := 0; r <= rows; r++ {
		nz := float64(r) / float64(rows)
		z := (nz - 0.5) * mapD
		row := make([]mhltVec3, cols+1)
		for c := 0; c <= cols; c++ {
			nx := float64(c) / float64(cols)
			x := (nx - 0.5) * mapW
			row[c] = mhltVec3{x, heightAt(nx, nz), z}
		}
		grid[r] = row
	}
	for r := range rows {
		for c := range cols {
			// CCW upward-facing quads
			bs.hologram.addQuad(grid[r][c], grid[r+1][c], grid[r+1][c+1], grid[r][c+1])
		}
	}

	// Base skirt framing the topographic relief
	bs.hologram.addBox(mhltVec3{0, baseY + 0.008, mapD * 0.5}, mapW, 0.016, 0.016)
	bs.hologram.addBox(mhltVec3{0, baseY + 0.008, -mapD * 0.5}, mapW, 0.016, 0.016)
	bs.hologram.addBox(mhltVec3{mapW * 0.5, baseY + 0.008, 0}, 0.016, 0.016, mapD)
	bs.hologram.addBox(mhltVec3{-mapW * 0.5, baseY + 0.008, 0}, 0.016, 0.016, mapD)

	// 7 tactical unit markers hovering over strategic terrain points
	for i := range 7 {
		nx := 0.16 + rng.Float64()*0.68
		nz := 0.18 + rng.Float64()*0.64
		x := (nx - 0.5) * mapW
		z := (nz - 0.5) * mapD
		ty := heightAt(nx, nz)
		pinY := ty + 0.14 + float64(i%3)*0.03
		// Vertical drop-stem
		bs.hologram.addFrustum(x, z, ty, pinY-0.03, 0.005, 0.005, 6, 0, false, false)
		// Floating tactical diamond marker
		bs.hologram.addOctahedron(mhltVec3{x, pinY, z}, 0.030, 0.045, 0.030, 0, float64(i)*0.7, 0)
	}

	if rings {
		// Elevated circular tactical range rings + cardinal ticks
		ringY := deckTopY + 0.42
		bs.hologram.addTorus(mhltVec3{0, ringY, 0}, 0.48, 0.007, 40, 6, 0, 0, 0)
		bs.hologram.addTorus(mhltVec3{0, ringY - 0.08, 0}, 0.72, 0.006, 44, 6, 0, 0, 0)
		for i := range 8 {
			ang := float64(i) * math.Pi * 0.25
			bs.hologram.addOrientedBox(mhltVec3{math.Cos(ang) * 0.72, ringY - 0.08, math.Sin(ang) * 0.72}, 0.06, 0.012, 0.012, 0, -ang, 0)
		}
	}
}

// mhltAddWedgeShip adds a stylized miniature sci-fi wedge capital ship.
func mhltAddWedgeShip(buf *mhltMeshBuf, c mhltVec3, length, width, height, yaw float64) {
	xform := func(v mhltVec3) mhltVec3 { return v.rotY(yaw).add(c) }
	hl := length * 0.5
	hw := width * 0.5
	hh := height * 0.5

	// Sleek triangular arrowhead hull: nose at +Z, stern at -Z
	nose := xform(mhltVec3{0, 0, hl})
	sternTopL := xform(mhltVec3{-hw, hh * 0.65, -hl})
	sternTopR := xform(mhltVec3{hw, hh * 0.65, -hl})
	sternBotL := xform(mhltVec3{-hw * 0.85, -hh * 0.55, -hl})
	sternBotR := xform(mhltVec3{hw * 0.85, -hh * 0.55, -hl})
	spineTop := xform(mhltVec3{0, hh, -hl * 0.72})
	spineBot := xform(mhltVec3{0, -hh * 0.75, -hl * 0.72})

	// Upper hull facets
	buf.addTri(nose, spineTop, sternTopL)
	buf.addTri(nose, sternTopR, spineTop)
	buf.addTri(spineTop, sternTopR, sternTopL)
	// Lower hull facets
	buf.addTri(nose, sternBotL, spineBot)
	buf.addTri(nose, spineBot, sternBotR)
	buf.addTri(spineBot, sternBotL, sternBotR)
	// Side flanks
	buf.addTri(nose, sternTopL, sternBotL)
	buf.addTri(nose, sternBotR, sternTopR)
	// Stern transom
	buf.addQuad(sternBotL, sternTopL, sternTopR, sternBotR)

	// Command bridge superstructure tower
	bridgeC := xform(mhltVec3{0, hh * 1.15, -hl * 0.55})
	buf.addOrientedBox(bridgeC, width*0.24, height*0.85, length*0.20, 0, yaw, 0)
	// Twin rear engine thruster pods
	for _, sx := range []float64{-1, 1} {
		engC := xform(mhltVec3{sx * hw * 0.42, 0, -hl * 1.06})
		buf.addOrientedBox(engC, width*0.18, height*0.42, length*0.12, 0, yaw, 0)
	}
}

// mhltBuildFleetHologram builds the floating holographic starship fleet formation and tactical rings.
func mhltBuildFleetHologram(bs *mhltBuffers, deckTopY float64, rings bool, rng *rand.Rand) {
	mhltAddProjectionBase(bs, deckTopY, 0.64)

	fleetYaw := (rng.Float64() - 0.5) * 0.45
	basePlaneY := deckTopY + 0.14

	// Central flagship dreadnought
	flagPos := mhltVec3{0, deckTopY + 0.50, 0.04}
	mhltAddWedgeShip(&bs.hologram, flagPos, 0.48, 0.24, 0.075, fleetYaw)
	bs.hologram.addFrustum(flagPos.x, flagPos.z, basePlaneY, flagPos.y-0.04, 0.005, 0.005, 6, 0, false, false)

	// 2 flanking cruisers
	cruisers := []mhltVec3{
		{-0.30, deckTopY + 0.42, -0.14},
		{0.30, deckTopY + 0.45, -0.12},
	}
	for _, cp := range cruisers {
		p := cp.rotY(fleetYaw)
		p.y += (rng.Float64() - 0.5) * 0.04
		mhltAddWedgeShip(&bs.hologram, p, 0.28, 0.14, 0.048, fleetYaw)
		bs.hologram.addFrustum(p.x, p.z, basePlaneY, p.y-0.03, 0.004, 0.004, 6, 0, false, false)
	}

	// 4 escort frigates in staggered 3D vanguard/flank positions
	escorts := []mhltVec3{
		{-0.20, deckTopY + 0.34, 0.28},
		{0.22, deckTopY + 0.38, 0.26},
		{-0.44, deckTopY + 0.54, 0.08},
		{0.44, deckTopY + 0.33, 0.06},
	}
	for _, ep := range escorts {
		p := ep.rotY(fleetYaw)
		p.y += (rng.Float64() - 0.5) * 0.05
		mhltAddWedgeShip(&bs.hologram, p, 0.16, 0.085, 0.032, fleetYaw)
		bs.hologram.addFrustum(p.x, p.z, basePlaneY, p.y-0.02, 0.0035, 0.0035, 6, 0, false, false)
	}

	if rings {
		// Concentric horizontal tactical grid rings + tilted targeting gimbal
		bs.hologram.addTorus(mhltVec3{0, basePlaneY, 0}, 0.62, 0.008, 44, 6, 0, 0, 0)
		bs.hologram.addTorus(mhltVec3{0, basePlaneY, 0}, 0.36, 0.006, 36, 6, 0, 0, 0)
		bs.hologram.addTorus(mhltVec3{0, deckTopY + 0.46, 0}, 0.60, 0.006, 44, 6, 0.26, fleetYaw, -0.14)
		for i := range 8 {
			ang := float64(i) * math.Pi * 0.25
			bs.hologram.addOrientedBox(mhltVec3{math.Cos(ang) * 0.49, basePlaneY, math.Sin(ang) * 0.49}, 0.24, 0.006, 0.008, 0, -ang, 0)
		}
	}
}

// mhltBuildCityHologram builds the cyberpunk/heist miniature architectural city skyline.
func mhltBuildCityHologram(bs *mhltBuffers, deckTopY float64, rings bool, rng *rand.Rand) {
	baseY := deckTopY + 0.04
	const (
		cols  = 9
		rows  = 5
		spanX = 1.76
		spanZ = 0.92
	)

	// Base street grid perimeter frame
	bs.hologram.addBox(mhltVec3{0, baseY, spanZ*0.5 + 0.04}, spanX+0.12, 0.012, 0.016)
	bs.hologram.addBox(mhltVec3{0, baseY, -spanZ*0.5 - 0.04}, spanX+0.12, 0.012, 0.016)
	bs.hologram.addBox(mhltVec3{spanX*0.5 + 0.04, baseY, 0}, 0.016, 0.012, spanZ+0.08)
	bs.hologram.addBox(mhltVec3{-spanX*0.5 - 0.04, baseY, 0}, 0.016, 0.012, spanZ+0.08)

	// Central megastructure citadel spire
	bs.hologram.addBox(mhltVec3{0, baseY + 0.24, 0}, 0.20, 0.48, 0.20)
	bs.hologram.addBox(mhltVec3{0, baseY + 0.54, 0}, 0.13, 0.14, 0.13)
	bs.hologram.addFrustum(0, 0, baseY+0.61, baseY+0.78, 0.016, 0.004, 8, 0, false, true)

	// Procedural city blocks radiating outward with height tapering toward the perimeter
	type mhltTower struct {
		x, z, h float64
	}
	var tallTowers []mhltTower
	for r := range rows {
		for c := range cols {
			if r == rows/2 && c == cols/2 {
				continue
			}
			nx := (float64(c)/float64(cols-1) - 0.5) * 2.0
			nz := (float64(r)/float64(rows-1) - 0.5) * 2.0
			x := nx * spanX * 0.48
			z := nz * spanZ * 0.46
			dist := math.Sqrt(nx*nx*0.6 + nz*nz*0.9)
			maxH := math.Max(0.08, 0.42-dist*0.26)
			h := 0.06 + rng.Float64()*maxH
			bw := 0.09 + rng.Float64()*0.065
			bd := 0.09 + rng.Float64()*0.065
			bs.hologram.addBox(mhltVec3{x, baseY + h*0.5, z}, bw, h, bd)
			// Stepped crown on taller skyscrapers
			if h > 0.24 {
				bs.hologram.addBox(mhltVec3{x, baseY + h + 0.035, z}, bw*0.62, 0.07, bd*0.62)
				tallTowers = append(tallTowers, mhltTower{x, z, h})
			}
		}
	}

	// Elevated skybridges linking nearby tall towers
	for i := 0; i+1 < len(tallTowers) && i < 6; i += 2 {
		a, b := tallTowers[i], tallTowers[i+1]
		dx, dz := b.x-a.x, b.z-a.z
		dist := math.Sqrt(dx*dx + dz*dz)
		if dist > 0.12 && dist < 0.72 {
			bridgeY := baseY + math.Min(a.h, b.h)*0.72
			mid := mhltVec3{(a.x + b.x) * 0.5, bridgeY, (a.z + b.z) * 0.5}
			ang := math.Atan2(dz, dx)
			bs.hologram.addOrientedBox(mid, dist, 0.018, 0.024, 0, -ang, 0)
		}
	}

	if rings {
		// Target-lock calibration ring around the central spire + elevated scan frame
		bs.hologram.addTorus(mhltVec3{0, baseY + 0.52, 0}, 0.28, 0.007, 36, 6, 0.12, 0, 0)
		bs.hologram.addTorus(mhltVec3{0, baseY + 0.30, 0}, 0.52, 0.006, 40, 6, 0, 0, 0)
	}
}

// mhltBuildRelicHologram builds the floating precursor geometric polyhedron artifact and gyroscope rings.
func mhltBuildRelicHologram(bs *mhltBuffers, deckTopY float64, rings bool, rng *rand.Rand) {
	mhltAddProjectionBase(bs, deckTopY, 0.58)

	center := mhltVec3{0, deckTopY + 0.52, 0}
	yaw := rng.Float64() * math.Pi

	// Interlocking compound octahedron / precursor polyhedron core
	bs.hologram.addOctahedron(center, 0.22, 0.30, 0.22, 0, yaw, 0)
	bs.hologram.addOctahedron(center, 0.24, 0.20, 0.24, math.Pi*0.25, yaw+math.Pi*0.25, math.Pi*0.25)

	// 6 floating satellite crystal shards at cardinal axes
	dirs := [6]mhltVec3{
		{1, 0, 0}, {-1, 0, 0},
		{0, 0, 1}, {0, 0, -1},
		{0, 1, 0}, {0, -1, 0},
	}
	for i, d := range dirs {
		dist := 0.38
		if i >= 4 {
			dist = 0.42
		}
		p := center.add(d.rotY(yaw).mul(dist))
		bs.hologram.addOctahedron(p, 0.032, 0.055, 0.032, 0, yaw+float64(i)*0.5, 0)
	}

	if rings {
		// 3 mutually tilted armillary precursor gyroscope rings
		bs.hologram.addTorus(center, 0.46, 0.011, 44, 8, 0.42, yaw, 0.15)
		bs.hologram.addTorus(center, 0.54, 0.009, 44, 8, -0.58, yaw+1.05, -0.25)
		bs.hologram.addTorus(center, 0.62, 0.008, 48, 8, 0.18, yaw+2.10, 0.62)
	}
}

// --- Top-Level Assembly and Export ---

func mhltBuild(opts mhltOptions) (*scenemodel.Built, mhltReport, error) {
	if !mhltValidPreset(opts.Preset) {
		return nil, mhltReport{}, fmt.Errorf("gen mesh holotable: unknown style %q", opts.Preset)
	}
	if !mhltValidHoloColor(opts.HoloColor) {
		return nil, mhltReport{}, fmt.Errorf("gen mesh holotable: unknown holo-color %q", opts.HoloColor)
	}
	if !mhltValidFinish(opts.Finish) {
		return nil, mhltReport{}, fmt.Errorf("gen mesh holotable: unknown finish %q", opts.Finish)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var bs mhltBuffers

	// 1. Build console hardware matching the preset silhouette
	var deckTopY float64
	switch opts.Preset {
	case mhltPresetTactical, mhltPresetCity:
		deckTopY = mhltBuildRectangularConsole(&bs, opts.Lit, rng)
	case mhltPresetRelic:
		deckTopY = mhltBuildCircularRelicConsole(&bs, opts.Lit, rng)
	default: // planet, fleet, off
		deckTopY = mhltBuildOctagonalConsole(&bs, opts.Lit, rng)
	}

	// 2. Build holographic projection when lit
	if opts.Lit {
		switch opts.Preset {
		case mhltPresetPlanet:
			mhltBuildPlanetHologram(&bs, deckTopY, opts.Rings, rng)
		case mhltPresetTactical:
			mhltBuildTacticalHologram(&bs, deckTopY, opts.Rings, rng)
		case mhltPresetFleet:
			mhltBuildFleetHologram(&bs, deckTopY, opts.Rings, rng)
		case mhltPresetCity:
			mhltBuildCityHologram(&bs, deckTopY, opts.Rings, rng)
		case mhltPresetRelic:
			mhltBuildRelicHologram(&bs, deckTopY, opts.Rings, rng)
		case mhltPresetOff:
			// Explicit -style off -lit=true emits a minimal diagnostic calibration projection.
			mhltAddProjectionBase(&bs, deckTopY, 0.52)
			if opts.Rings {
				bs.hologram.addTorus(mhltVec3{0, deckTopY + 0.34, 0}, 0.42, 0.008, 36, 6, 0, 0, 0)
			}
		}
	}

	// 3. Ground cleanly at y = 0 and apply uniform scale
	minY := math.Inf(1)
	for _, buf := range bs.allBufs() {
		for _, p := range buf.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mhltReport{}, fmt.Errorf("gen mesh holotable: generated empty mesh")
	}

	offset := mhltVec3{0, -minY * opts.Scale, 0}
	for _, buf := range bs.allBufs() {
		buf.scaleAndTranslate(opts.Scale, offset)
	}

	// 4. Build distinct PBR materials
	fPal := mhltFinishPalette(opts.Finish)
	holoRGB := mhltHoloColorRGB(opts.HoloColor)
	holoLin := mhltSRGBToLinear(holoRGB, 0.72)
	holoEmissive := math3d.Vec3{
		X: holoLin.X * 2.4,
		Y: holoLin.Y * 2.4,
		Z: holoLin.Z * 2.4,
	}

	// UI material uses the hologram color when lit, or subtle standby amber LEDs when off.
	uiRGB := holoRGB
	uiEmissiveScale := float32(1.8)
	if !opts.Lit {
		uiRGB = [3]float64{1.0, 0.56, 0.12}
		uiEmissiveScale = 0.85
	}
	uiLin := mhltSRGBToLinear(uiRGB, 1.0)
	uiEmissive := math3d.Vec3{
		X: uiLin.X * uiEmissiveScale,
		Y: uiLin.Y * uiEmissiveScale,
		Z: uiLin.Z * uiEmissiveScale,
	}

	chassisMat := scenemodel.Material{
		Name:      "holotable_chassis",
		BaseColor: mhltSRGBToLinear(fPal.chassisRGB, 1.0),
		Metallic:  fPal.chassisMetal,
		Roughness: fPal.chassisRough,
	}
	bezelMat := scenemodel.Material{
		Name:      "holotable_bezel",
		BaseColor: mhltSRGBToLinear(fPal.bezelRGB, 1.0),
		Metallic:  fPal.bezelMetal,
		Roughness: fPal.bezelRough,
	}
	emitterMat := scenemodel.Material{
		Name:               "holotable_emitter",
		BaseColor:          mhltSRGBToLinear([3]float64{0.05, 0.07, 0.10}, 1.0),
		Metallic:           0.15,
		Roughness:          0.08,
		Clearcoat:          0.90,
		ClearcoatRoughness: 0.06,
	}
	hologramMat := scenemodel.Material{
		Name:        "holotable_hologram",
		BaseColor:   holoLin,
		Metallic:    0.0,
		Roughness:   0.18,
		Emissive:    holoEmissive,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
	uiMat := scenemodel.Material{
		Name:      "holotable_ui",
		BaseColor: uiLin,
		Metallic:  0.0,
		Roughness: 0.22,
		Emissive:  uiEmissive,
	}
	cableMat := scenemodel.Material{
		Name:      "holotable_cable",
		BaseColor: mhltSRGBToLinear([3]float64{0.11, 0.12, 0.14}, 1.0),
		Metallic:  0.12,
		Roughness: 0.68,
	}

	type mhltPartSpec struct {
		buf *mhltMeshBuf
		mat scenemodel.Material
	}
	candidates := []mhltPartSpec{
		{&bs.chassis, chassisMat},
		{&bs.bezel, bezelMat},
		{&bs.emitter, emitterMat},
		{&bs.hologram, hologramMat},
		{&bs.ui, uiMat},
		{&bs.cable, cableMat},
	}

	var parts []scenemodel.Part
	var matNames []string
	var bMin, bMax [3]float64
	hasBounds := false
	totalVerts := 0
	totalTris := 0

	for _, c := range candidates {
		if len(c.buf.positions) == 0 || len(c.buf.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		m := c.buf.mesh()
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     id,
			MaterialID: id,
			Material:   c.mat,
		})
		matNames = append(matNames, c.mat.Name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		for _, v := range m.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				if pt[axis] < bMin[axis] {
					bMin[axis] = pt[axis]
				}
				if pt[axis] > bMax[axis] {
					bMax[axis] = pt[axis]
				}
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = mhltCleanZero(bMin[axis])
		bMax[axis] = mhltCleanZero(bMax[axis])
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("holotable_" + opts.Preset)
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: node.Name,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mhltReport{
		Preset:    opts.Preset,
		Scale:     mhltCleanZero(opts.Scale),
		HoloColor: opts.HoloColor,
		Lit:       opts.Lit,
		Rings:     opts.Rings,
		Finish:    opts.Finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mhltWriteGLB(outPath string, opts mhltOptions) (mhltReport, error) {
	built, rep, err := mhltBuild(opts)
	if err != nil {
		return mhltReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhltReport{}, fmt.Errorf("gen mesh holotable: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhltReport{}, fmt.Errorf("gen mesh holotable: mkdir: %w", err)
	}
	if err := mhltWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhltReport{}, fmt.Errorf("gen mesh holotable: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshholotable-*.tmp")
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
