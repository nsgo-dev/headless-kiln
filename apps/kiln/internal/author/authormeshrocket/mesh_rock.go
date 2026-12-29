package authormeshrocket

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mrckDefaultStyle     = "boulder"
	mrckDefaultRadius    = 1.0
	mrckDefaultScaleY    = 0.75
	mrckDefaultDetail    = 3
	mrckDefaultRoughness = 0.35
	mrckDefaultMoss      = 0.0
	mrckDefaultColor     = "#7a7670"
	mrckDefaultMossColor = "#4a6b3a"
	mrckDefaultCount     = 5
	mrckDefaultSeed      = int64(1)

	mrckMinDetail = 1
	mrckMaxDetail = 5
	mrckMinCount  = 1
	mrckMaxCount  = 24
)

// MeshRockOptions configures BuildMeshRock and WriteMeshRockGLB.
type MeshRockOptions struct {
	Style        string
	Radius       float64
	ScaleY       float64
	Detail       int
	Roughness    float64
	FlatShade    bool
	FlatShadeSet bool
	Moss         float64
	Color        string
	MossColor    string
	Count        int
	Seed         int64
}

// DefaultMeshRockOptions returns the default procedural rock generator options.
func DefaultMeshRockOptions() MeshRockOptions {
	return MeshRockOptions{
		Style:     mrckDefaultStyle,
		Radius:    mrckDefaultRadius,
		ScaleY:    mrckDefaultScaleY,
		Detail:    mrckDefaultDetail,
		Roughness: mrckDefaultRoughness,
		FlatShade: false,
		Moss:      mrckDefaultMoss,
		Color:     mrckDefaultColor,
		MossColor: mrckDefaultMossColor,
		Count:     mrckDefaultCount,
		Seed:      mrckDefaultSeed,
	}
}

