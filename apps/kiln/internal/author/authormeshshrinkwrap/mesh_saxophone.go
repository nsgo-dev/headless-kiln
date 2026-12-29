package authormeshshrinkwrap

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
	msaxDefaultPreset          = "alto"
	msaxDefaultScale           = 1.0
	msaxDefaultBellRadius      = 1.0
	msaxDefaultKeys            = true
	msaxDefaultStand           = true
	msaxDefaultSegments        = 20
	msaxDefaultSeed            = int64(1)
	msaxDefaultBrassColor      = "#d8aa38"
	msaxDefaultPearlColor      = "#f2efe6"
	msaxDefaultMouthpieceColor = "#16161a"
	msaxDefaultCorkColor       = "#c69862"
	msaxDefaultStandColor      = "#222428"

	msaxStageBodyHex   = "#1a1b20"
	msaxStageVelvetHex = "#5c1420"

	msaxMinSegments = 8
	msaxMaxSegments = 64
)

// MeshSaxophoneOptions configures BuildMeshSaxophone and WriteMeshSaxophoneGLB.
type MeshSaxophoneOptions struct {
	Preset          string
	Scale           float64
	BellRadius      float64
	Keys            bool
	Stand           bool
	Segments        int
	Seed            int64
	BrassColor      string
	PearlColor      string
	MouthpieceColor string
	CorkColor       string
	StandColor      string
}

// DefaultMeshSaxophoneOptions returns the default procedural saxophone generator options.
func DefaultMeshSaxophoneOptions() MeshSaxophoneOptions {
	return MeshSaxophoneOptions{
		Preset:          msaxDefaultPreset,
		Scale:           msaxDefaultScale,
		BellRadius:      msaxDefaultBellRadius,
		Keys:            msaxDefaultKeys,
		Stand:           msaxDefaultStand,
		Segments:        msaxDefaultSegments,
		Seed:            msaxDefaultSeed,
		BrassColor:      msaxDefaultBrassColor,
		PearlColor:      msaxDefaultPearlColor,
		MouthpieceColor: msaxDefaultMouthpieceColor,
		CorkColor:       msaxDefaultCorkColor,
		StandColor:      msaxDefaultStandColor,
	}
}

