package meshcan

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	martlDefaultStyle  = "howitzer"
	martlDefaultWidth  = 2.4
	martlDefaultDepth  = 5.8
	martlDefaultHeight = 2.1
	martlDefaultElev   = 18.0
	martlDefaultShells = true
	martlDefaultSeed   = int64(1)
)

type martlOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	elev   float64
	shells bool
	seed   int64
}

type martlResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Elev      float64    `json:"elev"`
	Shells    bool       `json:"shells"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials int        `json:"materials"`
	Submeshes int        `json:"submeshes"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

// martlStyles maps the -style values of gen mesh cannon that build the towed split-trail field howitzer, barbette naval deck cannon and heavy coastal bombard mortar kiln gen mesh artillery made, before it was merged into cannon, to that builder's own style names.
var martlStyles = map[string]string{"howitzer": "howitzer", "deck-gun": "naval", "coastal-mortar": "mortar"}

// mcnnSizeFlags are the size flags gen mesh cannon reads only for the styles of the merged artillery, artillery gun and field cannon builders.
type mcnnSizeFlags struct {
	width, height float64
	material      string
}

func (f *mcnnSizeFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.width, "width", 0, "with -style howitzer, deck-gun, coastal-mortar, modern-howitzer, wwii, napoleonic, carronade or siege-gun, overall `width` in metres (unset uses the style default)")
	fs.Float64Var(&f.height, "height", 0, "with -style howitzer, deck-gun, coastal-mortar, modern-howitzer, wwii, napoleonic, carronade or siege-gun, overall `height` in metres (unset uses the style default)")
	fs.StringVar(&f.material, "material", "", "with -style modern-howitzer or wwii, material `preset`: olive, desert, german_gray, winter, scifi_dark, or scifi_white (empty uses the style default)")
}

// mcnnMergedArgs are the cannon flags the styles of the merged builders read.
type mcnnMergedArgs struct {
	style     string
	length    float64
	elevation float64
	ammo      bool
	seed      int64
	out       string
	asJSON    bool
	size      mcnnSizeFlags
}

func mcnnPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mcnnRejectFlags returns a usage error for the first of names set on the command line.
func mcnnRejectFlags(set map[string]bool, style string, names ...string) error {
	for _, name := range names {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, style)
		}
	}
	return nil
}

// martlRun builds -style howitzer, deck-gun or coastal-mortar with that builder's own defaults for every flag left unset: 2.4 m wide, 5.8 m long, 2.1 m high, 18 degrees of elevation and seed 1; -ammo adds its shell casings.
func martlRun(a *clikit.IO, set map[string]bool, v mcnnMergedArgs) error {
	if err := mcnnRejectFlags(set, v.style, "material", "barrel-color", "carriage-color", "accent-color"); err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(v.out), ".glb") {
		return clikit.Usagef("-o must end in .glb, got %q", v.out)
	}
	width := mcnnPick(set, "width", v.size.width, martlDefaultWidth)
	depth := mcnnPick(set, "length", v.length, martlDefaultDepth)
	height := mcnnPick(set, "height", v.size.height, martlDefaultHeight)
	elev := mcnnPick(set, "elev", v.elevation, martlDefaultElev)
	if !martlIsFinite(width) || width <= 0 {
		return clikit.Usagef("-width must be finite and > 0, got %v", width)
	}
	if !martlIsFinite(depth) || depth <= 0 {
		return clikit.Usagef("-length must be finite and > 0 with -style %s, got %v", v.style, depth)
	}
	if !martlIsFinite(height) || height <= 0 {
		return clikit.Usagef("-height must be finite and > 0, got %v", height)
	}
	if !martlIsFinite(elev) || elev < 0 || elev > 65 {
		return clikit.Usagef("-elev must be finite and in [0, 65] with -style %s, got %v", v.style, elev)
	}

	opts := martlOptions{
		style:  martlStyles[v.style],
		width:  width,
		depth:  depth,
		height: height,
		elev:   elev,
		shells: v.ammo,
		seed:   mcnnPick(set, "seed", v.seed, martlDefaultSeed),
	}

	built, stats, err := martlBuild(opts)
	if err != nil {
		return err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return fmt.Errorf("gen mesh cannon: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(v.out), 0o755); err != nil {
		return fmt.Errorf("gen mesh cannon: mkdir: %w", err)
	}
	if err := martlWriteFileAtomic(v.out, glbBytes); err != nil {
		return fmt.Errorf("gen mesh cannon: write glb: %w", err)
	}

	doc := martlResult{
		Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshcannon"},
		Output:    v.out,
		Style:     v.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Elev:      opts.elev,
		Shells:    opts.shells,
		Seed:      opts.seed,
		Vertices:  stats.vertices,
		Triangles: stats.triangles,
		Materials: stats.materials,
		Submeshes: stats.submeshes,
		Bytes:     len(glbBytes),
		BoundsMin: stats.boundsMin,
		BoundsMax: stats.boundsMax,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, elev=%.1fdeg, shells=%t, mats=%d, verts=%d, tris=%d)\n",
			doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Elev, doc.Shells, doc.Materials, doc.Vertices, doc.Triangles)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// ---------------------------------------------------------------------------
// Materials & Style Palettes
// ---------------------------------------------------------------------------

type martlMatSpec struct {
	color     [3]float64 // linear RGB
	roughness float32
	metallic  float32
}

type martlPalette struct {
	armor    martlMatSpec // painted carriage, trails, gun shield, barbette
	gunmetal martlMatSpec // parkerized barrel, muzzle brake, recoil cylinders
	steel    martlMatSpec // machined piston rods, gear arcs, breech block, bolts
	brass    martlMatSpec // handwheels, sight dials, shell casings
	rubber   martlMatSpec // pneumatic tires, treads, grip pads, deck mats
	copper   martlMatSpec // driving bands, hydraulic jumper lines, warheads
}

func martlStylePalette(style string) martlPalette {
	switch style {
	case "naval":
		return martlPalette{
			armor:    martlMatSpec{color: martlHexLinear(0x5b6570), roughness: 0.62, metallic: 0.36},
			gunmetal: martlMatSpec{color: martlHexLinear(0x262d36), roughness: 0.34, metallic: 0.90},
			steel:    martlMatSpec{color: martlHexLinear(0x9aa3ac), roughness: 0.26, metallic: 0.94},
			brass:    martlMatSpec{color: martlHexLinear(0xbc8f34), roughness: 0.26, metallic: 0.93},
			rubber:   martlMatSpec{color: martlHexLinear(0x212428), roughness: 0.84, metallic: 0.04},
			copper:   martlMatSpec{color: martlHexLinear(0xa45d34), roughness: 0.38, metallic: 0.82},
		}
	case "mortar":
		return martlPalette{
			armor:    martlMatSpec{color: martlHexLinear(0x4e4a42), roughness: 0.72, metallic: 0.48},
			gunmetal: martlMatSpec{color: martlHexLinear(0x27282b), roughness: 0.46, metallic: 0.82},
			steel:    martlMatSpec{color: martlHexLinear(0x787c80), roughness: 0.36, metallic: 0.88},
			brass:    martlMatSpec{color: martlHexLinear(0xaa8034), roughness: 0.34, metallic: 0.88},
			rubber:   martlMatSpec{color: martlHexLinear(0x232220), roughness: 0.86, metallic: 0.02},
			copper:   martlMatSpec{color: martlHexLinear(0x904f2a), roughness: 0.44, metallic: 0.76},
		}
	default: // howitzer
		return martlPalette{
			armor:    martlMatSpec{color: martlHexLinear(0x4b563c), roughness: 0.78, metallic: 0.22},
			gunmetal: martlMatSpec{color: martlHexLinear(0x2b2f33), roughness: 0.38, metallic: 0.86},
			steel:    martlMatSpec{color: martlHexLinear(0x8e959c), roughness: 0.30, metallic: 0.92},
			brass:    martlMatSpec{color: martlHexLinear(0xc49a3a), roughness: 0.28, metallic: 0.92},
			rubber:   martlMatSpec{color: martlHexLinear(0x1f2123), roughness: 0.88, metallic: 0.02},
			copper:   martlMatSpec{color: martlHexLinear(0x9c5530), roughness: 0.42, metallic: 0.78},
		}
	}
}

