package meshga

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var MeshgantrycraneCommand = &clikit.Command{
	Name:    "meshgantrycrane",
	Summary: "Generate procedural factory overhead rail gantry crane GLBs",
	Define:  mgntcDefine,
}

const (
	mgntcDefaultStyle   = "factory"
	mgntcDefaultWidth   = 18.0
	mgntcDefaultDepth   = 14.0
	mgntcDefaultHeight  = 28.0
	mgntcDefaultTrolley = 0.50
	mgntcDefaultHoist   = 0.35
	mgntcDefaultSeed    = int64(1)

	mgntcMinWidth  = 4.0
	mgntcMaxWidth  = 80.0
	mgntcMinDepth  = 4.0
	mgntcMaxDepth  = 60.0
	mgntcMinHeight = 5.0
	mgntcMaxHeight = 90.0
)

type mgntcOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Trolley float64
	Hoist   float64
	Lit     bool
	Seed    int64
}

type mgntcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Trolley   float64    `json:"trolley"`
	Hoist     float64    `json:"hoist"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgntcResult struct {
	clikit.Result
	mgntcReport
}

func mgntcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		trolley float64
		hoist   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgntcDefaultStyle, "gantry crane `style`: factory (the seaport and rtg styles moved to kiln gen mesh harborcrane -preset seaport and yard-rtg)")
	fs.Float64Var(&width, "width", mgntcDefaultWidth, "portal span `width` in meters (4.0..80.0)")
	fs.Float64Var(&depth, "depth", mgntcDefaultDepth, "track wheelbase `depth` in meters (4.0..60.0)")
	fs.Float64Var(&height, "height", mgntcDefaultHeight, "overall crane `height` in meters (5.0..90.0)")
	fs.Float64Var(&trolley, "trolley", mgntcDefaultTrolley, "trolley horizontal `position` along boom or bridge (0.0..1.0)")
	fs.Float64Var(&hoist, "hoist", mgntcDefaultHoist, "spreader or hook `drop` fraction (0.0 raised .. 1.0 lowered)")
	fs.BoolVar(&lit, "lit", true, "enable glowing red apex aviation warning beacons and downward floodlights")
	fs.Int64Var(&seed, "seed", mgntcDefaultSeed, "deterministic PRNG `seed` for structural detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gantrycrane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gantrycrane needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if moved, ok := mgntcMovedStyles[style]; ok {
			return clikit.Usagef("-style %s moved to kiln gen mesh harborcrane -preset %s", style, moved)
		}
		if style != "factory" {
			return clikit.Usagef("-style must be factory, got %q", style)
		}
		return mgntcRun(a, "meshgantrycrane", style, mgntcOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Trolley: trolley,
			Hoist:   hoist,
			Lit:     lit,
			Seed:    seed,
		}, asJSON, outPath)
	}
}

// mgntcMovedStyles maps the styles kiln gen mesh gantrycrane no longer builds to the kiln gen mesh harborcrane presets that build them.
var mgntcMovedStyles = map[string]string{"seaport": "seaport", "rtg": "yard-rtg"}

// GantryCraneArgs are the flags of kiln gen mesh harborcrane -preset seaport and yard-rtg, which build this package's seaport ship-to-shore and rubber-tyred yard gantry cranes; Set names the flags given on the command line, and the others take this builder's own defaults (18 x 14 x 28 m, trolley 0.50, hoist 0.35, lights on, seed 1).
type GantryCraneArgs struct {
	Preset               string
	Set                  map[string]bool
	Width, Depth, Height float64
	Trolley, Hoist       float64
	Lit                  bool
	Seed                 int64
	Out                  string
	JSON                 bool
}

// RunGantryCrane builds kiln gen mesh harborcrane -preset seaport or yard-rtg, which write the bytes kiln gen mesh gantrycrane -style seaport and rtg wrote.
func RunGantryCrane(a *clikit.IO, v GantryCraneArgs) error {
	style := "seaport"
	if v.Preset == "yard-rtg" {
		style = "rtg"
	}
	pick := func(name string, value, def float64) float64 {
		if v.Set[name] {
			return value
		}
		return def
	}
	seed := mgntcDefaultSeed
	if v.Set["seed"] {
		seed = v.Seed
	}
	return mgntcRun(a, "meshharborcrane", v.Preset, mgntcOptions{
		Style:   style,
		Width:   pick("width", v.Width, mgntcDefaultWidth),
		Depth:   pick("depth", v.Depth, mgntcDefaultDepth),
		Height:  pick("height", v.Height, mgntcDefaultHeight),
		Trolley: pick("trolley", v.Trolley, mgntcDefaultTrolley),
		Hoist:   pick("hoist", v.Hoist, mgntcDefaultHoist),
		Lit:     v.Lit,
		Seed:    seed,
	}, v.JSON, v.Out)
}

// mgntcRun validates opts, writes the crane and reports it as command with label as its style.
func mgntcRun(a *clikit.IO, command, label string, opts mgntcOptions, asJSON bool, outPath string) error {
	width, depth, height, trolley, hoist := opts.Width, opts.Depth, opts.Height, opts.Trolley, opts.Hoist
	if !mgntcFinite(width) || width < mgntcMinWidth || width > mgntcMaxWidth {
		return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mgntcMinWidth, mgntcMaxWidth, width)
	}
	if !mgntcFinite(depth) || depth < mgntcMinDepth || depth > mgntcMaxDepth {
		return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mgntcMinDepth, mgntcMaxDepth, depth)
	}
	if !mgntcFinite(height) || height < mgntcMinHeight || height > mgntcMaxHeight {
		return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mgntcMinHeight, mgntcMaxHeight, height)
	}
	if !mgntcFinite(trolley) || trolley < 0 || trolley > 1 {
		return clikit.Usagef("-trolley must be in [0, 1], got %v", trolley)
	}
	if !mgntcFinite(hoist) || hoist < 0 || hoist > 1 {
		return clikit.Usagef("-hoist must be in [0, 1], got %v", hoist)
	}

	rep, err := mgntcWriteGLB(outPath, opts)
	if err != nil {
		return err
	}
	rep.Style = label

	doc := mgntcResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: command},
		mgntcReport: rep,
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, trolley=%.2f, hoist=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Trolley, rep.Hoist, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}

func mgntcValidStyle(style string) bool {
	switch style {
	case "seaport", "rtg", "factory":
		return true
	default:
		return false
	}
}

func mgntcFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgntcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mgntcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mgntcRNG struct {
	state uint64
}

func mgntcNewRNG(seed int64) *mgntcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgntcRNG{state: s}
}

func (r *mgntcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgntcRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgntcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Materials & Mesh Builder
// -----------------------------------------------------------------------------

type mgntcMatSpec struct {
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

func mgntcMaterials() map[string]mgntcMatSpec {
	return map[string]mgntcMatSpec{
		"port_blue":      {color: [3]float32{0.10, 0.28, 0.56}, roughness: 0.42, metallic: 0.35},
		"crane_red":      {color: [3]float32{0.68, 0.14, 0.12}, roughness: 0.42, metallic: 0.35},
		"safety_yellow":  {color: [3]float32{0.86, 0.66, 0.08}, roughness: 0.40, metallic: 0.28},
		"hazard_black":   {color: [3]float32{0.09, 0.09, 0.10}, roughness: 0.56, metallic: 0.24},
		"gunmetal":       {color: [3]float32{0.16, 0.18, 0.21}, roughness: 0.46, metallic: 0.84},
		"brushed_steel":  {color: [3]float32{0.58, 0.61, 0.65}, roughness: 0.34, metallic: 0.88},
		"rubber_tire":    {color: [3]float32{0.09, 0.09, 0.10}, roughness: 0.88, metallic: 0.02},
		"cab_glass":      {color: [3]float32{0.10, 0.20, 0.28}, roughness: 0.10, metallic: 0.18},
		"beacon_red_lit": {color: [3]float32{0.96, 0.10, 0.08}, emissive: [3]float32{2.60, 0.18, 0.12}, roughness: 0.16, metallic: 0.05},
		"beacon_red_off": {color: [3]float32{0.44, 0.08, 0.08}, roughness: 0.22, metallic: 0.05},
		"flood_lit":      {color: [3]float32{1.00, 0.96, 0.84}, emissive: [3]float32{2.40, 2.20, 1.75}, roughness: 0.15, metallic: 0.00},
		"flood_off":      {color: [3]float32{0.54, 0.58, 0.60}, roughness: 0.22, metallic: 0.15},
	}
}

type mgntcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgntcBuilder struct {
	specs    map[string]mgntcMatSpec
	subs     map[string]*mgntcSubmesh
	matOrder []string
}

func mgntcNewBuilder() *mgntcBuilder {
	return &mgntcBuilder{
		specs: mgntcMaterials(),
		subs:  make(map[string]*mgntcSubmesh),
	}
}

func (b *mgntcBuilder) sub(mat string) *mgntcSubmesh {
	if s, ok := b.subs[mat]; ok {
		return s
	}
	s := &mgntcSubmesh{}
	b.subs[mat] = s
	b.matOrder = append(b.matOrder, mat)
	return s
}

func (b *mgntcBuilder) addVert(s *mgntcSubmesh, x, y, z, nx, ny, nz, u, v float64) uint32 {
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		nx, ny, nz = 0, 1, 0
	} else {
		nx /= l
		ny /= l
		nz /= l
	}
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mgntcBuilder) addQuad(mat string, p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-10 {
		return
	}
	nx /= nLen
	ny /= nLen
	nz /= nLen

	uLen := math.Sqrt(e1[0]*e1[0]+e1[1]*e1[1]+e1[2]*e1[2]) * uvScale
	vLen := math.Sqrt(e2[0]*e2[0]+e2[1]*e2[1]+e2[2]*e2[2]) * uvScale

	s := b.sub(mat)
	i0 := b.addVert(s, p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := b.addVert(s, p1[0], p1[1], p1[2], nx, ny, nz, uLen, 0)
	i2 := b.addVert(s, p2[0], p2[1], p2[2], nx, ny, nz, uLen, vLen)
	i3 := b.addVert(s, p3[0], p3[1], p3[2], nx, ny, nz, 0, vLen)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mgntcBuilder) addBox(mat string, minX, minY, minZ, maxX, maxY, maxZ, uvScale float64) {
	if maxX <= minX+1e-7 || maxY <= minY+1e-7 || maxZ <= minZ+1e-7 {
		return
	}
	// +Z front
	b.addQuad(mat,
		[3]float64{minX, minY, maxZ},
		[3]float64{maxX, minY, maxZ},
		[3]float64{maxX, maxY, maxZ},
		[3]float64{minX, maxY, maxZ}, uvScale)
	// -Z back
	b.addQuad(mat,
		[3]float64{maxX, minY, minZ},
		[3]float64{minX, minY, minZ},
		[3]float64{minX, maxY, minZ},
		[3]float64{maxX, maxY, minZ}, uvScale)
	// +X right
	b.addQuad(mat,
		[3]float64{maxX, minY, maxZ},
		[3]float64{maxX, minY, minZ},
		[3]float64{maxX, maxY, minZ},
		[3]float64{maxX, maxY, maxZ}, uvScale)
	// -X left
	b.addQuad(mat,
		[3]float64{minX, minY, minZ},
		[3]float64{minX, minY, maxZ},
		[3]float64{minX, maxY, maxZ},
		[3]float64{minX, maxY, minZ}, uvScale)
	// +Y top
	b.addQuad(mat,
		[3]float64{minX, maxY, maxZ},
		[3]float64{maxX, maxY, maxZ},
		[3]float64{maxX, maxY, minZ},
		[3]float64{minX, maxY, minZ}, uvScale)
	// -Y bottom
	b.addQuad(mat,
		[3]float64{minX, minY, minZ},
		[3]float64{maxX, minY, minZ},
		[3]float64{maxX, minY, maxZ},
		[3]float64{minX, minY, maxZ}, uvScale)
}

func (b *mgntcBuilder) addStripedBox(matA, matB string, minX, minY, minZ, maxX, maxY, maxZ float64, stripes int, axis int, uvScale float64) {
	if stripes < 2 {
		b.addBox(matA, minX, minY, minZ, maxX, maxY, maxZ, uvScale)
		return
	}
	for i := 0; i < stripes; i++ {
		t0 := float64(i) / float64(stripes)
		t1 := float64(i+1) / float64(stripes)
		mat := matA
		if i%2 == 1 {
			mat = matB
		}
		switch axis {
		case 0:
			x0 := mgntcLerp(minX, maxX, t0)
			x1 := mgntcLerp(minX, maxX, t1)
			b.addBox(mat, x0, minY, minZ, x1, maxY, maxZ, uvScale)
		case 1:
			y0 := mgntcLerp(minY, maxY, t0)
			y1 := mgntcLerp(minY, maxY, t1)
			b.addBox(mat, minX, y0, minZ, maxX, y1, maxZ, uvScale)
		default:
			z0 := mgntcLerp(minZ, maxZ, t0)
			z1 := mgntcLerp(minZ, maxZ, t1)
			b.addBox(mat, minX, minY, z0, maxX, maxY, z1, uvScale)
		}
	}
}

func mgntcBasis(dir [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	// u = normalize(ref x dir)
	ux := ref[1]*dir[2] - ref[2]*dir[1]
	uy := ref[2]*dir[0] - ref[0]*dir[2]
	uz := ref[0]*dir[1] - ref[1]*dir[0]
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	if ul < 1e-12 {
		u = [3]float64{1, 0, 0}
	} else {
		u = [3]float64{ux / ul, uy / ul, uz / ul}
	}
	// v = dir x u so u x v = dir
	vx := dir[1]*u[2] - dir[2]*u[1]
	vy := dir[2]*u[0] - dir[0]*u[2]
	vz := dir[0]*u[1] - dir[1]*u[0]
	vl := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if vl < 1e-12 {
		v = [3]float64{0, 0, 1}
	} else {
		v = [3]float64{vx / vl, vy / vl, vz / vl}
	}
	return u, v
}

// addBeam adds an oriented rectangular box-girder beam between points a and b with cross-section w x h.
func (b *mgntcBuilder) addBeam(mat string, a, ptB [3]float64, w, h, uvScale float64) {
	dx := ptB[0] - a[0]
	dy := ptB[1] - a[1]
	dz := ptB[2] - a[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 || w <= 1e-7 || h <= 1e-7 {
		return
	}
	dir := [3]float64{dx / length, dy / length, dz / length}
	u, v := mgntcBasis(dir)
	hw := w * 0.5
	hh := h * 0.5

	corner := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + u[0]*su + v[0]*sv,
			base[1] + u[1]*su + v[1]*sv,
			base[2] + u[2]*su + v[2]*sv,
		}
	}
	a0 := corner(a, -hw, -hh)
	a1 := corner(a, hw, -hh)
	a2 := corner(a, hw, hh)
	a3 := corner(a, -hw, hh)

	b0 := corner(ptB, -hw, -hh)
	b1 := corner(ptB, hw, -hh)
	b2 := corner(ptB, hw, hh)
	b3 := corner(ptB, -hw, hh)

	// Side faces (outward normals)
	b.addQuad(mat, a0, a1, b1, b0, uvScale)
	b.addQuad(mat, a1, a2, b2, b1, uvScale)
	b.addQuad(mat, a2, a3, b3, b2, uvScale)
	b.addQuad(mat, a3, a0, b0, b3, uvScale)
	// End caps
	b.addQuad(mat, a0, a3, a2, a1, uvScale)
	b.addQuad(mat, b0, b1, b2, b3, uvScale)
}

// addCylinder adds an oriented cylinder/frustum between a and b with radii r0 and r1.
func (b *mgntcBuilder) addCylinder(mat string, a, ptB [3]float64, r0, r1 float64, segs int, capA, capB bool, uvScale float64) {
	if segs < 5 {
		segs = 5
	}
	dx := ptB[0] - a[0]
	dy := ptB[1] - a[1]
	dz := ptB[2] - a[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	dir := [3]float64{dx / length, dy / length, dz / length}
	u, v := mgntcBasis(dir)
	s := b.sub(mat)

	slope := (r0 - r1) / length
	circum := math.Pi * (r0 + r1)

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*u[0] + sa*v[0]
		ry := ca*u[1] + sa*v[1]
		rz := ca*u[2] + sa*v[2]
		nx := rx + slope*dir[0]
		ny := ry + slope*dir[1]
		nz := rz + slope*dir[2]

		pA := [3]float64{a[0] + rx*r0, a[1] + ry*r0, a[2] + rz*r0}
		pB := [3]float64{ptB[0] + rx*r1, ptB[1] + ry*r1, ptB[2] + rz*r1}
		ringA[i] = b.addVert(s, pA[0], pA[1], pA[2], nx, ny, nz, t*circum*uvScale, 0)
		ringB[i] = b.addVert(s, pB[0], pB[1], pB[2], nx, ny, nz, t*circum*uvScale, length*uvScale)
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices,
			ringA[i], ringA[i+1], ringB[i+1],
			ringA[i], ringB[i+1], ringB[i],
		)
	}

	if capA && r0 > 1e-7 {
		cIdx := b.addVert(s, a[0], a[1], a[2], -dir[0], -dir[1], -dir[2], 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := a[0] + (ca*u[0]+sa*v[0])*r0
			py := a[1] + (ca*u[1]+sa*v[1])*r0
			pz := a[2] + (ca*u[2]+sa*v[2])*r0
			capRing[i] = b.addVert(s, px, py, pz, -dir[0], -dir[1], -dir[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capRing[next], capRing[i])
		}
	}

	if capB && r1 > 1e-7 {
		cIdx := b.addVert(s, ptB[0], ptB[1], ptB[2], dir[0], dir[1], dir[2], 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := ptB[0] + (ca*u[0]+sa*v[0])*r1
			py := ptB[1] + (ca*u[1]+sa*v[1])*r1
			pz := ptB[2] + (ca*u[2]+sa*v[2])*r1
			capRing[i] = b.addVert(s, px, py, pz, dir[0], dir[1], dir[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capRing[i], capRing[next])
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Structural Subassemblies
// -----------------------------------------------------------------------------

func mgntcBeaconMat(lit bool) string {
	if lit {
		return "beacon_red_lit"
	}
	return "beacon_red_off"
}

func mgntcFloodMat(lit bool) string {
	if lit {
		return "flood_lit"
	}
	return "flood_off"
}

// mgntcAddBeacon adds a rooftop aviation warning beacon on a short stanchion mast.
func mgntcAddBeacon(b *mgntcBuilder, x, baseY, z, mastH, domeR float64, lit bool) {
	b.addCylinder("gunmetal", [3]float64{x, baseY, z}, [3]float64{x, baseY + mastH, z}, domeR*0.32, domeR*0.26, 8, true, true, 1.0)
	b.addCylinder("brushed_steel", [3]float64{x, baseY + mastH, z}, [3]float64{x, baseY + mastH + domeR*0.45, z}, domeR*0.92, domeR*0.85, 10, true, true, 1.0)
	b.addCylinder(mgntcBeaconMat(lit), [3]float64{x, baseY + mastH + domeR*0.45, z}, [3]float64{x, baseY + mastH + domeR*1.45, z}, domeR*0.78, domeR*0.42, 10, false, true, 1.0)
}

// mgntcAddFloodlight adds a downward-pointing industrial floodlight housing and lens.
func mgntcAddFloodlight(b *mgntcBuilder, x, mountY, z, size float64, lit bool) {
	hw := size * 0.5
	hd := size * 0.36
	hh := size * 0.28
	b.addBox("gunmetal", x-hw*0.35, mountY-hh*0.4, z-hd*0.35, x+hw*0.35, mountY, z+hd*0.35, 1.0)
	b.addBox("gunmetal", x-hw, mountY-hh*1.4, z-hd, x+hw, mountY-hh*0.4, z+hd, 1.0)
	b.addBox(mgntcFloodMat(lit), x-hw*0.84, mountY-hh*1.52, z-hd*0.80, x+hw*0.84, mountY-hh*1.4, z+hd*0.80, 1.0)
}

// mgntcAddRailWheel adds a flanged steel crane rail wheel centered at (cx, r, cz) with axle along X.
func mgntcAddRailWheel(b *mgntcBuilder, cx, wheelR, cz, wheelW float64) {
	// Main wheel tread
	b.addCylinder("gunmetal",
		[3]float64{cx - wheelW*0.5, wheelR, cz},
		[3]float64{cx + wheelW*0.5, wheelR, cz},
		wheelR, wheelR, 14, true, true, 0.8)
	// Inner and outer flanges
	flangeR := wheelR * 1.12
	flangeW := wheelW * 0.16
	b.addCylinder("brushed_steel",
		[3]float64{cx - wheelW*0.5 - flangeW, wheelR, cz},
		[3]float64{cx - wheelW*0.5, wheelR, cz},
		flangeR, flangeR, 14, true, true, 0.8)
	b.addCylinder("brushed_steel",
		[3]float64{cx + wheelW*0.5, wheelR, cz},
		[3]float64{cx + wheelW*0.5 + flangeW, wheelR, cz},
		flangeR, flangeR, 14, true, true, 0.8)
	// Axle hub
	b.addCylinder("brushed_steel",
		[3]float64{cx - wheelW*0.72, wheelR, cz},
		[3]float64{cx + wheelW*0.72, wheelR, cz},
		wheelR*0.28, wheelR*0.28, 10, true, true, 1.0)
}

// mgntcAddLadder adds a vertical steel access ladder with side rails, rungs, and safety cage hoops.
func mgntcAddLadder(b *mgntcBuilder, x, y0, y1, z, width, normalX float64, withCage bool) {
	if y1 <= y0+0.3 {
		return
	}
	railR := 0.035
	halfW := width * 0.5
	// Side stiles along Z
	b.addCylinder("brushed_steel", [3]float64{x, y0, z - halfW}, [3]float64{x, y1, z - halfW}, railR, railR, 6, true, true, 1.0)
	b.addCylinder("brushed_steel", [3]float64{x, y0, z + halfW}, [3]float64{x, y1, z + halfW}, railR, railR, 6, true, true, 1.0)

	// Rungs every ~0.42 m
	step := 0.42
	count := int(math.Floor((y1 - y0) / step))
	if count < 2 {
		count = 2
	}
	for i := 1; i < count; i++ {
		ry := mgntcLerp(y0, y1, float64(i)/float64(count))
		b.addCylinder("brushed_steel", [3]float64{x, ry, z - halfW}, [3]float64{x, ry, z + halfW}, railR*0.65, railR*0.65, 6, false, false, 1.0)
	}

	// Safety cage hoops above y0 + 2.2 m
	if withCage && (y1-y0) > 3.2 {
		cageDepth := width * 1.15
		hoopStart := y0 + 2.2
		hoopStep := 1.4
		for hy := hoopStart; hy <= y1-0.2; hy += hoopStep {
			p0 := [3]float64{x, hy, z - halfW}
			p1 := [3]float64{x + normalX*cageDepth, hy, z - halfW*0.85}
			p2 := [3]float64{x + normalX*cageDepth, hy, z + halfW*0.85}
			p3 := [3]float64{x, hy, z + halfW}
			b.addBeam("brushed_steel", p0, p1, 0.04, 0.04, 1.0)
			b.addBeam("brushed_steel", p1, p2, 0.04, 0.04, 1.0)
			b.addBeam("brushed_steel", p2, p3, 0.04, 0.04, 1.0)
		}
		// Cage vertical bars
		b.addCylinder("brushed_steel", [3]float64{x + normalX*cageDepth, hoopStart, z - halfW*0.5}, [3]float64{x + normalX*cageDepth, y1, z - halfW*0.5}, 0.025, 0.025, 6, true, true, 1.0)
		b.addCylinder("brushed_steel", [3]float64{x + normalX*cageDepth, hoopStart, z + halfW*0.5}, [3]float64{x + normalX*cageDepth, y1, z + halfW*0.5}, 0.025, 0.025, 6, true, true, 1.0)
	}
}

// mgntcAddCatwalk adds a brushed steel walkway deck with handrails running along X.
func mgntcAddCatwalk(b *mgntcBuilder, x0, x1, deckY, z0, z1, railH float64, railBothSides bool) {
	if x1 <= x0+0.2 || z1 <= z0+0.1 {
		return
	}
	b.addBox("brushed_steel", x0, deckY-0.06, z0, x1, deckY, z1, 0.6)
	railZList := []float64{z1 - 0.04}
	if railBothSides {
		railZList = append(railZList, z0+0.04)
	}
	postCount := int(math.Max(2, math.Round((x1-x0)/2.4)))
	for _, rz := range railZList {
		// Top & mid rails
		b.addCylinder("brushed_steel", [3]float64{x0, deckY + railH, rz}, [3]float64{x1, deckY + railH, rz}, 0.032, 0.032, 6, true, true, 0.8)
		b.addCylinder("brushed_steel", [3]float64{x0, deckY + railH*0.52, rz}, [3]float64{x1, deckY + railH*0.52, rz}, 0.025, 0.025, 6, true, true, 0.8)
		for i := 0; i <= postCount; i++ {
			px := mgntcLerp(x0, x1, float64(i)/float64(postCount))
			b.addCylinder("brushed_steel", [3]float64{px, deckY, rz}, [3]float64{px, deckY + railH, rz}, 0.03, 0.03, 6, false, true, 0.8)
		}
	}
}

// mgntcAddOperatorCab adds a suspended glass-fronted trolley operator cab.
func mgntcAddOperatorCab(b *mgntcBuilder, cx, topY, cz, cabW, cabH, cabD float64, bodyMat string) {
	// Mounting neck
	b.addBox("gunmetal", cx-cabW*0.30, topY-cabH*0.22, cz-cabD*0.30, cx+cabW*0.30, topY, cz+cabD*0.30, 0.8)
	y1 := topY - cabH*0.22
	y0 := y1 - cabH
	hw := cabW * 0.5
	hd := cabD * 0.5

	// Roof and lower frame
	b.addBox(bodyMat, cx-hw, y1-cabH*0.18, cz-hd, cx+hw, y1, cz+hd, 0.6)
	b.addBox(bodyMat, cx-hw, y0, cz-hd, cx+hw, y0+cabH*0.26, cz+hd, 0.6)
	// Corner pillars
	pT := math.Min(cabW, cabD) * 0.11
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px0 := cx + sx*hw - pT*0.5
			if sx < 0 {
				px0 = cx - hw
			} else {
				px0 = cx + hw - pT
			}
			pz0 := cz + sz*hd - pT*0.5
			if sz < 0 {
				pz0 = cz - hd
			} else {
				pz0 = cz + hd - pT
			}
			b.addBox(bodyMat, px0, y0+cabH*0.26, pz0, px0+pT, y1-cabH*0.18, pz0+pT, 0.8)
		}
	}
	// Panoramic tinted cab glass
	b.addBox("cab_glass", cx-hw*0.92, y0+cabH*0.24, cz-hd*0.92, cx+hw*0.92, y1-cabH*0.16, cz+hd*0.92, 0.5)
	// Bottom floor viewing window
	b.addBox("cab_glass", cx-hw*0.55, y0-0.03, cz-hd*0.55, cx+hw*0.55, y0+0.02, cz+hd*0.55, 0.5)
}

// mgntcAddISOSpreader adds a telescopic container spreader with hazard stripes, corner twist-locks, and guide flippers.
func mgntcAddISOSpreader(b *mgntcBuilder, cx, spreaderY, cz, spanX, spanZ, beamH float64) {
	// Central telescopic main beam along Z (container length axis)
	mainW := spanX * 0.42
	b.addBox("safety_yellow", cx-mainW*0.5, spreaderY, cz-spanZ*0.46, cx+mainW*0.5, spreaderY+beamH, cz+spanZ*0.46, 0.5)
	// Headblock sheave housing on top
	b.addBox("gunmetal", cx-mainW*0.72, spreaderY+beamH, cz-spanZ*0.18, cx+mainW*0.72, spreaderY+beamH*1.65, cz+spanZ*0.18, 0.6)

	// Front and rear hazard-striped end cross-beams
	endD := spanZ * 0.14
	for _, sz := range []float64{-1, 1} {
		ez0 := cz + sz*(spanZ*0.5-endD*0.5) - endD*0.5
		ez1 := ez0 + endD
		b.addStripedBox("safety_yellow", "hazard_black", cx-spanX*0.5, spreaderY-beamH*0.25, ez0, cx+spanX*0.5, spreaderY+beamH*0.85, ez1, 6, 0, 0.7)
		// Corner twist-lock boxes and angled flipper arms
		for _, sx := range []float64{-1, 1} {
			lx := cx + sx*spanX*0.48
			lz := cz + sz*spanZ*0.48
			b.addBox("gunmetal", lx-0.14, spreaderY-beamH*0.52, lz-0.14, lx+0.14, spreaderY-beamH*0.22, lz+0.14, 1.0)
			// Flipper guide ear
			b.addBeam("hazard_black",
				[3]float64{lx, spreaderY - beamH*0.15, lz},
				[3]float64{lx + sx*0.24, spreaderY - beamH*0.62, lz + sz*0.24},
				0.10, 0.14, 1.0)
		}
	}
}

// mgntcAddCraneHook adds a heavy multi-sheave block and forged C-hook hanging from topY.
func mgntcAddCraneHook(b *mgntcBuilder, cx, topY, cz, scale float64) {
	blkW := 0.72 * scale
	blkH := 0.85 * scale
	blkD := 0.42 * scale
	// Hazard-striped sheave block housing
	b.addStripedBox("safety_yellow", "hazard_black", cx-blkW*0.5, topY-blkH, cz-blkD*0.5, cx+blkW*0.5, topY, cz+blkD*0.5, 5, 1, 0.8)
	// Sheave axle pin
	b.addCylinder("gunmetal",
		[3]float64{cx, topY - blkH*0.42, cz - blkD*0.62},
		[3]float64{cx, topY - blkH*0.42, cz + blkD*0.62},
		0.11*scale, 0.11*scale, 10, true, true, 1.0)
	// Swivel shank
	shankBot := topY - blkH - 0.34*scale
	b.addCylinder("gunmetal",
		[3]float64{cx, topY - blkH, cz},
		[3]float64{cx, shankBot, cz},
		0.10*scale, 0.12*scale, 10, false, true, 1.0)

	// Forged C-hook curve built from smooth connected segments in XY plane
	pts := [][3]float64{
		{cx, shankBot, cz},
		{cx + 0.14*scale, shankBot - 0.22*scale, cz},
		{cx + 0.24*scale, shankBot - 0.50*scale, cz},
		{cx + 0.16*scale, shankBot - 0.78*scale, cz},
		{cx - 0.08*scale, shankBot - 0.90*scale, cz},
		{cx - 0.32*scale, shankBot - 0.78*scale, cz},
		{cx - 0.38*scale, shankBot - 0.52*scale, cz},
		{cx - 0.26*scale, shankBot - 0.34*scale, cz},
	}
	radii := []float64{0.11, 0.12, 0.13, 0.14, 0.13, 0.11, 0.08, 0.05}
	for i := 0; i < len(pts)-1; i++ {
		b.addCylinder("gunmetal", pts[i], pts[i+1], radii[i]*scale, radii[i+1]*scale, 10, i == 0, i == len(pts)-2, 1.0)
	}
	// Safety latch bar
	b.addBeam("brushed_steel",
		[3]float64{cx + 0.04*scale, shankBot - 0.14*scale, cz},
		[3]float64{cx - 0.25*scale, shankBot - 0.36*scale, cz},
		0.03*scale, 0.05*scale, 1.0)
}

// -----------------------------------------------------------------------------
// Style 1: Seaport Ship-to-Shore (STS) Container Gantry Crane
// -----------------------------------------------------------------------------

func mgntcBuildSeaport(b *mgntcBuilder, opts mgntcOptions, rng *mgntcRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	halfW := W * 0.5
	halfD := D * 0.5

	// Proportions scaled to overall dimensions
	wheelR := mgntcClamp(H*0.017, 0.24, 0.62)
	wheelW := wheelR * 0.55
	bogieTopY := wheelR*2.0 + wheelR*0.95
	sillH := mgntcClamp(H*0.038, 0.45, 1.45)
	sillW := mgntcClamp(W*0.065, 0.55, 1.70)
	sillTopY := bogieTopY + sillH

	portalY := H * 0.28
	boomY := H * 0.58
	apexY := H * 0.94
	legW := mgntcClamp(W*0.055, 0.50, 1.55)
	legD := mgntcClamp(D*0.075, 0.50, 1.55)

	outreachX := halfW + W*0.92
	backreachX := -halfW - W*0.42
	boomBeamH := mgntcClamp(H*0.042, 0.55, 1.60)
	boomBeamW := mgntcClamp(D*0.055, 0.40, 1.25)
	boomHalfZ := mgntcClamp(D*0.24, 1.4, 5.5)

	primaryMat := "port_blue"
	accentMat := "crane_red"

	// 1. Rail Bogie Trucks & Sill Beams (waterside +halfW, landside -halfW)
	for _, sx := range []float64{-1, 1} {
		railX := sx * halfW
		// 2 articulated bogie trucks per sill (front and rear)
		for _, sz := range []float64{-1, 1} {
			truckCenterZ := sz * (halfD * 0.72)
			truckLen := D * 0.36
			// Equalizer bogie frame
			b.addBox("gunmetal", railX-sillW*0.46, wheelR*1.15, truckCenterZ-truckLen*0.5, railX+sillW*0.46, bogieTopY, truckCenterZ+truckLen*0.5, 0.5)
			// 4 flanged rail wheels per bogie truck resting at y = 0
			for wi := 0; wi < 4; wi++ {
				wz := mgntcLerp(truckCenterZ-truckLen*0.38, truckCenterZ+truckLen*0.38, float64(wi)/3.0)
				mgntcAddRailWheel(b, railX, wheelR, wz, wheelW)
			}
			// Hazard-striped bumper skirt at outer ends of bogie trucks
			endZ := truckCenterZ + sz*(truckLen*0.5)
			b0 := endZ
			b1 := endZ + sz*sillW*0.55
			if b0 > b1 {
				b0, b1 = b1, b0
			}
			b.addStripedBox("safety_yellow", "hazard_black", railX-sillW*0.52, wheelR*0.45, b0, railX+sillW*0.52, bogieTopY*0.95, b1, 4, 0, 0.8)
			// Rubber rail end buffer
			bufZ := endZ + sz*(sillW*0.55+0.12)
			b.addCylinder("rubber_tire",
				[3]float64{railX, wheelR * 1.1, endZ + sz*sillW*0.55},
				[3]float64{railX, wheelR * 1.1, bufZ},
				wheelR*0.35, wheelR*0.32, 8, false, true, 1.0)
		}
		// Main sill box girder spanning between front & rear bogies
		b.addBox(primaryMat, railX-sillW*0.5, bogieTopY, -halfD*0.92, railX+sillW*0.5, sillTopY, halfD*0.92, 0.35)
		// Hazard trim strip along lower sill edge
		b.addStripedBox("safety_yellow", "hazard_black", railX-sillW*0.54, bogieTopY, -halfD*0.50, railX+sillW*0.54, bogieTopY+sillH*0.24, halfD*0.50, 8, 2, 0.7)
	}

	// 2. Four Portal Legs & A-Frame Superstructure
	topLegZ := boomHalfZ + boomBeamW*0.55
	for _, sx := range []float64{-1, 1} {
		railX := sx * halfW
		for _, sz := range []float64{-1, 1} {
			bot := [3]float64{railX, sillTopY, sz * halfD * 0.72}
			mid := [3]float64{railX, boomY, sz * topLegZ}
			// Lower portal leg
			b.addBeam(primaryMat, bot, mid, legW, legD, 0.3)
		}
		// Portal side tie beam at portalY (linking front & rear legs on same rail)
		legZAtPortal := mgntcLerp(halfD*0.72, topLegZ, (portalY-sillTopY)/(boomY-sillTopY))
		b.addBeam(primaryMat,
			[3]float64{railX, portalY, -legZAtPortal},
			[3]float64{railX, portalY, legZAtPortal},
			legW*0.82, legD*0.72, 0.35)
		// Diagonal portal knee braces
		b.addBeam(primaryMat,
			[3]float64{railX, portalY, -legZAtPortal * 0.55},
			[3]float64{railX, sillTopY + (portalY-sillTopY)*0.55, -mgntcLerp(halfD*0.72, topLegZ, 0.25)},
			legW*0.55, legD*0.55, 0.4)
		b.addBeam(primaryMat,
			[3]float64{railX, portalY, legZAtPortal * 0.55},
			[3]float64{railX, sillTopY + (portalY-sillTopY)*0.55, mgntcLerp(halfD*0.72, topLegZ, 0.25)},
			legW*0.55, legD*0.55, 0.4)
	}

	// Transverse portal beams spanning X between waterside & landside legs (truck lane clearance underneath)
	legZAtPortal := mgntcLerp(halfD*0.72, topLegZ, (portalY-sillTopY)/(boomY-sillTopY))
	for _, sz := range []float64{-1, 1} {
		b.addBeam(primaryMat,
			[3]float64{-halfW, portalY, sz * legZAtPortal},
			[3]float64{halfW, portalY, sz * legZAtPortal},
			legD*0.80, legW*0.85, 0.35)
		// Upper horizontal tie beam at boom level
		b.addBeam(primaryMat,
			[3]float64{-halfW, boomY, sz * topLegZ},
			[3]float64{halfW, boomY, sz * topLegZ},
			legD*0.85, boomBeamH*0.90, 0.35)
	}

	// A-Frame Mast rising from boom level to apex crosshead
	apexX := W * 0.08 // slightly waterside of center for classic STS silhouette
	apexHalfZ := boomHalfZ * 0.72
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addBeam(primaryMat,
				[3]float64{sx * halfW, boomY, sz * topLegZ},
				[3]float64{apexX, apexY, sz * apexHalfZ},
				legW*0.78, legD*0.75, 0.3)
		}
	}
	// Apex crosshead girder
	b.addBox(accentMat, apexX-legW*0.65, apexY-legW*0.45, -apexHalfZ-legD*0.5, apexX+legW*0.65, apexY+legW*0.55, apexHalfZ+legD*0.5, 0.4)
	// Intermediate A-frame cross-tie
	midAY := mgntcLerp(boomY, apexY, 0.54)
	midAHalfZ := mgntcLerp(topLegZ, apexHalfZ, 0.54)
	for _, sx := range []float64{-1, 1} {
		ax := mgntcLerp(sx*halfW, apexX, 0.54)
		b.addBeam(primaryMat,
			[3]float64{ax, midAY, -midAHalfZ},
			[3]float64{ax, midAY, midAHalfZ},
			legW*0.55, legD*0.55, 0.4)
	}

	// 3. Cantilevered Outreach & Backreach Twin Boom Girders
	for _, sz := range []float64{-1, 1} {
		bz := sz * boomHalfZ
		// Main boom box girder
		b.addBox(primaryMat, backreachX, boomY-boomBeamH*0.5, bz-boomBeamW*0.5, outreachX, boomY+boomBeamH*0.5, bz+boomBeamW*0.5, 0.25)
		// Top steel trolley rail
		b.addBox("gunmetal", backreachX+0.2, boomY+boomBeamH*0.5, bz-boomBeamW*0.18, outreachX-0.2, boomY+boomBeamH*0.5+0.14, bz+boomBeamW*0.18, 0.8)
		// Boom tip red accent cap
		b.addBox(accentMat, outreachX-boomBeamH*1.2, boomY-boomBeamH*0.52, bz-boomBeamW*0.54, outreachX+0.15, boomY+boomBeamH*0.52, bz+boomBeamW*0.54, 0.6)
		// End stop bumpers
		b.addBox("rubber_tire", outreachX-0.35, boomY+boomBeamH*0.5, bz-boomBeamW*0.32, outreachX-0.05, boomY+boomBeamH*0.5+0.42, bz+boomBeamW*0.32, 1.0)
		b.addBox("rubber_tire", backreachX+0.05, boomY+boomBeamH*0.5, bz-boomBeamW*0.32, backreachX+0.35, boomY+boomBeamH*0.5+0.42, bz+boomBeamW*0.32, 1.0)
	}
	// Boom transverse cross-ties
	braceCount := 9
	for i := 0; i <= braceCount; i++ {
		bx := mgntcLerp(backreachX+0.6, outreachX-0.6, float64(i)/float64(braceCount))
		b.addBox(primaryMat, bx-boomBeamW*0.30, boomY+boomBeamH*0.10, -boomHalfZ+boomBeamW*0.45, bx+boomBeamW*0.30, boomY+boomBeamH*0.45, boomHalfZ-boomBeamW*0.45, 0.5)
	}

	// Diagonal Tension Forestays & Backstays from Apex to Boom
	stayR := mgntcClamp(H*0.005, 0.06, 0.16)
	forestayFracs := []float64{0.48, 0.90}
	for _, frac := range forestayFracs {
		attachX := mgntcLerp(halfW, outreachX, frac)
		for _, sz := range []float64{-1, 1} {
			b.addCylinder("gunmetal",
				[3]float64{apexX + legW*0.4, apexY + legW*0.15, sz * apexHalfZ},
				[3]float64{attachX, boomY + boomBeamH*0.5, sz * boomHalfZ},
				stayR, stayR, 8, true, true, 0.5)
			// Attachment lug bracket
			b.addBox(accentMat, attachX-0.35, boomY+boomBeamH*0.5, sz*boomHalfZ-boomBeamW*0.35, attachX+0.35, boomY+boomBeamH*0.85, sz*boomHalfZ+boomBeamW*0.35, 0.8)
		}
	}
	// Backstay tension tie-bars
	backAttachX := mgntcLerp(-halfW, backreachX, 0.82)
	for _, sz := range []float64{-1, 1} {
		b.addCylinder("gunmetal",
			[3]float64{apexX - legW*0.4, apexY + legW*0.15, sz * apexHalfZ},
			[3]float64{backAttachX, boomY + boomBeamH*0.5, sz * boomHalfZ},
			stayR*1.1, stayR*1.1, 8, true, true, 0.5)
	}

	// 4. Machinery House above boom between A-frame legs
	mhY0 := boomY + boomBeamH*0.65
	mhH := mgntcClamp(H*0.11, 1.8, 4.4)
	mhW := W * 0.44
	mhD := boomHalfZ * 1.65
	mhCX := -W * 0.06
	b.addBox("brushed_steel", mhCX-mhW*0.5, mhY0, -mhD*0.5, mhCX+mhW*0.5, mhY0+mhH, mhD*0.5, 0.3)
	// Machinery house accent roof fascia
	b.addBox(accentMat, mhCX-mhW*0.52, mhY0+mhH-0.28, -mhD*0.52, mhCX+mhW*0.52, mhY0+mhH+0.12, mhD*0.52, 0.4)
	// Roof ventilation units
	ventCount := 2 + int(rng.nextU64()%2)
	for vi := 0; vi < ventCount; vi++ {
		vx := mgntcLerp(mhCX-mhW*0.32, mhCX+mhW*0.32, (float64(vi)+0.5)/float64(ventCount))
		b.addBox("gunmetal", vx-0.45, mhY0+mhH+0.12, -0.55, vx+0.45, mhY0+mhH+0.55, 0.55, 0.8)
	}
	// Boom maintenance catwalk along +Z side
	mgntcAddCatwalk(b, backreachX+0.8, outreachX-0.8, boomY+boomBeamH*0.52, boomHalfZ+boomBeamW*0.5, boomHalfZ+boomBeamW*0.5+0.85, 1.05, false)

	// 5. Caged Access Ladder climbing landside leg
	ladderX := -halfW - legW*0.55
	ladderZ := -legZAtPortal
	mgntcAddLadder(b, ladderX, sillTopY, mhY0, ladderZ, 0.52, -1.0, true)
	// Intermediate landing platform at portalY
	b.addBox("brushed_steel", ladderX-0.95, portalY-0.08, ladderZ-0.65, -halfW, portalY, ladderZ+0.65, 0.7)

	// 6. Traveling Trolley, Operator Cab & Suspended ISO Spreader
	trolleyMinX := backreachX + 2.2
	trolleyMaxX := outreachX - 2.2
	if trolleyMaxX <= trolleyMinX {
		trolleyMinX = -halfW * 0.5
		trolleyMaxX = halfW * 0.5
	}
	trolleyX := mgntcLerp(trolleyMinX, trolleyMaxX, opts.Trolley)
	trolleyW := mgntcClamp(W*0.14, 1.6, 3.8)
	trolleyTopY := boomY + boomBeamH*0.5 + 0.14
	trolleyFrameH := mgntcClamp(H*0.025, 0.35, 0.90)

	// Trolley carriage frame spanning across the twin boom girders
	b.addBox("gunmetal", trolleyX-trolleyW*0.5, trolleyTopY+0.18, -boomHalfZ-boomBeamW*0.45, trolleyX+trolleyW*0.5, trolleyTopY+0.18+trolleyFrameH, boomHalfZ+boomBeamW*0.45, 0.5)
	// Trolley rail wheels (4)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addCylinder("brushed_steel",
				[3]float64{trolleyX + sx*trolleyW*0.36, trolleyTopY + 0.18, sz*boomHalfZ - 0.18},
				[3]float64{trolleyX + sx*trolleyW*0.36, trolleyTopY + 0.18, sz*boomHalfZ + 0.18},
				0.18, 0.18, 10, true, true, 1.0)
		}
	}
	// Suspended operator cab beneath trolley
	cabW := mgntcClamp(trolleyW*0.85, 1.5, 2.8)
	cabH := mgntcClamp(H*0.075, 1.4, 2.5)
	cabD := mgntcClamp(boomHalfZ*0.62, 1.2, 2.4)
	mgntcAddOperatorCab(b, trolleyX, boomY-boomBeamH*0.5, 0, cabW, cabH, cabD, "safety_yellow")

	// Hoist cables & ISO container spreader
	spreaderSpanX := mgntcClamp(W*0.14, 2.0, 2.8)
	spreaderSpanZ := mgntcClamp(D*0.44, 3.6, 12.2)
	spreaderBeamH := mgntcClamp(H*0.022, 0.35, 0.75)
	spreaderHighY := boomY - boomBeamH*0.5 - cabH - 1.2
	spreaderLowY := math.Max(1.2, sillTopY*0.65)
	if spreaderHighY < spreaderLowY+0.6 {
		spreaderHighY = spreaderLowY + 0.6
	}
	spreaderY := mgntcLerp(spreaderHighY, spreaderLowY, opts.Hoist)

	// 4 taut hoist wire ropes from trolley sheaves to spreader headblock
	cableR := mgntcClamp(H*0.0018, 0.028, 0.065)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := trolleyX + sx*spreaderSpanX*0.26
			cz := sz * spreaderSpanZ * 0.14
			b.addCylinder("gunmetal",
				[3]float64{cx, trolleyTopY + 0.18, sz * boomHalfZ * 0.55},
				[3]float64{cx, spreaderY + spreaderBeamH*1.5, cz},
				cableR, cableR, 6, false, false, 1.0)
		}
	}
	mgntcAddISOSpreader(b, trolleyX, spreaderY, 0, spreaderSpanX, spreaderSpanZ, spreaderBeamH)

	// 7. Aviation Warning Beacons & Downward Floodlights
	mastH := mgntcClamp(H*0.04, 0.65, 1.6) + rng.rangeF(0, 0.18)
	domeR := mgntcClamp(H*0.009, 0.14, 0.32)
	mgntcAddBeacon(b, apexX, apexY+legW*0.55, -apexHalfZ*0.75, mastH, domeR, opts.Lit)
	mgntcAddBeacon(b, apexX, apexY+legW*0.55, apexHalfZ*0.75, mastH, domeR, opts.Lit)
	mgntcAddBeacon(b, outreachX-0.4, boomY+boomBeamH*0.52, 0, mastH*0.75, domeR*0.85, opts.Lit)

	// Downward floodlights along boom and under portal crossbeam
	floodSize := mgntcClamp(H*0.024, 0.42, 0.85)
	for _, fx := range []float64{0, outreachX * 0.45, outreachX * 0.82} {
		mgntcAddFloodlight(b, fx, boomY-boomBeamH*0.5, -boomHalfZ, floodSize, opts.Lit)
		mgntcAddFloodlight(b, fx, boomY-boomBeamH*0.5, boomHalfZ, floodSize, opts.Lit)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Rubber-Tyred Yard Gantry Crane (RTG)
// -----------------------------------------------------------------------------

func mgntcBuildRTG(b *mgntcBuilder, opts mgntcOptions, rng *mgntcRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	halfW := W * 0.5
	halfD := D * 0.5

	tireR := mgntcClamp(H*0.048, 0.45, 1.35)
	tireW := tireR * 0.46
	bogieTopY := tireR*2.0 + tireR*0.42
	sillH := mgntcClamp(H*0.048, 0.42, 1.30)
	sillW := mgntcClamp(W*0.075, 0.65, 1.85)
	sillTopY := bogieTopY + sillH

	bridgeH := mgntcClamp(H*0.072, 0.65, 2.0)
	bridgeTopY := H * 0.92
	bridgeBotY := bridgeTopY - bridgeH
	girderHalfZ := mgntcClamp(D*0.18, 0.85, 3.2)
	girderW := mgntcClamp(D*0.075, 0.40, 1.25)

	primaryMat := "crane_red"

	// 1. Four Steerable Dual-Wheel Rubber-Tyred Bogies & Lower Sill Beams
	for _, sx := range []float64{-1, 1} {
		sideX := sx * halfW
		for _, sz := range []float64{-1, 1} {
			bogieZ := sz * (halfD * 0.78)
			// Dual giant rubber tires resting at y = 0 (axle along X)
			for _, tx := range []float64{-1, 1} {
				wheelCX := sideX + tx*(tireW*0.72)
				// Tire tread
				b.addCylinder("rubber_tire",
					[3]float64{wheelCX - tireW*0.48, tireR, bogieZ},
					[3]float64{wheelCX + tireW*0.48, tireR, bogieZ},
					tireR, tireR, 18, true, true, 0.6)
				// Steel wheel rim hub
				b.addCylinder("safety_yellow",
					[3]float64{wheelCX - tireW*0.52, tireR, bogieZ},
					[3]float64{wheelCX + tireW*0.52, tireR, bogieZ},
					tireR*0.48, tireR*0.48, 12, true, true, 0.8)
			}
			// Heavy steering yoke & kingpin housing above dual tires
			b.addBox("gunmetal", sideX-tireW*1.28, tireR*1.65, bogieZ-tireR*0.95, sideX+tireW*1.28, bogieTopY, bogieZ+tireR*0.95, 0.5)
			// Hazard-striped anti-collision wheel bumper skirts
			for _, bDir := range []float64{-1, 1} {
				bz0 := bogieZ + bDir*(tireR*1.02)
				bz1 := bz0 + bDir*(tireR*0.32)
				if bz0 > bz1 {
					bz0, bz1 = bz1, bz0
				}
				b.addStripedBox("safety_yellow", "hazard_black", sideX-tireW*1.32, tireR*0.22, bz0, sideX+tireW*1.32, tireR*1.10, bz1, 4, 0, 0.8)
			}
		}
		// Longitudinal lower sill beam connecting front & rear tire bogies
		b.addBox(primaryMat, sideX-sillW*0.5, bogieTopY, -halfD*0.92, sideX+sillW*0.5, sillTopY, halfD*0.92, 0.35)
	}

	// 2. Diesel-Electric Generator Housing on the -X sill beam
	genW := mgntcClamp(sillW*1.55, 1.1, 2.8)
	genH := mgntcClamp(H*0.12, 1.3, 3.2)
	genD := D * 0.42
	genX0 := -halfW - genW*0.55
	genX1 := -halfW + genW*0.45
	b.addBox("brushed_steel", genX0, sillTopY, -genD*0.5, genX1, sillTopY+genH, genD*0.5, 0.35)
	// Generator roof fascia and radiator grille
	b.addBox(primaryMat, genX0-0.06, sillTopY+genH-0.22, -genD*0.52, genX1+0.06, sillTopY+genH+0.08, genD*0.52, 0.5)
	b.addBox("gunmetal", genX0-0.04, sillTopY+genH*0.25, -genD*0.32, genX0+0.04, sillTopY+genH*0.78, genD*0.32, 0.8)
	// Exhaust muffler & stack
	exX := genX0 + genW*0.25
	exZ := genD * 0.32
	b.addCylinder("gunmetal",
		[3]float64{exX, sillTopY + genH, exZ},
		[3]float64{exX, sillTopY + genH + 1.2 + rng.rangeF(0, 0.3), exZ},
		0.12, 0.10, 8, false, true, 1.0)

	// 3. A-Frame Portal Columns
	colW := mgntcClamp(W*0.048, 0.42, 1.35)
	colD := mgntcClamp(D*0.055, 0.40, 1.25)
	for _, sx := range []float64{-1, 1} {
		sideX := sx * halfW
		for _, sz := range []float64{-1, 1} {
			b.addBeam(primaryMat,
				[3]float64{sideX, sillTopY, sz * halfD * 0.72},
				[3]float64{sideX, bridgeBotY, sz * girderHalfZ},
				colW, colD, 0.3)
		}
		// Horizontal mid-height portal tie on each side
		midY := mgntcLerp(sillTopY, bridgeBotY, 0.52)
		midZ := mgntcLerp(halfD*0.72, girderHalfZ, 0.52)
		b.addBeam(primaryMat,
			[3]float64{sideX, midY, -midZ},
			[3]float64{sideX, midY, midZ},
			colW*0.72, colD*0.65, 0.4)
		// Corner cap connecting twin bridge girders on each end
		b.addBox(primaryMat, sideX-colW*0.65, bridgeBotY, -girderHalfZ-girderW*0.55, sideX+colW*0.65, bridgeTopY, girderHalfZ+girderW*0.55, 0.35)
	}

	// 4. Twin Upper Bridge Box Girders & Service Catwalk
	for _, sz := range []float64{-1, 1} {
		gz := sz * girderHalfZ
		b.addBox(primaryMat, -halfW-colW*0.65, bridgeBotY, gz-girderW*0.5, halfW+colW*0.65, bridgeTopY, gz+girderW*0.5, 0.25)
		// Trolley top rail
		b.addBox("gunmetal", -halfW+0.4, bridgeTopY, gz-girderW*0.16, halfW-0.4, bridgeTopY+0.12, gz+girderW*0.16, 0.8)
	}
	// Catwalk along +Z bridge girder
	mgntcAddCatwalk(b, -halfW+0.5, halfW-0.5, bridgeTopY-0.02, girderHalfZ+girderW*0.5, girderHalfZ+girderW*0.5+0.78, 1.0, false)
	// Caged access ladder climbing +X leg
	mgntcAddLadder(b, halfW+colW*0.55, sillTopY, bridgeTopY, girderHalfZ+0.35, 0.48, 1.0, true)

	// 5. Hoist Trolley, Side-Hung Operator Cab & ISO Spreader
	trolleyMinX := -halfW + colW*1.4 + 1.2
	trolleyMaxX := halfW - colW*1.4 - 1.2
	if trolleyMaxX <= trolleyMinX {
		trolleyMinX = -halfW * 0.35
		trolleyMaxX = halfW * 0.35
	}
	trolleyX := mgntcLerp(trolleyMinX, trolleyMaxX, opts.Trolley)
	trolleyW := mgntcClamp(W*0.14, 1.4, 3.2)
	trolleyBaseY := bridgeTopY + 0.12
	trolleyH := mgntcClamp(H*0.038, 0.40, 1.0)

	// Trolley deck and hoist machinery enclosure
	b.addBox("gunmetal", trolleyX-trolleyW*0.5, trolleyBaseY+0.16, -girderHalfZ-girderW*0.42, trolleyX+trolleyW*0.5, trolleyBaseY+0.16+trolleyH*0.5, girderHalfZ+girderW*0.42, 0.5)
	b.addBox("safety_yellow", trolleyX-trolleyW*0.38, trolleyBaseY+0.16+trolleyH*0.5, -girderHalfZ*0.62, trolleyX+trolleyW*0.38, trolleyBaseY+0.16+trolleyH*1.35, girderHalfZ*0.62, 0.5)
	// Trolley wheels
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addCylinder("brushed_steel",
				[3]float64{trolleyX + sx*trolleyW*0.36, trolleyBaseY + 0.16, sz*girderHalfZ - 0.15},
				[3]float64{trolleyX + sx*trolleyW*0.36, trolleyBaseY + 0.16, sz*girderHalfZ + 0.15},
				0.16, 0.16, 10, true, true, 1.0)
		}
	}

	// Side-hung operator cab attached beneath the +Z side of trolley
	cabW := mgntcClamp(trolleyW*0.80, 1.3, 2.3)
	cabH := mgntcClamp(H*0.095, 1.3, 2.3)
	cabD := mgntcClamp(girderHalfZ*0.65, 1.1, 2.0)
	mgntcAddOperatorCab(b, trolleyX, bridgeBotY, girderHalfZ+cabD*0.55, cabW, cabH, cabD, "safety_yellow")

	// Hoist cables & ISO container spreader
	spreaderSpanX := mgntcClamp(W*0.14, 1.8, 2.6)
	spreaderSpanZ := mgntcClamp(D*0.55, 3.2, 11.5)
	spreaderBeamH := mgntcClamp(H*0.028, 0.32, 0.68)
	spreaderHighY := bridgeBotY - 1.2
	spreaderLowY := math.Max(1.0, sillTopY*0.60)
	if spreaderHighY < spreaderLowY+0.5 {
		spreaderHighY = spreaderLowY + 0.5
	}
	spreaderY := mgntcLerp(spreaderHighY, spreaderLowY, opts.Hoist)

	cableR := mgntcClamp(H*0.0022, 0.025, 0.06)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := trolleyX + sx*spreaderSpanX*0.26
			cz := sz * spreaderSpanZ * 0.14
			b.addCylinder("gunmetal",
				[3]float64{cx, trolleyBaseY + 0.16, sz * girderHalfZ * 0.52},
				[3]float64{cx, spreaderY + spreaderBeamH*1.5, cz},
				cableR, cableR, 6, false, false, 1.0)
		}
	}
	mgntcAddISOSpreader(b, trolleyX, spreaderY, 0, spreaderSpanX, spreaderSpanZ, spreaderBeamH)

	// 6. Aviation Beacons & Yard Floodlights
	mastH := mgntcClamp(H*0.045, 0.55, 1.3) + rng.rangeF(0, 0.14)
	domeR := mgntcClamp(H*0.011, 0.12, 0.28)
	mgntcAddBeacon(b, -halfW, bridgeTopY, 0, mastH, domeR, opts.Lit)
	mgntcAddBeacon(b, halfW, bridgeTopY, 0, mastH, domeR, opts.Lit)

	floodSize := mgntcClamp(H*0.028, 0.38, 0.78)
	for _, fx := range []float64{-halfW * 0.55, 0, halfW * 0.55} {
		mgntcAddFloodlight(b, fx, bridgeBotY, -girderHalfZ, floodSize, opts.Lit)
		mgntcAddFloodlight(b, fx, bridgeBotY, girderHalfZ, floodSize, opts.Lit)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Heavy Industrial Factory Overhead Rail Portal Gantry Crane
// -----------------------------------------------------------------------------

func mgntcBuildFactory(b *mgntcBuilder, opts mgntcOptions, rng *mgntcRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	halfW := W * 0.5
	halfD := D * 0.5

	wheelR := mgntcClamp(H*0.024, 0.22, 0.58)
	wheelW := wheelR * 0.58
	truckTopY := wheelR*2.0 + wheelR*0.85
	sillH := mgntcClamp(H*0.042, 0.38, 1.25)
	sillW := mgntcClamp(W*0.062, 0.50, 1.50)
	sillTopY := truckTopY + sillH

	overhang := W * 0.14
	girderH := mgntcClamp(H*0.088, 0.65, 2.2)
	girderTopY := H * 0.88
	girderBotY := girderTopY - girderH
	girderHalfZ := mgntcClamp(D*0.16, 0.75, 2.8)
	flangeW := mgntcClamp(D*0.068, 0.36, 1.10)
	flangeT := girderH * 0.14
	webT := flangeW * 0.28

	primaryMat := "safety_yellow"

	// 1. Rail End-Trucks & Double-Flanged Steel Wheels
	for _, sx := range []float64{-1, 1} {
		railX := sx * halfW
		// End-truck box frame
		b.addBox("gunmetal", railX-sillW*0.46, wheelR*1.15, -halfD*0.92, railX+sillW*0.46, truckTopY, halfD*0.92, 0.5)
		// 2 heavy rail wheels per end-truck resting at y = 0
		for _, sz := range []float64{-1, 1} {
			wz := sz * halfD * 0.72
			mgntcAddRailWheel(b, railX, wheelR, wz, wheelW)
			// Hazard-striped rail sweeper bumper
			bz0 := sz * halfD * 0.92
			bz1 := bz0 + sz*sillW*0.45
			if bz0 > bz1 {
				bz0, bz1 = bz1, bz0
			}
			b.addStripedBox("safety_yellow", "hazard_black", railX-sillW*0.50, wheelR*0.35, bz0, railX+sillW*0.50, truckTopY*0.92, bz1, 4, 0, 0.8)
		}
		// Yellow sill box beam on top of end-truck
		b.addBox(primaryMat, railX-sillW*0.5, truckTopY, -halfD*0.92, railX+sillW*0.5, sillTopY, halfD*0.92, 0.35)
	}

	// 2. Heavy A-Frame Portal Legs with Horizontal Bracing
	legW := mgntcClamp(W*0.048, 0.42, 1.30)
	legD := mgntcClamp(D*0.055, 0.38, 1.15)
	for _, sx := range []float64{-1, 1} {
		railX := sx * halfW
		for _, sz := range []float64{-1, 1} {
			b.addBeam(primaryMat,
				[3]float64{railX, sillTopY, sz * halfD * 0.72},
				[3]float64{railX, girderBotY, sz * girderHalfZ},
				legW, legD, 0.3)
		}
		// Horizontal tie beams at 35% and 70% leg height
		for _, frac := range []float64{0.35, 0.70} {
			ty := mgntcLerp(sillTopY, girderBotY, frac)
			tz := mgntcLerp(halfD*0.72, girderHalfZ, frac)
			b.addBeam(primaryMat,
				[3]float64{railX, ty, -tz},
				[3]float64{railX, ty, tz},
				legW*0.68, legD*0.62, 0.4)
		}
		// Saddle beam supporting both I-beam girders
		b.addBox(primaryMat, railX-legW*0.62, girderBotY-legW*0.35, -girderHalfZ-flangeW*0.55, railX+legW*0.62, girderBotY, girderHalfZ+flangeW*0.55, 0.4)
	}

	// 3. Twin I-Beam Overhead Bridge Girders with Web Stiffeners
	xMin := -halfW - overhang
	xMax := halfW + overhang
	stiffCount := 10
	for _, sz := range []float64{-1, 1} {
		gz := sz * girderHalfZ
		// Bottom flange
		b.addBox(primaryMat, xMin, girderBotY, gz-flangeW*0.5, xMax, girderBotY+flangeT, gz+flangeW*0.5, 0.3)
		// Top flange
		b.addBox(primaryMat, xMin, girderTopY-flangeT, gz-flangeW*0.5, xMax, girderTopY, gz+flangeW*0.5, 0.3)
		// Recessed central I-beam web
		b.addBox(primaryMat, xMin, girderBotY+flangeT, gz-webT*0.5, xMax, girderTopY-flangeT, gz+webT*0.5, 0.3)
		// Periodic vertical gunmetal web stiffener ribs
		for i := 0; i <= stiffCount; i++ {
			sx := mgntcLerp(xMin+0.4, xMax-0.4, float64(i)/float64(stiffCount))
			b.addBox("gunmetal", sx-0.06, girderBotY+flangeT, gz-flangeW*0.46, sx+0.06, girderTopY-flangeT, gz+flangeW*0.46, 0.8)
		}
		// Top crane rail
		b.addBox("gunmetal", xMin+0.3, girderTopY, gz-webT*0.45, xMax-0.3, girderTopY+0.12, gz+webT*0.45, 0.8)
		// Hazard-striped girder end caps
		b.addStripedBox("safety_yellow", "hazard_black", xMin-0.12, girderBotY, gz-flangeW*0.52, xMin+0.18, girderTopY, gz+flangeW*0.52, 4, 1, 0.8)
		b.addStripedBox("safety_yellow", "hazard_black", xMax-0.18, girderBotY, gz-flangeW*0.52, xMax+0.12, girderTopY, gz+flangeW*0.52, 4, 1, 0.8)
	}
	// End cross-ties connecting twin I-beams
	b.addBox(primaryMat, xMin, girderBotY, -girderHalfZ, xMin+0.32, girderTopY, girderHalfZ, 0.4)
	b.addBox(primaryMat, xMax-0.32, girderBotY, -girderHalfZ, xMax, girderTopY, girderHalfZ, 0.4)

	// Service catwalk along +Z I-beam
	mgntcAddCatwalk(b, xMin+0.4, xMax-0.4, girderTopY-flangeT, girderHalfZ+flangeW*0.5, girderHalfZ+flangeW*0.5+0.82, 1.05, false)

	// 4. Side Access Stairs climbing the -X portal leg
	stairBot := [3]float64{-halfW - legW*0.85, sillTopY, -halfD * 0.65}
	stairTop := [3]float64{-halfW - legW*0.85, girderTopY - flangeT, girderHalfZ + flangeW*0.5 + 0.40}
	stairW := 0.82
	// Twin inclined stair stringers
	for _, sOff := range []float64{-stairW * 0.5, stairW * 0.5} {
		a := [3]float64{stairBot[0] + sOff, stairBot[1], stairBot[2]}
		ptB := [3]float64{stairTop[0] + sOff, stairTop[1], stairTop[2]}
		b.addBeam("brushed_steel", a, ptB, 0.08, 0.22, 0.8)
		// Stair handrail
		ha := [3]float64{a[0], a[1] + 1.0, a[2]}
		hb := [3]float64{ptB[0], ptB[1] + 1.0, ptB[2]}
		b.addCylinder("brushed_steel", ha, hb, 0.032, 0.032, 6, true, true, 0.8)
	}
	// Stepped treads
	treadCount := int(math.Max(6, math.Round((stairTop[1]-stairBot[1])/0.42)))
	for i := 1; i < treadCount; i++ {
		t := float64(i) / float64(treadCount)
		ty := mgntcLerp(stairBot[1], stairTop[1], t)
		tz := mgntcLerp(stairBot[2], stairTop[2], t)
		b.addBox("brushed_steel", stairBot[0]-stairW*0.48, ty-0.04, tz-0.14, stairBot[0]+stairW*0.48, ty, tz+0.14, 0.8)
	}
	// Top stair landing platform connecting to bridge catwalk
	b.addBox("brushed_steel", stairTop[0]-stairW*0.55, stairTop[1]-0.08, girderHalfZ+flangeW*0.5, -halfW, stairTop[1], girderHalfZ+flangeW*0.5+0.88, 0.7)

	// 5. Hoist Trolley, Cable Drum Winch, Operator Cab & Suspended Hook Block
	trolleyMinX := xMin + 1.6
	trolleyMaxX := xMax - 1.6
	if trolleyMaxX <= trolleyMinX {
		trolleyMinX = -halfW * 0.4
		trolleyMaxX = halfW * 0.4
	}
	trolleyX := mgntcLerp(trolleyMinX, trolleyMaxX, opts.Trolley)
	trolleyW := mgntcClamp(W*0.14, 1.5, 3.4)
	trolleyBaseY := girderTopY + 0.12
	trolleyH := mgntcClamp(H*0.042, 0.40, 1.1)

	// Trolley carriage frame
	b.addBox("gunmetal", trolleyX-trolleyW*0.5, trolleyBaseY+0.16, -girderHalfZ-flangeW*0.40, trolleyX+trolleyW*0.5, trolleyBaseY+0.16+trolleyH*0.45, girderHalfZ+flangeW*0.40, 0.5)
	// Cable hoist drum & electric winch motor
	drumR := mgntcClamp(trolleyH*0.52, 0.25, 0.62)
	drumY := trolleyBaseY + 0.16 + trolleyH*0.45 + drumR
	b.addCylinder("gunmetal",
		[3]float64{trolleyX - trolleyW*0.28, drumY, -girderHalfZ * 0.42},
		[3]float64{trolleyX - trolleyW*0.28, drumY, girderHalfZ * 0.42},
		drumR, drumR, 14, true, true, 0.8)
	b.addCylinder("crane_red",
		[3]float64{trolleyX + trolleyW*0.22, drumY, -girderHalfZ * 0.35},
		[3]float64{trolleyX + trolleyW*0.22, drumY, girderHalfZ * 0.35},
		drumR*0.68, drumR*0.68, 12, true, true, 0.8)
	// Trolley wheels
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addCylinder("brushed_steel",
				[3]float64{trolleyX + sx*trolleyW*0.36, trolleyBaseY + 0.16, sz*girderHalfZ - 0.14},
				[3]float64{trolleyX + sx*trolleyW*0.36, trolleyBaseY + 0.16, sz*girderHalfZ + 0.14},
				0.16, 0.16, 10, true, true, 1.0)
		}
	}

	// Operator cab suspended on the -Z side of the trolley
	cabW := mgntcClamp(trolleyW*0.75, 1.3, 2.2)
	cabH := mgntcClamp(H*0.095, 1.3, 2.3)
	cabD := mgntcClamp(girderHalfZ*0.65, 1.1, 1.9)
	mgntcAddOperatorCab(b, trolleyX, girderBotY, -girderHalfZ-cabD*0.55, cabW, cabH, cabD, "safety_yellow")

	// Hoist cables & forged hook block
	hookScale := mgntcClamp(H*0.055, 0.65, 1.65)
	hookHighY := girderBotY - 1.0
	hookLowY := math.Max(1.8*hookScale, sillTopY*0.65)
	if hookHighY < hookLowY+0.5 {
		hookHighY = hookLowY + 0.5
	}
	hookTopY := mgntcLerp(hookHighY, hookLowY, opts.Hoist)

	cableR := mgntcClamp(H*0.0020, 0.024, 0.058)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addCylinder("gunmetal",
				[3]float64{trolleyX + sx*0.18*hookScale, drumY, sz * 0.14 * hookScale},
				[3]float64{trolleyX + sx*0.18*hookScale, hookTopY, sz * 0.12 * hookScale},
				cableR, cableR, 6, false, false, 1.0)
		}
	}
	mgntcAddCraneHook(b, trolleyX, hookTopY, 0, hookScale)

	// 6. Warning Beacons & Downward Bay Floodlights
	mastH := mgntcClamp(H*0.042, 0.50, 1.2) + rng.rangeF(0, 0.14)
	domeR := mgntcClamp(H*0.010, 0.12, 0.26)
	mgntcAddBeacon(b, xMin+0.25, girderTopY, 0, mastH, domeR, opts.Lit)
	mgntcAddBeacon(b, xMax-0.25, girderTopY, 0, mastH, domeR, opts.Lit)

	floodSize := mgntcClamp(H*0.026, 0.36, 0.72)
	for _, fx := range []float64{-halfW * 0.5, 0, halfW * 0.5} {
		mgntcAddFloodlight(b, fx, girderBotY, -girderHalfZ, floodSize, opts.Lit)
		mgntcAddFloodlight(b, fx, girderBotY, girderHalfZ, floodSize, opts.Lit)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly & Atomic GLB Export
// -----------------------------------------------------------------------------

func mgntcBuild(opts mgntcOptions) (*scenemodel.Built, mgntcReport, error) {
	if !mgntcValidStyle(opts.Style) {
		return nil, mgntcReport{}, fmt.Errorf("gen mesh gantrycrane: invalid style %q", opts.Style)
	}

	b := mgntcNewBuilder()
	rng := mgntcNewRNG(opts.Seed)

	switch opts.Style {
	case "seaport":
		mgntcBuildSeaport(b, opts, rng)
	case "rtg":
		mgntcBuildRTG(b, opts, rng)
	case "factory":
		mgntcBuildFactory(b, opts, rng)
	}

	// Ground geometry cleanly at y = 0.
	minY := math.Inf(1)
	for _, name := range b.matOrder {
		sub := b.subs[name]
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	yOff := float32(minY)
	for _, name := range b.matOrder {
		sub := b.subs[name]
		for i := range sub.positions {
			sub.positions[i].Y -= yOff
		}
	}

	parts := make([]scenemodel.Part, 0, len(b.matOrder))
	matNames := make([]string, 0, len(b.matOrder))
	for _, name := range b.matOrder {
		sub := b.subs[name]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := b.specs[name]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: spec.color[0],
				Y: spec.color[1],
				Z: spec.color[2],
				W: 1,
			},
			Emissive: math3d.Vec3{
				X: spec.emissive[0],
				Y: spec.emissive[1],
				Z: spec.emissive[2],
			},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gantry_crane")
	if err := root.AddChild(node); err != nil {
		return nil, mgntcReport{}, fmt.Errorf("gen mesh gantrycrane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gantry_crane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gantry_crane",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mgntcReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Trolley:   opts.Trolley,
		Hoist:     opts.Hoist,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgntcCleanVec3(bMin),
		BoundsMax: mgntcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgntcCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mgntcWriteGLB(outPath string, opts mgntcOptions) (mgntcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgntcReport{}, errors.New("gen mesh gantrycrane: output path is required")
	}

	built, rep, err := mgntcBuild(opts)
	if err != nil {
		return mgntcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgntcReport{}, fmt.Errorf("gen mesh gantrycrane: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgntcReport{}, fmt.Errorf("gen mesh gantrycrane: mkdir: %w", err)
	}
	if err := mgntcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgntcReport{}, fmt.Errorf("gen mesh gantrycrane: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgntcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshgantrycrane-*.tmp")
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