// MeshSaxophoneReport summarizes a BuildMeshSaxophone or WriteMeshSaxophoneGLB run.
type MeshSaxophoneReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Scale      float64    `json:"scale"`
	BellRadius float64    `json:"bellRadius"`
	Keys       bool       `json:"keys"`
	Stand      bool       `json:"stand"`
	Segments   int        `json:"segments"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type msaxNormalizedOpts struct {
	preset          string
	scale           float64
	bellRadius      float64
	keys            bool
	stand           bool
	segments        int
	seed            int64
	brassColor      [3]float64
	pearlColor      [3]float64
	mouthpieceColor [3]float64
	corkColor       [3]float64
	standColor      [3]float64
}

func msaxNormalizeOptions(opts MeshSaxophoneOptions) (msaxNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msaxDefaultPreset
	}
	switch preset {
	case "alto", "tenor", "baritone", "soprano", "stage":
	default:
		return msaxNormalizedOpts{}, fmt.Errorf("gen mesh saxophone: unsupported preset %q (want alto, tenor, baritone, soprano, or stage)", opts.Preset)
	}

	if !msaxIsFinite(opts.Scale) || opts.Scale <= 0 {
		return msaxNormalizedOpts{}, fmt.Errorf("gen mesh saxophone: scale must be finite and > 0, got %v", opts.Scale)
	}
	if !msaxIsFinite(opts.BellRadius) || opts.BellRadius <= 0 {
		return msaxNormalizedOpts{}, fmt.Errorf("gen mesh saxophone: bell-radius must be finite and > 0, got %v", opts.BellRadius)
	}
	if opts.Segments < msaxMinSegments || opts.Segments > msaxMaxSegments {
		return msaxNormalizedOpts{}, fmt.Errorf("gen mesh saxophone: segments must be in [%d, %d], got %d", msaxMinSegments, msaxMaxSegments, opts.Segments)
	}

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		rgb, err := msaxParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	brassColor, err := parseOrDefault(opts.BrassColor, msaxDefaultBrassColor, "brass-color")
	if err != nil {
		return msaxNormalizedOpts{}, err
	}
	pearlColor, err := parseOrDefault(opts.PearlColor, msaxDefaultPearlColor, "pearl-color")
	if err != nil {
		return msaxNormalizedOpts{}, err
	}
	mouthpieceColor, err := parseOrDefault(opts.MouthpieceColor, msaxDefaultMouthpieceColor, "mouthpiece-color")
	if err != nil {
		return msaxNormalizedOpts{}, err
	}
	corkColor, err := parseOrDefault(opts.CorkColor, msaxDefaultCorkColor, "cork-color")
	if err != nil {
		return msaxNormalizedOpts{}, err
	}
	standColor, err := parseOrDefault(opts.StandColor, msaxDefaultStandColor, "stand-color")
	if err != nil {
		return msaxNormalizedOpts{}, err
	}

	return msaxNormalizedOpts{
		preset:          preset,
		scale:           opts.Scale,
		bellRadius:      opts.BellRadius,
		keys:            opts.Keys,
		stand:           opts.Stand,
		segments:        opts.Segments,
		seed:            opts.Seed,
		brassColor:      brassColor,
		pearlColor:      pearlColor,
		mouthpieceColor: mouthpieceColor,
		corkColor:       corkColor,
		standColor:      standColor,
	}, nil
}

type msaxMeshSet struct {
	body       *msaxSubmesh
	keywork    *msaxSubmesh
	pearl      *msaxSubmesh
	mouthpiece *msaxSubmesh
	cork       *msaxSubmesh
	stand      *msaxSubmesh
	velvet     *msaxSubmesh
}

// BuildMeshSaxophone constructs a deterministic procedural saxophone musical prop model.
func BuildMeshSaxophone(opts MeshSaxophoneOptions) (*scenemodel.Built, MeshSaxophoneReport, error) {
	cfg, err := msaxNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSaxophoneReport{}, err
	}

	meshes := &msaxMeshSet{
		body:       &msaxSubmesh{},
		keywork:    &msaxSubmesh{},
		pearl:      &msaxSubmesh{},
		mouthpiece: &msaxSubmesh{},
		cork:       &msaxSubmesh{},
		stand:      &msaxSubmesh{},
		velvet:     &msaxSubmesh{},
	}
	rng := msaxNewRNG(cfg.seed)

	switch cfg.preset {
	case "alto":
		msaxBuildCurved(cfg, rng, meshes, msaxAltoSpec())
	case "tenor":
		msaxBuildCurved(cfg, rng, meshes, msaxTenorSpec())
	case "baritone":
		msaxBuildBaritone(cfg, rng, meshes)
	case "soprano":
		msaxBuildSoprano(cfg, rng, meshes)
	case "stage":
		msaxBuildCurved(cfg, rng, meshes, msaxStageSpec())
	}

	// Ground the assembled saxophone (and optional stand) cleanly on Y = 0.
	allSubmeshes := []*msaxSubmesh{
		meshes.body,
		meshes.keywork,
		meshes.pearl,
		meshes.mouthpiece,
		meshes.cork,
		meshes.stand,
		meshes.velvet,
	}
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	bodyColor := cfg.brassColor
	bodyRough := float32(0.18)
	bodyMetal := float32(0.94)
	keyColor := [3]float64{
		math.Min(1.0, cfg.brassColor[0]*1.04),
		math.Min(1.0, cfg.brassColor[1]*1.03),
		math.Min(1.0, cfg.brassColor[2]*0.98),
	}
	keyRough := float32(0.14)
	keyMetal := float32(0.96)

	if cfg.preset == "stage" {
		stageBlack, _ := msaxParseHexRGBLinear(msaxStageBodyHex)
		bodyColor = stageBlack
		bodyRough = 0.46
		bodyMetal = 0.34
		keyColor = cfg.brassColor
		keyRough = 0.12
		keyMetal = 0.97
	}
	velvetRGB, _ := msaxParseHexRGBLinear(msaxStageVelvetHex)

	type msaxNamedPart struct {
		sub *msaxSubmesh
		mat scenemodel.Material
	}
	candidates := []msaxNamedPart{
		{
			sub: meshes.body,
			mat: scenemodel.Material{
				Name:      "sax_body",
				BaseColor: math3d.Vec4{X: float32(bodyColor[0]), Y: float32(bodyColor[1]), Z: float32(bodyColor[2]), W: 1.0},
				Roughness: bodyRough,
				Metallic:  bodyMetal,
			},
		},
		{
			sub: meshes.keywork,
			mat: scenemodel.Material{
				Name:      "sax_keywork",
				BaseColor: math3d.Vec4{X: float32(keyColor[0]), Y: float32(keyColor[1]), Z: float32(keyColor[2]), W: 1.0},
				Roughness: keyRough,
				Metallic:  keyMetal,
			},
		},
		{
			sub: meshes.pearl,
			mat: scenemodel.Material{
				Name:      "sax_pearl",
				BaseColor: math3d.Vec4{X: float32(cfg.pearlColor[0]), Y: float32(cfg.pearlColor[1]), Z: float32(cfg.pearlColor[2]), W: 1.0},
				Roughness: 0.16,
				Metallic:  0.18,
			},
		},
		{
			sub: meshes.mouthpiece,
			mat: scenemodel.Material{
				Name:      "sax_mouthpiece",
				BaseColor: math3d.Vec4{X: float32(cfg.mouthpieceColor[0]), Y: float32(cfg.mouthpieceColor[1]), Z: float32(cfg.mouthpieceColor[2]), W: 1.0},
				Roughness: 0.14,
				Metallic:  0.08,
			},
		},
		{
			sub: meshes.cork,
			mat: scenemodel.Material{
				Name:      "sax_cork",
				BaseColor: math3d.Vec4{X: float32(cfg.corkColor[0]), Y: float32(cfg.corkColor[1]), Z: float32(cfg.corkColor[2]), W: 1.0},
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			sub: meshes.stand,
			mat: scenemodel.Material{
				Name:      "sax_stand",
				BaseColor: math3d.Vec4{X: float32(cfg.standColor[0]), Y: float32(cfg.standColor[1]), Z: float32(cfg.standColor[2]), W: 1.0},
				Roughness: 0.38,
				Metallic:  0.78,
			},
		},
		{
			sub: meshes.velvet,
			mat: scenemodel.Material{
				Name:      "sax_velvet",
				BaseColor: math3d.Vec4{X: float32(velvetRGB[0]), Y: float32(velvetRGB[1]), Z: float32(velvetRGB[2]), W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(candidates))
	for _, c := range candidates {
		if len(c.sub.positions) == 0 {
			continue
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
	node := scene3d.NewNode("saxophone")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSaxophoneReport{}, fmt.Errorf("gen mesh saxophone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"saxophone": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "saxophone",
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

	rep := MeshSaxophoneReport{
		Preset:     cfg.preset,
		Scale:      cfg.scale,
		BellRadius: cfg.bellRadius,
		Keys:       cfg.keys,
		Stand:      cfg.stand,
		Segments:   cfg.segments,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  msaxCleanVec3(bMin),
		BoundsMax:  msaxCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSaxophoneGLB generates a procedural saxophone GLB and writes it atomically to outPath.
func WriteMeshSaxophoneGLB(outPath string, opts MeshSaxophoneOptions) (MeshSaxophoneReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSaxophoneReport{}, errors.New("gen mesh saxophone: output path is required")
	}

	built, rep, err := BuildMeshSaxophone(opts)
	if err != nil {
		return MeshSaxophoneReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSaxophoneReport{}, fmt.Errorf("gen mesh saxophone: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSaxophoneReport{}, fmt.Errorf("gen mesh saxophone: mkdir: %w", err)
	}
	if err := msaxWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSaxophoneReport{}, fmt.Errorf("gen mesh saxophone: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// msaxCurvedSpec parameterizes curved J-shaped saxophones (alto, tenor, stage).
type msaxCurvedSpec struct {
	bodyTopY     float64
	bodyBotY     float64
	bowRadius    float64
	bellTopY     float64
	bellLeanX    float64
	rNeckSocket  float64
	rBowStart    float64
	rBellBase    float64
	rBellLip     float64
	neckRiseY    float64
	neckReachX   float64
	neckDipX     float64
	neckDipY     float64
	rNeckEnd     float64
	mpLen        float64
	standHeight  float64
	standSpread  float64
	velvetPads   bool
	keyGuardRows int
}

func msaxAltoSpec() msaxCurvedSpec {
	return msaxCurvedSpec{
		bodyTopY:     0.58,
		bodyBotY:     0.18,
		bowRadius:    0.068,
		bellTopY:     0.42,
		bellLeanX:    0.018,
		rNeckSocket:  0.0135,
		rBowStart:    0.034,
		rBellBase:    0.045,
		rBellLip:     0.066,
		neckRiseY:    0.085,
		neckReachX:   -0.125,
		neckDipX:     0.0,
		neckDipY:     0.0,
		rNeckEnd:     0.0082,
		mpLen:        0.072,
		standHeight:  0.34,
		standSpread:  0.175,
		velvetPads:   false,
		keyGuardRows: 2,
	}
}

func msaxTenorSpec() msaxCurvedSpec {
	return msaxCurvedSpec{
		bodyTopY:     0.70,
		bodyBotY:     0.20,
		bowRadius:    0.082,
		bellTopY:     0.50,
		bellLeanX:    0.024,
		rNeckSocket:  0.0155,
		rBowStart:    0.041,
		rBellBase:    0.054,
		rBellLip:     0.079,
		neckRiseY:    0.095,
		neckReachX:   -0.165,
		neckDipX:     0.036,
		neckDipY:     0.045,
		rNeckEnd:     0.0096,
		mpLen:        0.086,
		standHeight:  0.40,
		standSpread:  0.21,
		velvetPads:   false,
		keyGuardRows: 3,
	}
}

func msaxStageSpec() msaxCurvedSpec {
	sp := msaxAltoSpec()
	sp.velvetPads = true
	sp.rBellLip = 0.069
	return sp
}

// msaxBuildCurved builds alto, tenor, and stage saxophones with conical body, U-bow,
// flared bell with rolled wire rim & inner cavity, S-neck, cork, ebonite mouthpiece + reed + ligature,
// keywork with mother-of-pearl touchpieces and rod linkages, and optional folding tripod stand.
func msaxBuildCurved(cfg msaxNormalizedOpts, rng *msaxRNG, m *msaxMeshSet, sp msaxCurvedSpec) {
	S := cfg.scale
	segs := cfg.segments
	// Subtle deterministic variation from seed.
	leanJitter := (rng.Float64() - 0.5) * 0.006
	bellLipR := sp.rBellLip * cfg.bellRadius * S

	bodyTop := msaxVec3{0, sp.bodyTopY * S, 0}
	bodyBot := msaxVec3{0, sp.bodyBotY * S, 0}
	bowR := sp.bowRadius * S
	bowCenter := msaxVec3{bowR, sp.bodyBotY * S, 0}
	bellBase := msaxVec3{2.0 * bowR, sp.bodyBotY * S, 0}
	bellTop := msaxVec3{2.0*bowR + (sp.bellLeanX+leanJitter)*S, sp.bellTopY * S, 0}

	// 1. Conical main body tube (top -> bow joint).
	bodyPts, bodyRads := msaxSampleLine(bodyTop, bodyBot, sp.rNeckSocket*S, sp.rBowStart*S, 14)
	msaxAddSweptTube(m.body, bodyPts, bodyRads, segs, false, false, false)

	// Neck receiver collar & tightening screw at top of body.
	msaxAddTorusOriented(m.keywork, bodyTop, msaxVec3{0, 1, 0}, sp.rNeckSocket*S*1.12, 0.0032*S, segs, 8)
	msaxAddCylinderOriented(m.keywork,
		msaxAdd(bodyTop, msaxVec3{-sp.rNeckSocket * S * 1.1, -0.006 * S, 0.008 * S}),
		msaxAdd(bodyTop, msaxVec3{-sp.rNeckSocket * S * 1.1, -0.006 * S, 0.024 * S}),
		0.0022*S, 0.0038*S, 8, 0, false, true, true)

	// 2. Smooth 180-degree U-bow bend.
	bowSteps := 18
	bowPts := make([]msaxVec3, bowSteps+1)
	bowRads := make([]float64, bowSteps+1)
	for i := 0; i <= bowSteps; i++ {
		t := float64(i) / float64(bowSteps)
		ang := math.Pi + t*math.Pi // pi -> 2*pi (left -> bottom -> right)
		bowPts[i] = msaxVec3{
			x: bowCenter.x + bowR*math.Cos(ang),
			y: bowCenter.y + bowR*math.Sin(ang),
			z: 0,
		}
		bowRads[i] = msaxLerp(sp.rBowStart*S, sp.rBellBase*S, t)
	}
	msaxAddSweptTube(m.body, bowPts, bowRads, segs, false, false, false)

	// Bow-to-body and bow-to-bell reinforcement ferrule rings.
	msaxAddTorusOriented(m.keywork, bodyBot, msaxVec3{0, 1, 0}, sp.rBowStart*S*1.04, 0.0035*S, segs, 8)
	msaxAddTorusOriented(m.keywork, bellBase, msaxVec3{0, 1, 0}, sp.rBellBase*S*1.04, 0.0038*S, segs, 8)

	// Protective bow guard strip along outer bottom arc.
	guardPts := make([]msaxVec3, 9)
	guardRads := make([]float64, 9)
	for i := 0; i < 9; i++ {
		t := 0.18 + 0.64*float64(i)/8.0
		ang := math.Pi + t*math.Pi
		rTube := msaxLerp(sp.rBowStart*S, sp.rBellBase*S, t)
		radOut := bowR + rTube + 0.0018*S
		guardPts[i] = msaxVec3{
			x: bowCenter.x + radOut*math.Cos(ang),
			y: bowCenter.y + radOut*math.Sin(ang),
			z: 0,
		}
		guardRads[i] = 0.0045 * S
	}
	msaxAddSweptTube(m.keywork, guardPts, guardRads, 10, true, true, false)

	// 3. Flared acoustic bell (outer surface + rolled wire rim + inner cavity).
	bellSteps := 18
	bellOuterPts := make([]msaxVec3, bellSteps+1)
	bellOuterRads := make([]float64, bellSteps+1)
	bellInnerRads := make([]float64, bellSteps+1)
	bellWall := 0.0022 * S
	for i := 0; i <= bellSteps; i++ {
		t := float64(i) / float64(bellSteps)
		bellOuterPts[i] = msaxLerpVec3(bellBase, bellTop, t)
		// Exponential acoustic horn flare near the lip.
		flare := math.Pow(t, 2.7)
		rOut := sp.rBellBase*S + (bellLipR-sp.rBellBase*S)*flare
		bellOuterRads[i] = rOut
		rIn := rOut - bellWall
		if rIn < 0.002*S {
			rIn = 0.002 * S
		}
		bellInnerRads[i] = rIn
	}
	msaxAddSweptTube(m.body, bellOuterPts, bellOuterRads, segs, false, false, false)
	// Inner bell cavity uses keywork material (gleaming gold interior on stage preset, polished brass on others).
	msaxAddSweptTube(m.keywork, bellOuterPts, bellInnerRads, segs, true, false, true)

	// Rolled wire rim torus at the bell lip.
	bellAxis := msaxUnit(msaxSub(bellTop, bellBase))
	msaxAddTorusOriented(m.keywork, bellTop, bellAxis, bellLipR-bellWall*0.5, bellWall*1.35, segs, 10)

	// 4. Bell-to-body structural brace ring and strut.
	braceY := (sp.bodyBotY + (sp.bellTopY-sp.bodyBotY)*0.52) * S
	tBell := (braceY - bellBase.y) / (bellTop.y - bellBase.y)
	braceBellPt := msaxLerpVec3(bellBase, bellTop, tBell)
	braceBodyPt := msaxVec3{0, braceY, 0}
	rBellAtBrace := sp.rBellBase*S + (bellLipR-sp.rBellBase*S)*math.Pow(tBell, 2.7)
	rBodyAtBrace := msaxLerp(sp.rNeckSocket*S, sp.rBowStart*S, (bodyTop.y-braceY)/(bodyTop.y-bodyBot.y))

	msaxAddTorusOriented(m.keywork, braceBellPt, bellAxis, rBellAtBrace*1.02, 0.0028*S, segs, 8)
	msaxAddTorusOriented(m.keywork, braceBodyPt, msaxVec3{0, 1, 0}, rBodyAtBrace*1.04, 0.0028*S, segs, 8)
	strutStart := msaxVec3{rBodyAtBrace, braceY, 0}
	strutEnd := msaxVec3{braceBellPt.x - rBellAtBrace, braceY, 0}
	if strutEnd.x > strutStart.x+0.004*S {
		strutMid := msaxLerpVec3(strutStart, strutEnd, 0.5)
		msaxAddCylinderOriented(m.keywork, strutStart, strutEnd, 0.0032*S, 0.0032*S, 10, 0, false, true, true)
		msaxAddTorusOriented(m.keywork, strutMid, msaxVec3{0, 0, 1}, 0.011*S, 0.0026*S, 14, 8)
	}

	// 5. Arched S-neck (crook), cork, ebonite mouthpiece, cane reed, and double-ring ligature.
	neckPts, neckRads := msaxBuildCurvedNeckCurve(bodyTop, sp, S, 16)
	msaxAddSweptTube(m.body, neckPts, neckRads, segs, true, false, false)

	// Octave key arch lever on top of the neck.
	if cfg.keys && len(neckPts) >= 10 {
		octStart := msaxAdd(neckPts[2], msaxVec3{0, neckRads[2] + 0.006*S, 0})
		octMid := msaxAdd(neckPts[6], msaxVec3{0, neckRads[6] + 0.013*S, 0})
		octEnd := msaxAdd(neckPts[10], msaxVec3{0, neckRads[10] + 0.004*S, 0})
		msaxAddCylinderOriented(m.keywork, octStart, octMid, 0.0018*S, 0.0018*S, 8, 0, false, true, true)
		msaxAddCylinderOriented(m.keywork, octMid, octEnd, 0.0018*S, 0.0016*S, 8, 0, false, true, true)
		msaxAddCylinderOriented(m.keywork, neckPts[10], octEnd, 0.0036*S, 0.0036*S, 10, 0, false, true, true)
	}

	neckEnd := neckPts[len(neckPts)-1]
	neckDir := msaxUnit(msaxSub(neckEnd, neckPts[len(neckPts)-2]))
	msaxAddMouthpieceAssembly(m, neckEnd, neckDir, sp.rNeckEnd*S, sp.mpLen*S, segs)

	// 6. Keywork: mother-of-pearl key stack, rods, palm keys, pinky table, bell key guards, thumb hook.
	if cfg.keys {
		msaxAddCurvedKeywork(m, rng, bodyTop, bodyBot, sp.rNeckSocket*S, sp.rBowStart*S, bellBase, bellTop, sp.rBellBase*S, bellLipR, sp.keyGuardRows, S, segs)
	}

	// 7. Folding tubular tripod stand.
	if cfg.stand {
		msaxAddCurvedStand(m, bowCenter, bowR, bellBase, bellTop, sp.rBellBase*S, bellLipR, sp.standHeight*S, sp.standSpread*S, sp.velvetPads, S, segs)
	}
}

func msaxBuildCurvedNeckCurve(start msaxVec3, sp msaxCurvedSpec, S float64, steps int) ([]msaxVec3, []float64) {
	// Cubic Bezier for alto/stage, extended S-curve for tenor (when neckDipX > 0).
	p0 := start
	p1 := msaxAdd(start, msaxVec3{sp.neckDipX * S, sp.neckRiseY * 0.78 * S, 0})
	p2 := msaxAdd(start, msaxVec3{sp.neckReachX * 0.55 * S, (sp.neckRiseY + sp.neckDipY*0.45) * S, 0})
	p3 := msaxAdd(start, msaxVec3{sp.neckReachX * S, (sp.neckRiseY*0.62 - sp.neckDipY*0.18) * S, 0})

	pts := make([]msaxVec3, steps+1)
	rads := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		pts[i] = msaxCubicBezier(p0, p1, p2, p3, t)
		rads[i] = msaxLerp(sp.rNeckSocket*S, sp.rNeckEnd*S, t)
	}
	return pts, rads
}

// msaxBuildBaritone builds the massive tall looped-neck low-A baritone saxophone with
// long double-bend upper coil, towering wide bell, dual braces, full keywork, and heavy tripod stand.
func msaxBuildBaritone(cfg msaxNormalizedOpts, rng *msaxRNG, m *msaxMeshSet) {
	S := cfg.scale
	segs := cfg.segments
	leanJitter := (rng.Float64() - 0.5) * 0.008

	bodyTopY := 0.86 * S
	bodyBotY := 0.22 * S
	bowR := 0.098 * S
	rLoopStart := 0.019 * S
	rBowStart := 0.050 * S
	rBellBase := 0.068 * S
	bellLipR := 0.104 * cfg.bellRadius * S
	bellTopY := 0.78 * S

	bodyTop := msaxVec3{0, bodyTopY, 0}
	bodyBot := msaxVec3{0, bodyBotY, 0}
	bowCenter := msaxVec3{bowR, bodyBotY, 0}
	bellBase := msaxVec3{2.0 * bowR, bodyBotY, 0}
	bellTop := msaxVec3{2.0*bowR + (0.028+leanJitter)*S, bellTopY, 0}

	// 1. Long conical main body tube.
	bodyPts, bodyRads := msaxSampleLine(bodyTop, bodyBot, rLoopStart, rBowStart, 18)
	msaxAddSweptTube(m.body, bodyPts, bodyRads, segs, false, false, false)

	// 2. Massive double-bend upper coil / pigtail loop at top of baritone body.
	// Rises from bodyTop, curves backward (-X) and down, loops forward (+X) and up to the mouthpiece neck.
	loopPts := make([]msaxVec3, 0, 29)
	loopRads := make([]float64, 0, 29)
	loopSteps := 28
	c1 := msaxVec3{-0.042 * S, bodyTopY + 0.095*S, 0}
	c2 := msaxVec3{-0.072 * S, bodyTopY - 0.055*S, 0}
	c3 := msaxVec3{-0.015 * S, bodyTopY + 0.035*S, 0}
	c4 := msaxVec3{-0.165 * S, bodyTopY + 0.055*S, 0}
	rNeckEnd := 0.0112 * S

	// Split into two smooth cubic segments joined cleanly at the bottom of the upper coil.
	midLoop := msaxVec3{-0.055 * S, bodyTopY - 0.010*S, 0.016 * S}
	half := loopSteps / 2
	for i := 0; i <= half; i++ {
		t := float64(i) / float64(half)
		p := msaxCubicBezier(bodyTop, c1, msaxAdd(c2, msaxVec3{0, 0.03 * S, 0.010 * S}), midLoop, t)
		loopPts = append(loopPts, p)
		loopRads = append(loopRads, msaxLerp(rLoopStart, 0.0145*S, t))
	}
	for i := 1; i <= half; i++ {
		t := float64(i) / float64(half)
		p := msaxCubicBezier(midLoop, msaxAdd(c3, msaxVec3{0, -0.02 * S, 0.016 * S}), msaxAdd(c3, msaxVec3{-0.05 * S, 0.06 * S, 0.006 * S}), c4, t)
		loopPts = append(loopPts, p)
		loopRads = append(loopRads, msaxLerp(0.0145*S, rNeckEnd, t))
	}
	msaxAddSweptTube(m.body, loopPts, loopRads, segs, false, false, false)

	// Upper loop receiver ring & brace.
	msaxAddTorusOriented(m.keywork, bodyTop, msaxVec3{0, 1, 0}, rLoopStart*1.12, 0.0038*S, segs, 8)
	msaxAddCylinderOriented(m.keywork, msaxVec3{0, bodyTopY - 0.03*S, 0}, midLoop, 0.0035*S, 0.0035*S, 8, 0, false, true, true)

	// Mouthpiece at end of coiled baritone neck.
	neckEnd := loopPts[len(loopPts)-1]
	neckDir := msaxUnit(msaxSub(neckEnd, loopPts[len(loopPts)-2]))
	msaxAddMouthpieceAssembly(m, neckEnd, neckDir, rNeckEnd, 0.098*S, segs)

	// 3. Deep wide lower U-bow.
	bowSteps := 20
	bowPts := make([]msaxVec3, bowSteps+1)
	bowRads := make([]float64, bowSteps+1)
	for i := 0; i <= bowSteps; i++ {
		t := float64(i) / float64(bowSteps)
		ang := math.Pi + t*math.Pi
		bowPts[i] = msaxVec3{
			x: bowCenter.x + bowR*math.Cos(ang),
			y: bowCenter.y + bowR*math.Sin(ang),
			z: 0,
		}
		bowRads[i] = msaxLerp(rBowStart, rBellBase, t)
	}
	msaxAddSweptTube(m.body, bowPts, bowRads, segs, false, false, false)
	msaxAddTorusOriented(m.keywork, bodyBot, msaxVec3{0, 1, 0}, rBowStart*1.05, 0.0045*S, segs, 8)
	msaxAddTorusOriented(m.keywork, bellBase, msaxVec3{0, 1, 0}, rBellBase*1.05, 0.0048*S, segs, 8)

	// Heavy bow guard.
	guardPts := make([]msaxVec3, 11)
	guardRads := make([]float64, 11)
	for i := 0; i < 11; i++ {
		t := 0.14 + 0.72*float64(i)/10.0
		ang := math.Pi + t*math.Pi
		rTube := msaxLerp(rBowStart, rBellBase, t)
		radOut := bowR + rTube + 0.0024*S
		guardPts[i] = msaxVec3{
			x: bowCenter.x + radOut*math.Cos(ang),
			y: bowCenter.y + radOut*math.Sin(ang),
			z: 0,
		}
		guardRads[i] = 0.0062 * S
	}
	msaxAddSweptTube(m.keywork, guardPts, guardRads, 10, true, true, false)

	// 4. Towering wide low-A bell.
	bellSteps := 20
	bellOuterPts := make([]msaxVec3, bellSteps+1)
	bellOuterRads := make([]float64, bellSteps+1)
	bellInnerRads := make([]float64, bellSteps+1)
	bellWall := 0.0028 * S
	for i := 0; i <= bellSteps; i++ {
		t := float64(i) / float64(bellSteps)
		bellOuterPts[i] = msaxLerpVec3(bellBase, bellTop, t)
		flare := math.Pow(t, 2.8)
		rOut := rBellBase + (bellLipR-rBellBase)*flare
		bellOuterRads[i] = rOut
		bellInnerRads[i] = math.Max(0.003*S, rOut-bellWall)
	}
	msaxAddSweptTube(m.body, bellOuterPts, bellOuterRads, segs, false, false, false)
	msaxAddSweptTube(m.keywork, bellOuterPts, bellInnerRads, segs, true, false, true)
	bellAxis := msaxUnit(msaxSub(bellTop, bellBase))
	msaxAddTorusOriented(m.keywork, bellTop, bellAxis, bellLipR-bellWall*0.5, bellWall*1.45, segs, 10)

	// Dual bell-to-body structural braces.
	for _, frac := range []float64{0.34, 0.72} {
		braceY := bodyBotY + (bellTopY-bodyBotY)*frac
		tBell := (braceY - bellBase.y) / (bellTop.y - bellBase.y)
		braceBellPt := msaxLerpVec3(bellBase, bellTop, tBell)
		braceBodyPt := msaxVec3{0, braceY, 0}
		rBellAt := rBellBase + (bellLipR-rBellBase)*math.Pow(tBell, 2.8)
		rBodyAt := msaxLerp(rLoopStart, rBowStart, (bodyTopY-braceY)/(bodyTopY-bodyBotY))
		msaxAddTorusOriented(m.keywork, braceBellPt, bellAxis, rBellAt*1.02, 0.0036*S, segs, 8)
		msaxAddTorusOriented(m.keywork, braceBodyPt, msaxVec3{0, 1, 0}, rBodyAt*1.04, 0.0036*S, segs, 8)
		s0 := msaxVec3{rBodyAt, braceY, 0}
		s1 := msaxVec3{braceBellPt.x - rBellAt, braceY, 0}
		if s1.x > s0.x+0.005*S {
			msaxAddCylinderOriented(m.keywork, s0, s1, 0.0044*S, 0.0044*S, 10, 0, false, true, true)
		}
	}

	// 5. Keywork + large bell key guards.
	if cfg.keys {
		msaxAddCurvedKeywork(m, rng, bodyTop, bodyBot, rLoopStart, rBowStart, bellBase, bellTop, rBellBase, bellLipR, 3, S, segs)
	}

	// 6. Heavy-duty folding tripod stand.
	if cfg.stand {
		msaxAddCurvedStand(m, bowCenter, bowR, bellBase, bellTop, rBellBase, bellLipR, 0.50*S, 0.25*S, false, S, segs)
	}
}

// msaxBuildSoprano builds a sleek straight conical brass soprano saxophone with downward-flared bell,
// pearl key row, rod linkages, neck cork + ebonite mouthpiece at top, and optional vertical peg tripod stand.
func msaxBuildSoprano(cfg msaxNormalizedOpts, rng *msaxRNG, m *msaxMeshSet) {
	S := cfg.scale
	segs := cfg.segments
	tiltJitter := (rng.Float64() - 0.5) * 0.004

	bellLipY := 0.14 * S
	bellFlareTopY := 0.27 * S
	bodyTopY := 0.68 * S
	rTop := 0.0085 * S
	rBellNeck := 0.026 * S
	bellLipR := 0.046 * cfg.bellRadius * S
	bellWall := 0.0018 * S

	// 1. Straight conical tube + smooth downward-flared acoustic bell.
	totalSteps := 26
	outerPts := make([]msaxVec3, totalSteps+1)
	outerRads := make([]float64, totalSteps+1)
	for i := 0; i <= totalSteps; i++ {
		t := float64(i) / float64(totalSteps) // 0 at top -> 1 at bell lip
		y := msaxLerp(bodyTopY, bellLipY, t)
		x := tiltJitter * S * t
		outerPts[i] = msaxVec3{x, y, 0}
		if y >= bellFlareTopY {
			ft := (bodyTopY - y) / (bodyTopY - bellFlareTopY)
			outerRads[i] = msaxLerp(rTop, rBellNeck, ft)
		} else {
			ft := (bellFlareTopY - y) / (bellFlareTopY - bellLipY)
			outerRads[i] = rBellNeck + (bellLipR-rBellNeck)*math.Pow(ft, 2.5)
		}
	}
	msaxAddSweptTube(m.body, outerPts, outerRads, segs, true, false, false)

	// Inner bell cavity (bottom flare section).
	innerSteps := 10
	innerPts := make([]msaxVec3, innerSteps+1)
	innerRads := make([]float64, innerSteps+1)
	for i := 0; i <= innerSteps; i++ {
		t := float64(i) / float64(innerSteps)
		y := msaxLerp(bellFlareTopY, bellLipY, t)
		innerPts[i] = msaxVec3{tiltJitter * S * (0.78 + 0.22*t), y, 0}
		rOut := rBellNeck + (bellLipR-rBellNeck)*math.Pow(t, 2.5)
		innerRads[i] = math.Max(0.002*S, rOut-bellWall)
	}
	msaxAddSweptTube(m.keywork, innerPts, innerRads, segs, true, false, true)

	// Rolled wire rim at bottom bell lip.
	lipCenter := outerPts[len(outerPts)-1]
	msaxAddTorusOriented(m.keywork, lipCenter, msaxVec3{0, -1, 0}, bellLipR-bellWall*0.5, bellWall*1.3, segs, 10)
	// Decorative collar ring above bell flare.
	msaxAddTorusOriented(m.keywork, msaxVec3{tiltJitter * S * 0.78, bellFlareTopY, 0}, msaxVec3{0, 1, 0}, rBellNeck*1.05, 0.0024*S, segs, 8)

	// 2. Cork + ebonite mouthpiece + reed + ligature at top pointing straight up (+Y).
	msaxAddMouthpieceAssembly(m, msaxVec3{0, bodyTopY, 0}, msaxVec3{0, 1, 0}, rTop*0.95, 0.062*S, segs)

	// 3. Pearl key row & parallel rod linkages along the front (+Z) of the straight conical body.
	if cfg.keys {
		rodX := 0.016 * S
		for _, side := range []float64{-1, 1} {
			rTopPt := msaxVec3{side * (rTop + 0.007*S), bodyTopY - 0.04*S, 0.008 * S}
			rBotPt := msaxVec3{side * (rBellNeck + 0.008*S), bellFlareTopY + 0.01*S, 0.012 * S}
			msaxAddCylinderOriented(m.keywork, rTopPt, rBotPt, 0.0016*S, 0.0016*S, 8, 0, false, true, true)
			// Mounting posts.
			for p := 0; p < 4; p++ {
				pt := msaxLerpVec3(rTopPt, rBotPt, float64(p)/3.0)
				bodyPt := msaxVec3{0, pt.y, 0}
				msaxAddCylinderOriented(m.keywork, bodyPt, pt, 0.0014*S, 0.0014*S, 6, 0, false, true, true)
			}
		}

		// 7 main front mother-of-pearl key cups running down the soprano body.
		keyCount := 7
		for i := 0; i < keyCount; i++ {
			t := 0.14 + 0.74*float64(i)/float64(keyCount-1)
			ky := msaxLerp(bodyTopY, bellFlareTopY, t)
			rBody := msaxLerp(rTop, rBellNeck, t)
			cupR := (0.0068 + 0.0022*t) * S
			cupH := 0.0042 * S
			// Chimney + brass key cup + domed mother-of-pearl inlay.
			pBase := msaxVec3{0, ky, rBody * 0.92}
			pCupTop := msaxVec3{0, ky, rBody + cupH*1.45}
			msaxAddCylinderOriented(m.keywork, pBase, msaxVec3{0, ky, rBody + cupH*0.5}, cupR*0.86, cupR*0.86, 12, 0, false, true, true)
			msaxAddCylinderOriented(m.keywork, msaxVec3{0, ky, rBody + cupH*0.45}, pCupTop, cupR, cupR*0.95, 12, 0, false, true, true)
			msaxAddEllipsoid(m.pearl, msaxAdd(pCupTop, msaxVec3{0, 0, 0.0006 * S}), cupR*0.74, cupR*0.74, cupH*0.36, 10, 6)
			// Connecting arm to side rod.
			side := 1.0
			if i%2 == 1 {
				side = -1.0
			}
			msaxAddCylinderOriented(m.keywork, msaxVec3{0, ky, rBody + cupH*0.8}, msaxVec3{side * (rBody + rodX*0.45), ky, 0.010 * S}, 0.0012*S, 0.0012*S, 6, 0, false, true, true)
		}

		// Back thumb hook (-Z).
		hookY := msaxLerp(bodyTopY, bellFlareTopY, 0.56)
		rHook := msaxLerp(rTop, rBellNeck, 0.56)
		msaxAddCylinderOriented(m.keywork,
			msaxVec3{0, hookY, -rHook * 0.9},
			msaxVec3{0, hookY - 0.006*S, -(rHook + 0.014*S)},
			0.0022*S, 0.0028*S, 8, 0, false, true, true)
	}

	// 4. Compact folding tripod peg stand rising into the downward-flared bell.
	if cfg.stand {
		hubY := 0.065 * S
		pegTopY := bellLipY + 0.095*S
		// Central vertical peg + padded velvet/rubber cone inside bell.
		msaxAddCylinderOriented(m.stand, msaxVec3{0, hubY, 0}, msaxVec3{0, bellLipY, 0}, 0.009*S, 0.008*S, 12, 0, false, true, true)
		msaxAddCylinderOriented(m.mouthpiece, msaxVec3{0, bellLipY - 0.005*S, 0}, msaxVec3{0, pegTopY, 0}, 0.022*S, 0.011*S, 14, 0, false, true, true)
		// Tripod hub collar.
		msaxAddCylinderOriented(m.stand, msaxVec3{0, hubY - 0.016*S, 0}, msaxVec3{0, hubY + 0.018*S, 0}, 0.016*S, 0.015*S, 12, 0, false, true, true)
		// Three splayed folding legs at 120 degrees.
		legSpread := 0.145 * S
		for i := 0; i < 3; i++ {
			ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
			foot := msaxVec3{legSpread * math.Cos(ang), 0.008 * S, legSpread * math.Sin(ang)}
			hip := msaxVec3{0.012 * S * math.Cos(ang), hubY, 0.012 * S * math.Sin(ang)}
			msaxAddCylinderOriented(m.stand, hip, foot, 0.0055*S, 0.0048*S, 10, 0, false, true, true)
			msaxAddEllipsoid(m.mouthpiece, msaxVec3{foot.x, 0.007 * S, foot.z}, 0.0085*S, 0.007*S, 0.0085*S, 10, 6)
		}
	}
}

// msaxAddMouthpieceAssembly builds the tan neck cork, glossy black ebonite mouthpiece with
// tapered chisel beak, double-ring brass ligature with thumbscrews, and flat tan cane reed.
func msaxAddMouthpieceAssembly(m *msaxMeshSet, origin, dir msaxVec3, neckR, mpLen float64, segs int) {
	u, v, w := msaxOrthoBasis(dir)
	// Ensure u points roughly "up/top" of beak so reed sits on the underside.
	if math.Abs(w.y) < 0.92 {
		u = msaxUnit(msaxCross(msaxVec3{0, 0, 1}, w))
		if u.y < 0 {
			u = msaxScale(u, -1)
		}
		v = msaxUnit(msaxCross(w, u))
	}

	// 1. Tan cork sleeve wrapping the end of the neck.
	corkLen := mpLen * 0.28
	corkEnd := msaxAdd(origin, msaxScale(w, corkLen))
	msaxAddCylinderOriented(m.cork, origin, corkEnd, neckR*1.08, neckR*1.06, segs, 0, false, true, true)

	// 2. Ebonite mouthpiece cylindrical shank.
	shankStart := msaxAdd(origin, msaxScale(w, corkLen*0.65))
	shankEnd := msaxAdd(origin, msaxScale(w, corkLen*0.65+mpLen*0.52))
	mpR := neckR * 1.24
	msaxAddCylinderOriented(m.mouthpiece, shankStart, shankEnd, mpR, mpR*0.96, segs, 0, false, true, true)

	// 3. Tapered chisel beak tip (sloped top, flat reed table underneath).
	beakLen := mpLen * 0.48
	beakEnd := msaxAdd(shankEnd, msaxScale(w, beakLen))
	beakSteps := 8
	for i := 0; i < beakSteps; i++ {
		t0 := float64(i) / float64(beakSteps)
		t1 := float64(i+1) / float64(beakSteps)
		p0 := msaxLerpVec3(shankEnd, beakEnd, t0)
		p1 := msaxLerpVec3(shankEnd, beakEnd, t1)
		// Shift slightly downward (-u) as top slopes toward the flat reed table.
		r0 := mpR * (0.96 - 0.56*t0)
		r1 := mpR * (0.96 - 0.56*t1)
		off0 := -mpR * 0.42 * t0
		off1 := -mpR * 0.42 * t1
		msaxAddCylinderOriented(m.mouthpiece,
			msaxAdd(p0, msaxScale(u, off0)),
			msaxAdd(p1, msaxScale(u, off1)),
			r0, r1, segs, 0, false, i == 0, i == beakSteps-1)
	}

	// 4. Flat tan cane reed along the underside (-u) of the mouthpiece.
	reedCenter := msaxAdd(
		msaxLerpVec3(shankStart, beakEnd, 0.54),
		msaxScale(u, -mpR*0.96),
	)
	msaxAddBoxOriented(m.cork, reedCenter, u, v, w, mpR*0.14, mpR*0.68, mpLen*0.42)

	// 5. Double-ring brass ligature with twin thumbscrews.
	for _, frac := range []float64{0.22, 0.44} {
		ligPos := msaxLerpVec3(shankStart, beakEnd, frac)
		msaxAddTorusOriented(m.keywork, ligPos, w, mpR*1.02, mpR*0.14, segs, 8)
		screwBase := msaxAdd(ligPos, msaxScale(u, -mpR*1.08))
		screwTip := msaxAdd(ligPos, msaxScale(u, -mpR*1.58))
		msaxAddCylinderOriented(m.keywork, screwBase, screwTip, mpR*0.16, mpR*0.24, 8, 0, false, true, true)
	}
}

// msaxAddCurvedKeywork populates the body tube and bell with mother-of-pearl key cups,
// side palm keys, pinky spatula cluster, parallel rod linkages on posts, thumb hook, and bell key guards.
func msaxAddCurvedKeywork(
	m *msaxMeshSet,
	rng *msaxRNG,
	bodyTop, bodyBot msaxVec3,
	rTop, rBot float64,
	bellBase, bellTop msaxVec3,
	rBellBase, rBellLip float64,
	guardRows int,
	S float64,
	segs int,
) {
	// Side rod linkages mounted on posts on both +Z and -Z faces of the main body tube.
	for _, zSign := range []float64{-1, 1} {
		rodTop := msaxVec3{-0.008 * S, msaxLerp(bodyTop.y, bodyBot.y, 0.12), zSign * (rTop + 0.011*S)}
		rodBot := msaxVec3{-0.008 * S, msaxLerp(bodyTop.y, bodyBot.y, 0.88), zSign * (rBot + 0.012*S)}
		msaxAddCylinderOriented(m.keywork, rodTop, rodBot, 0.0020*S, 0.0020*S, 8, 0, false, true, true)

		// Second auxiliary side rod slightly offset toward +X.
		rod2Top := msaxVec3{0.010 * S, msaxLerp(bodyTop.y, bodyBot.y, 0.18), zSign * (rTop + 0.010*S)}
		rod2Bot := msaxVec3{0.010 * S, msaxLerp(bodyTop.y, bodyBot.y, 0.82), zSign * (rBot + 0.011*S)}
		msaxAddCylinderOriented(m.keywork, rod2Top, rod2Bot, 0.0017*S, 0.0017*S, 8, 0, false, true, true)

		for p := 0; p < 5; p++ {
			t := float64(p) / 4.0
			pt := msaxLerpVec3(rodTop, rodBot, t)
			msaxAddCylinderOriented(m.keywork, msaxVec3{0, pt.y, 0}, pt, 0.0016*S, 0.0016*S, 6, 0, false, true, true)
		}
	}

	// Main front stack of 6 mother-of-pearl key cups (3 upper left-hand + 3 lower right-hand) facing -X.
	keyFracs := []float64{0.18, 0.27, 0.36, 0.52, 0.62, 0.72}
	for i, t := range keyFracs {
		ky := msaxLerp(bodyTop.y, bodyBot.y, t)
		rBody := msaxLerp(rTop, rBot, t)
		cupR := (0.0085 + 0.0042*t) * S
		cupH := 0.0052 * S
		// Slight ergonomic offset around -X face.
		zOff := (rng.Float64() - 0.5) * 0.002 * S
		if i == 0 || i == 3 {
			zOff = 0.003 * S
		}
		// Tone hole chimney + brass key cup + domed iridescent mother-of-pearl inlay.
		pTube := msaxVec3{-rBody * 0.90, ky, zOff}
		pCupBot := msaxVec3{-(rBody + cupH*0.45), ky, zOff}
		pCupTop := msaxVec3{-(rBody + cupH*1.35), ky, zOff}
		msaxAddCylinderOriented(m.keywork, pTube, pCupBot, cupR*0.84, cupR*0.84, 12, 0, false, true, true)
		msaxAddCylinderOriented(m.keywork, pCupBot, pCupTop, cupR, cupR*0.94, 12, 0, false, true, true)
		msaxAddEllipsoid(m.pearl, msaxAdd(pCupTop, msaxVec3{-0.0008 * S, 0, 0}), cupH*0.36, cupR*0.76, cupR*0.76, 10, 6)
		// Linkage arm connecting cup to side rod.
		sideZ := 1.0
		if i >= 3 {
			sideZ = -1.0
		}
		msaxAddCylinderOriented(m.keywork, pCupBot, msaxVec3{-0.008 * S, ky, sideZ * (rBody + 0.011*S)}, 0.0014*S, 0.0014*S, 6, 0, false, true, true)
	}

	// Side palm keys (3 elongated brass spatulas near top left of body).
	for i := 0; i < 3; i++ {
		t := 0.09 + 0.055*float64(i)
		ky := msaxLerp(bodyTop.y, bodyBot.y, t)
		rBody := msaxLerp(rTop, rBot, t)
		cx := -(rBody + 0.012*S)
		cz := (0.012 + 0.005*float64(i)) * S
		msaxAddBoxOriented(m.keywork,
			msaxVec3{cx, ky, cz},
			msaxVec3{1, 0, 0}, msaxVec3{0, 1, 0}, msaxVec3{0, 0, 1},
			0.0025*S, 0.0095*S, 0.0042*S)
		msaxAddCylinderOriented(m.keywork, msaxVec3{-rBody * 0.8, ky, 0.004 * S}, msaxVec3{cx, ky, cz}, 0.0015*S, 0.0015*S, 6, 0, false, true, true)
	}

	// Left-hand pinky table cluster (4 spatula keys near mid-lower body).
	tableY := msaxLerp(bodyTop.y, bodyBot.y, 0.45)
	rTable := msaxLerp(rTop, rBot, 0.45)
	for i := 0; i < 4; i++ {
		offY := (float64(i) - 1.5) * 0.011 * S
		msaxAddBoxOriented(m.keywork,
			msaxVec3{-0.006 * S, tableY + offY, rTable + 0.015*S},
			msaxVec3{1, 0, 0}, msaxVec3{0, 1, 0}, msaxVec3{0, 0, 1},
			0.008*S, 0.0042*S, 0.0024*S)
	}

	// Right-hand thumb hook on back (+X) of body.
	hookY := msaxLerp(bodyTop.y, bodyBot.y, 0.60)
	rHook := msaxLerp(rTop, rBot, 0.60)
	msaxAddCylinderOriented(m.keywork,
		msaxVec3{rHook * 0.88, hookY, 0},
		msaxVec3{rHook + 0.016*S, hookY - 0.008*S, 0},
		0.0028*S, 0.0036*S, 8, 0, false, true, true)

	// Bell key cups + arched protective wire key guards on the flared bell.
	bellAxis := msaxUnit(msaxSub(bellTop, bellBase))
	if guardRows < 2 {
		guardRows = 2
	}
	for i := 0; i < guardRows; i++ {
		t := 0.20 + 0.24*float64(i)
		if t > 0.72 {
			t = 0.72
		}
		bp := msaxLerpVec3(bellBase, bellTop, t)
		rBell := rBellBase + (rBellLip-rBellBase)*math.Pow(t, 2.7)
		zSign := 1.0
		if i%2 == 1 {
			zSign = -1.0
		}
		cupR := rBell * 0.34
		cupPos := msaxAdd(bp, msaxVec3{0, 0, zSign * (rBell + 0.0045*S)})
		msaxAddCylinderOriented(m.keywork,
			msaxAdd(bp, msaxVec3{0, 0, zSign * (rBell - 0.002*S)}),
			cupPos,
			cupR, cupR*0.95, 12, 0, false, true, true)

		// Arched wire key guard over the bell key cup.
		g0 := msaxAdd(bp, msaxVec3{-cupR * 1.15, -cupR * 0.4, zSign * (rBell * 0.96)})
		g1 := msaxAdd(bp, msaxVec3{-cupR * 0.6, 0, zSign * (rBell + 0.019*S)})
		g2 := msaxAdd(bp, msaxVec3{cupR * 0.6, 0, zSign * (rBell + 0.019*S)})
		g3 := msaxAdd(bp, msaxVec3{cupR * 1.15, cupR * 0.4, zSign * (rBell * 0.96)})
		gPts := make([]msaxVec3, 9)
		gRads := make([]float64, 9)
		for k := 0; k < 9; k++ {
			gt := float64(k) / 8.0
			gPts[k] = msaxCubicBezier(g0, g1, g2, g3, gt)
			gRads[k] = 0.0024 * S
		}
		msaxAddSweptTube(m.keywork, gPts, gRads, 8, true, true, false)
	}
	_ = bellAxis
	_ = segs
}

// msaxAddCurvedStand builds a folding black tubular steel tripod saxophone stand with
// padded upper bell cradle, lower bow yoke, central column, folding struts, and rubber feet.
func msaxAddCurvedStand(
	m *msaxMeshSet,
	bowCenter msaxVec3,
	bowR float64,
	bellBase, bellTop msaxVec3,
	rBellBase, rBellLip float64,
	standHeight, standSpread float64,
	velvetPads bool,
	S float64,
	segs int,
) {
	padMesh := m.mouthpiece
	if velvetPads {
		padMesh = m.velvet
	}

	colX := bowCenter.x + bowR*0.55
	floorY := bowCenter.y - bowR - rBellBase - 0.085*S
	hubY := floorY + 0.075*S
	colTopY := floorY + standHeight

	// Central vertical steel column.
	msaxAddCylinderOriented(m.stand,
		msaxVec3{colX, hubY - 0.015*S, 0},
		msaxVec3{colX, colTopY, 0},
		0.0105*S, 0.0092*S, segs/2+4, 0, false, true, true)

	// Upper hub & lower tripod collar.
	msaxAddCylinderOriented(m.stand,
		msaxVec3{colX, hubY - 0.022*S, 0},
		msaxVec3{colX, hubY + 0.022*S, 0},
		0.018*S, 0.017*S, 12, 0, false, true, true)
	msaxAddCylinderOriented(m.stand,
		msaxVec3{colX, hubY + 0.075*S, 0},
		msaxVec3{colX, hubY + 0.105*S, 0},
		0.015*S, 0.015*S, 12, 0, false, true, true)

	// Three folding tripod legs at 120 degrees with diagonal folding struts & rubber feet.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		dx, dz := math.Cos(ang), math.Sin(ang)
		hip := msaxVec3{colX + 0.014*S*dx, hubY, 0.014 * S * dz}
		foot := msaxVec3{colX + standSpread*dx, floorY + 0.008*S, standSpread * dz}
		msaxAddCylinderOriented(m.stand, hip, foot, 0.0068*S, 0.0058*S, 10, 0, false, true, true)

		// Folding brace strut from upper collar to mid-leg.
		midLeg := msaxLerpVec3(hip, foot, 0.48)
		upperCollar := msaxVec3{colX + 0.012*S*dx, hubY + 0.090*S, 0.012 * S * dz}
		msaxAddCylinderOriented(m.stand, upperCollar, midLeg, 0.0038*S, 0.0038*S, 8, 0, false, true, true)

		// Rubber foot cap resting cleanly at floorY.
		msaxAddEllipsoid(m.mouthpiece, msaxVec3{foot.x, floorY + 0.008*S, foot.z}, 0.0105*S, 0.008*S, 0.0105*S, 10, 6)
	}

	// Lower padded bow rest arm supporting the bottom of the U-bow.
	bowBottom := msaxVec3{bowCenter.x, bowCenter.y - bowR - rBellBase*0.92, 0}
	armBase := msaxVec3{colX, bowBottom.y - 0.012*S, 0}
	msaxAddCylinderOriented(m.stand, armBase, bowBottom, 0.0058*S, 0.0052*S, 10, 0, false, true, true)
	// Padded U-cradle forks under the bow.
	for _, zSign := range []float64{-1, 1} {
		forkEnd := msaxAdd(bowBottom, msaxVec3{-0.010 * S, 0.022 * S, zSign * (rBellBase * 0.95)})
		msaxAddCylinderOriented(padMesh, bowBottom, forkEnd, 0.0075*S, 0.0068*S, 10, 0, false, true, true)
	}

	// Upper padded bell cradle fork clasping the bell near colTopY.
	cradleY := colTopY
	tBell := msaxClamp((cradleY-bellBase.y)/(bellTop.y-bellBase.y), 0.15, 0.85)
	bellCenterAt := msaxLerpVec3(bellBase, bellTop, tBell)
	rBellAt := rBellBase + (rBellLip-rBellBase)*math.Pow(tBell, 2.7)
	cradleBack := msaxVec3{colX, cradleY, 0}
	cradleMeet := msaxVec3{bellCenterAt.x + rBellAt*0.98, cradleY, 0}
	msaxAddCylinderOriented(m.stand, cradleBack, cradleMeet, 0.0062*S, 0.0058*S, 10, 0, false, true, true)

	// Twin padded curved yoke arms hugging the bell.
	for _, zSign := range []float64{-1, 1} {
		yokePts := make([]msaxVec3, 7)
		yokeRads := make([]float64, 7)
		for k := 0; k < 7; k++ {
			t := float64(k) / 6.0
			ang := zSign * t * (math.Pi * 0.56)
			yokePts[k] = msaxVec3{
				x: bellCenterAt.x + (rBellAt+0.008*S)*math.Cos(ang),
				y: cradleY,
				z: (rBellAt + 0.008*S) * math.Sin(ang),
			}
			yokeRads[k] = 0.0072 * S
		}
		msaxAddSweptTube(padMesh, yokePts, yokeRads, 10, true, true, false)
	}
}

// msaxSubmesh accumulates indexed triangles with outward unit normals and UVs.
type msaxSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msaxSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msaxNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msaxSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type msaxVec3 struct {
	x, y, z float64
}

func msaxAdd(a, b msaxVec3) msaxVec3 { return msaxVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func msaxSub(a, b msaxVec3) msaxVec3 { return msaxVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func msaxScale(a msaxVec3, s float64) msaxVec3 { return msaxVec3{a.x * s, a.y * s, a.z * s} }

func msaxDot(a, b msaxVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func msaxCross(a, b msaxVec3) msaxVec3 {
	return msaxVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func msaxLen(a msaxVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func msaxUnit(a msaxVec3) msaxVec3 {
	nx, ny, nz := msaxNormalize3(a.x, a.y, a.z)
	return msaxVec3{nx, ny, nz}
}

func msaxLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func msaxLerpVec3(a, b msaxVec3, t float64) msaxVec3 {
	return msaxVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func msaxClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msaxCubicBezier(p0, p1, p2, p3 msaxVec3, t float64) msaxVec3 {
	u := 1.0 - t
	b0 := u * u * u
	b1 := 3.0 * u * u * t
	b2 := 3.0 * u * t * t
	b3 := t * t * t
	return msaxVec3{
		x: b0*p0.x + b1*p1.x + b2*p2.x + b3*p3.x,
		y: b0*p0.y + b1*p1.y + b2*p2.y + b3*p3.y,
		z: b0*p0.z + b1*p1.z + b2*p2.z + b3*p3.z,
	}
}

func msaxSampleLine(p0, p1 msaxVec3, r0, r1 float64, steps int) ([]msaxVec3, []float64) {
	pts := make([]msaxVec3, steps+1)
	rads := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		pts[i] = msaxLerpVec3(p0, p1, t)
		rads[i] = msaxLerp(r0, r1, t)
	}
	return pts, rads
}

func msaxOrthoBasis(axis msaxVec3) (msaxVec3, msaxVec3, msaxVec3) {
	w := msaxUnit(axis)
	ref := msaxVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = msaxVec3{1, 0, 0}
	}
	u := msaxUnit(msaxCross(ref, w))
	v := msaxUnit(msaxCross(w, u))
	return u, v, w
}

// msaxAddSweptTube sweeps a variable-radius circular cross-section along pts using
// parallel-transport Bishop frames so curved bows and loops never twist or kink.
func msaxAddSweptTube(m *msaxSubmesh, pts []msaxVec3, radii []float64, segs int, capStart, capEnd, invertNormals bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}

	// Compute tangents and cumulative arc lengths.
	tangents := make([]msaxVec3, n)
	arcLen := make([]float64, n)
	for i := 0; i < n; i++ {
		if i == 0 {
			tangents[i] = msaxUnit(msaxSub(pts[1], pts[0]))
		} else if i == n-1 {
			tangents[i] = msaxUnit(msaxSub(pts[n-1], pts[n-2]))
		} else {
			tangents[i] = msaxUnit(msaxSub(pts[i+1], pts[i-1]))
		}
		if i > 0 {
			arcLen[i] = arcLen[i-1] + msaxLen(msaxSub(pts[i], pts[i-1]))
		}
	}
	totalArc := arcLen[n-1]
	if totalArc < 1e-9 {
		totalArc = 1.0
	}

	// Parallel-transport (rotation-minimizing) frames.
	uFrames := make([]msaxVec3, n)
	vFrames := make([]msaxVec3, n)
	u0, v0, _ := msaxOrthoBasis(tangents[0])
	uFrames[0], vFrames[0] = u0, v0
	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		rotAxis := msaxCross(tPrev, tCur)
		sinA := msaxLen(rotAxis)
		if sinA > 1e-8 {
			axis := msaxScale(rotAxis, 1.0/sinA)
			cosA := msaxClamp(msaxDot(tPrev, tCur), -1.0, 1.0)
			ang := math.Atan2(sinA, cosA)
			uFrames[i] = msaxUnit(msaxRotateAroundAxis(uFrames[i-1], axis, ang))
		} else {
			uFrames[i] = uFrames[i-1]
		}
		// Re-orthogonalize against tCur.
		uFrames[i] = msaxUnit(msaxSub(uFrames[i], msaxScale(tCur, msaxDot(uFrames[i], tCur))))
		vFrames[i] = msaxUnit(msaxCross(tCur, uFrames[i]))
	}

	// Slope dr/ds at each station for accurate conical/flared normals.
	drds := make([]float64, n)
	for i := 0; i < n; i++ {
		if i == 0 {
			ds := arcLen[1] - arcLen[0]
			if ds > 1e-9 {
				drds[i] = (radii[1] - radii[0]) / ds
			}
		} else if i == n-1 {
			ds := arcLen[n-1] - arcLen[n-2]
			if ds > 1e-9 {
				drds[i] = (radii[n-1] - radii[n-2]) / ds
			}
		} else {
			ds := arcLen[i+1] - arcLen[i-1]
			if ds > 1e-9 {
				drds[i] = (radii[i+1] - radii[i-1]) / ds
			}
		}
	}

	ringStride := segs + 1
	ringVerts := make([]uint32, n*ringStride)
	normSign := 1.0
	if invertNormals {
		normSign = -1.0
	}

	for i := 0; i < n; i++ {
		vCoord := arcLen[i] / totalArc
		r := radii[i]
		slope := drds[i]
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			uCoord := float64(s) / float64(segs)
			c, sn := math.Cos(t), math.Sin(t)
			radDir := msaxAdd(msaxScale(uFrames[i], c), msaxScale(vFrames[i], sn))
			pos := msaxAdd(pts[i], msaxScale(radDir, r))
			// Outward normal: radDir - slope * tangent, normalized.
			nrm := msaxUnit(msaxSub(radDir, msaxScale(tangents[i], slope)))
			nrm = msaxScale(nrm, normSign)
			ringVerts[i*ringStride+s] = m.AddVertex(pos.x, pos.y, pos.z, nrm.x, nrm.y, nrm.z, uCoord, vCoord)
		}
	}

	for i := 0; i < n-1; i++ {
		row0 := i * ringStride
		row1 := (i + 1) * ringStride
		for s := 0; s < segs; s++ {
			va := ringVerts[row0+s]
			vb := ringVerts[row0+s+1]
			vc := ringVerts[row1+s+1]
			vd := ringVerts[row1+s]
			if !invertNormals {
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			} else {
				m.AddTri(va, vc, vb)
				m.AddTri(va, vd, vc)
			}
		}
	}

	if capStart && radii[0] > 1e-6 {
		nCap := msaxScale(tangents[0], -normSign)
		center := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, nCap.x, nCap.y, nCap.z, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(t), math.Sin(t)
			radDir := msaxAdd(msaxScale(uFrames[0], c), msaxScale(vFrames[0], sn))
			pos := msaxAdd(pts[0], msaxScale(radDir, radii[0]))
			ring[s] = m.AddVertex(pos.x, pos.y, pos.z, nCap.x, nCap.y, nCap.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			if !invertNormals {
				m.AddTri(center, ring[s+1], ring[s])
			} else {
				m.AddTri(center, ring[s], ring[s+1])
			}
		}
	}

	if capEnd && radii[n-1] > 1e-6 {
		last := n - 1
		nCap := msaxScale(tangents[last], normSign)
		center := m.AddVertex(pts[last].x, pts[last].y, pts[last].z, nCap.x, nCap.y, nCap.z, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(t), math.Sin(t)
			radDir := msaxAdd(msaxScale(uFrames[last], c), msaxScale(vFrames[last], sn))
			pos := msaxAdd(pts[last], msaxScale(radDir, radii[last]))
			ring[s] = m.AddVertex(pos.x, pos.y, pos.z, nCap.x, nCap.y, nCap.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			if !invertNormals {
				m.AddTri(center, ring[s], ring[s+1])
			} else {
				m.AddTri(center, ring[s+1], ring[s])
			}
		}
	}
}

func msaxRotateAroundAxis(v, axis msaxVec3, angle float64) msaxVec3 {
	c := math.Cos(angle)
	s := math.Sin(angle)
	term1 := msaxScale(v, c)
	term2 := msaxScale(msaxCross(axis, v), s)
	term3 := msaxScale(axis, msaxDot(axis, v)*(1.0-c))
	return msaxAdd(msaxAdd(term1, term2), term3)
}

// msaxAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func msaxAddCylinderOriented(m *msaxSubmesh, p0, p1 msaxVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := msaxSub(p1, p0)
	length := msaxLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := msaxOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base msaxVec3, rad, angle float64) msaxVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return msaxAdd(base, msaxAdd(msaxScale(uAxis, rad*c), msaxScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) msaxVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := msaxAdd(msaxScale(uAxis, c), msaxScale(vAxis, s))
		return msaxUnit(msaxAdd(msaxScale(radDir, nr), msaxScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := msaxScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// msaxAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func msaxAddTorusOriented(m *msaxSubmesh, center, axis msaxVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := msaxOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (msaxVec3, msaxVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := msaxAdd(msaxScale(uAxis, ca), msaxScale(vAxis, sa))
		n := msaxUnit(msaxAdd(msaxScale(radDir, cb), msaxScale(wAxis, sb)))
		p := msaxAdd(center, msaxAdd(msaxScale(radDir, majorR+minorR*cb), msaxScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// msaxAddEllipsoid adds a UV-mapped ellipsoid centered at center with semi-axes (rx, ry, rz).
func msaxAddEllipsoid(m *msaxSubmesh, center msaxVec3, rx, ry, rz float64, segs, rings int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || segs < 4 || rings < 3 {
		return
	}
	stride := segs + 1
	verts := make([]uint32, (rings+1)*stride)
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			px := center.x + rx*sp*ct
			py := center.y - ry*cp
			pz := center.z + rz*sp*st
			nx := sp * ct / rx
			ny := -cp / ry
			nz := sp * st / rz
			verts[i*stride+j] = m.AddVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			v00 := verts[i*stride+j]
			v10 := verts[(i+1)*stride+j]
			v11 := verts[(i+1)*stride+j+1]
			v01 := verts[i*stride+j+1]
			if i > 0 {
				m.AddTri(v00, v10, v01)
			}
			if i < rings-1 {
				m.AddTri(v10, v11, v01)
			}
		}
	}
}

// msaxAddBoxOriented adds an oriented box centered at center with orthonormal axes (u, v, w) and half-extents (hx, hy, hz).
func msaxAddBoxOriented(m *msaxSubmesh, center, u, v, w msaxVec3, hx, hy, hz float64) {
	pt := func(su, sv, sw float64) msaxVec3 {
		return msaxAdd(center, msaxAdd(msaxAdd(msaxScale(u, su*hx), msaxScale(v, sv*hy)), msaxScale(w, sw*hz)))
	}
	addFace := func(a, b, c, d, n msaxVec3) {
		va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}
	// +u, -u
	addFace(pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), pt(1, -1, 1), u)
	addFace(pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), pt(-1, -1, -1), msaxScale(u, -1))
	// +v, -v
	addFace(pt(-1, 1, -1), pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), v)
	addFace(pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), pt(-1, -1, -1), msaxScale(v, -1))
	// +w, -w
	addFace(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w)
	addFace(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), msaxScale(w, -1))
}

func msaxNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type msaxRNG struct {
	state uint64
}

func msaxNewRNG(seed int64) *msaxRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msaxRNG{state: s}
}

func (r *msaxRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msaxRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func msaxCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msaxCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msaxCleanZero(v[0]), msaxCleanZero(v[1]), msaxCleanZero(v[2])}
}

func msaxIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msaxParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msaxSRGBToLinear(float64(r) / 255.0),
		msaxSRGBToLinear(float64(g) / 255.0),
		msaxSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msaxSRGBToLinear(c float64) float64 {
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

func msaxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsaxophone-*.tmp")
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