// MeshRockReport summarizes a BuildMeshRock or WriteMeshRockGLB run.
type MeshRockReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Radius    float64    `json:"radius"`
	Detail    int        `json:"detail"`
	Seed      int64      `json:"seed"`
	FlatShade bool       `json:"flatShade"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrckNormalizedOpts struct {
	style           string
	radius          float64
	scaleY          float64
	detail          int
	roughness       float64
	flatShade       bool
	moss            float64
	colorLinear     [3]float64
	mossColorLinear [3]float64
	count           int
	seed            int64
}

func mrckNormalizeOptions(opts MeshRockOptions) (mrckNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mrckDefaultStyle
	}
	switch style {
	case "boulder", "cliff", "crystal", "stalagmite", "lowpoly":
	default:
		return mrckNormalizedOpts{}, fmt.Errorf("gen mesh rock: unsupported style %q (want boulder, cliff, crystal, stalagmite, or lowpoly)", opts.Style)
	}

	if !mrckIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mrckNormalizedOpts{}, fmt.Errorf("gen mesh rock: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mrckIsFinite(opts.ScaleY) || opts.ScaleY <= 0 {
		return mrckNormalizedOpts{}, fmt.Errorf("gen mesh rock: scale-y must be finite and > 0, got %v", opts.ScaleY)
	}
	if opts.Detail < mrckMinDetail || opts.Detail > mrckMaxDetail {
		return mrckNormalizedOpts{}, fmt.Errorf("gen mesh rock: detail must be in [%d, %d], got %d", mrckMinDetail, mrckMaxDetail, opts.Detail)
	}
	if !mrckIsFinite(opts.Roughness) || opts.Roughness < 0 || opts.Roughness > 1 {
		return mrckNormalizedOpts{}, fmt.Errorf("gen mesh rock: roughness must be in [0, 1], got %v", opts.Roughness)
	}
	if !mrckIsFinite(opts.Moss) || opts.Moss < 0 || opts.Moss > 1 {
		return mrckNormalizedOpts{}, fmt.Errorf("gen mesh rock: moss must be in [0, 1], got %v", opts.Moss)
	}

	hexColor := strings.TrimSpace(opts.Color)
	if hexColor == "" {
		hexColor = mrckDefaultColor
	}
	colorLinear, err := mrckParseHexRGBLinear(hexColor)
	if err != nil {
		return mrckNormalizedOpts{}, diag.Usagef("-base-color: %v", err)
	}

	hexMoss := strings.TrimSpace(opts.MossColor)
	if hexMoss == "" {
		hexMoss = mrckDefaultMossColor
	}
	mossColorLinear, err := mrckParseHexRGBLinear(hexMoss)
	if err != nil {
		return mrckNormalizedOpts{}, diag.Usagef("-moss-color: %v", err)
	}

	count := opts.Count
	if count == 0 {
		count = mrckDefaultCount
	}
	if count < mrckMinCount || count > mrckMaxCount {
		return mrckNormalizedOpts{}, fmt.Errorf("gen mesh rock: count must be in [%d, %d], got %d", mrckMinCount, mrckMaxCount, count)
	}

	flatShade := opts.FlatShade
	if !opts.FlatShadeSet && (style == "lowpoly" || style == "crystal") {
		flatShade = true
	}

	return mrckNormalizedOpts{
		style:           style,
		radius:          opts.Radius,
		scaleY:          opts.ScaleY,
		detail:          opts.Detail,
		roughness:       opts.Roughness,
		flatShade:       flatShade,
		moss:            opts.Moss,
		colorLinear:     colorLinear,
		mossColorLinear: mossColorLinear,
		count:           count,
		seed:            opts.Seed,
	}, nil
}

type mrckVec3 struct {
	x, y, z float64
}

func (v mrckVec3) Add(o mrckVec3) mrckVec3 { return mrckVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mrckVec3) Sub(o mrckVec3) mrckVec3 { return mrckVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mrckVec3) Scale(s float64) mrckVec3 { return mrckVec3{v.x * s, v.y * s, v.z * s} }

func (v mrckVec3) Dot(o mrckVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mrckVec3) Cross(o mrckVec3) mrckVec3 {
	return mrckVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mrckVec3) Length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mrckVec3) Normalized() mrckVec3 {
	l := v.Length()
	if l <= 1e-12 {
		return mrckVec3{0, 1, 0}
	}
	return mrckVec3{v.x / l, v.y / l, v.z / l}
}

type mrckTri [3]int

type mrckPlane struct {
	normal mrckVec3
	dist   float64
}

// BuildMeshRock constructs a deterministic procedural rock scene model according to opts.
func BuildMeshRock(opts MeshRockOptions) (*scenemodel.Built, MeshRockReport, error) {
	cfg, err := mrckNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRockReport{}, err
	}

	var verts []mrckVec3
	var tris []mrckTri

	switch cfg.style {
	case "boulder":
		verts, tris = mrckBuildBoulder(cfg)
	case "cliff":
		verts, tris = mrckBuildCliff(cfg)
	case "crystal":
		verts, tris = mrckBuildCrystal(cfg)
	case "stalagmite":
		verts, tris = mrckBuildStalagmite(cfg)
	case "lowpoly":
		verts, tris = mrckBuildLowpoly(cfg)
	}

	// Center horizontally in XZ and ground cleanly at Y = 0.
	mrckCenterAndGround(verts)

	positions, normals, uvs, indices := mrckFinalizeGeometry(verts, tris, cfg.flatShade)

	var vcolors []math3d.Vec4
	if cfg.moss > 0 {
		vcolors = make([]math3d.Vec4, len(positions))
		for i, n := range normals {
			up := math.Max(0, float64(n.Y))
			t := mrckClamp(math.Pow(up, 1.5)*cfg.moss, 0, 1)
			r := cfg.colorLinear[0]*(1-t) + cfg.mossColorLinear[0]*t
			g := cfg.colorLinear[1]*(1-t) + cfg.mossColorLinear[1]*t
			b := cfg.colorLinear[2]*(1-t) + cfg.mossColorLinear[2]*t
			vcolors[i] = math3d.Vec4{X: float32(r), Y: float32(g), Z: float32(b), W: 1.0}
		}
	}

	bMin, bMax := mrckComputeBounds(positions)

	matColor := math3d.Vec4{
		X: float32(cfg.colorLinear[0]),
		Y: float32(cfg.colorLinear[1]),
		Z: float32(cfg.colorLinear[2]),
		W: 1.0,
	}
	if cfg.moss > 0 {
		// Vertex colors carry the full rock-to-moss linear albedo.
		matColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}

	matRoughness := float32(0.88)
	if cfg.style == "crystal" {
		matRoughness = 0.25
	}

	mat := scenemodel.Material{
		Name:      "rock_" + cfg.style,
		BaseColor: matColor,
		Roughness: matRoughness,
		Metallic:  0.0,
		AlphaMode: render3d.AlphaOpaque,
	}

	mesh := sceneuvupright.Mesh(render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: vcolors,
	})

	part := scenemodel.Part{
		Mesh:         mesh,
		VertexColors: slices.Clone(mesh.LinearColors),
		MeshID:       0,
		MaterialID:   0,
		Material:     mat,
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("rock")
	if err := root.AddChild(node); err != nil {
		return nil, MeshRockReport{}, fmt.Errorf("gen mesh rock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"rock": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "rock",
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	rep := MeshRockReport{
		Style:     cfg.style,
		Radius:    cfg.radius,
		Detail:    cfg.detail,
		Seed:      cfg.seed,
		FlatShade: cfg.flatShade,
		Vertices:  len(mesh.Positions),
		Triangles: len(indices) / 3,
		BoundsMin: mrckCleanVec3(bMin),
		BoundsMax: mrckCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshRockGLB generates a procedural rock mesh and writes it atomically to outPath.
func WriteMeshRockGLB(outPath string, opts MeshRockOptions) (MeshRockReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRockReport{}, errors.New("gen mesh rock: output path is required")
	}

	built, rep, err := BuildMeshRock(opts)
	if err != nil {
		return MeshRockReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRockReport{}, fmt.Errorf("gen mesh rock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRockReport{}, fmt.Errorf("gen mesh rock: mkdir: %w", err)
	}
	if err := mrckWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRockReport{}, fmt.Errorf("gen mesh rock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style builders ---

func mrckBuildBoulder(cfg mrckNormalizedOpts) ([]mrckVec3, []mrckTri) {
	verts, tris := mrckBuildIcosphere(cfg.detail)
	rng := mrckNewRNG(cfg.seed)
	planes := mrckGenerateVoronoiPlanes(rng, 14, 0.72, 0.96)

	// Mild organic elongation in X/Z so boulders aren't perfectly circular.
	aspectX := 0.88 + rng.Float64()*0.30
	aspectZ := 0.88 + rng.Float64()*0.30
	rotY := rng.Float64() * 2.0 * math.Pi
	cosR, sinR := math.Cos(rotY), math.Sin(rotY)

	for i, dir := range verts {
		p := dir

		// Apply soft Voronoi planar chipping.
		if cfg.roughness > 0 {
			p = mrckApplyVoronoiChipping(p, planes, 0.55*cfg.roughness)
		}

		// Multi-octave FBM micro-relief and broad boulder undulation.
		broad := mrckFBM3(dir.x*1.6, dir.y*1.6, dir.z*1.6, cfg.seed, 3)
		micro := mrckFBM3(dir.x*4.2+13.7, dir.y*4.2-7.1, dir.z*4.2+3.3, cfg.seed^0x51a7, 4)
		disp := 1.0 + cfg.roughness*(0.28*broad+0.12*micro)
		if disp < 0.35 {
			disp = 0.35
		}
		p = p.Scale(disp)

		// Slightly flatten the underside so the boulder rests naturally on the ground.
		if p.y < -0.35 {
			p.y = -0.35 + (p.y+0.35)*0.32
		}

		// Apply aspect ratio, rotation, and scale.
		px := p.x * aspectX
		pz := p.z * aspectZ
		rx := px*cosR - pz*sinR
		rz := px*sinR + pz*cosR
		verts[i] = mrckVec3{
			x: rx * cfg.radius,
			y: p.y * cfg.radius * cfg.scaleY,
			z: rz * cfg.radius,
		}
	}
	return verts, tris
}

func mrckBuildCliff(cfg mrckNormalizedOpts) ([]mrckVec3, []mrckTri) {
	verts, tris := mrckBuildIcosphere(cfg.detail)
	rng := mrckNewRNG(cfg.seed)

	// Steep vertical fracture planes plus a couple of diagonal cleavage planes.
	planes := mrckGenerateCliffPlanes(rng, 12)
	strataFreq := 4.5 + rng.Float64()*3.0
	strataPhase := rng.Float64() * 2.0 * math.Pi
	aspectX := 1.15 + rng.Float64()*0.35
	aspectZ := 0.72 + rng.Float64()*0.25
	rotY := rng.Float64() * 2.0 * math.Pi
	cosR, sinR := math.Cos(rotY), math.Sin(rotY)

	for i, dir := range verts {
		p := dir

		// Angular cleavage cuts.
		p = mrckApplyVoronoiChipping(p, planes, 0.35+0.55*cfg.roughness)

		// Horizontal sedimentary strata stepping.
		yCoord := p.y*strataFreq + strataPhase
		stair := math.Floor(yCoord) + mrckSmoothstep(0.15, 0.85, yCoord-math.Floor(yCoord))
		strataWave := math.Sin(stair * math.Pi)
		ridge := mrckRidgedFBM3(dir.x*2.4+5.1, dir.y*3.2-2.3, dir.z*2.4+9.7, cfg.seed^0x2c91, 4)

		horizScale := 1.0 + cfg.roughness*(0.22*strataWave+0.28*(ridge-0.5))
		if horizScale < 0.4 {
			horizScale = 0.4
		}
		p.x *= horizScale
		p.z *= horizScale

		// Flatten top ledge slightly and flatten bottom base strongly.
		if p.y > 0.65 {
			p.y = 0.65 + (p.y-0.65)*0.40
		}
		if p.y < -0.55 {
			p.y = -0.55 + (p.y+0.55)*0.20
		}

		px := p.x * aspectX
		pz := p.z * aspectZ
		rx := px*cosR - pz*sinR
		rz := px*sinR + pz*cosR
		verts[i] = mrckVec3{
			x: rx * cfg.radius,
			y: p.y * cfg.radius * cfg.scaleY,
			z: rz * cfg.radius,
		}
	}
	return verts, tris
}

func mrckBuildLowpoly(cfg mrckNormalizedOpts) ([]mrckVec3, []mrckTri) {
	verts, tris := mrckBuildIcosphere(cfg.detail)
	rng := mrckNewRNG(cfg.seed)

	// Bold, crisp Voronoi planar cuts that define clean indie-game facets.
	planes := mrckGenerateVoronoiPlanes(rng, 10, 0.64, 0.90)
	aspectX := 0.85 + rng.Float64()*0.35
	aspectZ := 0.85 + rng.Float64()*0.35
	rotY := rng.Float64() * 2.0 * math.Pi
	cosR, sinR := math.Cos(rotY), math.Sin(rotY)

	for i, dir := range verts {
		p := dir

		// Strong planar clipping for unmistakable faceted silhouette.
		strength := 0.45 + 0.55*cfg.roughness
		p = mrckApplyVoronoiChipping(p, planes, strength)

		// Low-frequency angular offset without noisy high-frequency clutter.
		macro := mrckFBM3(dir.x*1.3, dir.y*1.3, dir.z*1.3, cfg.seed^0x71b3, 2)
		disp := 1.0 + cfg.roughness*0.22*macro
		if disp < 0.4 {
			disp = 0.4
		}
		p = p.Scale(disp)

		// Clean flat base cut.
		if p.y < -0.45 {
			p.y = -0.45 + (p.y+0.45)*0.15
		}

		px := p.x * aspectX
		pz := p.z * aspectZ
		rx := px*cosR - pz*sinR
		rz := px*sinR + pz*cosR
		verts[i] = mrckVec3{
			x: rx * cfg.radius,
			y: p.y * cfg.radius * cfg.scaleY,
			z: rz * cfg.radius,
		}
	}
	return verts, tris
}

func mrckBuildStalagmite(cfg mrckNormalizedOpts) ([]mrckVec3, []mrckTri) {
	verts, tris := mrckBuildIcosphere(cfg.detail)
	rng := mrckNewRNG(cfg.seed)

	ringFreq := 18.0 + rng.Float64()*10.0
	ringPhase := rng.Float64() * 2.0 * math.Pi
	// Stalagmites are naturally taller than wide; ScaleY still scales the overall height.
	spireHeight := cfg.radius * cfg.scaleY * 2.6
	leanX := (rng.Float64()*2.0 - 1.0) * 0.14 * cfg.radius
	leanZ := (rng.Float64()*2.0 - 1.0) * 0.14 * cfg.radius

	for i, dir := range verts {
		// Normalize vertical parameter t in [0, 1] from bottom pole to top pole.
		t := mrckClamp((dir.y+1.0)*0.5, 0.0, 1.0)

		// Tapered cave spire profile: wide flared base, narrow rounded tip.
		baseFlare := 0.25 * math.Exp(-t*6.0)
		taper := math.Pow(1.0-0.86*math.Pow(t, 0.78), 1.0) + baseFlare

		// Horizontal drip-ribbed calcium carbonate rings.
		ringNoise := mrckFBM3(dir.x*2.0, t*4.5, dir.z*2.0, cfg.seed^0x4d2f, 3)
		dripRibs := math.Sin(t*ringFreq+ringPhase+ringNoise*1.8) * (0.04 + 0.12*cfg.roughness)
		fluting := mrckRidgedFBM3(dir.x*3.5, t*2.0, dir.z*3.5, cfg.seed^0x9e11, 3) - 0.5

		radialMult := taper * (1.0 + dripRibs + cfg.roughness*0.24*fluting)
		if radialMult < 0.08 {
			radialMult = 0.08
		}

		// Unit horizontal direction from icosphere vertex.
		horizLen := math.Hypot(dir.x, dir.z)
		hx, hz := dir.x, dir.z
		if horizLen > 1e-9 {
			// Preserve spherical pole convergence smoothly while applying spire radius.
			poleFade := math.Sin(t * math.Pi)
			if t < 0.05 {
				poleFade = t / 0.05
			} else if t > 0.95 {
				poleFade = (1.0 - t) / 0.05
			}
			r := cfg.radius * 0.55 * radialMult * math.Pow(poleFade, 0.35)
			hx = (dir.x / horizLen) * r
			hz = (dir.z / horizLen) * r
		}

		// Slight organic lean toward the tip.
		yPos := t * spireHeight
		if t < 0.08 {
			yPos *= 0.25
		}
		verts[i] = mrckVec3{
			x: hx + leanX*t*t,
			y: yPos,
			z: hz + leanZ*t*t,
		}
	}
	return verts, tris
}

func mrckBuildCrystal(cfg mrckNormalizedOpts) ([]mrckVec3, []mrckTri) {
	rng := mrckNewRNG(cfg.seed)

	// 1. Rocky base mound (uses cfg.detail so higher detail increases triangle count).
	baseVerts, baseTris := mrckBuildIcosphere(cfg.detail)
	basePlanes := mrckGenerateVoronoiPlanes(rng, 10, 0.72, 0.94)
	for i, dir := range baseVerts {
		p := mrckApplyVoronoiChipping(dir, basePlanes, 0.35+0.4*cfg.roughness)
		n := mrckFBM3(dir.x*2.2, dir.y*2.2, dir.z*2.2, cfg.seed^0x3a71, 3)
		p = p.Scale(1.0 + cfg.roughness*0.20*n)
		if p.y < -0.3 {
			p.y = -0.3 + (p.y+0.3)*0.2
		}
		baseVerts[i] = mrckVec3{
			x: p.x * cfg.radius * 0.78,
			y: (p.y*0.32 + 0.22) * cfg.radius * cfg.scaleY,
			z: p.z * cfg.radius * 0.78,
		}
	}

	verts := make([]mrckVec3, 0, len(baseVerts)+cfg.count*32)
	tris := make([]mrckTri, 0, len(baseTris)+cfg.count*48)
	verts = append(verts, baseVerts...)
	tris = append(tris, baseTris...)

	// 2. Cluster of pointed hexagonal crystal prisms radiating from the rocky base.
	shaftRings := cfg.detail
	for c := 0; c < cfg.count; c++ {
		var tilt, azimuth, height, prismRadius, offsetR float64
		if c == 0 {
			// Primary central crystal spire.
			tilt = rng.Float64() * 0.14
			azimuth = rng.Float64() * 2.0 * math.Pi
			height = cfg.radius * cfg.scaleY * (1.55 + rng.Float64()*0.35)
			prismRadius = cfg.radius * (0.20 + rng.Float64()*0.06)
			offsetR = cfg.radius * 0.06 * rng.Float64()
		} else {
			sector := (2.0 * math.Pi) / float64(cfg.count-1)
			azimuth = float64(c-1)*sector + (rng.Float64()-0.5)*sector*0.45
			tilt = 0.28 + rng.Float64()*0.52
			height = cfg.radius * cfg.scaleY * (0.80 + rng.Float64()*0.65)
			prismRadius = cfg.radius * (0.12 + rng.Float64()*0.08)
			offsetR = cfg.radius * (0.14 + rng.Float64()*0.20)
		}

		// Local orthonormal basis for the tilted crystal axis.
		axis := mrckVec3{
			x: math.Sin(tilt) * math.Cos(azimuth),
			y: math.Cos(tilt),
			z: math.Sin(tilt) * math.Sin(azimuth),
		}.Normalized()

		ref := mrckVec3{0, 1, 0}
		if math.Abs(axis.Dot(ref)) > 0.95 {
			ref = mrckVec3{1, 0, 0}
		}
		tangent := ref.Cross(axis).Normalized()
		bitangent := axis.Cross(tangent).Normalized()

		spin := rng.Float64() * 2.0 * math.Pi
		origin := mrckVec3{
			x: math.Cos(azimuth) * offsetR,
			y: cfg.radius * cfg.scaleY * 0.08,
			z: math.Sin(azimuth) * offsetR,
		}

		// Slight organic asymmetry across the 6 hexagonal sides.
		var sideScale [6]float64
		for s := 0; s < 6; s++ {
			sideScale[s] = 1.0 + (rng.Float64()*2.0-1.0)*0.14*cfg.roughness
		}

		shaftHeight := height * (0.72 + rng.Float64()*0.10)
		mrckAppendHexCrystal(&verts, &tris, origin, axis, tangent, bitangent, prismRadius, shaftHeight, height, spin, sideScale, shaftRings)
	}

	return verts, tris
}

func mrckAppendHexCrystal(
	verts *[]mrckVec3,
	tris *[]mrckTri,
	origin, axis, tangent, bitangent mrckVec3,
	radius, shaftHeight, totalHeight, spin float64,
	sideScale [6]float64,
	shaftRings int,
) {
	const sides = 6
	baseIdx := len(*verts)

	// Bottom center vertex.
	*verts = append(*verts, origin)

	// Shaft rings from bottom (r=0) to shoulder (r=shaftRings).
	for r := 0; r <= shaftRings; r++ {
		frac := float64(r) / float64(shaftRings)
		h := frac * shaftHeight
		// Slight taper toward shoulder for natural quartz silhouette.
		ringRadius := radius * (1.0 - 0.08*frac)
		for s := 0; s < sides; s++ {
			ang := spin + float64(s)*(2.0*math.Pi/sides)
			sr := ringRadius * sideScale[s]
			local := tangent.Scale(math.Cos(ang) * sr).Add(bitangent.Scale(math.Sin(ang) * sr))
			*verts = append(*verts, origin.Add(axis.Scale(h)).Add(local))
		}
	}

	// Apex tip vertex.
	tipIdx := len(*verts)
	*verts = append(*verts, origin.Add(axis.Scale(totalHeight)))

	// Bottom cap (outward normal points along -axis).
	ring0 := baseIdx + 1
	for s := 0; s < sides; s++ {
		next := (s + 1) % sides
		*tris = append(*tris, mrckTri{baseIdx, ring0 + next, ring0 + s})
	}

	// Shaft quads (outward CCW around +axis).
	for r := 0; r < shaftRings; r++ {
		curr := ring0 + r*sides
		above := curr + sides
		for s := 0; s < sides; s++ {
			next := (s + 1) % sides
			*tris = append(*tris,
				mrckTri{curr + s, above + next, above + s},
				mrckTri{curr + s, curr + next, above + next},
			)
		}
	}

	// Pointed pyramidal termination cap.
	topRing := ring0 + shaftRings*sides
	for s := 0; s < sides; s++ {
		next := (s + 1) % sides
		*tris = append(*tris, mrckTri{topRing + s, topRing + next, tipIdx})
	}
}

// --- Icosphere ---

func mrckBuildIcosphere(detail int) ([]mrckVec3, []mrckTri) {
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	raw := []mrckVec3{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	verts := make([]mrckVec3, len(raw))
	for i, v := range raw {
		verts[i] = v.Normalized()
	}

	tris := []mrckTri{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}

	// Ensure outward CCW winding on base icosahedron.
	for i, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		n := b.Sub(a).Cross(c.Sub(a))
		cent := a.Add(b).Add(c)
		if n.Dot(cent) < 0 {
			tris[i] = mrckTri{t[0], t[2], t[1]}
		}
	}

	type edgeKey struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	for step := 0; step < detail; step++ {
		edgeMid := make(map[edgeKey]int, len(tris)*3/2)
		nextTris := make([]mrckTri, 0, len(tris)*4)

		midpoint := func(i, j int) int {
			if i > j {
				i, j = j, i
			}
			k := edgeKey{i, j}
			if idx, ok := edgeMid[k]; ok {
				return idx
			}
			m := verts[i].Add(verts[j]).Scale(0.5).Normalized()
			idx := len(verts)
			verts = append(verts, m)
			edgeMid[k] = idx
			return idx
		}

		for _, t := range tris {
			a, b, c := t[0], t[1], t[2]
			ab := midpoint(a, b)
			bc := midpoint(b, c)
			ca := midpoint(c, a)
			nextTris = append(nextTris,
				mrckTri{a, ab, ca},
				mrckTri{b, bc, ab},
				mrckTri{c, ca, bc},
				mrckTri{ab, bc, ca},
			)
		}
		tris = nextTris
	}

	return verts, tris
}

// --- Voronoi planar fracture chipping ---

func mrckGenerateVoronoiPlanes(rng *mrckRNG, count int, minDist, maxDist float64) []mrckPlane {
	planes := make([]mrckPlane, count)
	goldenAngle := math.Pi * (3.0 - math.Sqrt(5.0))
	for i := 0; i < count; i++ {
		y := 1.0 - (float64(i)+0.5)*(2.0/float64(count))
		r := math.Sqrt(math.Max(0, 1.0-y*y))
		theta := goldenAngle*float64(i) + rng.Float64()*0.8
		jitter := mrckVec3{
			x: (rng.Float64()*2.0 - 1.0) * 0.25,
			y: (rng.Float64()*2.0 - 1.0) * 0.25,
			z: (rng.Float64()*2.0 - 1.0) * 0.25,
		}
		n := mrckVec3{
			x: math.Cos(theta) * r,
			y: y,
			z: math.Sin(theta) * r,
		}.Add(jitter).Normalized()
		d := minDist + rng.Float64()*(maxDist-minDist)
		planes[i] = mrckPlane{normal: n, dist: d}
	}
	return planes
}

func mrckGenerateCliffPlanes(rng *mrckRNG, count int) []mrckPlane {
	planes := make([]mrckPlane, count)
	for i := 0; i < count; i++ {
		ang := (float64(i) + rng.Float64()*0.6) * (2.0 * math.Pi / float64(count))
		// Predominantly steep side fracture faces with mild tilt.
		yTilt := (rng.Float64()*2.0 - 1.0) * 0.35
		n := mrckVec3{
			x: math.Cos(ang),
			y: yTilt,
			z: math.Sin(ang),
		}.Normalized()
		d := 0.70 + rng.Float64()*0.25
		planes[i] = mrckPlane{normal: n, dist: d}
	}
	return planes
}

func mrckApplyVoronoiChipping(p mrckVec3, planes []mrckPlane, strength float64) mrckVec3 {
	if strength <= 0 || len(planes) == 0 {
		return p
	}
	out := p
	for _, pl := range planes {
		excess := out.Dot(pl.normal) - pl.dist
		if excess > 0 {
			out = out.Sub(pl.normal.Scale(excess * strength))
		}
	}
	return out
}

// --- Geometry finalization ---

func mrckCenterAndGround(verts []mrckVec3) {
	if len(verts) == 0 {
		return
	}
	minX, maxX := verts[0].x, verts[0].x
	minY := verts[0].y
	minZ, maxZ := verts[0].z, verts[0].z
	for _, v := range verts[1:] {
		if v.x < minX {
			minX = v.x
		}
		if v.x > maxX {
			maxX = v.x
		}
		if v.y < minY {
			minY = v.y
		}
		if v.z < minZ {
			minZ = v.z
		}
		if v.z > maxZ {
			maxZ = v.z
		}
	}
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	for i := range verts {
		verts[i].x -= cx
		verts[i].y -= minY
		verts[i].z -= cz
	}
}

func mrckFinalizeGeometry(verts []mrckVec3, tris []mrckTri, flatShade bool) ([]math3d.Vec3, []math3d.Vec3, []math3d.Vec2, []uint32) {
	// Compute vertical center for spherical UV projection.
	var maxY float64
	for _, v := range verts {
		if v.y > maxY {
			maxY = v.y
		}
	}
	centerY := maxY * 0.5

	if flatShade {
		nVerts := len(tris) * 3
		positions := make([]math3d.Vec3, 0, nVerts)
		normals := make([]math3d.Vec3, 0, nVerts)
		uvs := make([]math3d.Vec2, 0, nVerts)
		indices := make([]uint32, 0, nVerts)

		for _, t := range tris {
			a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
			fn := b.Sub(a).Cross(c.Sub(a)).Normalized()
			base := uint32(len(positions))
			for _, v := range [3]mrckVec3{a, b, c} {
				positions = append(positions, math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)})
				normals = append(normals, math3d.Vec3{X: float32(fn.x), Y: float32(fn.y), Z: float32(fn.z)})
				uvs = append(uvs, mrckSphericalUV(v, centerY))
			}
			indices = append(indices, base, base+1, base+2)
		}
		return positions, normals, uvs, indices
	}

	// Smooth shading: area-weighted vertex normals.
	accum := make([]mrckVec3, len(verts))
	for _, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		wn := b.Sub(a).Cross(c.Sub(a))
		accum[t[0]] = accum[t[0]].Add(wn)
		accum[t[1]] = accum[t[1]].Add(wn)
		accum[t[2]] = accum[t[2]].Add(wn)
	}

	positions := make([]math3d.Vec3, len(verts))
	normals := make([]math3d.Vec3, len(verts))
	uvs := make([]math3d.Vec2, len(verts))
	for i, v := range verts {
		positions[i] = math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
		n := accum[i].Normalized()
		normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
		uvs[i] = mrckSphericalUV(v, centerY)
	}

	indices := make([]uint32, 0, len(tris)*3)
	for _, t := range tris {
		indices = append(indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
	}
	return positions, normals, uvs, indices
}

func mrckSphericalUV(v mrckVec3, centerY float64) math3d.Vec2 {
	dx, dy, dz := v.x, v.y-centerY, v.z
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l <= 1e-12 {
		return math3d.Vec2{X: 0.5, Y: 0.5}
	}
	u := 0.5 + math.Atan2(dz, dx)/(2.0*math.Pi)
	vCoord := 0.5 - math.Asin(mrckClamp(dy/l, -1.0, 1.0))/math.Pi
	return math3d.Vec2{
		X: float32(mrckClamp(u, 0, 1)),
		Y: float32(mrckClamp(vCoord, 0, 1)),
	}
}

// --- Deterministic 3D noise & FBM ---

func mrckHash3(ix, iy, iz int64, seed int64) float64 {
	h := uint64(ix)*0x9e3779b185ebca87 ^
		uint64(iy)*0xc2b2ae3d27d4eb4f ^
		uint64(iz)*0x165667b19e3779f9 ^
		uint64(seed)*0x27d4eb2f165667c5
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11)/float64(1<<53)*2.0 - 1.0
}

func mrckValueNoise3(x, y, z float64, seed int64) float64 {
	ix := int64(math.Floor(x))
	iy := int64(math.Floor(y))
	iz := int64(math.Floor(z))
	fx := x - float64(ix)
	fy := y - float64(iy)
	fz := z - float64(iz)

	ux := mrckFade(fx)
	uy := mrckFade(fy)
	uz := mrckFade(fz)

	c000 := mrckHash3(ix, iy, iz, seed)
	c100 := mrckHash3(ix+1, iy, iz, seed)
	c010 := mrckHash3(ix, iy+1, iz, seed)
	c110 := mrckHash3(ix+1, iy+1, iz, seed)
	c001 := mrckHash3(ix, iy, iz+1, seed)
	c101 := mrckHash3(ix+1, iy, iz+1, seed)
	c011 := mrckHash3(ix, iy+1, iz+1, seed)
	c111 := mrckHash3(ix+1, iy+1, iz+1, seed)

	x00 := c000 + (c100-c000)*ux
	x10 := c010 + (c110-c010)*ux
	x01 := c001 + (c101-c001)*ux
	x11 := c011 + (c111-c011)*ux

	y0 := x00 + (x10-x00)*uy
	y1 := x01 + (x11-x01)*uy

	return y0 + (y1-y0)*uz
}

func mrckFBM3(x, y, z float64, seed int64, octaves int) float64 {
	var sum, norm float64
	amp := 1.0
	freq := 1.0
	for o := 0; o < octaves; o++ {
		sum += amp * mrckValueNoise3(x*freq, y*freq, z*freq, seed+int64(o)*1013)
		norm += amp
		amp *= 0.5
		freq *= 2.03
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func mrckRidgedFBM3(x, y, z float64, seed int64, octaves int) float64 {
	var sum, norm float64
	amp := 1.0
	freq := 1.0
	for o := 0; o < octaves; o++ {
		n := 1.0 - math.Abs(mrckValueNoise3(x*freq, y*freq, z*freq, seed+int64(o)*1301))
		sum += amp * n * n
		norm += amp
		amp *= 0.5
		freq *= 2.07
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func mrckFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func mrckSmoothstep(edge0, edge1, x float64) float64 {
	t := mrckClamp((x-edge0)/(edge1-edge0), 0.0, 1.0)
	return t * t * (3.0 - 2.0*t)
}

// --- PRNG & math utilities ---

type mrckRNG struct {
	state uint64
}

func mrckNewRNG(seed int64) *mrckRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrckRNG{state: s}
}

func (r *mrckRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrckRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mrckClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mrckIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrckComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(pos[0].X), float64(pos[0].Y), float64(pos[0].Z)}
	bMax := bMin
	for _, p := range pos[1:] {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	return bMin, bMax
}

func mrckCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrckCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrckCleanZero(v[0]), mrckCleanZero(v[1]), mrckCleanZero(v[2])}
}

func mrckParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mrckSRGBToLinear(float64(r) / 255.0),
		mrckSRGBToLinear(float64(g) / 255.0),
		mrckSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mrckSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mrckWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshrock-*.tmp")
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