// ---------------------------------------------------------------------------
// Mesh Builder State
// ---------------------------------------------------------------------------

type martlStats struct {
	vertices  int
	triangles int
	materials int
	submeshes int
	boundsMin [3]float64
	boundsMax [3]float64
}

type martlVec3 struct {
	x, y, z float64
}

type martlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *martlSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *martlSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type martlMats struct {
	armor    *martlSubmesh
	gunmetal *martlSubmesh
	steel    *martlSubmesh
	brass    *martlSubmesh
	rubber   *martlSubmesh
	copper   *martlSubmesh
}

func martlBuild(opts martlOptions) (*scenemodel.Built, martlStats, error) {
	mats := &martlMats{
		armor:    &martlSubmesh{},
		gunmetal: &martlSubmesh{},
		steel:    &martlSubmesh{},
		brass:    &martlSubmesh{},
		rubber:   &martlSubmesh{},
		copper:   &martlSubmesh{},
	}
	rng := martlNewRNG(opts.seed)
	elevRad := opts.elev * math.Pi / 180.0

	switch opts.style {
	case "howitzer":
		martlBuildHowitzer(rng, mats, elevRad, opts.shells)
	case "naval":
		martlBuildNaval(rng, mats, elevRad, opts.shells)
	case "mortar":
		martlBuildMortar(rng, mats, elevRad, opts.shells)
	default:
		return nil, martlStats{}, fmt.Errorf("gen mesh cannon: unsupported style %q", opts.style)
	}

	// Ground cleanly at y=0, center X/Z, and scale to requested width/height/depth
	// while transforming normals by inverse-transpose so all normals remain unit length.
	allSubs := []*martlSubmesh{mats.armor, mats.gunmetal, mats.steel, mats.brass, mats.rubber, mats.copper}
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, s := range allSubs {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minY, 1) {
		minX, minY, minZ = 0, 0, 0
		maxX, maxY, maxZ = 1, 1, 1
	}

	curW := math.Max(maxX-minX, 1e-6)
	curH := math.Max(maxY-minY, 1e-6)
	curD := math.Max(maxZ-minZ, 1e-6)
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	sx := opts.width / curW
	sy := opts.height / curH
	sz := opts.depth / curD

	for _, s := range allSubs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx := float64(n.X) / sx
			ny := float64(n.Y) / sy
			nz := float64(n.Z) / sz
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l > 1e-12 {
				nx /= l
				ny /= l
				nz /= l
			} else {
				nx, ny, nz = 0, 1, 0
			}
			s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	pal := martlStylePalette(opts.style)
	defs := []struct {
		name string
		sub  *martlSubmesh
		spec martlMatSpec
	}{
		{"artillery_armor", mats.armor, pal.armor},
		{"artillery_gunmetal", mats.gunmetal, pal.gunmetal},
		{"artillery_steel", mats.steel, pal.steel},
		{"artillery_brass", mats.brass, pal.brass},
		{"artillery_rubber", mats.rubber, pal.rubber},
		{"artillery_copper", mats.copper, pal.copper},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   d.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:      d.name,
				BaseColor: math3d.Vec4{X: float32(d.spec.color[0]), Y: float32(d.spec.color[1]), Z: float32(d.spec.color[2]), W: 1.0},
				Roughness: d.spec.roughness,
				Metallic:  d.spec.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "artillery_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, martlStats{}, fmt.Errorf("gen mesh cannon: scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	var stats martlStats
	stats.materials = len(parts)
	stats.submeshes = len(parts)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		stats.vertices += len(p.Mesh.Positions)
		stats.triangles += len(p.Mesh.Indices) / 3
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
	stats.boundsMin = martlCleanVec3(bMin)
	stats.boundsMax = martlCleanVec3(bMax)

	return built, stats, nil
}

// ---------------------------------------------------------------------------
// Style 1: Howitzer (Towed Split-Trail 105mm/155mm Field Howitzer)
// ---------------------------------------------------------------------------

func martlBuildHowitzer(rng *martlRNG, mats *martlMats, elevRad float64, includeShells bool) {
	const (
		wheelR   = 0.54
		axleY    = wheelR
		wheelX   = 0.96
		trunnion = 0.96
		trunZ    = 0.08
	)

	// Main tubular steel axle and central carriage saddle.
	martlAddCylinder(mats.armor, martlVec3{-wheelX + 0.08, axleY, 0}, martlVec3{wheelX - 0.08, axleY, 0}, 0.075, 0.075, 16, true)
	martlAddBox(mats.armor, 0, axleY+0.12, 0.02, 0.62, 0.30, 0.44)
	martlAddBox(mats.steel, 0, axleY-0.06, 0.02, 0.50, 0.08, 0.36)

	// Left and right pneumatic rubber artillery wheels resting at y = 0.
	for _, side := range []float64{-1, 1} {
		martlBuildArtilleryWheel(rng, mats, side*wheelX, axleY, 0, wheelR, 0.25)
		// Torsion suspension arm & hub clamp.
		martlAddBox(mats.armor, side*(wheelX-0.18), axleY+0.04, 0, 0.14, 0.22, 0.20)
	}

	// Trunnion cheek brackets rising from carriage saddle.
	for _, side := range []float64{-1, 1} {
		martlAddBox(mats.armor, side*0.26, axleY+0.30, trunZ-0.02, 0.09, 0.46, 0.42)
		// Trunnion bearing cap with twin bolts.
		martlAddCylinder(mats.steel,
			martlVec3{side * 0.21, trunnion, trunZ},
			martlVec3{side * 0.33, trunnion, trunZ},
			0.085, 0.085, 14, true)
		for _, dz := range []float64{-0.09, 0.09} {
			martlAddCylinder(mats.steel,
				martlVec3{side * 0.26, trunnion + 0.06, trunZ + dz},
				martlVec3{side * 0.26, trunnion + 0.13, trunZ + dz},
				0.018, 0.018, 8, true)
		}
	}

	// Twin splayed split-trail legs with ground spades resting at y = 0.
	for _, side := range []float64{-1, 1} {
		pStart := martlVec3{side * 0.25, axleY - 0.02, -0.18}
		pEnd := martlVec3{side * 1.02, 0.14, -3.10}
		trailDir := martlNorm3(martlSub3(pEnd, pStart))
		trailLen := martlLen3(martlSub3(pEnd, pStart))
		trailMid := martlScale3(martlAdd3(pStart, pEnd), 0.5)
		tRight := martlNorm3(martlCross3(martlVec3{0, 1, 0}, trailDir))
		tUp := martlNorm3(martlCross3(trailDir, tRight))

		// Main welded box-section trail beam.
		martlAddOrientedBox(mats.armor, trailMid, tRight, tUp, trailDir, 0.14, 0.17, trailLen)
		// Top & bottom stiffening flanges.
		martlAddOrientedBox(mats.armor, martlAdd3(trailMid, martlScale3(tUp, 0.095)), tRight, tUp, trailDir, 0.17, 0.025, trailLen*0.94)
		martlAddOrientedBox(mats.armor, martlAdd3(trailMid, martlScale3(tUp, -0.095)), tRight, tUp, trailDir, 0.17, 0.025, trailLen*0.94)

		// Trail hinge knuckle at saddle.
		martlAddCylinder(mats.steel,
			martlVec3{pStart.x, pStart.y - 0.12, pStart.z},
			martlVec3{pStart.x, pStart.y + 0.14, pStart.z},
			0.055, 0.055, 12, true)

		// Rear ground spade digging blade resting at y = 0.
		spadeCenter := martlVec3{pEnd.x + side*0.04, 0.17, pEnd.z - 0.14}
		spadeTilt := 0.34
		sFwd := martlVec3{0, math.Sin(spadeTilt), math.Cos(spadeTilt)}
		sUp := martlVec3{0, math.Cos(spadeTilt), -math.Sin(spadeTilt)}
		sRight := martlVec3{1, 0, 0}
		martlAddOrientedBox(mats.armor, spadeCenter, sRight, sUp, sFwd, 0.42, 0.34, 0.045)
		// Vertical spade reinforcing gussets and foot shoe touching y = 0.
		martlAddBox(mats.armor, spadeCenter.x, 0.025, spadeCenter.z+0.08, 0.42, 0.05, 0.24)
		for _, gx := range []float64{-0.14, 0.14} {
			martlAddBox(mats.steel, spadeCenter.x+gx, 0.14, spadeCenter.z+0.07, 0.03, 0.22, 0.16)
		}
		// Towing lunette ring at trail tip.
		martlAddTorus(mats.steel, martlVec3{pEnd.x, 0.19, pEnd.z - 0.30}, martlVec3{0, 1, 0}, 0.075, 0.02, 16, 8)
	}

	// Stowage rammer staff & cleaning rod clipped along the right trail leg.
	martlAddCylinder(mats.copper,
		martlVec3{0.48, 0.48, -0.72},
		martlVec3{0.92, 0.31, -2.55},
		0.022, 0.022, 10, true)
	martlAddCylinder(mats.brass,
		martlVec3{0.46, 0.49, -0.64},
		martlVec3{0.49, 0.48, -0.76},
		0.042, 0.042, 10, true)

	// Angled armored gun shield forward of trunnions with central barrel slot.
	martlBuildHowitzerShield(rng, mats)

	// Pivoting ordnance assembly: recoil cradle, recuperators, rifled barrel, muzzle brake, breech block.
	pivot := martlVec3{0, trunnion, trunZ}
	fwd := martlVec3{0, math.Sin(elevRad), math.Cos(elevRad)}
	up := martlVec3{0, math.Cos(elevRad), -math.Sin(elevRad)}
	right := martlVec3{1, 0, 0}
	pt := func(lx, ly, lz float64) martlVec3 {
		return martlAdd3(pivot,
			martlAdd3(martlScale3(right, lx),
				martlAdd3(martlScale3(up, ly), martlScale3(fwd, lz))))
	}

	// Recoil cradle trough & bronze slide rails.
	martlAddOrientedBox(mats.armor, pt(0, -0.11, 0.36), right, up, fwd, 0.30, 0.15, 1.55)
	for _, side := range []float64{-1, 1} {
		martlAddOrientedBox(mats.brass, pt(side*0.14, -0.02, 0.36), right, up, fwd, 0.035, 0.055, 1.48)
	}

	// Twin hydro-pneumatic recoil & recuperator cylinders (upper and lower).
	martlAddCylinder(mats.gunmetal, pt(0, 0.17, -0.35), pt(0, 0.17, 1.08), 0.068, 0.068, 16, true)
	martlAddCylinder(mats.steel, pt(0, 0.17, 1.08), pt(0, 0.17, 1.24), 0.036, 0.036, 12, true)
	for _, side := range []float64{-1, 1} {
		martlAddCylinder(mats.gunmetal, pt(side*0.12, -0.17, -0.32), pt(side*0.12, -0.17, 0.96), 0.052, 0.052, 14, true)
		martlAddCylinder(mats.steel, pt(side*0.12, -0.17, 0.96), pt(side*0.12, -0.17, 1.12), 0.028, 0.028, 10, true)
	}
	// Copper hydraulic pressure jumper tube connecting recuperator to cradle.
	martlAddCylinder(mats.copper, pt(0.08, 0.16, -0.26), pt(0.14, -0.15, -0.26), 0.014, 0.014, 8, true)

	// Stepped rifled howitzer barrel with genuine hollow muzzle bore.
	martlAddCylinder(mats.gunmetal, pt(0, 0, -0.45), pt(0, 0, 0.72), 0.125, 0.115, 22, true)
	martlAddCylinder(mats.gunmetal, pt(0, 0, 0.72), pt(0, 0, 1.75), 0.105, 0.092, 22, true)
	martlAddCylinder(mats.gunmetal, pt(0, 0, 1.75), pt(0, 0, 2.82), 0.088, 0.078, 22, false)
	martlAddHollowTube(mats.gunmetal, pt(0, 0, 2.80), pt(0, 0, 3.04), 0.082, 0.078, 0.054, 0.054, 22)
	// Barrel reinforcing collar.
	martlAddCylinder(mats.steel, pt(0, 0, 1.72), pt(0, 0, 1.82), 0.102, 0.102, 20, true)

	// Slotted twin-baffle muzzle brake at barrel tip.
	martlBuildMuzzleBrake(mats, pt, right, up, fwd, 3.04)

	// Breech block housing, horizontal sliding wedge, and brass operating lever.
	martlAddOrientedBox(mats.gunmetal, pt(0, 0, -0.62), right, up, fwd, 0.30, 0.28, 0.34)
	martlAddOrientedBox(mats.steel, pt(0.02, 0.0, -0.68), right, up, fwd, 0.22, 0.18, 0.12)
	// Brass breech crank lever on right side.
	martlAddCylinder(mats.brass, pt(0.15, 0.04, -0.64), pt(0.28, 0.12, -0.70), 0.018, 0.018, 10, true)
	martlAddCylinder(mats.rubber, pt(0.28, 0.12, -0.70), pt(0.36, 0.16, -0.72), 0.024, 0.022, 10, true)
	// Rear loading tray.
	martlAddOrientedBox(mats.steel, pt(0, -0.10, -0.92), right, up, fwd, 0.18, 0.03, 0.30)

	// Curved toothed elevation arc gear rack under cradle.
	martlAddArcRack(mats.steel, pivot, right, martlVec3{0, -1, 0}, 0.42, 0.05, 0.04, -0.25, 0.85, 16)

	// Dual spoked machined brass handwheels (elevation left, traverse right) + dial sight.
	martlBuildHandwheel(mats, martlVec3{-0.39, 0.86, -0.20}, martlVec3{-1, 0, 0}, 0.145)
	martlBuildHandwheel(mats, martlVec3{0.39, 0.78, -0.28}, martlVec3{1, 0, 0}, 0.135)
	// Panoramic optical dial sight on left trunnion arm.
	martlAddCylinder(mats.steel, martlVec3{-0.30, trunnion + 0.02, trunZ - 0.04}, martlVec3{-0.42, trunnion + 0.28, trunZ - 0.08}, 0.020, 0.020, 10, true)
	martlAddCylinder(mats.brass, martlVec3{-0.42, trunnion + 0.28, trunZ - 0.08}, martlVec3{-0.42, trunnion + 0.40, trunZ - 0.08}, 0.044, 0.044, 14, true)
	martlAddCylinder(mats.copper, martlVec3{-0.42, trunnion + 0.37, trunZ - 0.08}, martlVec3{-0.42, trunnion + 0.37, trunZ + 0.02}, 0.028, 0.026, 12, true)

	if includeShells {
		martlBuildShellStack(rng, mats, 1.24, -1.55, 0.056, 0.56, 6)
	}
}

func martlBuildHowitzerShield(rng *martlRNG, mats *martlMats) {
	tilt := 0.28 // ~16 degrees sloped armor
	sUp := martlVec3{0, math.Cos(tilt), -math.Sin(tilt)}
	sFwd := martlVec3{0, math.Sin(tilt), math.Cos(tilt)}
	sRight := martlVec3{1, 0, 0}

	// Left and right main armor plates leaving central recoil slot.
	for _, side := range []float64{-1, 1} {
		center := martlVec3{side * 0.50, 1.02, 0.34}
		martlAddOrientedBox(mats.armor, center, sRight, sUp, sFwd, 0.62, 1.12, 0.04)

		// Angled outer side wing flaps.
		wingYaw := side * 0.42
		wRight := martlVec3{math.Cos(wingYaw), 0, -math.Sin(wingYaw)}
		wFwd := martlNorm3(martlCross3(wRight, sUp))
		wingCenter := martlVec3{side * 0.90, 0.98, 0.27}
		martlAddOrientedBox(mats.armor, wingCenter, wRight, sUp, wFwd, 0.26, 0.96, 0.036)

		// Shield perimeter bolts/rivets with subtle seed jitter.
		for r := 0; r < 4; r++ {
			ry := 0.62 + float64(r)*0.26 + rng.rangeF(-0.006, 0.006)
			rx := side * (0.76 + rng.rangeF(-0.005, 0.005))
			rz := 0.34 - (ry-1.02)*math.Tan(tilt) + 0.025
			martlAddCylinder(mats.steel, martlVec3{rx, ry, rz - 0.02}, martlVec3{rx, ry, rz + 0.02}, 0.016, 0.016, 8, true)
		}
	}

	// Lower apron skirt beneath axle.
	martlAddOrientedBox(mats.armor, martlVec3{0, 0.38, 0.44}, sRight, sUp, sFwd, 1.54, 0.28, 0.036)
	// Upper header bridge above barrel slot.
	martlAddOrientedBox(mats.armor, martlVec3{0, 1.50, 0.20}, sRight, sUp, sFwd, 0.46, 0.16, 0.04)
	// Vision port shutter on left shield panel.
	martlAddOrientedBox(mats.steel, martlVec3{-0.48, 1.24, 0.28}, sRight, sUp, sFwd, 0.22, 0.12, 0.055)
}

func martlBuildArtilleryWheel(rng *martlRNG, mats *martlMats, cx, cy, cz, outerR, width float64) {
	minorR := width * 0.48
	majorR := outerR - minorR
	center := martlVec3{cx, cy, cz}
	axis := martlVec3{1, 0, 0}

	// Pneumatic tire carcass.
	martlAddTorus(mats.rubber, center, axis, majorR, minorR, 28, 14)

	// Circumferential tread lugs around tire outer rim.
	const lugs = 20
	for i := 0; i < lugs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(lugs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := martlVec3{0, ca, sa}
		tang := martlVec3{0, -sa, ca}
		lugPos := martlAdd3(center, martlScale3(rad, outerR-0.015))
		martlAddOrientedBox(mats.rubber, lugPos, axis, rad, tang, width*0.78, 0.03, 0.055)
	}

	// Stamped steel wheel rim & hub drum.
	hubR := majorR - minorR*0.65
	martlAddCylinder(mats.armor,
		martlVec3{cx - width*0.36, cy, cz},
		martlVec3{cx + width*0.36, cy, cz},
		hubR, hubR, 20, true)
	martlAddCylinder(mats.gunmetal,
		martlVec3{cx - width*0.44, cy, cz},
		martlVec3{cx + width*0.44, cy, cz},
		hubR*0.36, hubR*0.36, 14, true)

	// 8 wheel lug nuts on outer face.
	outSign := 1.0
	if cx < 0 {
		outSign = -1.0
	}
	boltOff := rng.rangeF(0, 0.25)
	for i := 0; i < 8; i++ {
		ang := boltOff + 2.0*math.Pi*float64(i)/8.0
		by := cy + math.Cos(ang)*hubR*0.65
		bz := cz + math.Sin(ang)*hubR*0.65
		martlAddCylinder(mats.steel,
			martlVec3{cx + outSign*(width*0.35), by, bz},
			martlVec3{cx + outSign*(width*0.42), by, bz},
			0.020, 0.020, 6, true)
	}
}

func martlBuildMuzzleBrake(mats *martlMats, pt func(lx, ly, lz float64) martlVec3, right, up, fwd martlVec3, zStart float64) {
	// Collar neck.
	martlAddCylinder(mats.gunmetal, pt(0, 0, zStart-0.04), pt(0, 0, zStart+0.06), 0.105, 0.105, 16, true)
	// Top and bottom baffle plates forming slotted side vents.
	martlAddOrientedBox(mats.gunmetal, pt(0, 0.095, zStart+0.24), right, up, fwd, 0.20, 0.045, 0.36)
	martlAddOrientedBox(mats.gunmetal, pt(0, -0.095, zStart+0.24), right, up, fwd, 0.20, 0.045, 0.36)
	// Three vertical transverse baffle ribs.
	for _, dz := range []float64{0.08, 0.24, 0.40} {
		for _, side := range []float64{-1, 1} {
			martlAddOrientedBox(mats.gunmetal, pt(side*0.082, 0, zStart+dz), right, up, fwd, 0.042, 0.19, 0.048)
		}
	}
	// Front bore exit ring.
	martlAddHollowTube(mats.gunmetal, pt(0, 0, zStart+0.40), pt(0, 0, zStart+0.46), 0.092, 0.086, 0.056, 0.056, 18)
}

// ---------------------------------------------------------------------------
// Style 2: Naval (Circular-Barbette Open-Mount Naval Deck Cannon)
// ---------------------------------------------------------------------------

func martlBuildNaval(rng *martlRNG, mats *martlMats, elevRad float64, includeShells bool) {
	const (
		pedR     = 0.62
		trunY    = 1.24
		trunZ    = 0.06
		baseRing = 0.98
	)

	// Bolted circular deck barbette flange resting at y = 0.
	martlAddCylinder(mats.armor, martlVec3{0, 0, 0}, martlVec3{0, 0.10, 0}, baseRing, baseRing*0.96, 32, true)
	// Anti-slip rubber deck matting collar around barbette base.
	martlAddCylinder(mats.rubber, martlVec3{0, 0, 0}, martlVec3{0, 0.03, 0}, baseRing+0.14, baseRing+0.12, 32, true)

	// 16 hex anchor bolts around flange perimeter.
	boltOff := rng.rangeF(0, 0.15)
	for i := 0; i < 16; i++ {
		ang := boltOff + 2.0*math.Pi*float64(i)/16.0
		bx := math.Cos(ang) * (baseRing - 0.08)
		bz := math.Sin(ang) * (baseRing - 0.08)
		martlAddCylinder(mats.steel, martlVec3{bx, 0.08, bz}, martlVec3{bx, 0.15, bz}, 0.028, 0.028, 6, true)
	}

	// Tapered heavy steel pedestal & roller-path traverse bearing ring.
	martlAddCylinder(mats.armor, martlVec3{0, 0.10, 0}, martlVec3{0, 0.72, 0}, 0.76, pedR, 28, true)
	martlAddCylinder(mats.steel, martlVec3{0, 0.72, 0}, martlVec3{0, 0.82, 0}, pedR+0.06, pedR+0.06, 28, true)
	// Rotating turntable deck plate.
	martlAddCylinder(mats.armor, martlVec3{0, 0.82, 0}, martlVec3{0, 0.92, 0}, 0.84, 0.84, 28, true)

	// Left and right heavy carriage cheeks rising to trunnions.
	for _, side := range []float64{-1, 1} {
		martlAddBox(mats.armor, side*0.30, 1.12, trunZ-0.06, 0.11, 0.44, 0.64)
		martlAddCylinder(mats.steel,
			martlVec3{side * 0.24, trunY, trunZ},
			martlVec3{side * 0.39, trunY, trunZ},
			0.095, 0.095, 16, true)
		// Crew gunner footplate & rubber shoulder pad.
		martlAddBox(mats.armor, side*0.58, 0.78, -0.42, 0.36, 0.04, 0.48)
		martlAddBox(mats.rubber, side*0.58, 0.81, -0.42, 0.32, 0.025, 0.42)
	}

	// Curved open-back armored naval turret gun shield.
	martlBuildNavalShield(rng, mats)

	// Pivoting high-velocity naval gun assembly.
	pivot := martlVec3{0, trunY, trunZ}
	fwd := martlVec3{0, math.Sin(elevRad), math.Cos(elevRad)}
	up := martlVec3{0, math.Cos(elevRad), -math.Sin(elevRad)}
	right := martlVec3{1, 0, 0}
	pt := func(lx, ly, lz float64) martlVec3 {
		return martlAdd3(pivot,
			martlAdd3(martlScale3(right, lx),
				martlAdd3(martlScale3(up, ly), martlScale3(fwd, lz))))
	}

	// Cylindrical armored recoil slide jacket & twin side-mounted hydro-spring recuperators.
	martlAddCylinder(mats.armor, pt(0, 0, -0.35), pt(0, 0, 0.92), 0.165, 0.155, 22, true)
	for _, side := range []float64{-1, 1} {
		martlAddCylinder(mats.gunmetal, pt(side*0.18, -0.06, -0.30), pt(side*0.18, -0.06, 0.98), 0.058, 0.058, 14, true)
		martlAddCylinder(mats.steel, pt(side*0.18, -0.06, 0.98), pt(side*0.18, -0.06, 1.18), 0.032, 0.032, 10, true)
	}
	// Copper hydraulic recoil manifold pipe.
	martlAddCylinder(mats.copper, pt(-0.18, -0.06, -0.24), pt(0.18, -0.06, -0.24), 0.016, 0.016, 8, true)

	// Long high-velocity stepped naval gun barrel with hollow muzzle.
	martlAddCylinder(mats.gunmetal, pt(0, 0, 0.90), pt(0, 0, 2.15), 0.122, 0.102, 24, true)
	martlAddCylinder(mats.gunmetal, pt(0, 0, 2.15), pt(0, 0, 3.45), 0.098, 0.080, 24, false)
	martlAddHollowTube(mats.gunmetal, pt(0, 0, 3.42), pt(0, 0, 3.68), 0.088, 0.086, 0.056, 0.056, 24)
	// Naval barrel jacket rings.
	martlAddCylinder(mats.steel, pt(0, 0, 2.12), pt(0, 0, 2.20), 0.112, 0.112, 22, true)

	// Semi-automatic vertical sliding breech block & brass ejection tray.
	martlAddOrientedBox(mats.gunmetal, pt(0, 0, -0.58), right, up, fwd, 0.34, 0.32, 0.42)
	martlAddOrientedBox(mats.steel, pt(0, -0.04, -0.66), right, up, fwd, 0.24, 0.24, 0.14)
	martlAddOrientedBox(mats.brass, pt(0, -0.15, -0.96), right, up, fwd, 0.20, 0.04, 0.38)
	martlAddCylinder(mats.brass, pt(0.18, 0.06, -0.60), pt(0.30, 0.14, -0.64), 0.018, 0.018, 10, true)

	// Large toothed elevation gear sector + dual brass handwheels & naval rangefinder sights.
	martlAddArcRack(mats.steel, pivot, right, martlVec3{0, -1, 0}, 0.48, 0.055, 0.045, -0.20, 0.90, 18)
	martlBuildHandwheel(mats, martlVec3{-0.46, 1.08, -0.24}, martlVec3{-1, 0, 0}, 0.16)
	martlBuildHandwheel(mats, martlVec3{0.46, 1.08, -0.24}, martlVec3{1, 0, 0}, 0.16)

	// Twin telescopic naval sights mounted through shield ports.
	for _, side := range []float64{-1, 1} {
		martlAddCylinder(mats.brass,
			martlVec3{side * 0.42, 1.38, -0.28},
			martlVec3{side * 0.42, 1.38, 0.24},
			0.032, 0.028, 12, true)
		martlAddCylinder(mats.rubber,
			martlVec3{side * 0.42, 1.38, -0.34},
			martlVec3{side * 0.42, 1.38, -0.28},
			0.038, 0.032, 12, true)
	}

	if includeShells {
		martlBuildReadyUseRack(rng, mats, 1.18, -0.62, 0.054, 0.62)
	}
}

func martlBuildNavalShield(rng *martlRNG, mats *martlMats) {
	// Wraparound curved turret shield formed from faceted armor segments around Y axis.
	const (
		segs    = 10
		radius  = 0.96
		yBot    = 0.78
		yTop    = 1.76
		thick   = 0.055
		angSpan = 1.95 // radians across front arc
	)
	for i := 0; i < segs; i++ {
		a0 := -angSpan*0.5 + angSpan*float64(i)/float64(segs)
		a1 := -angSpan*0.5 + angSpan*float64(i+1)/float64(segs)
		am := 0.5 * (a0 + a1)
		segW := 2.0*radius*math.Sin(0.5*(a1-a0)) + 0.015

		// Leave central barrel elevation slot in the two center segments.
		isCenter := i == segs/2-1 || i == segs/2
		outDir := martlVec3{math.Sin(am), 0, math.Cos(am)}
		tang := martlVec3{math.Cos(am), 0, -math.Sin(am)}
		// Slight backward slope on shield wall.
		sUp := martlNorm3(martlAdd3(martlVec3{0, 1, 0}, martlScale3(outDir, -0.18)))
		sFwd := martlNorm3(martlCross3(tang, sUp))

		if isCenter {
			// Lower glacis below barrel slot.
			cBot := martlVec3{outDir.x * (radius + 0.03), yBot + 0.16, outDir.z * (radius + 0.03)}
			martlAddOrientedBox(mats.armor, cBot, tang, sUp, sFwd, segW, 0.34, thick)
			// Upper brow above barrel slot.
			cTop := martlVec3{outDir.x * (radius - 0.10), yTop - 0.07, outDir.z * (radius - 0.10)}
			martlAddOrientedBox(mats.armor, cTop, tang, sUp, sFwd, segW, 0.16, thick)
		} else {
			cMid := martlVec3{outDir.x * radius, 0.5 * (yBot + yTop), outDir.z * radius}
			martlAddOrientedBox(mats.armor, cMid, tang, sUp, sFwd, segW, yTop-yBot, thick)
			// Rivet bolt near top edge.
			rOff := rng.rangeF(-0.006, 0.006)
			rPos := martlVec3{outDir.x * (radius - 0.04), yTop - 0.12 + rOff, outDir.z * (radius - 0.04)}
			martlAddCylinder(mats.steel,
				martlAdd3(rPos, martlScale3(outDir, -0.02)),
				martlAdd3(rPos, martlScale3(outDir, 0.04)),
				0.018, 0.018, 6, true)
		}
	}

	// Sloped armored turret roof overhang.
	martlAddBox(mats.armor, 0, yTop+0.02, 0.28, 1.38, 0.05, 0.96)
	martlAddBox(mats.steel, 0, yTop+0.07, 0.56, 0.44, 0.07, 0.26)
}

func martlBuildReadyUseRack(rng *martlRNG, mats *martlMats, cx, cz, shellR, shellH float64) {
	// Grounded steel ammo locker frame at y = 0.
	martlAddBox(mats.armor, cx, 0.035, cz, 0.48, 0.07, 0.34)
	martlAddBox(mats.steel, cx, 0.34, cz, 0.48, 0.03, 0.34)
	for _, dx := range []float64{-0.21, 0.21} {
		for _, dz := range []float64{-0.14, 0.14} {
			martlAddCylinder(mats.steel,
				martlVec3{cx + dx, 0.04, cz + dz},
				martlVec3{cx + dx, 0.36, cz + dz},
				0.016, 0.016, 8, true)
		}
	}

	// 6 vertical naval rounds in 3x2 grid.
	for row := 0; row < 2; row++ {
		for col := 0; col < 3; col++ {
			sx := cx + (float64(col)-1.0)*0.14 + rng.rangeF(-0.004, 0.004)
			sz := cz + (float64(row)-0.5)*0.14 + rng.rangeF(-0.004, 0.004)
			martlAddArtilleryShell(mats, martlVec3{sx, 0.07, sz}, martlVec3{0, 1, 0}, shellR, shellH)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Mortar (Heavy Siege Fortress / WWI Coastal Bombard Mortar)
// ---------------------------------------------------------------------------

func martlBuildMortar(rng *martlRNG, mats *martlMats, elevRad float64, includeShells bool) {
	const (
		trunY = 0.90
		trunZ = -0.10
	)

	// Massive square-chamfered ground baseplate resting at y = 0.
	martlAddBox(mats.armor, 0, 0.07, -0.05, 1.96, 0.14, 2.30)
	// Four corner steel ground anchor stakes & recoil stop blocks.
	for _, sx := range []float64{-0.86, 0.86} {
		for _, sz := range []float64{-1.06, 0.96} {
			martlAddCylinder(mats.steel, martlVec3{sx, 0, sz}, martlVec3{sx, 0.24, sz}, 0.045, 0.036, 8, true)
		}
	}
	// Rubber shock buffer pads along rear recoil beam.
	martlAddBox(mats.rubber, 0, 0.17, -1.04, 1.32, 0.07, 0.16)

	// Circular iron traverse racer rail bolted to baseplate.
	martlAddTorus(mats.steel, martlVec3{0, 0.16, -0.05}, martlVec3{0, 1, 0}, 0.84, 0.045, 28, 10)
	// Rotating low traverse chassis bed.
	martlAddBox(mats.armor, 0, 0.26, -0.05, 1.46, 0.14, 1.88)

	// Low riveted iron carriage side cheeks with gusset ribs & rivet studs.
	for _, side := range []float64{-1, 1} {
		martlAddBox(mats.armor, side*0.54, 0.62, -0.08, 0.15, 0.62, 1.56)
		// Sloped forward & rear gusset ribs.
		martlAddOrientedBox(mats.armor, martlVec3{side * 0.63, 0.50, 0.34}, martlVec3{1, 0, 0}, martlVec3{0, 0.86, 0.51}, martlVec3{0, -0.51, 0.86}, 0.08, 0.42, 0.56)
		martlAddOrientedBox(mats.armor, martlVec3{side * 0.63, 0.50, -0.50}, martlVec3{1, 0, 0}, martlVec3{0, 0.86, -0.51}, martlVec3{0, 0.51, 0.86}, 0.08, 0.42, 0.56)

		// Heavy trunnion bearing cap.
		martlAddCylinder(mats.steel,
			martlVec3{side * 0.46, trunY, trunZ},
			martlVec3{side * 0.64, trunY, trunZ},
			0.125, 0.125, 16, true)

		// Rivet rows along outer cheek faces.
		for k := 0; k < 6; k++ {
			rz := -0.70 + float64(k)*0.25 + rng.rangeF(-0.005, 0.005)
			martlAddCylinder(mats.steel,
				martlVec3{side * 0.61, 0.78, rz},
				martlVec3{side * 0.65, 0.78, rz},
				0.020, 0.020, 8, true)
			martlAddCylinder(mats.steel,
				martlVec3{side * 0.61, 0.38, rz},
				martlVec3{side * 0.65, 0.38, rz},
				0.020, 0.020, 8, true)
		}

		// Heavy iron lifting ring on side cheek.
		martlAddTorus(mats.steel, martlVec3{side * 0.66, 0.58, -0.78}, martlVec3{1, 0, 0}, 0.07, 0.018, 14, 8)
	}

	// Pivoting short wide-bore siege mortar barrel & twin recoil cylinders.
	pivot := martlVec3{0, trunY, trunZ}
	fwd := martlVec3{0, math.Sin(elevRad), math.Cos(elevRad)}
	up := martlVec3{0, math.Cos(elevRad), -math.Sin(elevRad)}
	right := martlVec3{1, 0, 0}
	pt := func(lx, ly, lz float64) martlVec3 {
		return martlAdd3(pivot,
			martlAdd3(martlScale3(right, lx),
				martlAdd3(martlScale3(up, ly), martlScale3(fwd, lz))))
	}

	// Heavy cast-iron recoil sleigh cradle.
	martlAddOrientedBox(mats.armor, pt(0, -0.18, 0.24), right, up, fwd, 0.76, 0.22, 1.38)
	// Twin heavy hydro-pneumatic recoil cylinders flanking the barrel.
	for _, side := range []float64{-1, 1} {
		martlAddCylinder(mats.gunmetal, pt(side*0.34, -0.14, -0.34), pt(side*0.34, -0.14, 1.02), 0.095, 0.095, 16, true)
		martlAddCylinder(mats.steel, pt(side*0.34, -0.14, 1.02), pt(side*0.34, -0.14, 1.22), 0.052, 0.052, 12, true)
		// Copper pressure equalizer tube.
		martlAddCylinder(mats.copper, pt(side*0.34, -0.02, -0.26), pt(side*0.24, 0.08, -0.26), 0.018, 0.018, 8, true)
	}

	// Short wide-bore siege mortar barrel with reinforcing hoops and deep hollow bore.
	martlAddCylinder(mats.gunmetal, pt(0, 0.06, -0.56), pt(0, 0.06, 0.48), 0.34, 0.31, 26, true)
	martlAddCylinder(mats.gunmetal, pt(0, 0.06, 0.48), pt(0, 0.06, 1.24), 0.29, 0.25, 26, false)
	martlAddHollowTube(mats.gunmetal, pt(0, 0.06, 1.20), pt(0, 0.06, 1.62), 0.27, 0.26, 0.165, 0.165, 26)
	// Reinforcing forged iron barrel hoops.
	for _, hz := range []float64{-0.22, 0.36, 0.92, 1.48} {
		hr := 0.355 - (hz+0.22)*0.042
		martlAddCylinder(mats.steel, pt(0, 0.06, hz-0.05), pt(0, 0.06, hz+0.05), hr, hr, 24, true)
	}

	// Interrupted-screw siege breech block & swing carrier with brass locking lever.
	martlAddCylinder(mats.steel, pt(0, 0.06, -0.74), pt(0, 0.06, -0.54), 0.22, 0.22, 20, true)
	martlAddCylinder(mats.brass, pt(0, 0.06, -0.82), pt(0, 0.06, -0.74), 0.09, 0.07, 14, true)
	martlAddCylinder(mats.brass, pt(0.16, 0.06, -0.76), pt(0.32, 0.20, -0.80), 0.022, 0.022, 10, true)

	// Heavy toothed elevation arc rack under mortar cradle.
	martlAddArcRack(mats.steel, pivot, right, martlVec3{0, -1, 0}, 0.64, 0.07, 0.06, -0.15, 1.05, 20)

	// Oversized 5-spoke brass elevation handwheel & gunner's brass clinometer quadrant.
	martlBuildHandwheel(mats, martlVec3{-0.70, 0.72, -0.26}, martlVec3{-1, 0, 0}, 0.22)
	martlBuildHandwheel(mats, martlVec3{0.70, 0.62, -0.72}, martlVec3{1, 0, 0}, 0.17)
	martlAddBox(mats.brass, -0.64, 0.96, 0.10, 0.07, 0.12, 0.12)

	if includeShells {
		// Low iron skid with 4 fat siege mortar shells grounded at y = 0.
		cx, cz := 1.24, -0.45
		martlAddBox(mats.armor, cx, 0.03, cz, 0.52, 0.06, 0.68)
		for i := 0; i < 4; i++ {
			row := i / 2
			col := i % 2
			sx := cx + (float64(col)-0.5)*0.24 + rng.rangeF(-0.008, 0.008)
			sz := cz + (float64(row)-0.5)*0.28 + rng.rangeF(-0.008, 0.008)
			martlAddArtilleryShell(mats, martlVec3{sx, 0.06, sz}, martlVec3{0, 1, 0}, 0.095, 0.58)
		}
	}
}

// ---------------------------------------------------------------------------
// Shared Mechanical Sub-Assemblies
// ---------------------------------------------------------------------------

func martlBuildHandwheel(mats *martlMats, center, axis martlVec3, radius float64) {
	axis = martlNorm3(axis)
	u, v := martlOrthoBasis(axis)
	// Brass rim torus.
	martlAddTorus(mats.brass, center, axis, radius, radius*0.11, 22, 10)
	// Steel hub & shaft.
	martlAddCylinder(mats.steel,
		martlAdd3(center, martlScale3(axis, -radius*0.65)),
		martlAdd3(center, martlScale3(axis, radius*0.16)),
		radius*0.18, radius*0.18, 12, true)
	// 4 spokes.
	for i := 0; i < 4; i++ {
		ang := math.Pi * 0.5 * float64(i)
		dir := martlAdd3(martlScale3(u, math.Cos(ang)), martlScale3(v, math.Sin(ang)))
		martlAddCylinder(mats.brass, center, martlAdd3(center, martlScale3(dir, radius)), radius*0.07, radius*0.06, 8, true)
	}
	// Rubber crank grip projecting outward from rim.
	gripBase := martlAdd3(center, martlScale3(u, radius))
	martlAddCylinder(mats.rubber, gripBase, martlAdd3(gripBase, martlScale3(axis, radius*0.58)), radius*0.09, radius*0.08, 10, true)
}

func martlBuildShellStack(rng *martlRNG, mats *martlMats, cx, cz, shellR, shellH float64, count int) {
	// Grounded timber/steel pallet skid at y = 0.
	martlAddBox(mats.armor, cx, 0.025, cz, 0.52, 0.05, 0.64)
	// Horizontal pyramid stack (3 bottom + 2 upper).
	bottomN := 3
	if count < 3 {
		bottomN = count
	}
	for i := 0; i < bottomN; i++ {
		sx := cx + (float64(i)-1.0)*(shellR*2.15) + rng.rangeF(-0.004, 0.004)
		sz := cz - shellH*0.5 + rng.rangeF(-0.015, 0.015)
		martlAddArtilleryShell(mats, martlVec3{sx, 0.05 + shellR, sz}, martlVec3{0, 0, 1}, shellR, shellH)
	}
	if count >= 5 {
		for i := 0; i < 2; i++ {
			sx := cx + (float64(i)-0.5)*(shellR*2.15) + rng.rangeF(-0.004, 0.004)
			sz := cz - shellH*0.5 + rng.rangeF(-0.015, 0.015)
			martlAddArtilleryShell(mats, martlVec3{sx, 0.05 + shellR*2.78, sz}, martlVec3{0, 0, 1}, shellR, shellH)
		}
	}
	// Upright ready shell beside pallet.
	if count >= 6 {
		ux := cx + 0.36 + rng.rangeF(-0.01, 0.01)
		uz := cz + 0.14 + rng.rangeF(-0.01, 0.01)
		martlAddArtilleryShell(mats, martlVec3{ux, 0.0, uz}, martlVec3{0, 1, 0}, shellR, shellH)
	}
}

func martlAddArtilleryShell(mats *martlMats, base, dir martlVec3, radius, totalH float64) {
	dir = martlNorm3(dir)
	pRim := martlAdd3(base, martlScale3(dir, totalH*0.04))
	pCase := martlAdd3(base, martlScale3(dir, totalH*0.56))
	pBand := martlAdd3(base, martlScale3(dir, totalH*0.64))
	pOgive := martlAdd3(base, martlScale3(dir, totalH*0.88))
	pTip := martlAdd3(base, martlScale3(dir, totalH))

	// Rimmed brass casing.
	martlAddCylinder(mats.brass, base, pRim, radius*1.08, radius*1.08, 14, true)
	martlAddCylinder(mats.brass, pRim, pCase, radius, radius*0.95, 14, true)
	// Copper driving band.
	martlAddCylinder(mats.copper, pCase, pBand, radius*0.97, radius*0.97, 14, true)
	// Ogive warhead body & steel nose fuse.
	martlAddCylinder(mats.gunmetal, pBand, pOgive, radius*0.94, radius*0.44, 14, true)
	martlAddCylinder(mats.steel, pOgive, pTip, radius*0.44, radius*0.08, 12, true)
}

// ---------------------------------------------------------------------------
// Geometry Primitives
// ---------------------------------------------------------------------------

func martlAddBox(m *martlSubmesh, cx, cy, cz, sx, sy, sz float64) {
	martlAddOrientedBox(m, martlVec3{cx, cy, cz}, martlVec3{1, 0, 0}, martlVec3{0, 1, 0}, martlVec3{0, 0, 1}, sx, sy, sz)
}

func martlAddOrientedBox(m *martlSubmesh, center, xAxis, yAxis, zAxis martlVec3, sx, sy, sz float64) {
	xAxis = martlNorm3(xAxis)
	yAxis = martlNorm3(yAxis)
	zAxis = martlNorm3(zAxis)
	// Ensure right-handed basis so triangle winding stays outward CCW.
	if martlDot3(martlCross3(xAxis, yAxis), zAxis) < 0 {
		zAxis = martlScale3(zAxis, -1)
	}
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz

	corner := func(dx, dy, dz float64) martlVec3 {
		return martlAdd3(center,
			martlAdd3(martlScale3(xAxis, dx),
				martlAdd3(martlScale3(yAxis, dy), martlScale3(zAxis, dz))))
	}

	faces := []struct {
		n martlVec3
		p [4]martlVec3
	}{
		{zAxis, [4]martlVec3{corner(-hx, -hy, hz), corner(hx, -hy, hz), corner(hx, hy, hz), corner(-hx, hy, hz)}},
		{martlScale3(zAxis, -1), [4]martlVec3{corner(hx, -hy, -hz), corner(-hx, -hy, -hz), corner(-hx, hy, -hz), corner(hx, hy, -hz)}},
		{xAxis, [4]martlVec3{corner(hx, -hy, hz), corner(hx, -hy, -hz), corner(hx, hy, -hz), corner(hx, hy, hz)}},
		{martlScale3(xAxis, -1), [4]martlVec3{corner(-hx, -hy, -hz), corner(-hx, -hy, hz), corner(-hx, hy, hz), corner(-hx, hy, -hz)}},
		{yAxis, [4]martlVec3{corner(-hx, hy, hz), corner(hx, hy, hz), corner(hx, hy, -hz), corner(-hx, hy, -hz)}},
		{martlScale3(yAxis, -1), [4]martlVec3{corner(-hx, -hy, -hz), corner(hx, -hy, -hz), corner(hx, -hy, hz), corner(-hx, -hy, hz)}},
	}

	for _, f := range faces {
		i0 := m.addVertex(f.p[0].x, f.p[0].y, f.p[0].z, f.n.x, f.n.y, f.n.z, 0, 0)
		i1 := m.addVertex(f.p[1].x, f.p[1].y, f.p[1].z, f.n.x, f.n.y, f.n.z, 1, 0)
		i2 := m.addVertex(f.p[2].x, f.p[2].y, f.p[2].z, f.n.x, f.n.y, f.n.z, 1, 1)
		i3 := m.addVertex(f.p[3].x, f.p[3].y, f.p[3].z, f.n.x, f.n.y, f.n.z, 0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}
}

func martlAddCylinder(m *martlSubmesh, p0, p1 martlVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := martlSub3(p1, p0)
	length := martlLen3(axis)
	if length <= 1e-8 || segs < 3 {
		return
	}
	dir := martlScale3(axis, 1.0/length)
	uAxis, vAxis := martlOrthoBasis(dir)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		ang := 2.0 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := martlAdd3(martlScale3(uAxis, ca), martlScale3(vAxis, sa))
		n := martlNorm3(martlAdd3(rad, martlScale3(dir, slope)))
		u := float64(j) / float64(segs)

		q0 := martlAdd3(p0, martlScale3(rad, r0))
		q1 := martlAdd3(p1, martlScale3(rad, r1))
		ring0[j] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, u, 0)
		ring1[j] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, u, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
		m.addTri(ring0[j], ring1[j+1], ring1[j])
	}

	if capEnds {
		addCap := func(center, normal martlVec3, r float64, flip bool) {
			if r <= 1e-6 {
				return
			}
			ci := m.addVertex(center.x, center.y, center.z, normal.x, normal.y, normal.z, 0.5, 0.5)
			pts := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := 2.0 * math.Pi * float64(j) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := martlAdd3(martlScale3(uAxis, ca), martlScale3(vAxis, sa))
				q := martlAdd3(center, martlScale3(rad, r))
				pts[j] = m.addVertex(q.x, q.y, q.z, normal.x, normal.y, normal.z, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				jn := (j + 1) % segs
				if flip {
					m.addTri(ci, pts[jn], pts[j])
				} else {
					m.addTri(ci, pts[j], pts[jn])
				}
			}
		}
		addCap(p0, martlScale3(dir, -1), r0, true)
		addCap(p1, dir, r1, false)
	}
}

func martlAddHollowTube(m *martlSubmesh, p0, p1 martlVec3, rOut0, rOut1, rIn0, rIn1 float64, segs int) {
	axis := martlSub3(p1, p0)
	length := martlLen3(axis)
	if length <= 1e-8 || segs < 3 {
		return
	}
	dir := martlScale3(axis, 1.0/length)
	uAxis, vAxis := martlOrthoBasis(dir)

	// Outer wall.
	martlAddCylinder(m, p0, p1, rOut0, rOut1, segs, false)

	// Inner bore wall (inward normals, reversed winding).
	inSlope := (rIn0 - rIn1) / length
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		ang := 2.0 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := martlAdd3(martlScale3(uAxis, ca), martlScale3(vAxis, sa))
		n := martlNorm3(martlScale3(martlAdd3(rad, martlScale3(dir, inSlope)), -1))
		u := float64(j) / float64(segs)
		q0 := martlAdd3(p0, martlScale3(rad, rIn0))
		q1 := martlAdd3(p1, martlScale3(rad, rIn1))
		in0[j] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, u, 0)
		in1[j] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, u, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(in0[j], in1[j+1], in0[j+1])
		m.addTri(in0[j], in1[j], in1[j+1])
	}

	// Annular muzzle end cap at p1 and closed inner plug at p0.
	outCap := make([]uint32, segs+1)
	inCap := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		ang := 2.0 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := martlAdd3(martlScale3(uAxis, ca), martlScale3(vAxis, sa))
		qo := martlAdd3(p1, martlScale3(rad, rOut1))
		qi := martlAdd3(p1, martlScale3(rad, rIn1))
		outCap[j] = m.addVertex(qo.x, qo.y, qo.z, dir.x, dir.y, dir.z, 0.5+0.5*ca, 0.5+0.5*sa)
		inCap[j] = m.addVertex(qi.x, qi.y, qi.z, dir.x, dir.y, dir.z, 0.5+0.3*ca, 0.5+0.3*sa)
	}
	for j := 0; j < segs; j++ {
		m.addTri(inCap[j], outCap[j], outCap[j+1])
		m.addTri(inCap[j], outCap[j+1], inCap[j+1])
	}
	// Back bore plug facing forward (+dir) so no light leaks through barrel.
	ci := m.addVertex(p0.x, p0.y, p0.z, dir.x, dir.y, dir.z, 0.5, 0.5)
	plug := make([]uint32, segs)
	for j := 0; j < segs; j++ {
		ang := 2.0 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := martlAdd3(martlScale3(uAxis, ca), martlScale3(vAxis, sa))
		q := martlAdd3(p0, martlScale3(rad, rIn0))
		plug[j] = m.addVertex(q.x, q.y, q.z, dir.x, dir.y, dir.z, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for j := 0; j < segs; j++ {
		jn := (j + 1) % segs
		m.addTri(ci, plug[j], plug[jn])
	}
}

func martlAddTorus(m *martlSubmesh, center, axis martlVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	axis = martlNorm3(axis)
	uAxis, vAxis := martlOrthoBasis(axis)

	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := martlAdd3(martlScale3(uAxis, ct), martlScale3(vAxis, st))
		ringC := martlAdd3(center, martlScale3(rad, majorR))

		grid[i] = make([]uint32, minSegs+1)
		u := float64(i) / float64(majSegs)
		for j := 0; j <= minSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := martlNorm3(martlAdd3(martlScale3(rad, cp), martlScale3(axis, sp)))
			p := martlAdd3(ringC, martlScale3(n, minorR))
			v := float64(j) / float64(minSegs)
			grid[i][j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, u, v)
		}
	}

	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func martlAddArcRack(m *martlSubmesh, center, axis, startDir martlVec3, radius, radialH, width, startAng, endAng float64, segs int) {
	if segs < 2 {
		return
	}
	axis = martlNorm3(axis)
	e1 := martlNorm3(martlSub3(startDir, martlScale3(axis, martlDot3(startDir, axis))))
	e2 := martlNorm3(martlCross3(axis, e1))

	for i := 0; i < segs; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		am := 0.5 * (a0 + a1)
		rad := martlAdd3(martlScale3(e1, math.Cos(am)), martlScale3(e2, math.Sin(am)))
		tang := martlNorm3(martlCross3(axis, rad))
		segLen := radius * math.Abs(a1-a0) * 1.04
		segPos := martlAdd3(center, martlScale3(rad, radius))
		martlAddOrientedBox(m, segPos, axis, rad, tang, width, radialH, segLen)
		// Gear tooth on outer edge.
		toothPos := martlAdd3(center, martlScale3(rad, radius+radialH*0.65))
		martlAddOrientedBox(m, toothPos, axis, rad, tang, width*0.86, radialH*0.38, segLen*0.46)
	}
}

