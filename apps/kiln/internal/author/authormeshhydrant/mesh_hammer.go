package authormeshhydrant

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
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
	mhmrDefaultStyle      = "warhammer"
	mhmrDefaultLength     = 0.95
	mhmrDefaultHeavyLen   = 1.35
	mhmrDefaultHeadSize   = 1.0
	mhmrDefaultHeadColor  = "#8a929a"
	mhmrDefaultShaftColor = "#6b4423"
	mhmrDefaultGripColor  = "#3b281c"
	mhmrDefaultSeed       = int64(1)

	mhmrMinHeadSize = 0.5
	mhmrMaxHeadSize = 2.0
)

// MeshHammerOptions configures BuildMeshHammer and WriteMeshHammerGLB.
type MeshHammerOptions struct {
	Style      string
	Length     float64 // 0 uses style default (0.95m, or 1.35m for maul/scifi)
	HeadSize   float64 // head scale multiplier in [0.5, 2.0]
	HeadColor  string
	ShaftColor string
	GripColor  string
	Seed       int64
}

// DefaultMeshHammerOptions returns the default procedural hammer generator options.
func DefaultMeshHammerOptions() MeshHammerOptions {
	return MeshHammerOptions{
		Style:      mhmrDefaultStyle,
		Length:     0,
		HeadSize:   mhmrDefaultHeadSize,
		HeadColor:  mhmrDefaultHeadColor,
		ShaftColor: mhmrDefaultShaftColor,
		GripColor:  mhmrDefaultGripColor,
		Seed:       mhmrDefaultSeed,
	}
}

// MeshHammerDefaultLength returns the default weapon length in meters for style.
func MeshHammerDefaultLength(style string) float64 {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "maul", "scifi":
		return mhmrDefaultHeavyLen
	default:
		return mhmrDefaultLength
	}
}

