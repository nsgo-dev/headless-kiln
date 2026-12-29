package meshbi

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
	mbdbDefaultStyle  = "classical"
	mbdbDefaultWidth  = 0.62
	mbdbDefaultDepth  = 0.62
	mbdbDefaultHeight = 0.88
	mbdbDefaultSeed   = int64(1)
	mbdbMinSpan       = 0.20
	mbdbMaxSpan       = 3.00
	mbdbMinHeight     = 0.30
	mbdbMaxHeight     = 3.50
)

var MeshbirdbathCommand = &clikit.Command{
	Name:    "meshbirdbath",
	Summary: "Generate procedural garden birdbath prop GLBs (classical, bronze, tiered)",
	Define:  mbdbDefine,
}

type mbdbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Water  bool
	Seed   int64
}

type mbdbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Water     bool       `json:"water"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbdbResult struct {
	clikit.Result
	mbdbReport
}

func mbdbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		water   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbdbDefaultStyle, "birdbath `style`: classical, bronze, or tiered")
	fs.Float64Var(&width, "width", mbdbDefaultWidth, "overall basin `width` in meters (0.20..3.00)")
	fs.Float64Var(&depth, "depth", mbdbDefaultDepth, "overall basin `depth` in meters (0.20..3.00)")
	fs.Float64Var(&height, "height", mbdbDefaultHeight, "overall birdbath `height` in meters (0.30..3.50)")
	fs.BoolVar(&water, "water", true, "include translucent rippled water disc in the basin")
	fs.Int64Var(&seed, "seed", mbdbDefaultSeed, "deterministic PRNG `seed` for organic variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh birdbath takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh birdbath needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "classical", "bronze", "tiered":
		default:
			return clikit.Usagef("-style must be classical, bronze, or tiered, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mbdbMinSpan || width > mbdbMaxSpan {
			return clikit.Usagef("-width must be finite and in [%v, %v], got %v", mbdbMinSpan, mbdbMaxSpan, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mbdbMinSpan || depth > mbdbMaxSpan {
			return clikit.Usagef("-depth must be finite and in [%v, %v], got %v", mbdbMinSpan, mbdbMaxSpan, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mbdbMinHeight || height > mbdbMaxHeight {
			return clikit.Usagef("-height must be finite and in [%v, %v], got %v", mbdbMinHeight, mbdbMaxHeight, height)
		}

		opts := mbdbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Water:  water,
			Seed:   seed,
		}

		rep, err := mbdbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbdbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbirdbath"},
			mbdbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, water=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Water, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mbdbMatSpec struct {
	name               string
	color              math3d.Vec4
	roughness          float32
	metallic           float32
	ior                float32
	clearcoat          float32
	clearcoatRoughness float32
	alphaMode          render3d.AlphaMode
	doubleSided        bool
}

type mbdbMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mbdbMesh) empty() bool {
	return len(m.pos) == 0 || len(m.idx) == 0
}

func (m *mbdbMesh) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(m.pos))
	m.pos = append(m.pos, p)
	m.nrm = append(m.nrm, mbdbNormalize(n))
	m.uv = append(m.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (m *mbdbMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mbdbMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

type mbdbSlot struct {
	spec    mbdbMatSpec
	builder *mbdbMesh
}

type mbdbProfilePt struct {
	r float64
	y float64
}

func mbdbBuild(opts mbdbOptions) (*scenemodel.Built, mbdbReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))

	var slots []mbdbSlot
	switch opts.Style {
	case "classical":
		slots = mbdbBuildClassical(opts, rng)
	case "bronze":
		slots = mbdbBuildBronze(opts, rng)
	case "tiered":
		slots = mbdbBuildTiered(opts, rng)
	default:
		return nil, mbdbReport{}, fmt.Errorf("gen mesh birdbath: unsupported style %q", opts.Style)
	}

	// Apply elliptical X/Z scaling when width != depth, preserving unit normals via inverse-transpose.
	sx := opts.Width / mbdbDefaultWidth
	sz := opts.Depth / mbdbDefaultDepth
	ratioXZ := sz / sx
	if math.Abs(ratioXZ-1.0) > 1e-6 {
		invZ := 1.0 / ratioXZ
		for _, sl := range slots {
			b := sl.builder
			for i := range b.pos {
				b.pos[i].Z = float32(float64(b.pos[i].Z) * ratioXZ)
				b.nrm[i] = mbdbNormalize(math3d.Vec3{
					X: b.nrm[i].X,
					Y: b.nrm[i].Y,
					Z: float32(float64(b.nrm[i].Z) * invZ),
				})
			}
		}
	}

	// Ground geometry strictly at y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.pos {
				sl.builder.pos[i].Y += shift
			}
		}
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
	)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if sl.builder.empty() {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}

		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:               sl.spec.name,
				BaseColor:          sl.spec.color,
				Roughness:          sl.spec.roughness,
				Metallic:           sl.spec.metallic,
				IOR:                sl.spec.ior,
				Clearcoat:          sl.spec.clearcoat,
				ClearcoatRoughness: sl.spec.clearcoatRoughness,
				AlphaMode:          sl.spec.alphaMode,
				DoubleSided:        sl.spec.doubleSided || sl.spec.name == "weathered_limestone",
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mbdbCleanZero(bMin[axis])
		bMax[axis] = mbdbCleanZero(bMax[axis])
	}

	nodeName := "birdbath_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mbdbReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mbdbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Water:     opts.Water,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Classical Carved Limestone Pedestal Birdbath
// -----------------------------------------------------------------------------

func mbdbBuildClassical(opts mbdbOptions, rng *rand.Rand) []mbdbSlot {
	limestone := &mbdbMesh{}
	trim := &mbdbMesh{}
	moss := &mbdbMesh{}
	bird := &mbdbMesh{}
	water := &mbdbMesh{}

	rBasin := opts.Width * 0.5
	h := opts.Height

	// 1. Octagonal stepped plinth (y: 0 -> 0.16*h).
	rBase := rBasin * 0.64
	mbdbAddPolygonPrism(limestone, 8, rBase, rBase*0.97, 0.0, 0.055*h, math.Pi/8.0)
	mbdbAddPolygonPrism(trim, 8, rBase*0.97, rBase*0.86, 0.055*h, 0.075*h, math.Pi/8.0)
	mbdbAddPolygonPrism(limestone, 8, rBase*0.86, rBase*0.84, 0.075*h, 0.125*h, math.Pi/8.0)
	mbdbAddPolygonPrism(trim, 8, rBase*0.84, rBase*0.66, 0.125*h, 0.160*h, math.Pi/8.0)

	// Subtle mossy stone collar tufts nestled around the plinth steps.
	mossCount := 5 + rng.Intn(3)
	for i := 0; i < mossCount; i++ {
		ang := float64(i)*2.0*math.Pi/float64(mossCount) + rng.Float64()*0.45
		mr := rBase * (0.78 + rng.Float64()*0.10)
		cx := math.Cos(ang) * mr
		cz := math.Sin(ang) * mr
		mbdbAddEllipsoid(moss,
			math3d.Vec3{X: float32(cx), Y: float32(0.062 * h), Z: float32(cz)},
			rBasin*0.085*(0.8+rng.Float64()*0.4),
			0.018*h*(0.8+rng.Float64()*0.4),
			rBasin*0.065*(0.8+rng.Float64()*0.4),
			ang, 0, 10, 6,
		)
	}

	// 2. Turned fluted baluster column (y: 0.16*h -> 0.76*h).
	// Base torus & collar molding.
	baseMolding := []mbdbProfilePt{
		{r: rBasin * 0.40, y: 0.160 * h},
		{r: rBasin * 0.43, y: 0.180 * h},
		{r: rBasin * 0.39, y: 0.205 * h},
		{r: rBasin * 0.31, y: 0.225 * h},
		{r: rBasin * 0.34, y: 0.240 * h},
		{r: rBasin * 0.30, y: 0.255 * h},
	}
	mbdbAddLathe(trim, baseMolding, 28, false, false)

	// Fluted baluster shaft (12 classical concave flutes).
	balusterProfile := []mbdbProfilePt{
		{r: rBasin * 0.30, y: 0.255 * h},
		{r: rBasin * 0.37, y: 0.315 * h},
		{r: rBasin * 0.41, y: 0.385 * h},
		{r: rBasin * 0.36, y: 0.465 * h},
		{r: rBasin * 0.25, y: 0.545 * h},
		{r: rBasin * 0.22, y: 0.605 * h},
		{r: rBasin * 0.27, y: 0.660 * h},
	}
	mbdbAddModulatedLathe(limestone, balusterProfile, 48, 12, -0.075, false, false)

	// Upper astragal rings & flared echinus capital.
	capitalProfile := []mbdbProfilePt{
		{r: rBasin * 0.27, y: 0.660 * h},
		{r: rBasin * 0.31, y: 0.678 * h},
		{r: rBasin * 0.27, y: 0.695 * h},
		{r: rBasin * 0.36, y: 0.725 * h},
		{r: rBasin * 0.46, y: 0.755 * h},
		{r: rBasin * 0.44, y: 0.770 * h},
	}
	mbdbAddLathe(trim, capitalProfile, 32, false, false)

	// 3. Wide scalloped shallow basin (y: 0.755*h -> 0.945*h).
	// Exterior sculpted bowl with gentle 16-lobe scallop along the rim.
	basinOuter := []mbdbProfilePt{
		{r: rBasin * 0.42, y: 0.755 * h},
		{r: rBasin * 0.62, y: 0.790 * h},
		{r: rBasin * 0.82, y: 0.840 * h},
		{r: rBasin * 0.95, y: 0.895 * h},
		{r: rBasin * 1.00, y: 0.925 * h},
		{r: rBasin * 0.99, y: 0.945 * h},
	}
	mbdbAddScallopedRimLathe(limestone, basinOuter, 64, 16, 0.042, 0.45)

	// Carved rim lip and smooth concave interior basin floor.
	basinInner := []mbdbProfilePt{
		{r: rBasin * 0.99, y: 0.945 * h},
		{r: rBasin * 0.92, y: 0.948 * h},
		{r: rBasin * 0.86, y: 0.930 * h},
		{r: rBasin * 0.74, y: 0.892 * h},
		{r: rBasin * 0.50, y: 0.858 * h},
		{r: rBasin * 0.24, y: 0.842 * h},
		{r: 0.001, y: 0.838 * h},
	}
	mbdbAddLathe(trim, basinInner, 48, false, true)

	// Decorative carved bead ring tucked under the rim lip.
	beadCount := 24
	for i := 0; i < beadCount; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(beadCount)
		br := rBasin * 0.935
		mbdbAddEllipsoid(trim,
			math3d.Vec3{X: float32(math.Cos(ang) * br), Y: float32(0.902 * h), Z: float32(math.Sin(ang) * br)},
			rBasin*0.032, 0.015*h, rBasin*0.032,
			ang, 0, 8, 6,
		)
	}

	// 4. Perched sculpted little songbird figurine on the rim.
	birdAzimuth := rng.Float64() * 2.0 * math.Pi
	perchR := rBasin * 0.93
	perchPos := math3d.Vec3{
		X: float32(math.Cos(birdAzimuth) * perchR),
		Y: float32(0.946 * h),
		Z: float32(math.Sin(birdAzimuth) * perchR),
	}
	// Face inward toward the water with a slight lively head turn.
	birdYaw := birdAzimuth + math.Pi + (rng.Float64()-0.5)*0.45
	birdScale := math.Min(rBasin*0.24, h*0.10)
	mbdbAddSongbird(bird, perchPos, birdYaw, birdScale)

	// 5. Translucent rippled water disc inside the basin.
	if opts.Water {
		ripplePhase := rng.Float64() * 2.0 * math.Pi
		mbdbAddWaterDisc(water, 0.912*h, rBasin*0.84, 48, 12, 0.0045*h, 5.5, ripplePhase)
	}

	return []mbdbSlot{
		{
			spec: mbdbMatSpec{
				name:      "weathered_limestone",
				color:     math3d.Vec4{X: 0.74, Y: 0.71, Z: 0.64, W: 1.0},
				roughness: 0.84,
				metallic:  0.02,
			},
			builder: limestone,
		},
		{
			spec: mbdbMatSpec{
				name:      "carved_limestone_trim",
				color:     math3d.Vec4{X: 0.80, Y: 0.77, Z: 0.71, W: 1.0},
				roughness: 0.76,
				metallic:  0.03,
			},
			builder: trim,
		},
		{
			spec: mbdbMatSpec{
				name:      "mossy_stone_accent",
				color:     math3d.Vec4{X: 0.34, Y: 0.43, Z: 0.25, W: 1.0},
				roughness: 0.90,
				metallic:  0.0,
			},
			builder: moss,
		},
		{
			spec: mbdbMatSpec{
				name:      "bronze_songbird",
				color:     math3d.Vec4{X: 0.34, Y: 0.27, Z: 0.19, W: 1.0},
				roughness: 0.36,
				metallic:  0.86,
			},
			builder: bird,
		},
		{
			spec: mbdbMatSpec{
				name:               "water_surface",
				color:              math3d.Vec4{X: 0.38, Y: 0.64, Z: 0.70, W: 0.68},
				roughness:          0.08,
				metallic:           0.04,
				ior:                1.333,
				clearcoat:          0.65,
				clearcoatRoughness: 0.05,
				alphaMode:          render3d.AlphaBlend,
				doubleSided:        true,
			},
			builder: water,
		},
	}
}

// -----------------------------------------------------------------------------
// Style 2: Victorian Patinated Verdigris-Bronze Botanical Birdbath
// -----------------------------------------------------------------------------

func mbdbBuildBronze(opts mbdbOptions, rng *rand.Rand) []mbdbSlot {
	verdigris := &mbdbMesh{}
	agedBronze := &mbdbMesh{}
	gilded := &mbdbMesh{}
	water := &mbdbMesh{}

	rBasin := opts.Width * 0.5
	h := opts.Height
	baseYaw := rng.Float64() * 2.0 * math.Pi / 3.0

	// 1. Scrolled tripod claw feet (3 ornate S-curved legs at 120° intervals).
	footSpread := rBasin * 0.66
	hubY := 0.24 * h
	for leg := 0; leg < 3; leg++ {
		ang := baseYaw + float64(leg)*2.0*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Claw foot pad grounded at y = 0.
		padR := footSpread
		mbdbAddEllipsoid(agedBronze,
			math3d.Vec3{X: float32(ca * padR), Y: float32(0.018 * h), Z: float32(sa * padR)},
			rBasin*0.10, 0.018*h, rBasin*0.075,
			ang, 0, 10, 6,
		)
		// Three splayed claw toes gripping the ground.
		for toe := -1; toe <= 1; toe++ {
			tAng := ang + float64(toe)*0.34
			tca, tsa := math.Cos(tAng), math.Sin(tAng)
			clawPts := []math3d.Vec3{
				{X: float32(ca * padR), Y: float32(0.025 * h), Z: float32(sa * padR)},
				{X: float32(ca*padR + tca*rBasin*0.065), Y: float32(0.020 * h), Z: float32(sa*padR + tsa*rBasin*0.065)},
				{X: float32(ca*padR + tca*rBasin*0.115), Y: float32(0.008 * h), Z: float32(sa*padR + tsa*rBasin*0.115)},
			}
			clawRad := []float64{rBasin * 0.022, rBasin * 0.016, rBasin * 0.007}
			mbdbAddTube(agedBronze, clawPts, clawRad, 8, true, true)
		}

		// S-scroll leg sweeping from claw up to central tripod hub.
		legPts := []math3d.Vec3{
			{X: float32(ca * padR * 0.96), Y: float32(0.026 * h), Z: float32(sa * padR * 0.96)},
			{X: float32(ca * padR * 0.88), Y: float32(0.095 * h), Z: float32(sa * padR * 0.88)},
			{X: float32(ca * padR * 0.64), Y: float32(0.155 * h), Z: float32(sa * padR * 0.64)},
			{X: float32(ca * padR * 0.36), Y: float32(0.195 * h), Z: float32(sa * padR * 0.36)},
			{X: float32(ca * rBasin * 0.14), Y: float32(hubY), Z: float32(sa * rBasin * 0.14)},
		}
		legRad := []float64{
			rBasin * 0.048,
			rBasin * 0.044,
			rBasin * 0.040,
			rBasin * 0.036,
			rBasin * 0.034,
		}
		mbdbAddTube(verdigris, legPts, legRad, 10, true, true)

		// Lower decorative C-scroll volute curl beneath each leg.
		volPts := []math3d.Vec3{
			{X: float32(ca * padR * 0.56), Y: float32(0.145 * h), Z: float32(sa * padR * 0.56)},
			{X: float32(ca * padR * 0.44), Y: float32(0.085 * h), Z: float32(sa * padR * 0.44)},
			{X: float32(ca * padR * 0.32), Y: float32(0.075 * h), Z: float32(sa * padR * 0.32)},
			{X: float32(ca * padR * 0.28), Y: float32(0.115 * h), Z: float32(sa * padR * 0.28)},
		}
		volRad := []float64{rBasin * 0.022, rBasin * 0.019, rBasin * 0.016, rBasin * 0.013}
		mbdbAddTube(agedBronze, volPts, volRad, 8, true, true)
	}

	// Central stabilizing ring & tripod hub collar.
	ringPts := make([]math3d.Vec3, 25)
	ringRad := make([]float64, 25)
	ringR := footSpread * 0.56
	for i := 0; i <= 24; i++ {
		a := float64(i) * 2.0 * math.Pi / 24.0
		ringPts[i] = math3d.Vec3{X: float32(math.Cos(a) * ringR), Y: float32(0.145 * h), Z: float32(math.Sin(a) * ringR)}
		ringRad[i] = rBasin * 0.018
	}
	mbdbAddTube(agedBronze, ringPts, ringRad, 8, false, false)

	hubProfile := []mbdbProfilePt{
		{r: rBasin * 0.14, y: 0.160 * h},
		{r: rBasin * 0.21, y: 0.200 * h},
		{r: rBasin * 0.23, y: 0.240 * h},
		{r: rBasin * 0.16, y: 0.275 * h},
	}
	mbdbAddLathe(verdigris, hubProfile, 24, true, false)

	// 2. Twisted vine stem (y: 0.24*h -> 0.76*h).
	stemProfile := []mbdbProfilePt{
		{r: rBasin * 0.14, y: 0.240 * h},
		{r: rBasin * 0.10, y: 0.360 * h},
		{r: rBasin * 0.085, y: 0.520 * h},
		{r: rBasin * 0.095, y: 0.660 * h},
		{r: rBasin * 0.17, y: 0.725 * h},
		{r: rBasin * 0.25, y: 0.765 * h},
	}
	mbdbAddLathe(verdigris, stemProfile, 24, false, false)

	// Three helical twisted vines wrapping the stem with sculpted botanical leaves.
	vineSteps := 22
	for v := 0; v < 3; v++ {
		vStart := baseYaw + float64(v)*2.0*math.Pi/3.0
		pts := make([]math3d.Vec3, vineSteps)
		rads := make([]float64, vineSteps)
		for i := 0; i < vineSteps; i++ {
			t := float64(i) / float64(vineSteps-1)
			y := (0.245 + t*0.505) * h
			ang := vStart + t*2.0*math.Pi*1.35
			vr := rBasin * (0.145 - 0.045*math.Sin(t*math.Pi) + 0.03*t)
			pts[i] = math3d.Vec3{
				X: float32(math.Cos(ang) * vr),
				Y: float32(y),
				Z: float32(math.Sin(ang) * vr),
			}
			rads[i] = rBasin * (0.024 - 0.008*t)
		}
		mbdbAddTube(agedBronze, pts, rads, 8, true, true)

		// Add 2 sculpted bronze leaves sprouting along each vine.
		for _, frac := range []float64{0.38, 0.72} {
			idx := int(frac * float64(vineSteps-1))
			ang := vStart + frac*2.0*math.Pi*1.35
			lp := pts[idx]
			leafCenter := math3d.Vec3{
				X: lp.X + float32(math.Cos(ang)*rBasin*0.075),
				Y: lp.Y + float32(0.018*h),
				Z: lp.Z + float32(math.Sin(ang)*rBasin*0.075),
			}
			mbdbAddEllipsoid(verdigris, leafCenter,
				rBasin*0.085, 0.010*h, rBasin*0.042,
				ang, 0.35, 10, 6,
			)
		}
	}

	// 3. Lotus-petal flared basin (y: 0.75*h -> 0.925*h).
	bowlProfile := []mbdbProfilePt{
		{r: rBasin * 0.24, y: 0.755 * h},
		{r: rBasin * 0.48, y: 0.785 * h},
		{r: rBasin * 0.74, y: 0.835 * h},
		{r: rBasin * 0.90, y: 0.895 * h},
		{r: rBasin * 0.94, y: 0.922 * h},
		{r: rBasin * 0.89, y: 0.926 * h},
		{r: rBasin * 0.82, y: 0.905 * h},
		{r: rBasin * 0.62, y: 0.865 * h},
		{r: rBasin * 0.32, y: 0.842 * h},
		{r: 0.001, y: 0.836 * h},
	}
	mbdbAddLathe(verdigris, bowlProfile, 40, false, true)

	// Two staggered rings of flared lotus petals around the basin rim.
	mbdbAddLotusPetalRing(verdigris, gilded, 10, 0.845*h, 0.930*h, rBasin*0.66, rBasin*1.00, 0.0)
	mbdbAddLotusPetalRing(agedBronze, gilded, 10, 0.810*h, 0.905*h, rBasin*0.58, rBasin*0.95, math.Pi/10.0)

	// 4. Center acorn finial rising from the basin floor (y: 0.835*h -> 1.00*h).
	// Pedestal boss + ribbed acorn cupule + smooth acorn nut + tip stem.
	cupuleProfile := []mbdbProfilePt{
		{r: rBasin * 0.14, y: 0.835 * h},
		{r: rBasin * 0.11, y: 0.875 * h},
		{r: rBasin * 0.13, y: 0.900 * h},
		{r: rBasin * 0.15, y: 0.922 * h},
		{r: rBasin * 0.135, y: 0.932 * h},
	}
	mbdbAddModulatedLathe(agedBronze, cupuleProfile, 28, 10, 0.04, false, false)

	acornNutProfile := []mbdbProfilePt{
		{r: rBasin * 0.125, y: 0.928 * h},
		{r: rBasin * 0.128, y: 0.952 * h},
		{r: rBasin * 0.102, y: 0.976 * h},
		{r: rBasin * 0.048, y: 0.992 * h},
		{r: rBasin * 0.015, y: 0.996 * h},
		{r: rBasin * 0.010, y: 1.000 * h},
	}
	mbdbAddLathe(gilded, acornNutProfile, 24, false, true)

	// 5. Translucent rippled water disc around the acorn finial.
	if opts.Water {
		ripplePhase := rng.Float64() * 2.0 * math.Pi
		mbdbAddWaterDisc(water, 0.896*h, rBasin*0.81, 44, 12, 0.0040*h, 6.0, ripplePhase)
	}

	return []mbdbSlot{
		{
			spec: mbdbMatSpec{
				name:      "verdigris_bronze",
				color:     math3d.Vec4{X: 0.29, Y: 0.46, Z: 0.41, W: 1.0},
				roughness: 0.48,
				metallic:  0.72,
			},
			builder: verdigris,
		},
		{
			spec: mbdbMatSpec{
				name:      "aged_bronze_trim",
				color:     math3d.Vec4{X: 0.36, Y: 0.28, Z: 0.17, W: 1.0},
				roughness: 0.34,
				metallic:  0.88,
			},
			builder: agedBronze,
		},
		{
			spec: mbdbMatSpec{
				name:      "gilded_bronze_accent",
				color:     math3d.Vec4{X: 0.58, Y: 0.45, Z: 0.24, W: 1.0},
				roughness: 0.28,
				metallic:  0.92,
			},
			builder: gilded,
		},
		{
			spec: mbdbMatSpec{
				name:               "water_surface",
				color:              math3d.Vec4{X: 0.30, Y: 0.56, Z: 0.60, W: 0.68},
				roughness:          0.07,
				metallic:           0.04,
				ior:                1.333,
				clearcoat:          0.70,
				clearcoatRoughness: 0.05,
				alphaMode:          render3d.AlphaBlend,
				doubleSided:        true,
			},
			builder: water,
		},
	}
}

// -----------------------------------------------------------------------------
// Style 3: Cottage Courtyard Two-Tier Rustic Granite Birdbath
// -----------------------------------------------------------------------------

func mbdbBuildTiered(opts mbdbOptions, rng *rand.Rand) []mbdbSlot {
	granite := &mbdbMesh{}
	fieldstone := &mbdbMesh{}
	moss := &mbdbMesh{}
	pebbles := &mbdbMesh{}
	water := &mbdbMesh{}

	rBasin := opts.Width * 0.5
	h := opts.Height

	// 1. Mossy stacked fieldstone base (y: 0 -> 0.27*h).
	// Grounded rustic flagstone pad.
	mbdbAddPolygonPrism(fieldstone, 12, rBasin*0.76, rBasin*0.73, 0.0, 0.045*h, 0.12)

	// 3 stacked courses of organically jittered fieldstones around a solid core.
	mbdbAddPolygonPrism(fieldstone, 10, rBasin*0.48, rBasin*0.36, 0.040*h, 0.265*h, 0.0)

	courseHeights := []float64{0.080 * h, 0.155 * h, 0.225 * h}
	courseRadii := []float64{rBasin * 0.58, rBasin * 0.48, rBasin * 0.40}
	courseCounts := []int{8, 7, 6}
	for c := range courseHeights {
		cnt := courseCounts[c]
		baseOff := rng.Float64() * 2.0 * math.Pi / float64(cnt)
		for i := 0; i < cnt; i++ {
			ang := baseOff + float64(i)*2.0*math.Pi/float64(cnt) + (rng.Float64()-0.5)*0.16
			cr := courseRadii[c] * (0.93 + rng.Float64()*0.14)
			cy := courseHeights[c] + (rng.Float64()-0.5)*0.012*h
			sx := rBasin * (0.17 + rng.Float64()*0.05)
			sy := 0.038 * h * (0.88 + rng.Float64()*0.24)
			sz := rBasin * (0.14 + rng.Float64()*0.04)
			mbdbAddEllipsoid(fieldstone,
				math3d.Vec3{X: float32(math.Cos(ang) * cr), Y: float32(cy), Z: float32(math.Sin(ang) * cr)},
				sx, sy, sz, ang, (rng.Float64()-0.5)*0.12, 10, 6,
			)
		}
		// Tucked moss cushions in stone joints.
		mossCnt := 3 + rng.Intn(3)
		for i := 0; i < mossCnt; i++ {
			ang := rng.Float64() * 2.0 * math.Pi
			mr := courseRadii[c] * (1.02 + rng.Float64()*0.08)
			mbdbAddEllipsoid(moss,
				math3d.Vec3{X: float32(math.Cos(ang) * mr), Y: float32(courseHeights[c] - 0.022*h), Z: float32(math.Sin(ang) * mr)},
				rBasin*0.085*(0.75+rng.Float64()*0.5),
				0.020*h*(0.75+rng.Float64()*0.4),
				rBasin*0.065*(0.75+rng.Float64()*0.5),
				ang, 0, 8, 5,
			)
		}
	}

	// 2. Lower splash bowl (y: 0.255*h -> 0.475*h).
	lowerBowl := []mbdbProfilePt{
		{r: rBasin * 0.42, y: 0.255 * h},
		{r: rBasin * 0.68, y: 0.295 * h},
		{r: rBasin * 0.90, y: 0.355 * h},
		{r: rBasin * 1.00, y: 0.425 * h},
		{r: rBasin * 1.00, y: 0.472 * h},
		{r: rBasin * 0.91, y: 0.476 * h},
		{r: rBasin * 0.84, y: 0.445 * h},
		{r: rBasin * 0.66, y: 0.398 * h},
		{r: rBasin * 0.35, y: 0.382 * h},
		{r: 0.001, y: 0.378 * h},
	}
	mbdbAddLathe(granite, lowerBowl, 40, false, true)

	// 3. Upper granite pedestal & upper dish (y: 0.38*h -> 0.945*h).
	upperPedestal := []mbdbProfilePt{
		{r: rBasin * 0.24, y: 0.380 * h},
		{r: rBasin * 0.21, y: 0.460 * h},
		{r: rBasin * 0.18, y: 0.575 * h},
		{r: rBasin * 0.23, y: 0.605 * h},
		{r: rBasin * 0.17, y: 0.635 * h},
		{r: rBasin * 0.19, y: 0.720 * h},
		{r: rBasin * 0.27, y: 0.775 * h},
	}
	mbdbAddLathe(granite, upperPedestal, 28, false, false)

	rUpper := rBasin * 0.64
	upperDish := []mbdbProfilePt{
		{r: rBasin * 0.26, y: 0.770 * h},
		{r: rUpper * 0.72, y: 0.815 * h},
		{r: rUpper * 0.96, y: 0.880 * h},
		{r: rUpper * 1.00, y: 0.935 * h},
		{r: rUpper * 0.90, y: 0.940 * h},
		{r: rUpper * 0.82, y: 0.912 * h},
		{r: rUpper * 0.52, y: 0.878 * h},
		{r: 0.001, y: 0.868 * h},
	}
	mbdbAddLathe(granite, upperDish, 36, false, true)

	// Central granite splash-bud spout finial at the top of the upper dish.
	spoutProfile := []mbdbProfilePt{
		{r: rUpper * 0.19, y: 0.868 * h},
		{r: rUpper * 0.15, y: 0.920 * h},
		{r: rUpper * 0.19, y: 0.955 * h},
		{r: rUpper * 0.13, y: 0.985 * h},
		{r: rUpper * 0.04, y: 1.000 * h},
	}
	mbdbAddLathe(granite, spoutProfile, 20, false, true)

	// 4. Decorative river pebbles resting inside the lower splash bowl and around the base.
	bowlPebbles := 12 + rng.Intn(5)
	for i := 0; i < bowlPebbles; i++ {
		ang := float64(i)*2.0*math.Pi/float64(bowlPebbles) + (rng.Float64()-0.5)*0.4
		pr := rBasin * (0.34 + rng.Float64()*0.38)
		py := (0.394 + (pr/rBasin-0.34)*0.035) * h
		rx := rBasin * (0.048 + rng.Float64()*0.032)
		ry := 0.016 * h * (0.8 + rng.Float64()*0.5)
		rz := rBasin * (0.036 + rng.Float64()*0.026)
		mbdbAddEllipsoid(pebbles,
			math3d.Vec3{X: float32(math.Cos(ang) * pr), Y: float32(py), Z: float32(math.Sin(ang) * pr)},
			rx, ry, rz, rng.Float64()*math.Pi, 0, 10, 6,
		)
	}

	// Ground-level accent pebbles tucked beside the fieldstone pad (guaranteed y >= 0).
	basePebbles := 6 + rng.Intn(4)
	for i := 0; i < basePebbles; i++ {
		ang := rng.Float64() * 2.0 * math.Pi
		pr := rBasin * (0.74 + rng.Float64()*0.10)
		ry := 0.017 * h * (0.8 + rng.Float64()*0.4)
		mbdbAddEllipsoid(pebbles,
			math3d.Vec3{X: float32(math.Cos(ang) * pr), Y: float32(ry), Z: float32(math.Sin(ang) * pr)},
			rBasin*(0.055+rng.Float64()*0.030),
			ry,
			rBasin*(0.042+rng.Float64()*0.025),
			rng.Float64()*math.Pi, 0, 8, 5,
		)
	}

	// 5. Two translucent rippled water discs (lower splash bowl & upper pedestal dish).
	if opts.Water {
		phaseLower := rng.Float64() * 2.0 * math.Pi
		phaseUpper := rng.Float64() * 2.0 * math.Pi
		mbdbAddWaterDisc(water, 0.442*h, rBasin*0.84, 44, 12, 0.0040*h, 5.5, phaseLower)
		mbdbAddWaterDisc(water, 0.910*h, rUpper*0.82, 36, 10, 0.0032*h, 5.0, phaseUpper)
	}

	return []mbdbSlot{
		{
			spec: mbdbMatSpec{
				name:      "rustic_granite",
				color:     math3d.Vec4{X: 0.53, Y: 0.54, Z: 0.52, W: 1.0},
				roughness: 0.86,
				metallic:  0.04,
			},
			builder: granite,
		},
		{
			spec: mbdbMatSpec{
				name:      "mossy_fieldstone",
				color:     math3d.Vec4{X: 0.44, Y: 0.47, Z: 0.36, W: 1.0},
				roughness: 0.90,
				metallic:  0.01,
			},
			builder: fieldstone,
		},
		{
			spec: mbdbMatSpec{
				name:      "moss_patch",
				color:     math3d.Vec4{X: 0.26, Y: 0.42, Z: 0.19, W: 1.0},
				roughness: 0.92,
				metallic:  0.0,
			},
			builder: moss,
		},
		{
			spec: mbdbMatSpec{
				name:      "river_pebbles",
				color:     math3d.Vec4{X: 0.38, Y: 0.36, Z: 0.33, W: 1.0},
				roughness: 0.32,
				metallic:  0.05,
			},
			builder: pebbles,
		},
		{
			spec: mbdbMatSpec{
				name:               "water_surface",
				color:              math3d.Vec4{X: 0.36, Y: 0.62, Z: 0.68, W: 0.68},
				roughness:          0.08,
				metallic:           0.04,
				ior:                1.333,
				clearcoat:          0.65,
				clearcoatRoughness: 0.05,
				alphaMode:          render3d.AlphaBlend,
				doubleSided:        true,
			},
			builder: water,
		},
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Primitives
// -----------------------------------------------------------------------------

func mbdbAddLathe(m *mbdbMesh, profile []mbdbProfilePt, segs int, capBottom, capTop bool) {
	mbdbAddModulatedLathe(m, profile, segs, 0, 0, capBottom, capTop)
}

func mbdbAddModulatedLathe(m *mbdbMesh, profile []mbdbProfilePt, segs, lobes int, amp float64, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)

	// Compute cumulative arc length along the profile for clean V coordinates.
	vCoords := make([]float64, nProf)
	totalLen := 0.0
	for i := 1; i < nProf; i++ {
		dr := profile[i].r - profile[i-1].r
		dy := profile[i].y - profile[i-1].y
		totalLen += math.Hypot(dr, dy)
		vCoords[i] = totalLen
	}
	if totalLen < 1e-8 {
		totalLen = 1.0
	}

	// Precompute 2D profile normals (dr, dy) -> outward (dy, -dr).
	profNrm := make([][2]float64, nProf)
	for i := 0; i < nProf; i++ {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1].r - profile[0].r
			dy = profile[1].y - profile[0].y
		case i == nProf-1:
			dr = profile[i].r - profile[i-1].r
			dy = profile[i].y - profile[i-1].y
		default:
			dr = profile[i+1].r - profile[i-1].r
			dy = profile[i+1].y - profile[i-1].y
		}
		nx, ny := dy, -dr
		nl := math.Hypot(nx, ny)
		if nl < 1e-8 {
			nx, ny = 1, 0
		} else {
			nx /= nl
			ny /= nl
		}
		profNrm[i] = [2]float64{nx, ny}
	}

	ringStride := segs + 1
	baseIdx := uint32(len(m.pos))

	for i := 0; i < nProf; i++ {
		rBase := profile[i].r
		y := profile[i].y
		v := float32(vCoords[i] / totalLen)
		// Taper modulation smoothly at the ends so moldings join seamlessly.
		endFade := 1.0
		if lobes > 0 && amp != 0 {
			t := float64(i) / float64(nProf-1)
			endFade = math.Sin(t * math.Pi)
		}
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			mod := 1.0
			dModDTheta := 0.0
			if lobes > 0 && amp != 0 {
				mod = 1.0 + amp*endFade*math.Cos(float64(lobes)*theta)
				dModDTheta = -amp * endFade * float64(lobes) * math.Sin(float64(lobes)*theta)
			}
			r := rBase * mod
			px := r * ct
			pz := r * st

			// Combine radial profile normal with azimuthal flute slope.
			nr := profNrm[i][0]
			ny := profNrm[i][1]
			tangentScale := 0.0
			if r > 1e-6 {
				tangentScale = -dModDTheta / mod
			}
			nx := nr*ct - nr*tangentScale*st
			nz := nr*st + nr*tangentScale*ct

			m.addVert(
				math3d.Vec3{X: float32(px), Y: float32(y), Z: float32(pz)},
				math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
				float32(u), v,
			)
		}
	}

	for i := 0; i < nProf-1; i++ {
		r0 := baseIdx + uint32(i*ringStride)
		r1 := baseIdx + uint32((i+1)*ringStride)
		for s := 0; s < segs; s++ {
			a := r0 + uint32(s)
			b := r0 + uint32(s+1)
			c := r1 + uint32(s+1)
			d := r1 + uint32(s)
			m.addQuad(a, d, c, b)
		}
	}

	if capBottom && profile[0].r > 1e-5 {
		mbdbAddDiskCap(m, profile[0].y, profile[0].r, segs, false)
	}
	if capTop && profile[nProf-1].r > 1e-5 {
		mbdbAddDiskCap(m, profile[nProf-1].y, profile[nProf-1].r, segs, true)
	}
}

func mbdbAddScallopedRimLathe(m *mbdbMesh, profile []mbdbProfilePt, segs, lobes int, amp, startFrac float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)
	ringStride := segs + 1
	baseIdx := uint32(len(m.pos))

	for i := 0; i < nProf; i++ {
		t := float64(i) / float64(nProf-1)
		fade := 0.0
		if t > startFrac {
			fade = (t - startFrac) / (1.0 - startFrac)
			fade = fade * fade * (3.0 - 2.0*fade)
		}
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1].r - profile[0].r
			dy = profile[1].y - profile[0].y
		case i == nProf-1:
			dr = profile[i].r - profile[i-1].r
			dy = profile[i].y - profile[i-1].y
		default:
			dr = profile[i+1].r - profile[i-1].r
			dy = profile[i+1].y - profile[i-1].y
		}
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-8 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}

		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			mod := 1.0 + amp*fade*math.Cos(float64(lobes)*theta)
			dMod := -amp * fade * float64(lobes) * math.Sin(float64(lobes)*theta)
			r := profile[i].r * mod
			px := r * ct
			pz := r * st

			tScale := 0.0
			if r > 1e-6 {
				tScale = -dMod / mod
			}
			nx := nr*ct - nr*tScale*st
			nz := nr*st + nr*tScale*ct

			m.addVert(
				math3d.Vec3{X: float32(px), Y: float32(profile[i].y), Z: float32(pz)},
				math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
				float32(u), float32(t),
			)
		}
	}

	for i := 0; i < nProf-1; i++ {
		r0 := baseIdx + uint32(i*ringStride)
		r1 := baseIdx + uint32((i+1)*ringStride)
		for s := 0; s < segs; s++ {
			a := r0 + uint32(s)
			b := r0 + uint32(s+1)
			c := r1 + uint32(s+1)
			d := r1 + uint32(s)
			m.addQuad(a, d, c, b)
		}
	}
}

func mbdbAddDiskCap(m *mbdbMesh, y, r float64, segs int, faceUp bool) {
	ny := float32(1)
	if !faceUp {
		ny = -1
	}
	nrm := math3d.Vec3{Y: ny}
	center := m.addVert(math3d.Vec3{Y: float32(y)}, nrm, 0.5, 0.5)
	ringStart := uint32(len(m.pos))
	for s := 0; s <= segs; s++ {
		theta := float64(s) * 2.0 * math.Pi / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		m.addVert(
			math3d.Vec3{X: float32(r * ct), Y: float32(y), Z: float32(r * st)},
			nrm,
			float32(0.5+0.5*ct), float32(0.5+0.5*st),
		)
	}
	for s := 0; s < segs; s++ {
		a := ringStart + uint32(s)
		b := ringStart + uint32(s+1)
		if faceUp {
			m.addTri(center, b, a)
		} else {
			m.addTri(center, a, b)
		}
	}
}

func mbdbAddPolygonPrism(m *mbdbMesh, sides int, rBot, rTop, y0, y1, rotOffset float64) {
	if sides < 3 || y1 <= y0 {
		return
	}
	// Flat-shaded crisp architectural side faces.
	for i := 0; i < sides; i++ {
		a0 := rotOffset + float64(i)*2.0*math.Pi/float64(sides)
		a1 := rotOffset + float64(i+1)*2.0*math.Pi/float64(sides)
		p0 := math3d.Vec3{X: float32(rBot * math.Cos(a0)), Y: float32(y0), Z: float32(rBot * math.Sin(a0))}
		p1 := math3d.Vec3{X: float32(rBot * math.Cos(a1)), Y: float32(y0), Z: float32(rBot * math.Sin(a1))}
		p2 := math3d.Vec3{X: float32(rTop * math.Cos(a1)), Y: float32(y1), Z: float32(rTop * math.Sin(a1))}
		p3 := math3d.Vec3{X: float32(rTop * math.Cos(a0)), Y: float32(y1), Z: float32(rTop * math.Sin(a0))}

		e1 := mbdbSub(p3, p0)
		e2 := mbdbSub(p1, p0)
		n := mbdbNormalize(mbdbCross(e1, e2))

		u0 := float32(i) / float32(sides)
		u1 := float32(i+1) / float32(sides)
		v0 := m.addVert(p0, n, u0, 0)
		v1 := m.addVert(p1, n, u1, 0)
		v2 := m.addVert(p2, n, u1, 1)
		v3 := m.addVert(p3, n, u0, 1)
		m.addQuad(v0, v3, v2, v1)
	}

	// Bottom and top flat caps.
	mbdbAddPolyCap(m, sides, rBot, y0, rotOffset, false)
	mbdbAddPolyCap(m, sides, rTop, y1, rotOffset, true)
}

func mbdbAddPolyCap(m *mbdbMesh, sides int, r, y, rotOffset float64, faceUp bool) {
	ny := float32(1)
	if !faceUp {
		ny = -1
	}
	nrm := math3d.Vec3{Y: ny}
	center := m.addVert(math3d.Vec3{Y: float32(y)}, nrm, 0.5, 0.5)
	ring := make([]uint32, sides+1)
	for i := 0; i <= sides; i++ {
		ang := rotOffset + float64(i)*2.0*math.Pi/float64(sides)
		ct, st := math.Cos(ang), math.Sin(ang)
		ring[i] = m.addVert(
			math3d.Vec3{X: float32(r * ct), Y: float32(y), Z: float32(r * st)},
			nrm,
			float32(0.5+0.5*ct), float32(0.5+0.5*st),
		)
	}
	for i := 0; i < sides; i++ {
		if faceUp {
			m.addTri(center, ring[i+1], ring[i])
		} else {
			m.addTri(center, ring[i], ring[i+1])
		}
	}
}

func mbdbAddTube(m *mbdbMesh, pts []math3d.Vec3, radii []float64, radialSegs int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || radialSegs < 3 {
		return
	}

	tangents := make([]math3d.Vec3, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = mbdbNormalize(mbdbSub(pts[1], pts[0]))
		case i == n-1:
			tangents[i] = mbdbNormalize(mbdbSub(pts[i], pts[i-1]))
		default:
			tangents[i] = mbdbNormalize(mbdbSub(pts[i+1], pts[i-1]))
		}
	}

	// Parallel-transport (Bishop) frames to avoid torsion twists.
	normals := make([]math3d.Vec3, n)
	binormals := make([]math3d.Vec3, n)
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(mbdbDot(tangents[0], ref))) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	normals[0] = mbdbNormalize(mbdbCross(tangents[0], ref))
	binormals[0] = mbdbNormalize(mbdbCross(tangents[0], normals[0]))

	for i := 1; i < n; i++ {
		prevN := normals[i-1]
		proj := mbdbSub(prevN, mbdbScale(tangents[i], mbdbDot(prevN, tangents[i])))
		if mbdbLen(proj) < 1e-6 {
			normals[i] = normals[i-1]
		} else {
			normals[i] = mbdbNormalize(proj)
		}
		binormals[i] = mbdbNormalize(mbdbCross(tangents[i], normals[i]))
	}

	stride := radialSegs + 1
	baseIdx := uint32(len(m.pos))
	for i := 0; i < n; i++ {
		v := float32(i) / float32(n-1)
		r := float32(radii[i])
		for s := 0; s <= radialSegs; s++ {
			u := float64(s) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			dir := mbdbAdd(mbdbScale(normals[i], ca), mbdbScale(binormals[i], sa))
			pos := mbdbAdd(pts[i], mbdbScale(dir, r))
			m.addVert(pos, dir, float32(u), v)
		}
	}

	for i := 0; i < n-1; i++ {
		r0 := baseIdx + uint32(i*stride)
		r1 := baseIdx + uint32((i+1)*stride)
		for s := 0; s < radialSegs; s++ {
			a := r0 + uint32(s)
			b := r0 + uint32(s+1)
			c := r1 + uint32(s+1)
			d := r1 + uint32(s)
			m.addQuad(a, b, c, d)
		}
	}

	if capStart {
		negT := mbdbScale(tangents[0], -1)
		cIdx := m.addVert(pts[0], negT, 0.5, 0.5)
		ringStart := uint32(len(m.pos))
		r := float32(radii[0])
		for s := 0; s <= radialSegs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(radialSegs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			dir := mbdbAdd(mbdbScale(normals[0], ca), mbdbScale(binormals[0], sa))
			m.addVert(mbdbAdd(pts[0], mbdbScale(dir, r)), negT, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < radialSegs; s++ {
			m.addTri(cIdx, ringStart+uint32(s+1), ringStart+uint32(s))
		}
	}

	if capEnd {
		tEnd := tangents[n-1]
		cIdx := m.addVert(pts[n-1], tEnd, 0.5, 0.5)
		ringStart := uint32(len(m.pos))
		r := float32(radii[n-1])
		for s := 0; s <= radialSegs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(radialSegs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			dir := mbdbAdd(mbdbScale(normals[n-1], ca), mbdbScale(binormals[n-1], sa))
			m.addVert(mbdbAdd(pts[n-1], mbdbScale(dir, r)), tEnd, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < radialSegs; s++ {
			m.addTri(cIdx, ringStart+uint32(s), ringStart+uint32(s+1))
		}
	}
}

func mbdbAddEllipsoid(m *mbdbMesh, center math3d.Vec3, rx, ry, rz, yaw, pitch float64, uSegs, vSegs int) {
	if uSegs < 4 || vSegs < 3 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)

	rot := func(x, y, z float64) math3d.Vec3 {
		// Pitch around Z, then yaw around Y.
		x1 := x*cp - y*sp
		y1 := x*sp + y*cp
		z1 := z
		x2 := x1*cy + z1*sy
		z2 := -x1*sy + z1*cy
		return math3d.Vec3{X: float32(x2), Y: float32(y1), Z: float32(z2)}
	}

	stride := uSegs + 1
	baseIdx := uint32(len(m.pos))
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			theta := u * 2.0 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)

			lx := rx * sinP * cosT
			ly := ry * cosP
			lz := rz * sinP * sinT

			nx := sinP * cosT / rx
			ny := cosP / ry
			nz := sinP * sinT / rz

			p := mbdbAdd(center, rot(lx, ly, lz))
			n := mbdbNormalize(rot(nx, ny, nz))
			m.addVert(p, n, float32(u), float32(v))
		}
	}

	for j := 0; j < vSegs; j++ {
		r0 := baseIdx + uint32(j*stride)
		r1 := baseIdx + uint32((j+1)*stride)
		for i := 0; i < uSegs; i++ {
			a := r0 + uint32(i)
			b := r0 + uint32(i+1)
			c := r1 + uint32(i+1)
			d := r1 + uint32(i)
			m.addQuad(a, b, c, d)
		}
	}
}

func mbdbAddWaterDisc(m *mbdbMesh, y, radius float64, radialSegs, ringSegs int, rippleAmp, rippleFreq, phase float64) {
	if radialSegs < 8 || ringSegs < 2 || radius <= 0 {
		return
	}
	// Center vertex.
	centerY := y + rippleAmp*math.Cos(phase)
	centerIdx := m.addVert(math3d.Vec3{Y: float32(centerY)}, math3d.Vec3{Y: 1}, 0.5, 0.5)

	stride := radialSegs + 1
	ringBase := uint32(len(m.pos))

	for rIdx := 1; rIdx <= ringSegs; rIdx++ {
		frac := float64(rIdx) / float64(ringSegs)
		r := radius * frac
		// Dampen ripples smoothly toward the basin edge.
		env := 1.0 - frac*frac
		arg := frac*rippleFreq*2.0*math.Pi + phase
		dy := rippleAmp * env * math.Cos(arg)
		// Radial slope dy/dr for analytical rippled normal.
		dydr := rippleAmp * ((-2.0*frac/radius)*math.Cos(arg) - env*(rippleFreq*2.0*math.Pi/radius)*math.Sin(arg))

		for s := 0; s <= radialSegs; s++ {
			theta := float64(s) * 2.0 * math.Pi / float64(radialSegs)
			ct, st := math.Cos(theta), math.Sin(theta)
			px := r * ct
			pz := r * st
			nrm := mbdbNormalize(math3d.Vec3{
				X: float32(-dydr * ct),
				Y: 1.0,
				Z: float32(-dydr * st),
			})
			m.addVert(
				math3d.Vec3{X: float32(px), Y: float32(y + dy), Z: float32(pz)},
				nrm,
				float32(0.5+0.5*frac*ct), float32(0.5+0.5*frac*st),
			)
		}
	}

	// Inner fan from center to first ring.
	for s := 0; s < radialSegs; s++ {
		m.addTri(centerIdx, ringBase+uint32(s+1), ringBase+uint32(s))
	}
	// Concentric quads for outer rings.
	for rIdx := 0; rIdx < ringSegs-1; rIdx++ {
		r0 := ringBase + uint32(rIdx*stride)
		r1 := ringBase + uint32((rIdx+1)*stride)
		for s := 0; s < radialSegs; s++ {
			a := r0 + uint32(s)
			b := r0 + uint32(s+1)
			c := r1 + uint32(s+1)
			d := r1 + uint32(s)
			m.addQuad(a, b, c, d)
		}
	}
}

func mbdbAddLotusPetalRing(petalMesh, ribMesh *mbdbMesh, count int, yBase, yTip, rInner, rOuter, angleOffset float64) {
	petalWidth := (rOuter - rInner) * 0.42
	petalThick := (yTip - yBase) * 0.14
	for i := 0; i < count; i++ {
		ang := angleOffset + float64(i)*2.0*math.Pi/float64(count)
		ca, sa := math.Cos(ang), math.Sin(ang)
		midR := (rInner + rOuter) * 0.52
		midY := (yBase + yTip) * 0.50
		pitch := math.Atan2(yTip-yBase, rOuter-rInner)

		// Sculpted cupped lotus petal lobe.
		mbdbAddEllipsoid(petalMesh,
			math3d.Vec3{X: float32(ca * midR), Y: float32(midY), Z: float32(sa * midR)},
			(rOuter-rInner)*0.56, petalThick, petalWidth,
			ang, pitch, 10, 6,
		)

		// Raised gilded central midrib along each lotus petal.
		ribPts := []math3d.Vec3{
			{X: float32(ca * rInner), Y: float32(yBase + petalThick*0.4), Z: float32(sa * rInner)},
			{X: float32(ca * midR), Y: float32(midY + petalThick*0.7), Z: float32(sa * midR)},
			{X: float32(ca * rOuter * 0.96), Y: float32(yTip + petalThick*0.3), Z: float32(sa * rOuter * 0.96)},
		}
		ribRad := []float64{petalThick * 0.42, petalThick * 0.36, petalThick * 0.16}
		mbdbAddTube(ribMesh, ribPts, ribRad, 6, true, true)
	}
}

func mbdbAddSongbird(m *mbdbMesh, perch math3d.Vec3, yaw, scale float64) {
	if scale <= 0 {
		return
	}
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	local := func(x, y, z float64) math3d.Vec3 {
		lx := x * scale
		ly := y * scale
		lz := z * scale
		return math3d.Vec3{
			X: perch.X + float32(lx*cy+lz*sy),
			Y: perch.Y + float32(ly),
			Z: perch.Z + float32(-lx*sy+lz*cy),
		}
	}

	// Legs gripping the rim.
	for _, side := range []float64{-0.16, 0.16} {
		legPts := []math3d.Vec3{
			local(-0.04, 0.0, side),
			local(0.02, 0.28, side),
		}
		mbdbAddTube(m, legPts, []float64{0.032 * scale, 0.038 * scale}, 6, true, true)
	}

	// Plump songbird torso tilted slightly upward.
	mbdbAddEllipsoid(m, local(0.02, 0.48, 0.0), 0.46*scale, 0.28*scale, 0.26*scale, yaw, 0.26, 12, 8)

	// Folded left and right wings.
	for _, side := range []float64{-0.22, 0.22} {
		mbdbAddEllipsoid(m, local(-0.05, 0.50, side), 0.34*scale, 0.14*scale, 0.09*scale, yaw, 0.18, 10, 6)
	}

	// Rounded head.
	mbdbAddEllipsoid(m, local(0.42, 0.74, 0.0), 0.22*scale, 0.21*scale, 0.20*scale, yaw, 0.0, 10, 8)

	// Tapered beak pointing forward.
	beakPts := []math3d.Vec3{
		local(0.58, 0.74, 0.0),
		local(0.84, 0.70, 0.0),
	}
	mbdbAddTube(m, beakPts, []float64{0.075 * scale, 0.012 * scale}, 6, true, true)

	// Fanned tail feathers angled downward behind the rim.
	tailPts := []math3d.Vec3{
		local(-0.34, 0.42, 0.0),
		local(-0.68, 0.28, 0.0),
		local(-0.92, 0.20, 0.0),
	}
	mbdbAddTube(m, tailPts, []float64{0.11 * scale, 0.08 * scale, 0.035 * scale}, 6, true, true)
}

// -----------------------------------------------------------------------------
// GLB Output & Math Helpers
// -----------------------------------------------------------------------------

func mbdbWriteGLB(outPath string, opts mbdbOptions) (mbdbReport, error) {
	built, rep, err := mbdbBuild(opts)
	if err != nil {
		return mbdbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbdbReport{}, fmt.Errorf("gen mesh birdbath: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbdbReport{}, err
	}
	if err := mbdbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbdbReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mbdbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbirdbath-*.tmp")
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

func mbdbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mbdbAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mbdbSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mbdbScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mbdbDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mbdbCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mbdbLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mbdbNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mbdbLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