// ---------------------------------------------------------------------------
// Vector Math, Deterministic PRNG, Color & File Utilities
// ---------------------------------------------------------------------------

func martlOrthoBasis(dir martlVec3) (martlVec3, martlVec3) {
	ref := martlVec3{0, 1, 0}
	if math.Abs(martlDot3(dir, ref)) > 0.9 {
		ref = martlVec3{1, 0, 0}
	}
	u := martlNorm3(martlCross3(ref, dir))
	v := martlNorm3(martlCross3(dir, u))
	return u, v
}

func martlAdd3(a, b martlVec3) martlVec3 { return martlVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func martlSub3(a, b martlVec3) martlVec3 { return martlVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func martlScale3(a martlVec3, s float64) martlVec3 {
	return martlVec3{a.x * s, a.y * s, a.z * s}
}
func martlDot3(a, b martlVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func martlCross3(a, b martlVec3) martlVec3 {
	return martlVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func martlLen3(a martlVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func martlNorm3(a martlVec3) martlVec3 {
	l := martlLen3(a)
	if l <= 1e-12 {
		return martlVec3{0, 1, 0}
	}
	return martlScale3(a, 1.0/l)
}

type martlRNG struct{ state uint64 }

func martlNewRNG(seed int64) *martlRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &martlRNG{state: s}
}

func (r *martlRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *martlRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *martlRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func martlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func martlSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func martlHexLinear(hex uint32) [3]float64 {
	r := martlSRGBToLinear(float64((hex>>16)&0xff) / 255.0)
	g := martlSRGBToLinear(float64((hex>>8)&0xff) / 255.0)
	b := martlSRGBToLinear(float64(hex&0xff) / 255.0)
	return [3]float64{r, g, b}
}

func martlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func martlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshartillery-*.tmp")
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