// MeshHammerReport summarizes a BuildMeshHammer or WriteMeshHammerGLB run.
type MeshHammerReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	HeadSize  float64    `json:"headSize"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhmrNormalizedOpts struct {
	style      string
	length     float64
	headSize   float64
	headColor  [3]float64
	shaftColor [3]float64
	gripColor  [3]float64
	seed       int64
}

func mhmrNormalizeOptions(opts MeshHammerOptions) (mhmrNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhmrDefaultStyle
	}
	switch style {
	case "warhammer", "maul", "mace", "sledge", "scifi":
	default:
		return mhmrNormalizedOpts{}, fmt.Errorf("gen mesh hammer: unsupported style %q (want warhammer, maul, mace, sledge, or scifi)", opts.Style)
	}

	length := opts.Length
	if length == 0 {
		length = MeshHammerDefaultLength(style)
	}
	if !mhmrIsFinite(length) || length <= 0 {
		return mhmrNormalizedOpts{}, fmt.Errorf("gen mesh hammer: length must be finite and > 0, got %v", opts.Length)
	}

	headSize := opts.HeadSize
	if headSize == 0 {
		headSize = mhmrDefaultHeadSize
	}
	if !mhmrIsFinite(headSize) || headSize < mhmrMinHeadSize || headSize > mhmrMaxHeadSize {
		return mhmrNormalizedOpts{}, fmt.Errorf("gen mesh hammer: head-size must be in [%.1f, %.1f], got %v", mhmrMinHeadSize, mhmrMaxHeadSize, opts.HeadSize)
	}

	rawHead := strings.TrimSpace(opts.HeadColor)
	if rawHead == "" {
		rawHead = mhmrDefaultHeadColor
	}
	headColor, err := mhmrParseHexRGBLinear(rawHead)
	if err != nil {
		return mhmrNormalizedOpts{}, diag.Usagef("-head-color: %v", err)
	}

	rawShaft := strings.TrimSpace(opts.ShaftColor)
	if rawShaft == "" {
		rawShaft = mhmrDefaultShaftColor
	}
	shaftColor, err := mhmrParseHexRGBLinear(rawShaft)
	if err != nil {
		return mhmrNormalizedOpts{}, diag.Usagef("-shaft-color: %v", err)
	}

	rawGrip := strings.TrimSpace(opts.GripColor)
	if rawGrip == "" {
		rawGrip = mhmrDefaultGripColor
	}
	gripColor, err := mhmrParseHexRGBLinear(rawGrip)
	if err != nil {
		return mhmrNormalizedOpts{}, diag.Usagef("-grip-color: %v", err)
	}

	return mhmrNormalizedOpts{
		style:      style,
		length:     length,
		headSize:   headSize,
		headColor:  headColor,
		shaftColor: shaftColor,
		gripColor:  gripColor,
		seed:       opts.Seed,
	}, nil
}

// BuildMeshHammer constructs a deterministic grip-centered procedural hammer or mace model.
func BuildMeshHammer(opts MeshHammerOptions) (*scenemodel.Built, MeshHammerReport, error) {
	cfg, err := mhmrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHammerReport{}, err
	}

	head := &mhmrSubmesh{}
	shaft := &mhmrSubmesh{}
	grip := &mhmrSubmesh{}
	accent := &mhmrSubmesh{}

	rng := mhmrNewRNG(cfg.seed)

	switch cfg.style {
	case "warhammer":
		mhmrBuildWarhammer(cfg, rng, head, shaft, grip)
	case "maul":
		mhmrBuildMaul(cfg, rng, head, shaft, grip, accent)
	case "mace":
		mhmrBuildMace(cfg, rng, head, shaft, grip)
	case "sledge":
		mhmrBuildSledge(cfg, rng, head, shaft, grip)
	case "scifi":
		mhmrBuildSciFi(cfg, rng, head, shaft, grip, accent)
	}

	headMetal := float32(0.88)
	headRough := float32(0.32)
	shaftMetal := float32(0.05)
	shaftRough := float32(0.72)
	gripMetal := float32(0.02)
	gripRough := float32(0.82)

	switch cfg.style {
	case "maul":
		headMetal = 0.90
		headRough = 0.30
		shaftMetal = 0.55
		shaftRough = 0.45
	case "mace":
		headMetal = 0.92
		headRough = 0.28
		shaftMetal = 0.78
		shaftRough = 0.36
	case "sledge":
		headMetal = 0.82
		headRough = 0.46
		shaftMetal = 0.0
		shaftRough = 0.74
		gripRough = 0.86
	case "scifi":
		headMetal = 0.86
		headRough = 0.26
		shaftMetal = 0.75
		shaftRough = 0.34
		gripMetal = 0.12
		gripRough = 0.68
	}

	headMat := scenemodel.Material{
		Name: "hammer_head",
		BaseColor: math3d.Vec4{
			X: float32(cfg.headColor[0]),
			Y: float32(cfg.headColor[1]),
			Z: float32(cfg.headColor[2]),
			W: 1.0,
		},
		Roughness: headRough,
		Metallic:  headMetal,
	}
	shaftMat := scenemodel.Material{
		Name: "hammer_shaft",
		BaseColor: math3d.Vec4{
			X: float32(cfg.shaftColor[0]),
			Y: float32(cfg.shaftColor[1]),
			Z: float32(cfg.shaftColor[2]),
			W: 1.0,
		},
		Roughness: shaftRough,
		Metallic:  shaftMetal,
	}
	gripMat := scenemodel.Material{
		Name: "hammer_grip",
		BaseColor: math3d.Vec4{
			X: float32(cfg.gripColor[0]),
			Y: float32(cfg.gripColor[1]),
			Z: float32(cfg.gripColor[2]),
			W: 1.0,
		},
		Roughness: gripRough,
		Metallic:  gripMetal,
	}

	parts := make([]scenemodel.Part, 0, 4)
	addPart := func(sub *mhmrSubmesh, mat scenemodel.Material) {
		if len(sub.positions) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	addPart(head, headMat)
	addPart(shaft, shaftMat)
	addPart(grip, gripMat)

	if len(accent.positions) > 0 {
		var accentMat scenemodel.Material
		if cfg.style == "scifi" {
			accentMat = scenemodel.Material{
				Name:      "hammer_emissive",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.78, Z: 1.0, W: 1.0},
				Emissive:  math3d.Vec3{X: 0.25, Y: 1.35, Z: 2.1},
				Roughness: 0.2,
				Metallic:  0.1,
			}
		} else {
			// Gilded brass/gold trim for maul.
			accentMat = scenemodel.Material{
				Name:      "hammer_trim",
				BaseColor: math3d.Vec4{X: 0.83, Y: 0.62, Z: 0.20, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.92,
			}
		}
		addPart(accent, accentMat)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hammer")
	if err := root.AddChild(node); err != nil {
		return nil, MeshHammerReport{}, fmt.Errorf("gen mesh hammer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hammer": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hammer",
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

	rep := MeshHammerReport{
		Style:     cfg.style,
		Length:    cfg.length,
		HeadSize:  cfg.headSize,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mhmrCleanVec3(bMin),
		BoundsMax: mhmrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHammerGLB generates a procedural hammer/mace GLB and writes it atomically to outPath.
func WriteMeshHammerGLB(outPath string, opts MeshHammerOptions) (MeshHammerReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHammerReport{}, errors.New("gen mesh hammer: output path is required")
	}

	built, rep, err := BuildMeshHammer(opts)
	if err != nil {
		return MeshHammerReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHammerReport{}, fmt.Errorf("gen mesh hammer: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHammerReport{}, fmt.Errorf("gen mesh hammer: mkdir: %w", err)
	}
	if err := mhmrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHammerReport{}, fmt.Errorf("gen mesh hammer: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style builders
// ---------------------------------------------------------------------------

// mhmrBuildWarhammer builds a classic medieval knight warhammer:
// square chamfered striking face, curved rear armor-piercing beak spike,
// top thrusting spike, iron langets, and leather-wrapped shaft.
func mhmrBuildWarhammer(cfg mhmrNormalizedOpts, rng *mhmrRNG, head, shaft, grip *mhmrSubmesh) {
	L := cfg.length
	hs := cfg.headSize

	yBot := -0.22 * L
	yTop := yBot + L

	shaftR := 0.0175 * L * rng.Jitter(0.025)
	pommelH := 0.055 * L
	gripBot := -0.12 * L
	gripTop := 0.12 * L

	topSpikeH := 0.14 * L * hs * rng.Jitter(0.03)
	socketH := 0.072 * L * hs
	headCenterY := yTop - topSpikeH - 0.5*socketH
	if headCenterY < gripTop+0.15*L {
		headCenterY = gripTop + 0.15*L
	}
	socketBot := headCenterY - 0.5*socketH
	socketTop := headCenterY + 0.5*socketH

	// Octagonal hardwood shaft from pommel collar up to socket top.
	mhmrAddLathe(shaft, []mhmrRing2D{
		{y: yBot + pommelH*0.85, r: shaftR * 1.02},
		{y: gripBot, r: shaftR * 0.98},
		{y: gripTop, r: shaftR * 1.00},
		{y: socketBot, r: shaftR * 1.06},
		{y: socketTop, r: shaftR * 1.04},
	}, 8, math.Pi/8, true)

	// Leather-wrapped grip centered at Y=0 with spiral-like ribbed bands.
	mhmrBuildRibbedGrip(grip, gripBot, gripTop, shaftR*1.12, shaftR*1.22, 12, 16, rng)

	// Steel grip guard rings at bottom and top of leather wrap.
	mhmrAddCollar(head, gripBot-0.008*L, gripBot+0.006*L, shaftR*1.28, 12, true)
	mhmrAddCollar(head, gripTop-0.006*L, gripTop+0.010*L, shaftR*1.32, 12, true)

	// Faceted steel pommel below grip (reaches yBot).
	mhmrAddLathe(head, []mhmrRing2D{
		{y: yBot, r: shaftR * 0.35},
		{y: yBot + pommelH*0.28, r: shaftR * 1.55},
		{y: yBot + pommelH*0.62, r: shaftR * 1.62},
		{y: yBot + pommelH*0.92, r: shaftR * 1.15},
	}, 8, math.Pi/8, true)

	// Central square-chamfered steel head socket.
	sockW := shaftR * 1.55 * math.Sqrt(hs)
	mhmrAddChamferedBoxY(head, 0, headCenterY, 0, sockW*2.15, socketH, sockW*1.95, sockW*0.26)

	// Front square chamfered striking face (+X) with neck taper and 4-point crowned face.
	faceReach := 0.115 * L * hs * rng.Jitter(0.025)
	neckHalf := sockW * 0.72
	faceHalf := sockW * 1.06
	mhmrAddLoft(head, [][]mhmrVec3{
		mhmrOctSectionYZ(sockW*0.75, headCenterY, neckHalf*1.05, neckHalf*1.05, 0.25),
		mhmrOctSectionYZ(faceReach*0.48, headCenterY, neckHalf*0.86, neckHalf*0.86, 0.25),
		mhmrOctSectionYZ(faceReach*0.76, headCenterY, faceHalf, faceHalf, 0.24),
		mhmrOctSectionYZ(faceReach*0.94, headCenterY, faceHalf*0.92, faceHalf*0.92, 0.24),
		mhmrOctSectionYZ(faceReach, headCenterY, faceHalf*0.72, faceHalf*0.72, 0.28),
	}, true, true)

	// 4 small armor-biting corner prongs on the striking face.
	prongOff := faceHalf * 0.48
	prongSize := faceHalf * 0.26
	prongLen := 0.014 * L * hs
	for _, sy := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhmrAddLoft(head, [][]mhmrVec3{
				mhmrQuadSectionYZ(faceReach*0.92, headCenterY+sy*prongOff, sz*prongOff, prongSize, prongSize),
				mhmrQuadSectionYZ(faceReach+prongLen, headCenterY+sy*prongOff, sz*prongOff, prongSize*0.25, prongSize*0.25),
			}, true, true)
		}
	}

	// Curved rear armor-piercing beak spike (-X, curving slightly toward -Y).
	beakLen := 0.185 * L * hs * rng.Jitter(0.03)
	beakDrop := 0.055 * L * hs * rng.Jitter(0.05)
	beakSteps := 7
	beakRings := make([][]mhmrVec3, 0, beakSteps+1)
	for i := 0; i <= beakSteps; i++ {
		t := float64(i) / float64(beakSteps)
		x := -sockW*0.75 - t*beakLen
		y := headCenterY - beakDrop*t*t
		// Derivative of spine along -X, -Y:
		tx := -beakLen
		ty := -2 * beakDrop * t
		tLen := math.Hypot(tx, ty)
		tan := mhmrVec3{tx / tLen, ty / tLen, 0}
		up := mhmrVec3{-tan.y, tan.x, 0} // perpendicular in XY plane
		side := mhmrVec3{0, 0, 1}
		if mhmrDot(mhmrCross(up, side), tan) < 0 {
			up = mhmrScale(up, -1)
		}
		hY := sockW * 0.85 * (1.0 - 0.90*math.Pow(t, 0.82))
		hZ := sockW * 0.52 * (1.0 - 0.92*math.Pow(t, 0.82))
		if i == beakSteps {
			hY = 0.0022 * L * hs
			hZ = 0.0018 * L * hs
		}
		beakRings = append(beakRings, mhmrDiamondRing(mhmrVec3{x, y, 0}, up, side, hY, hZ))
	}
	mhmrAddLoft(head, beakRings, true, true)

	// Top thrusting spike (+Y) reaching yTop.
	spikeBase := sockW * 0.68
	mhmrAddLoft(head, [][]mhmrVec3{
		mhmrDiamondSectionXZ(socketTop-0.005*L, spikeBase, spikeBase),
		mhmrDiamondSectionXZ(socketTop+topSpikeH*0.20, spikeBase*0.62, spikeBase*0.62),
		mhmrDiamondSectionXZ(yTop, 0.0022*L*hs, 0.0022*L*hs),
	}, true, true)

	// Two iron langets running down the +Z and -Z faces of the upper shaft with rivets.
	langetLen := 0.24 * L
	langetTop := socketBot + 0.008*L
	langetBot := langetTop - langetLen
	if langetBot < gripTop+0.02*L {
		langetBot = gripTop + 0.02*L
	}
	langetW := shaftR * 0.82
	langetThick := shaftR * 0.22
	for _, sz := range []float64{-1, 1} {
		zPos := sz * (shaftR*1.02 + langetThick*0.45)
		mhmrAddBox(head, 0, 0.5*(langetBot+langetTop), zPos, langetW, langetTop-langetBot, langetThick)
		// 3 rivets per langet.
		for ri := 0; ri < 3; ri++ {
			ry := langetBot + (float64(ri)+0.5)/3.0*(langetTop-langetBot)
			mhmrAddBox(head, 0, ry, zPos+sz*langetThick*0.55, langetW*0.36, langetW*0.36, langetThick*0.45)
		}
	}
}

// mhmrBuildMaul builds a massive two-handed dwarven/paladin beveled octagonal
// block war-maul with stepped metallic end-plates, gilded trim collars, and heavy pommel.
func mhmrBuildMaul(cfg mhmrNormalizedOpts, rng *mhmrRNG, head, shaft, grip, trim *mhmrSubmesh) {
	L := cfg.length
	hs := cfg.headSize

	yBot := -0.26 * L
	yTop := yBot + L

	shaftR := 0.0195 * L * rng.Jitter(0.02)
	pommelH := 0.075 * L
	gripBot := -0.16 * L
	gripTop := 0.16 * L

	headH := 0.145 * L * hs * rng.Jitter(0.02)
	finialH := 0.048 * L * hs
	headCenterY := yTop - finialH - 0.5*headH
	if headCenterY < gripTop+0.20*L {
		headCenterY = gripTop + 0.20*L
	}

	// Reinforced octagonal shaft.
	mhmrAddLathe(shaft, []mhmrRing2D{
		{y: yBot + pommelH*0.8, r: shaftR * 1.04},
		{y: gripBot, r: shaftR * 1.00},
		{y: gripTop, r: shaftR * 1.02},
		{y: headCenterY - 0.5*headH, r: shaftR * 1.15},
		{y: headCenterY + 0.5*headH, r: shaftR * 1.12},
	}, 8, math.Pi/8, true)

	// Two-handed ribbed leather grip centered at Y=0.
	mhmrBuildRibbedGrip(grip, gripBot, gripTop, shaftR*1.12, shaftR*1.23, 18, 16, rng)

	// Gilded trim collars along grip and shaft neck.
	mhmrAddCollar(trim, gripBot-0.012*L, gripBot+0.008*L, shaftR*1.42, 8, true)
	mhmrAddCollar(trim, -0.010*L, 0.010*L, shaftR*1.32, 8, true) // center divider ring
	mhmrAddCollar(trim, gripTop-0.008*L, gripTop+0.014*L, shaftR*1.46, 8, true)
	mhmrAddCollar(trim, headCenterY-0.5*headH-0.032*L, headCenterY-0.5*headH+0.005*L, shaftR*1.58, 8, true)

	// Heavy dwarven faceted pommel reaching yBot, with gilded band.
	mhmrAddLathe(head, []mhmrRing2D{
		{y: yBot, r: shaftR * 0.55},
		{y: yBot + pommelH*0.25, r: shaftR * 1.85},
		{y: yBot + pommelH*0.65, r: shaftR * 1.95},
		{y: yBot + pommelH*0.95, r: shaftR * 1.30},
	}, 8, math.Pi/8, true)
	mhmrAddCollar(trim, yBot+pommelH*0.38, yBot+pommelH*0.56, shaftR*2.04, 8, true)

	// Massive symmetric beveled octagonal war-maul block along X.
	halfSpan := 0.165 * L * hs * rng.Jitter(0.025)
	midHalf := 0.5 * headH
	waistHalf := midHalf * 0.84
	endHalf := midHalf * 1.08

	// Main octagonal iron block from -halfSpan*0.82 to +halfSpan*0.82.
	mhmrAddLoft(head, [][]mhmrVec3{
		mhmrOctSectionYZ(-halfSpan*0.82, headCenterY, endHalf*0.92, endHalf*0.92, 0.30),
		mhmrOctSectionYZ(-halfSpan*0.68, headCenterY, endHalf, endHalf, 0.30),
		mhmrOctSectionYZ(-halfSpan*0.24, headCenterY, waistHalf, waistHalf, 0.30),
		mhmrOctSectionYZ(halfSpan*0.24, headCenterY, waistHalf, waistHalf, 0.30),
		mhmrOctSectionYZ(halfSpan*0.68, headCenterY, endHalf, endHalf, 0.30),
		mhmrOctSectionYZ(halfSpan*0.82, headCenterY, endHalf*0.92, endHalf*0.92, 0.30),
	}, true, true)

	// Stepped metallic end-plates on both +X and -X striking faces.
	for _, sx := range []float64{-1, 1} {
		// Gilded trim band framing the stepped end-plate.
		x0 := sx * halfSpan * 0.64
		x1 := sx * halfSpan * 0.76
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		mhmrAddLoft(trim, [][]mhmrVec3{
			mhmrOctSectionYZ(x0, headCenterY, endHalf*1.06, endHalf*1.06, 0.30),
			mhmrOctSectionYZ(x1, headCenterY, endHalf*1.06, endHalf*1.06, 0.30),
		}, true, true)

		// Outer stepped impact plate (two tiers).
		p0 := sx * halfSpan * 0.78
		p1 := sx * halfSpan * 0.91
		p2 := sx * halfSpan
		if sx < 0 {
			mhmrAddLoft(head, [][]mhmrVec3{
				mhmrOctSectionYZ(p2, headCenterY, endHalf*0.64, endHalf*0.64, 0.30),
				mhmrOctSectionYZ(p1, headCenterY, endHalf*0.84, endHalf*0.84, 0.30),
				mhmrOctSectionYZ(p0, headCenterY, endHalf*0.86, endHalf*0.86, 0.30),
			}, true, true)
		} else {
			mhmrAddLoft(head, [][]mhmrVec3{
				mhmrOctSectionYZ(p0, headCenterY, endHalf*0.86, endHalf*0.86, 0.30),
				mhmrOctSectionYZ(p1, headCenterY, endHalf*0.84, endHalf*0.84, 0.30),
				mhmrOctSectionYZ(p2, headCenterY, endHalf*0.64, endHalf*0.64, 0.30),
			}, true, true)
		}
	}

	// Central gilded vertical crest band wrapping around the waist of the head.
	mhmrAddLoft(trim, [][]mhmrVec3{
		mhmrOctSectionYZ(-halfSpan*0.14, headCenterY, waistHalf*1.07, waistHalf*1.07, 0.30),
		mhmrOctSectionYZ(halfSpan*0.14, headCenterY, waistHalf*1.07, waistHalf*1.07, 0.30),
	}, true, true)

	// Top octagonal finial cap reaching yTop.
	finBot := headCenterY + waistHalf*0.95
	mhmrAddLathe(head, []mhmrRing2D{
		{y: finBot, r: shaftR * 1.75},
		{y: finBot + finialH*0.45, r: shaftR * 1.45},
		{y: yTop, r: shaftR * 0.45},
	}, 8, math.Pi/8, true)
}

// mhmrBuildMace builds an iconic Gothic flanged steel mace with 6 radial sharpened
// flanges mounted around a central collar hub.
func mhmrBuildMace(cfg mhmrNormalizedOpts, rng *mhmrRNG, head, shaft, grip *mhmrSubmesh) {
	L := cfg.length
	hs := cfg.headSize

	yBot := -0.22 * L
	yTop := yBot + L

	shaftR := 0.0165 * L * rng.Jitter(0.02)
	pommelH := 0.060 * L
	gripBot := -0.12 * L
	gripTop := 0.12 * L

	finialH := 0.065 * L * hs
	flangeH := 0.215 * L * hs * rng.Jitter(0.02)
	hubTop := yTop - finialH
	hubBot := hubTop - flangeH
	if hubBot < gripTop+0.12*L {
		hubBot = gripTop + 0.12*L
		hubTop = hubBot + flangeH
	}

	// Tapered steel shaft.
	mhmrAddLathe(shaft, []mhmrRing2D{
		{y: yBot + pommelH*0.85, r: shaftR * 1.02},
		{y: gripBot, r: shaftR * 0.96},
		{y: gripTop, r: shaftR * 1.00},
		{y: hubBot - 0.02*L, r: shaftR * 1.08},
		{y: hubTop, r: shaftR * 1.12},
	}, 12, 0, false)

	// Ribbed leather grip centered at Y=0.
	mhmrBuildRibbedGrip(grip, gripBot, gripTop, shaftR*1.12, shaftR*1.22, 12, 16, rng)

	// Gothic guard collars above/below grip and mid-shaft decorative ring.
	mhmrAddCollar(head, gripBot-0.010*L, gripBot+0.008*L, shaftR*1.38, 12, false)
	mhmrAddCollar(head, gripTop-0.008*L, gripTop+0.014*L, shaftR*1.48, 12, false)
	midShaftY := 0.5 * (gripTop + hubBot)
	mhmrAddCollar(head, midShaftY-0.008*L, midShaftY+0.008*L, shaftR*1.26, 12, false)

	// Fluted Gothic pommel reaching yBot.
	mhmrAddLathe(head, []mhmrRing2D{
		{y: yBot, r: shaftR * 0.30},
		{y: yBot + pommelH*0.25, r: shaftR * 1.50},
		{y: yBot + pommelH*0.60, r: shaftR * 1.65},
		{y: yBot + pommelH*0.92, r: shaftR * 1.15},
	}, 6, 0, true)

	// Central collar hub with stepped bottom/top rings.
	hubR := shaftR * 1.42 * math.Sqrt(hs)
	mhmrAddLathe(head, []mhmrRing2D{
		{y: hubBot - 0.018*L, r: shaftR * 1.20},
		{y: hubBot - 0.004*L, r: hubR * 1.12},
		{y: hubBot + 0.012*L, r: hubR},
		{y: hubTop - 0.012*L, r: hubR},
		{y: hubTop + 0.004*L, r: hubR * 1.10},
		{y: hubTop + finialH*0.28, r: hubR * 0.72},
		{y: yTop, r: 0.0024 * L * hs},
	}, 12, 0, false)

	// 6 radial sharpened Gothic flanges around the central hub.
	const numFlanges = 6
	flangeReach := 0.088 * L * hs * rng.Jitter(0.03)
	flangeRootThick := 0.013 * L * hs
	for i := 0; i < numFlanges; i++ {
		angle := float64(i) * (2.0 * math.Pi / float64(numFlanges))
		mhmrAddGothicFlange(head, angle, hubBot, hubTop, hubR*0.85, hubR+flangeReach, flangeRootThick)
	}
}

// mhmrBuildSledge builds an industrial/crafting heavy blacksmith double-faced
// sledgehammer with beveled octagonal iron head and ergonomic hardwood handle.
func mhmrBuildSledge(cfg mhmrNormalizedOpts, rng *mhmrRNG, head, shaft, grip *mhmrSubmesh) {
	L := cfg.length
	hs := cfg.headSize

	yBot := -0.22 * L
	yTop := yBot + L

	baseRx := 0.020 * L * rng.Jitter(0.02)
	baseRz := 0.0145 * L * rng.Jitter(0.02)
	gripBot := -0.14 * L
	gripTop := 0.14 * L

	headH := 0.085 * L * hs * rng.Jitter(0.02)
	eyeProtrude := 0.012 * L
	headCenterY := yTop - eyeProtrude - 0.5*headH
	if headCenterY < gripTop+0.20*L {
		headCenterY = gripTop + 0.20*L
	}

	// Ergonomic contoured oval hardwood handle from yBot to yTop (protruding through eye).
	handleRings := [][]mhmrVec3{
		mhmrOvalSectionXZ(yBot, baseRx*0.85, baseRz*0.85, 14),
		mhmrOvalSectionXZ(yBot+0.03*L, baseRx*1.22, baseRz*1.16, 14),
		mhmrOvalSectionXZ(gripBot, baseRx*1.12, baseRz*1.08, 14),
		mhmrOvalSectionXZ(0, baseRx*1.04, baseRz*1.02, 14),
		mhmrOvalSectionXZ(gripTop, baseRx*0.96, baseRz*0.95, 14),
		mhmrOvalSectionXZ(headCenterY-0.5*headH-0.06*L, baseRx*1.02, baseRz*0.98, 14),
		mhmrOvalSectionXZ(headCenterY-0.5*headH, baseRx*1.16, baseRz*1.08, 14),
		mhmrOvalSectionXZ(yTop, baseRx*1.12, baseRz*1.04, 14),
	}
	mhmrAddLoft(shaft, handleRings, true, false)

	// Ergonomic rubberized/leather grip sleeve centered at Y=0.
	gripSteps := 14
	gripRings := make([][]mhmrVec3, 0, gripSteps+1)
	for i := 0; i <= gripSteps; i++ {
		t := float64(i) / float64(gripSteps)
		y := gripBot + t*(gripTop-gripBot)
		rib := 1.0 + 0.035*math.Sin(t*10.0*math.Pi)
		taper := 1.12 - 0.14*t
		if i == 0 || i == gripSteps {
			rib = 0.96
		}
		gripRings = append(gripRings, mhmrOvalSectionXZ(y, baseRx*taper*1.09*rib, baseRz*taper*1.09*rib, 14))
	}
	mhmrAddLoft(grip, gripRings, true, false)

	// Heavy double-faced beveled octagonal iron sledgehammer head along X.
	halfSpan := 0.135 * L * hs * rng.Jitter(0.025)
	eyeHalfY := 0.5 * headH
	eyeHalfZ := 0.46 * headH
	faceHalfY := eyeHalfY * 0.92
	faceHalfZ := eyeHalfZ * 0.92

	mhmrAddLoft(head, [][]mhmrVec3{
		mhmrOctSectionYZ(-halfSpan, headCenterY, faceHalfY*0.78, faceHalfZ*0.78, 0.30),
		mhmrOctSectionYZ(-halfSpan*0.88, headCenterY, faceHalfY, faceHalfZ, 0.30),
		mhmrOctSectionYZ(-halfSpan*0.32, headCenterY, eyeHalfY, eyeHalfZ, 0.30),
		mhmrOctSectionYZ(halfSpan*0.32, headCenterY, eyeHalfY, eyeHalfZ, 0.30),
		mhmrOctSectionYZ(halfSpan*0.88, headCenterY, faceHalfY, faceHalfZ, 0.30),
		mhmrOctSectionYZ(halfSpan, headCenterY, faceHalfY*0.78, faceHalfZ*0.78, 0.30),
	}, true, true)

	// Iron overstrike collar protecting the neck just below the head.
	mhmrAddLoft(head, [][]mhmrVec3{
		mhmrOvalSectionXZ(headCenterY-eyeHalfY-0.035*L, baseRx*1.20, baseRz*1.12, 12),
		mhmrOvalSectionXZ(headCenterY-eyeHalfY+0.004*L, baseRx*1.26, baseRz*1.18, 12),
	}, true, true)
}

// mhmrBuildSciFi builds a futuristic kinetic/gravity war-hammer with chamfered
// armored impact head, rear thruster vents, and glowing emissive kinetic core panels.
func mhmrBuildSciFi(cfg mhmrNormalizedOpts, rng *mhmrRNG, head, shaft, grip, emissive *mhmrSubmesh) {
	L := cfg.length
	hs := cfg.headSize

	yBot := -0.26 * L
	yTop := yBot + L

	shaftR := 0.019 * L * rng.Jitter(0.02)
	pommelH := 0.070 * L
	gripBot := -0.16 * L
	gripTop := 0.16 * L

	headH := 0.150 * L * hs * rng.Jitter(0.02)
	spineH := 0.026 * L * hs
	headCenterY := yTop - spineH - 0.5*headH
	if headCenterY < gripTop+0.20*L {
		headCenterY = gripTop + 0.20*L
	}

	// Angular octagonal alloy shaft with structural collar segments.
	mhmrAddLathe(shaft, []mhmrRing2D{
		{y: yBot + pommelH*0.8, r: shaftR * 1.05},
		{y: gripBot, r: shaftR * 1.02},
		{y: gripTop, r: shaftR * 1.04},
		{y: headCenterY - 0.5*headH, r: shaftR * 1.22},
		{y: headCenterY + 0.5*headH, r: shaftR * 1.18},
	}, 8, math.Pi/8, true)

	// Structural rib collars along upper shaft.
	for i := 0; i < 3; i++ {
		ry := gripTop + (float64(i)+1.0)/4.0*(headCenterY-0.5*headH-gripTop)
		mhmrAddCollar(head, ry-0.009*L, ry+0.009*L, shaftR*1.36, 8, true)
	}

	// Segmented tactical grip centered at Y=0.
	mhmrBuildRibbedGrip(grip, gripBot, gripTop, shaftR*1.14, shaftR*1.25, 16, 8, rng)
	mhmrAddCollar(head, gripBot-0.012*L, gripBot+0.006*L, shaftR*1.44, 8, true)
	mhmrAddCollar(head, gripTop-0.006*L, gripTop+0.016*L, shaftR*1.52, 8, true)

	// Counterweighted angular sci-fi pommel reaching yBot.
	mhmrAddLathe(head, []mhmrRing2D{
		{y: yBot, r: shaftR * 0.65},
		{y: yBot + pommelH*0.30, r: shaftR * 1.72},
		{y: yBot + pommelH*0.70, r: shaftR * 1.65},
		{y: yBot + pommelH*0.95, r: shaftR * 1.28},
	}, 8, math.Pi/8, true)
	// Small emissive status ring on pommel.
	mhmrAddCollar(emissive, yBot+pommelH*0.42, yBot+pommelH*0.54, shaftR*1.76, 8, true)

	// Chamfered armored impact head housing along X.
	frontX := 0.185 * L * hs * rng.Jitter(0.02)
	rearX := -0.155 * L * hs * rng.Jitter(0.02)
	bodyHalfY := 0.5 * headH
	bodyHalfZ := 0.44 * headH

	// Main armored core chassis.
	mhmrAddLoft(head, [][]mhmrVec3{
		mhmrOctSectionYZ(rearX*0.72, headCenterY, bodyHalfY*0.78, bodyHalfZ*0.78, 0.28),
		mhmrOctSectionYZ(rearX*0.35, headCenterY, bodyHalfY*0.96, bodyHalfZ*0.94, 0.28),
		mhmrOctSectionYZ(frontX*0.52, headCenterY, bodyHalfY*1.00, bodyHalfZ*0.98, 0.26),
		mhmrOctSectionYZ(frontX*0.86, headCenterY, bodyHalfY*1.08, bodyHalfZ*1.04, 0.26),
		mhmrOctSectionYZ(frontX, headCenterY, bodyHalfY*0.88, bodyHalfZ*0.86, 0.28),
	}, true, true)

	// Top armored spine ridge reaching yTop.
	mhmrAddChamferedBoxY(head, 0.015*L*hs, headCenterY+bodyHalfY+0.5*spineH-0.004*L, 0,
		(frontX-rearX)*0.62, spineH+0.008*L, bodyHalfZ*0.72, bodyHalfZ*0.14)

	// Rear thruster vents (-X): twin vertical-stacked armored thruster pods with emissive exhaust cores.
	ventSpacingY := bodyHalfY * 0.42
	ventR := bodyHalfZ * 0.34
	for _, sy := range []float64{-1, 1} {
		vy := headCenterY + sy*ventSpacingY
		// Armored thruster nozzle shroud.
		mhmrAddLoft(head, [][]mhmrVec3{
			mhmrOctSectionYZ(rearX, vy, ventR*1.12, ventR*1.12, 0.28),
			mhmrOctSectionYZ(rearX*0.84, vy, ventR*0.95, ventR*0.95, 0.28),
			mhmrOctSectionYZ(rearX*0.58, vy, ventR*1.05, ventR*1.05, 0.28),
		}, true, true)
		// Glowing kinetic thruster core inset at the rear nozzle.
		mhmrAddLoft(emissive, [][]mhmrVec3{
			mhmrOctSectionYZ(rearX*1.02, vy, ventR*0.64, ventR*0.64, 0.28),
			mhmrOctSectionYZ(rearX*0.86, vy, ventR*0.72, ventR*0.72, 0.28),
		}, true, true)
	}

	// Glowing emissive kinetic core panels along +Z and -Z sides of the armored head.
	panelLenX := (frontX - rearX) * 0.42
	panelCenterX := 0.5 * (rearX*0.35 + frontX*0.65)
	panelH := bodyHalfY * 0.46
	panelThick := bodyHalfZ * 0.16
	for _, sz := range []float64{-1, 1} {
		pz := sz * (bodyHalfZ*0.96 + panelThick*0.35)
		mhmrAddBox(emissive, panelCenterX, headCenterY, pz, panelLenX, panelH, panelThick)
	}

	// Glowing kinetic shock ring near front impact ram.
	mhmrAddLoft(emissive, [][]mhmrVec3{
		mhmrOctSectionYZ(frontX*0.66, headCenterY, bodyHalfY*1.04, bodyHalfZ*1.02, 0.26),
		mhmrOctSectionYZ(frontX*0.74, headCenterY, bodyHalfY*1.04, bodyHalfZ*1.02, 0.26),
	}, true, true)
}

// ---------------------------------------------------------------------------
// Shared detail builders
// ---------------------------------------------------------------------------

// mhmrBuildRibbedGrip creates a closed ribbed leather/tactical grip sleeve along Y.
func mhmrBuildRibbedGrip(m *mhmrSubmesh, yBot, yTop, innerR, outerR float64, ribs, sides int, rng *mhmrRNG) {
	if ribs < 2 {
		ribs = 2
	}
	steps := ribs * 2
	profile := make([]mhmrRing2D, 0, steps+3)
	profile = append(profile, mhmrRing2D{y: yBot, r: innerR * 0.96})
	phase := rng.NextFloat() * 0.25
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := yBot + t*(yTop-yBot)
		// Subtle palm swell in the middle of the grip.
		swell := 1.0 + 0.04*math.Sin(t*math.Pi)
		var r float64
		if i%2 == 0 {
			r = innerR * swell
		} else {
			r = outerR * swell * (1.0 + 0.015*math.Sin(float64(i)+phase))
		}
		profile = append(profile, mhmrRing2D{y: y, r: r})
	}
	profile = append(profile, mhmrRing2D{y: yTop, r: innerR * 0.96})
	mhmrAddLathe(m, profile, sides, 0, sides <= 8)
}

// mhmrAddCollar builds a beveled ring collar along Y.
func mhmrAddCollar(m *mhmrSubmesh, yBot, yTop, r float64, sides int, flat bool) {
	h := yTop - yBot
	bevel := h * 0.22
	mhmrAddLathe(m, []mhmrRing2D{
		{y: yBot, r: r * 0.84},
		{y: yBot + bevel, r: r},
		{y: yTop - bevel, r: r},
		{y: yTop, r: r * 0.84},
	}, sides, math.Pi/float64(sides), flat)
}

// mhmrAddChamferedBoxY builds a closed box with chamfered vertical corners centered at (cx, cy, cz).
func mhmrAddChamferedBoxY(m *mhmrSubmesh, cx, cy, cz, sx, sy, sz, chamfer float64) {
	hx := 0.5 * sx
	hy := 0.5 * sy
	hz := 0.5 * sz
	c := math.Min(chamfer, math.Min(hx, hz)*0.45)
	ring := func(y float64, shrink float64) []mhmrVec3 {
		x := hx - shrink
		z := hz - shrink
		cc := math.Min(c, math.Min(x, z)*0.45)
		// CCW looking from +Y down toward -Y: (+X -> -Z -> -X -> +Z)
		return []mhmrVec3{
			{cx + x, y, cz + z - cc},
			{cx + x, y, cz - z + cc},
			{cx + x - cc, y, cz - z},
			{cx - x + cc, y, cz - z},
			{cx - x, y, cz - z + cc},
			{cx - x, y, cz + z - cc},
			{cx - x + cc, y, cz + z},
			{cx + x - cc, y, cz + z},
		}
	}
	b := math.Min(c*0.65, hy*0.25)
	mhmrAddLoft(m, [][]mhmrVec3{
		ring(cy-hy, b),
		ring(cy-hy+b, 0),
		ring(cy+hy-b, 0),
		ring(cy+hy, b),
	}, true, true)
}

// mhmrAddGothicFlange builds one closed sharpened Gothic mace flange radiating at angle in XZ.
func mhmrAddGothicFlange(m *mhmrSubmesh, angle, yBot, yTop, innerR, outerR, rootThick float64) {
	ca, sa := math.Cos(angle), math.Sin(angle)
	rad := mhmrVec3{ca, 0, -sa}
	tan := mhmrVec3{sa, 0, ca} // rad x tan = (0, +1, 0)? Wait: (ca,0,-sa) x (sa,0,ca) = (0, -sa^2-ca^2, 0) = (0,-1,0).
	// We want U x V = +Y, so with U = rad, V = (sa, 0, ca) gives U x V = -Y; flip tan:
	tan = mhmrVec3{-sa, 0, -ca} // check: (ca,0,-sa) x (-sa,0,-ca) = (0, sa^2+ca^2, 0) = +Y!

	h := yTop - yBot
	// Gothic blade profile: (t in [0,1], outerExtent in [0,1], halfThickFactor)
	type fStep struct {
		t, ext, thick float64
	}
	steps := []fStep{
		{0.00, 0.14, 0.70},
		{0.18, 0.58, 0.90},
		{0.42, 0.85, 1.00},
		{0.64, 1.00, 1.00},
		{0.82, 0.86, 0.92},
		{0.93, 0.50, 0.78},
		{1.00, 0.14, 0.55},
	}

	rings := make([][]mhmrVec3, 0, len(steps))
	edgeHalfThick := rootThick * 0.08
	for _, s := range steps {
		y := yBot + s.t*h
		rOut := innerR + s.ext*(outerR-innerR)
		ht := 0.5 * rootThick * s.thick
		// 4-point closed horizontal cross-section (CCW in U,V so U x V = +Y):
		// inner-right (+tan), outer-right (+tan edge), outer-left (-tan edge), inner-left (-tan)
		// Wait: with U = rad (+r), V = tan:
		// To be CCW in (U, V):
		// (rIn, -ht) -> (rOut, -edge) -> (rOut, +edge) -> (rIn, +ht)
		pt := func(r, v float64) mhmrVec3 {
			return mhmrVec3{
				x: r*rad.x + v*tan.x,
				y: y,
				z: r*rad.z + v*tan.z,
			}
		}
		rings = append(rings, []mhmrVec3{
			pt(innerR, -ht),
			pt(rOut, -edgeHalfThick),
			pt(rOut, edgeHalfThick),
			pt(innerR, ht),
		})
	}
	mhmrAddLoft(m, rings, true, true)
}

// ---------------------------------------------------------------------------
// Geometry primitives (guaranteed outward winding & unit normals)
// ---------------------------------------------------------------------------

type mhmrVec3 struct {
	x, y, z float64
}

func mhmrAdd(a, b mhmrVec3) mhmrVec3 { return mhmrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mhmrSub(a, b mhmrVec3) mhmrVec3 { return mhmrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mhmrScale(a mhmrVec3, s float64) mhmrVec3 { return mhmrVec3{a.x * s, a.y * s, a.z * s} }

func mhmrDot(a, b mhmrVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mhmrCross(a, b mhmrVec3) mhmrVec3 {
	return mhmrVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mhmrNorm(a mhmrVec3) mhmrVec3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l < 1e-12 {
		return mhmrVec3{0, 1, 0}
	}
	return mhmrVec3{a.x / l, a.y / l, a.z / l}
}

type mhmrRing2D struct {
	y, r float64
}

// mhmrSubmesh accumulates indexed triangles with outward unit normals and clean UVs.
type mhmrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhmrSubmesh) AddVertex(p, n mhmrVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhmrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhmrSubmesh) AddFlatTri(a, b, c mhmrVec3, au, av, bu, bv, cu, cv float64) {
	n := mhmrNorm(mhmrCross(mhmrSub(b, a), mhmrSub(c, a)))
	ia := m.AddVertex(a, n, au, av)
	ib := m.AddVertex(b, n, bu, bv)
	ic := m.AddVertex(c, n, cu, cv)
	m.AddTri(ia, ib, ic)
}

func (m *mhmrSubmesh) AddFlatQuad(a, b, c, d mhmrVec3, au, av, bu, bv, cu, cv, du, dv float64) {
	n := mhmrNorm(mhmrCross(mhmrSub(b, a), mhmrSub(c, a)))
	ia := m.AddVertex(a, n, au, av)
	ib := m.AddVertex(b, n, bu, bv)
	ic := m.AddVertex(c, n, cu, cv)
	id := m.AddVertex(d, n, du, dv)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mhmrAddLathe builds a closed surface of revolution along +Y from bottom to top.
func mhmrAddLathe(m *mhmrSubmesh, profile []mhmrRing2D, sides int, angleOffset float64, flat bool) {
	if len(profile) < 2 || sides < 3 {
		return
	}
	rings := make([][]mhmrVec3, len(profile))
	for i, pr := range profile {
		r := math.Max(pr.r, 1e-5)
		ring := make([]mhmrVec3, sides)
		for j := 0; j < sides; j++ {
			a := angleOffset + float64(j)*(2.0*math.Pi/float64(sides))
			ring[j] = mhmrVec3{r * math.Cos(a), pr.y, -r * math.Sin(a)}
		}
		rings[i] = ring
	}
	mhmrAddLoft(m, rings, true, flat)
}

// mhmrAddLoft connects a sequence of closed rings with outward-wound quads and optional end caps.
// Each ring must have the same vertex count >= 3 and be ordered CCW when viewed from ring[i+1] toward ring[i].
func mhmrAddLoft(m *mhmrSubmesh, rings [][]mhmrVec3, caps bool, flat bool) {
	if len(rings) < 2 {
		return
	}
	n := len(rings[0])
	if n < 3 {
		return
	}

	// Precompute cumulative arc-length V coordinates along the loft.
	vCoords := make([]float64, len(rings))
	prevC := mhmrRingCentroid(rings[0])
	for i := 1; i < len(rings); i++ {
		c := mhmrRingCentroid(rings[i])
		vCoords[i] = vCoords[i-1] + math.Sqrt(mhmrDot(mhmrSub(c, prevC), mhmrSub(c, prevC)))
		prevC = c
	}
	totalV := vCoords[len(vCoords)-1]
	if totalV < 1e-6 {
		totalV = 1.0
	}

	if flat {
		for i := 0; i < len(rings)-1; i++ {
			r0 := rings[i]
			r1 := rings[i+1]
			v0 := vCoords[i] / totalV
			v1 := vCoords[i+1] / totalV
			for j := 0; j < n; j++ {
				jn := (j + 1) % n
				u0 := float64(j) / float64(n)
				u1 := float64(j+1) / float64(n)
				m.AddFlatQuad(r0[j], r0[jn], r1[jn], r1[j], u0, v0, u1, v0, u1, v1, u0, v1)
			}
		}
	} else {
		// Smooth normals averaged from adjacent face normals.
		grid := make([][]uint32, len(rings))
		for i := 0; i < len(rings); i++ {
			row := make([]uint32, n+1)
			v := vCoords[i] / totalV
			for j := 0; j <= n; j++ {
				jj := j % n
				jp := (jj + 1) % n
				jm := (jj - 1 + n) % n
				tanRing := mhmrSub(rings[i][jp], rings[i][jm])
				var tanSpine mhmrVec3
				if i == 0 {
					tanSpine = mhmrSub(rings[1][jj], rings[0][jj])
				} else if i == len(rings)-1 {
					tanSpine = mhmrSub(rings[i][jj], rings[i-1][jj])
				} else {
					tanSpine = mhmrSub(rings[i+1][jj], rings[i-1][jj])
				}
				nrm := mhmrNorm(mhmrCross(tanRing, tanSpine))
				u := float64(j) / float64(n)
				row[j] = m.AddVertex(rings[i][jj], nrm, u, v)
			}
			grid[i] = row
		}
		for i := 0; i < len(rings)-1; i++ {
			for j := 0; j < n; j++ {
				a := grid[i][j]
				b := grid[i][j+1]
				c := grid[i+1][j+1]
				d := grid[i+1][j]
				m.AddTri(a, b, c)
				m.AddTri(a, c, d)
			}
		}
	}

	if caps {
		// Start cap (normal points opposite to loft direction: c, r[jn], r[j]).
		rStart := rings[0]
		cStart := mhmrRingCentroid(rStart)
		for j := 0; j < n; j++ {
			jn := (j + 1) % n
			a0 := float64(j) * 2 * math.Pi / float64(n)
			a1 := float64(j+1) * 2 * math.Pi / float64(n)
			m.AddFlatTri(
				cStart, rStart[jn], rStart[j],
				0.5, 0.5,
				0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1),
				0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0),
			)
		}

		// End cap (normal points along loft direction: c, r[j], r[jn]).
		rEnd := rings[len(rings)-1]
		cEnd := mhmrRingCentroid(rEnd)
		for j := 0; j < n; j++ {
			jn := (j + 1) % n
			a0 := float64(j) * 2 * math.Pi / float64(n)
			a1 := float64(j+1) * 2 * math.Pi / float64(n)
			m.AddFlatTri(
				cEnd, rEnd[j], rEnd[jn],
				0.5, 0.5,
				0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0),
				0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1),
			)
		}
	}
}

func mhmrRingCentroid(ring []mhmrVec3) mhmrVec3 {
	var c mhmrVec3
	for _, p := range ring {
		c.x += p.x
		c.y += p.y
		c.z += p.z
	}
	inv := 1.0 / float64(len(ring))
	return mhmrVec3{c.x * inv, c.y * inv, c.z * inv}
}

// mhmrAddBox builds a closed axis-aligned box centered at (cx, cy, cz) with full extents (sx, sy, sz).
func mhmrAddBox(m *mhmrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	p000 := mhmrVec3{cx - hx, cy - hy, cz - hz}
	p100 := mhmrVec3{cx + hx, cy - hy, cz - hz}
	p110 := mhmrVec3{cx + hx, cy + hy, cz - hz}
	p010 := mhmrVec3{cx - hx, cy + hy, cz - hz}
	p001 := mhmrVec3{cx - hx, cy - hy, cz + hz}
	p101 := mhmrVec3{cx + hx, cy - hy, cz + hz}
	p111 := mhmrVec3{cx + hx, cy + hy, cz + hz}
	p011 := mhmrVec3{cx - hx, cy + hy, cz + hz}

	// +Z front
	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 0, 1, 1, 0, 1)
	// -Z back
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 0, 1, 1, 0, 1)
	// +X right
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 0, 1, 1, 0, 1)
	// -X left
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 0, 1, 1, 0, 1)
	// +Y top
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 0, 1, 1, 0, 1)
	// -Y bottom
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 0, 1, 1, 0, 1)
}

// ---------------------------------------------------------------------------
// Cross-section ring helpers (CCW looking from +loftDir toward -loftDir)
// ---------------------------------------------------------------------------

// mhmrOctSectionYZ returns an 8-point beveled-square/octagonal ring in the YZ plane at X=x,
// ordered CCW when viewed from +X toward -X (so lofting from smaller X to larger X is outward).
// In frame U=(0,1,0), V=(0,0,1), T=(1,0,0): U x V = T = +X.
func mhmrOctSectionYZ(x, cy, hy, hz, bevelFrac float64) []mhmrVec3 {
	by := hy * bevelFrac
	bz := hz * bevelFrac
	return []mhmrVec3{
		{x, cy + hy, -hz + bz},
		{x, cy + hy, hz - bz},
		{x, cy + hy - by, hz},
		{x, cy - hy + by, hz},
		{x, cy - hy, hz - bz},
		{x, cy - hy, -hz + bz},
		{x, cy - hy + by, -hz},
		{x, cy + hy - by, -hz},
	}
}

// mhmrQuadSectionYZ returns a 4-point rectangular ring in the YZ plane at X=x,
// ordered CCW when viewed from +X toward -X.
func mhmrQuadSectionYZ(x, cy, cz, hy, hz float64) []mhmrVec3 {
	return []mhmrVec3{
		{x, cy + hy, cz - hz},
		{x, cy + hy, cz + hz},
		{x, cy - hy, cz + hz},
		{x, cy - hy, cz - hz},
	}
}

// mhmrDiamondSectionXZ returns a 4-point diamond ring in the XZ plane at Y=y,
// ordered CCW when viewed from +Y toward -Y (U=(1,0,0), V=(0,0,-1), U x V = +Y).
func mhmrDiamondSectionXZ(y, hx, hz float64) []mhmrVec3 {
	return []mhmrVec3{
		{hx, y, 0},
		{0, y, -hz},
		{-hx, y, 0},
		{0, y, hz},
	}
}

// mhmrDiamondRing returns a 4-point diamond ring centered at c in basis (u, v) with U x V = +T.
func mhmrDiamondRing(c, u, v mhmrVec3, hu, hv float64) []mhmrVec3 {
	return []mhmrVec3{
		mhmrAdd(c, mhmrScale(u, hu)),
		mhmrAdd(c, mhmrScale(v, hv)),
		mhmrAdd(c, mhmrScale(u, -hu)),
		mhmrAdd(c, mhmrScale(v, -hv)),
	}
}

// mhmrOvalSectionXZ returns an elliptical ring in the XZ plane at Y=y,
// ordered CCW when viewed from +Y toward -Y.
func mhmrOvalSectionXZ(y, rx, rz float64, sides int) []mhmrVec3 {
	ring := make([]mhmrVec3, sides)
	for j := 0; j < sides; j++ {
		a := float64(j) * 2.0 * math.Pi / float64(sides)
		ring[j] = mhmrVec3{rx * math.Cos(a), y, -rz * math.Sin(a)}
	}
	return ring
}

// ---------------------------------------------------------------------------
// Deterministic PRNG, color parsing, numeric & atomic write utilities
// ---------------------------------------------------------------------------

type mhmrRNG struct {
	state uint64
}

func mhmrNewRNG(seed int64) *mhmrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhmrRNG{state: s}
}

func (r *mhmrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhmrRNG) NextFloat() float64 {
	return float64(r.NextUint64()>>11) / float64(1<<53)
}

// jitter returns a deterministic multiplier in [1-amp, 1+amp].
func (r *mhmrRNG) Jitter(amp float64) float64 {
	return 1.0 + (r.NextFloat()*2.0-1.0)*amp
}

func mhmrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhmrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mhmrParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("want #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mhmrSRGBToLinear(r), mhmrSRGBToLinear(g), mhmrSRGBToLinear(b)}, nil
}

func mhmrSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mhmrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhammer-*.tmp")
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
