package meshcr

import (
	"errors"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcrnbDefaultStyle = "tower"
	mcrnbDefaultYaw   = 20.0
	mcrnbDefaultLit   = true
	mcrnbDefaultSeed  = int64(1)
	mcrnbMinDim       = 1.0
	mcrnbMaxDim       = 200.0
	mcrnbMinYaw       = -180.0
	mcrnbMaxYaw       = 180.0

	mcrnbCabEmissive    = float32(2.4)
	mcrnbFloodEmissive  = float32(3.6)
	mcrnbBeaconEmissive = float32(4.2)
)

type mcrnbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Yaw    float64
	Lit    bool
	Seed   int64
}

type mcrnbReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Yaw         float64    `json:"yaw"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcrnbResult struct {
	clikit.Result
	mcrnbReport
}

// mcrnbStyles maps the -style values of gen mesh crane and gen mesh cranetruck that build the skyscraper lattice tower crane, shipyard rail gantry crane and all-terrain telescopic boom crane kiln gen mesh craneboom made, before it was merged into them, to that builder's own style names.
var mcrnbStyles = map[string]string{"skyscraper": "tower", "rail-gantry": "gantry", "all-terrain": "mobile"}

// mcrnbArgs are the flags those styles read.
type mcrnbArgs struct {
	command              string
	style                string
	width, depth, height float64
	yaw                  float64
	yawFlag              string
	lit                  bool
	seed                 int64
	out                  string
	asJSON               bool
}

func mcrnbPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mcrnbRun builds -style skyscraper, rail-gantry or all-terrain with that builder's own defaults for every flag left unset: the style's own size, a 20 degree slew, lights on and seed 1.
func mcrnbRun(a *clikit.IO, set map[string]bool, rejected []string, v mcrnbArgs) error {
	for _, name := range rejected {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	if err := mcrnbValidateDim("-width", v.width); err != nil {
		return clikit.Usagef("%v", err)
	}
	if err := mcrnbValidateDim("-depth", v.depth); err != nil {
		return clikit.Usagef("%v", err)
	}
	if err := mcrnbValidateDim("-height", v.height); err != nil {
		return clikit.Usagef("%v", err)
	}
	yaw := mcrnbPick(set, v.yawFlag, v.yaw, mcrnbDefaultYaw)
	if !mcrnbIsFinite(yaw) || yaw < mcrnbMinYaw || yaw > mcrnbMaxYaw {
		return clikit.Usagef("-%s must be finite and in [%v, %v], got %v", v.yawFlag, mcrnbMinYaw, mcrnbMaxYaw, yaw)
	}

	opts := mcrnbOptions{
		Style:  mcrnbStyles[v.style],
		Width:  v.width,
		Depth:  v.depth,
		Height: v.height,
		Yaw:    yaw,
		Lit:    mcrnbPick(set, "lit", v.lit, mcrnbDefaultLit),
		Seed:   mcrnbPick(set, "seed", v.seed, mcrnbDefaultSeed),
	}

	rep, err := mcrnbWriteGLB(v.out, opts)
	if err != nil {
		return err
	}
	rep.Style = v.style

	doc := mcrnbResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: v.command},
		mcrnbReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, yaw=%.1fdeg, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Yaw, rep.Lit,
			rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mcrnbValidStyle(style string) bool {
	switch style {
	case "tower", "mobile", "gantry":
		return true
	default:
		return false
	}
}

func mcrnbValidateDim(name string, v float64) error {
	if !mcrnbIsFinite(v) || v < 0 {
		return fmt.Errorf("%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mcrnbMinDim || v > mcrnbMaxDim) {
		return fmt.Errorf("%s must be 0 or in [%v, %v], got %v", name, mcrnbMinDim, mcrnbMaxDim, v)
	}
	return nil
}

func mcrnbValidateYaw(v float64) error {
	if !mcrnbIsFinite(v) || v < mcrnbMinYaw || v > mcrnbMaxYaw {
		return fmt.Errorf("-yaw must be finite and in [%v, %v], got %v", mcrnbMinYaw, mcrnbMaxYaw, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Scene Buffers & PBR Material Assembly
// -----------------------------------------------------------------------------

type mcrnbSceneBuffers struct {
	paintYellow *mcrnbSubmesh
	paintBlue   *mcrnbSubmesh
	steelDark   *mcrnbSubmesh
	steelChrome *mcrnbSubmesh
	concrete    *mcrnbSubmesh
	rubber      *mcrnbSubmesh
	glass       *mcrnbSubmesh
	cabGlow     *mcrnbSubmesh
	floodlight  *mcrnbSubmesh
	beaconRed   *mcrnbSubmesh
}

func mcrnbNewBuffers() *mcrnbSceneBuffers {
	return &mcrnbSceneBuffers{
		paintYellow: &mcrnbSubmesh{},
		paintBlue:   &mcrnbSubmesh{},
		steelDark:   &mcrnbSubmesh{},
		steelChrome: &mcrnbSubmesh{},
		concrete:    &mcrnbSubmesh{},
		rubber:      &mcrnbSubmesh{},
		glass:       &mcrnbSubmesh{},
		cabGlow:     &mcrnbSubmesh{},
		floodlight:  &mcrnbSubmesh{},
		beaconRed:   &mcrnbSubmesh{},
	}
}

func (b *mcrnbSceneBuffers) all() []*mcrnbSubmesh {
	return []*mcrnbSubmesh{
		b.paintYellow,
		b.paintBlue,
		b.steelDark,
		b.steelChrome,
		b.concrete,
		b.rubber,
		b.glass,
		b.cabGlow,
		b.floodlight,
		b.beaconRed,
	}
}

func mcrnbBuildModel(opts mcrnbOptions) (*scenemodel.Built, mcrnbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcrnbDefaultStyle
	}
	if !mcrnbValidStyle(style) {
		return nil, mcrnbReport{}, fmt.Errorf("gen mesh crane: unsupported style %q", opts.Style)
	}
	if err := mcrnbValidateDim("width", opts.Width); err != nil {
		return nil, mcrnbReport{}, fmt.Errorf("gen mesh crane: %w", err)
	}
	if err := mcrnbValidateDim("depth", opts.Depth); err != nil {
		return nil, mcrnbReport{}, fmt.Errorf("gen mesh crane: %w", err)
	}
	if err := mcrnbValidateDim("height", opts.Height); err != nil {
		return nil, mcrnbReport{}, fmt.Errorf("gen mesh crane: %w", err)
	}
	if err := mcrnbValidateYaw(opts.Yaw); err != nil {
		return nil, mcrnbReport{}, fmt.Errorf("gen mesh crane: %w", err)
	}

	bufs := mcrnbNewBuffers()
	rng := mcrnbNewRNG(opts.Seed)
	yawRad := opts.Yaw * math.Pi / 180.0

	switch style {
	case "tower":
		mcrnbBuildTower(bufs, rng, yawRad)
	case "mobile":
		mcrnbBuildMobile(bufs, rng, yawRad)
	case "gantry":
		mcrnbBuildGantry(bufs, rng, yawRad)
	}

	mcrnbGroundAndFit(bufs.all(), opts.Width, opts.Depth, opts.Height)

	type mcrnbSlot struct {
		sub *mcrnbSubmesh
		mat scenemodel.Material
	}

	yellowCol := mcrnbSRGB(0xea, 0xb0, 0x18)
	blueCol := mcrnbSRGB(0x23, 0x4e, 0x78)
	steelDarkCol := mcrnbSRGB(0x2c, 0x31, 0x38)
	chromeCol := mcrnbSRGB(0xc8, 0xd0, 0xd8)
	concreteCol := mcrnbSRGB(0x8c, 0x8a, 0x84)
	rubberCol := mcrnbSRGB(0x18, 0x19, 0x1c)
	glassCol := mcrnbSRGB(0x3a, 0x62, 0x7a)

	cabGlowCol := mcrnbSRGB(0x3b, 0x3e, 0x44)
	floodCol := mcrnbSRGB(0x6c, 0x72, 0x78)
	beaconCol := mcrnbSRGB(0x52, 0x12, 0x12)
	var cabEm, floodEm, beaconEm math3d.Vec3
	if opts.Lit {
		cabGlowCol = mcrnbSRGB(0xff, 0xdd, 0x94)
		floodCol = mcrnbSRGB(0xff, 0xf6, 0xdc)
		beaconCol = mcrnbSRGB(0xff, 0x24, 0x18)
		cabEm = math3d.Vec3{
			X: cabGlowCol[0] * mcrnbCabEmissive,
			Y: cabGlowCol[1] * mcrnbCabEmissive,
			Z: cabGlowCol[2] * mcrnbCabEmissive,
		}
		floodEm = math3d.Vec3{
			X: floodCol[0] * mcrnbFloodEmissive,
			Y: floodCol[1] * mcrnbFloodEmissive,
			Z: floodCol[2] * mcrnbFloodEmissive,
		}
		beaconEm = math3d.Vec3{
			X: beaconCol[0] * mcrnbBeaconEmissive,
			Y: beaconCol[1] * mcrnbBeaconEmissive,
			Z: beaconCol[2] * mcrnbBeaconEmissive,
		}
	}

	slots := []mcrnbSlot{
		{
			sub: bufs.paintYellow,
			mat: scenemodel.Material{
				Name:      "craneboom_paint_yellow",
				BaseColor: math3d.Vec4{X: yellowCol[0], Y: yellowCol[1], Z: yellowCol[2], W: 1},
				Roughness: 0.40,
				Metallic:  0.16,
			},
		},
		{
			sub: bufs.paintBlue,
			mat: scenemodel.Material{
				Name:      "craneboom_paint_blue",
				BaseColor: math3d.Vec4{X: blueCol[0], Y: blueCol[1], Z: blueCol[2], W: 1},
				Roughness: 0.42,
				Metallic:  0.22,
			},
		},
		{
			sub: bufs.steelDark,
			mat: scenemodel.Material{
				Name:      "craneboom_steel_dark",
				BaseColor: math3d.Vec4{X: steelDarkCol[0], Y: steelDarkCol[1], Z: steelDarkCol[2], W: 1},
				Roughness: 0.44,
				Metallic:  0.84,
			},
		},
		{
			sub: bufs.steelChrome,
			mat: scenemodel.Material{
				Name:      "craneboom_steel_chrome",
				BaseColor: math3d.Vec4{X: chromeCol[0], Y: chromeCol[1], Z: chromeCol[2], W: 1},
				Roughness: 0.18,
				Metallic:  0.94,
			},
		},
		{
			sub: bufs.concrete,
			mat: scenemodel.Material{
				Name:      "craneboom_concrete",
				BaseColor: math3d.Vec4{X: concreteCol[0], Y: concreteCol[1], Z: concreteCol[2], W: 1},
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			sub: bufs.rubber,
			mat: scenemodel.Material{
				Name:      "craneboom_rubber",
				BaseColor: math3d.Vec4{X: rubberCol[0], Y: rubberCol[1], Z: rubberCol[2], W: 1},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: bufs.glass,
			mat: scenemodel.Material{
				Name:      "craneboom_glass",
				BaseColor: math3d.Vec4{X: glassCol[0], Y: glassCol[1], Z: glassCol[2], W: 1},
				Roughness: 0.12,
				Metallic:  0.12,
			},
		},
		{
			sub: bufs.cabGlow,
			mat: scenemodel.Material{
				Name:      "craneboom_cab_glow",
				BaseColor: math3d.Vec4{X: cabGlowCol[0], Y: cabGlowCol[1], Z: cabGlowCol[2], W: 1},
				Roughness: 0.22,
				Metallic:  0.0,
				Emissive:  cabEm,
			},
		},
		{
			sub: bufs.floodlight,
			mat: scenemodel.Material{
				Name:      "craneboom_floodlight",
				BaseColor: math3d.Vec4{X: floodCol[0], Y: floodCol[1], Z: floodCol[2], W: 1},
				Roughness: 0.16,
				Metallic:  0.0,
				Emissive:  floodEm,
			},
		},
		{
			sub: bufs.beaconRed,
			mat: scenemodel.Material{
				Name:      "craneboom_beacon_red",
				BaseColor: math3d.Vec4{X: beaconCol[0], Y: beaconCol[1], Z: beaconCol[2], W: 1},
				Roughness: 0.16,
				Metallic:  0.0,
				Emissive:  beaconEm,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("craneboom")
	if err := root.AddChild(node); err != nil {
		return nil, mcrnbReport{}, fmt.Errorf("gen mesh crane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"craneboom": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "craneboom",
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

	rep := mcrnbReport{
		Style:       style,
		Width:       mcrnbCleanZero(bMax[0] - bMin[0]),
		Depth:       mcrnbCleanZero(bMax[2] - bMin[2]),
		Height:      mcrnbCleanZero(bMax[1] - bMin[1]),
		Yaw:         mcrnbCleanZero(opts.Yaw),
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: opts.Lit,
		Materials:   matNames,
		BoundsMin:   mcrnbCleanVec3(bMin),
		BoundsMax:   mcrnbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrnbWriteGLB(outPath string, opts mcrnbOptions) (mcrnbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrnbReport{}, errors.New("gen mesh crane: output path is required")
	}

	built, rep, err := mcrnbBuildModel(opts)
	if err != nil {
		return mcrnbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrnbReport{}, fmt.Errorf("gen mesh crane: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrnbReport{}, fmt.Errorf("gen mesh crane: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mcrnbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrnbReport{}, fmt.Errorf("gen mesh crane: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Slewing Frame Helper
// -----------------------------------------------------------------------------

type mcrnbYawFrame struct {
	px, pz float64
	cosY   float64
	sinY   float64
}

func mcrnbNewYawFrame(pivotX, pivotZ, yawRad float64) mcrnbYawFrame {
	return mcrnbYawFrame{
		px:   pivotX,
		pz:   pivotZ,
		cosY: math.Cos(yawRad),
		sinY: math.Sin(yawRad),
	}
}

func (f mcrnbYawFrame) pt(x, y, z float64) mcrnbVec3 {
	return mcrnbV3(
		f.px+x*f.cosY+z*f.sinY,
		y,
		f.pz-x*f.sinY+z*f.cosY,
	)
}

func (f mcrnbYawFrame) dir(x, y, z float64) mcrnbVec3 {
	return mcrnbV3(
		x*f.cosY+z*f.sinY,
		y,
		-x*f.sinY+z*f.cosY,
	)
}

func (f mcrnbYawFrame) addBox(s *mcrnbSubmesh, cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(
		f.pt(cx, cy, cz),
		f.dir(1, 0, 0),
		mcrnbV3(0, 1, 0),
		f.dir(0, 0, 1),
		sx, sy, sz,
	)
}

func (f mcrnbYawFrame) addStrut(s *mcrnbSubmesh, a, b mcrnbVec3, thick float64) {
	s.addStrut(f.pt(a.x, a.y, a.z), f.pt(b.x, b.y, b.z), thick)
}

func (f mcrnbYawFrame) addCylinder(s *mcrnbSubmesh, a, b mcrnbVec3, rBot, rTop float64, segs int, caps bool) {
	s.addCylinder(f.pt(a.x, a.y, a.z), f.pt(b.x, b.y, b.z), rBot, rTop, segs, caps)
}

// -----------------------------------------------------------------------------
// Shared Crane Sub-Assemblies (Hook Block, Hazard Stripes, Operator Cab)
// -----------------------------------------------------------------------------

// mcrnbAddStripedHookBlock builds a yellow-and-black hazard striped hoist hook
// block with chrome pulley sheaves and a curved forged steel hook at world center.
func mcrnbAddStripedHookBlock(b *mcrnbSceneBuffers, f mcrnbYawFrame, cx, topY, cz, scale float64) {
	blockH := 0.85 * scale
	blockW := 0.52 * scale
	blockD := 0.36 * scale
	cy := topY - blockH*0.5

	// Upper shackle bar and sheave housing cheeks (alternating yellow & black stripes).
	stripes := 5
	bandH := blockH / float64(stripes)
	for i := 0; i < stripes; i++ {
		by := topY - (float64(i)+0.5)*bandH
		target := b.paintYellow
		if i%2 == 1 {
			target = b.rubber
		}
		f.addBox(target, cx, by, cz, blockW, bandH*0.98, blockD)
	}

	// Side cheek reinforcement plates and chrome pulley axle.
	f.addBox(b.steelDark, cx, topY+0.06*scale, cz, blockW*0.86, 0.12*scale, blockD*0.75)
	f.addCylinder(b.steelChrome,
		mcrnbV3(cx-blockW*0.58, cy+0.12*scale, cz),
		mcrnbV3(cx+blockW*0.58, cy+0.12*scale, cz),
		0.07*scale, 0.07*scale, 10, true)
	// Visible upper sheave wheel rim.
	f.addCylinder(b.steelChrome,
		mcrnbV3(cx-blockW*0.18, topY+0.02*scale, cz),
		mcrnbV3(cx+blockW*0.18, topY+0.02*scale, cz),
		0.22*scale, 0.22*scale, 12, true)

	// Lower swivel collar & forged steel J-hook.
	swivelTop := topY - blockH
	f.addCylinder(b.steelDark,
		mcrnbV3(cx, swivelTop, cz),
		mcrnbV3(cx, swivelTop-0.22*scale, cz),
		0.11*scale, 0.08*scale, 10, true)

	hookOrigin := f.pt(cx, swivelTop-0.22*scale, cz)
	b.steelDark.addHook(hookOrigin, f.dir(0, 0, 1), f.dir(1, 0, 0), 0.58*scale)
}

// mcrnbAddHazardBumper adds a horizontal bumper bar with alternating yellow and black hazard segments.
func mcrnbAddHazardBumper(b *mcrnbSceneBuffers, center mcrnbVec3, sx, sy, sz float64, segments int) {
	if segments < 2 {
		segments = 2
	}
	if sx >= sz {
		segW := sx / float64(segments)
		startX := center.x - sx*0.5
		for i := 0; i < segments; i++ {
			target := b.paintYellow
			if i%2 == 1 {
				target = b.rubber
			}
			target.addBox(mcrnbV3(startX+(float64(i)+0.5)*segW, center.y, center.z), segW*0.99, sy, sz)
		}
	} else {
		segD := sz / float64(segments)
		startZ := center.z - sz*0.5
		for i := 0; i < segments; i++ {
			target := b.paintYellow
			if i%2 == 1 {
				target = b.rubber
			}
			target.addBox(mcrnbV3(center.x, center.y, startZ+(float64(i)+0.5)*segD), sx, sy, segD*0.99)
		}
	}
}

// mcrnbAddOperatorCab builds a glazed industrial crane cab with warm interior glow,
// roof beacon/floodlight bar, and steel frame posts in the given slewing frame.
func mcrnbAddOperatorCab(b *mcrnbSceneBuffers, f mcrnbYawFrame, cx, baseY, cz, w, h, d float64) {
	// Floor deck and roof slab.
	f.addBox(b.steelDark, cx, baseY+0.07, cz, w*1.04, 0.14, d*1.04)
	f.addBox(b.paintYellow, cx, baseY+h-0.07, cz, w*1.06, 0.14, d*1.06)

	// Rear solid bulkhead and lower waist panels.
	f.addBox(b.paintYellow, cx, baseY+h*0.5, cz-d*0.46, w, h, 0.12)
	waistH := h * 0.34
	f.addBox(b.paintYellow, cx, baseY+0.14+waistH*0.5, cz+d*0.46, w, waistH, 0.10)
	f.addBox(b.paintYellow, cx-w*0.46, baseY+0.14+waistH*0.5, cz, 0.10, waistH, d*0.92)
	f.addBox(b.paintYellow, cx+w*0.46, baseY+0.14+waistH*0.5, cz, 0.10, waistH, d*0.92)

	// Corner mullions.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			f.addBox(b.steelDark, cx+sx*(w*0.46), baseY+h*0.5, cz+sz*(d*0.46), 0.11, h-0.14, 0.11)
		}
	}

	// Panoramic glazing (front, left, right).
	winBase := baseY + 0.14 + waistH
	winH := h - 0.28 - waistH
	winCY := winBase + winH*0.5
	f.addBox(b.glass, cx, winCY, cz+d*0.47, w*0.86, winH*0.92, 0.04)
	f.addBox(b.glass, cx-w*0.47, winCY, cz+d*0.04, 0.04, winH*0.92, d*0.78)
	f.addBox(b.glass, cx+w*0.47, winCY, cz+d*0.04, 0.04, winH*0.92, d*0.78)

	// Interior operator console, seat, and illuminated cab interior ceiling/back panel.
	f.addBox(b.steelDark, cx, baseY+0.55, cz+d*0.24, w*0.64, 0.52, 0.36)
	f.addBox(b.rubber, cx, baseY+0.70, cz-d*0.14, w*0.36, 0.78, 0.42)
	f.addBox(b.cabGlow, cx, baseY+h-0.17, cz, w*0.76, 0.06, d*0.72)
	f.addBox(b.cabGlow, cx, winCY, cz-d*0.36, w*0.74, winH*0.62, 0.06)

	// Front brow floodlight pair mounted under cab roof overhang.
	for _, sx := range []float64{-0.30, 0.30} {
		f.addBox(b.steelDark, cx+sx*w, baseY+h-0.02, cz+d*0.54, 0.22, 0.14, 0.14)
		f.addBox(b.floodlight, cx+sx*w, baseY+h-0.02, cz+d*0.61, 0.18, 0.10, 0.03)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Skyscraper Lattice Tower Crane
// -----------------------------------------------------------------------------

func mcrnbBuildTower(b *mcrnbSceneBuffers, rng *mcrnbRNG, yawRad float64) {
	// 1. Anchored concrete ballast foundation (y = 0 .. 1.65).
	b.concrete.addBox(mcrnbV3(0, 0.24, 0), 5.4, 0.48, 5.4)
	b.concrete.addBox(mcrnbV3(0, 0.56, 0), 4.6, 0.18, 4.6)

	// Heavy steel cruciform anchor beams and corner anchor shoes.
	b.steelDark.addBox(mcrnbV3(0, 0.85, 0), 4.8, 0.42, 0.65)
	b.steelDark.addBox(mcrnbV3(0, 0.85, 0), 0.65, 0.42, 4.8)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// Concrete ballast stacks in the 4 quadrants.
			for layer := 0; layer < 2; layer++ {
				by := 0.90 + float64(layer)*0.42
				b.concrete.addBox(mcrnbV3(sx*1.50, by, sz*1.50), 1.55, 0.36, 1.55)
				b.steelDark.addBox(mcrnbV3(sx*1.50, by+0.20, sz*1.50), 0.24, 0.06, 0.24)
			}
			// Steel anchor knee braces to mast base.
			b.steelDark.addStrut(
				mcrnbV3(sx*2.1, 0.72, sz*2.1),
				mcrnbV3(sx*0.85, 2.25, sz*0.85),
				0.18,
			)
			b.steelDark.addBox(mcrnbV3(sx*2.2, 0.56, sz*2.2), 0.52, 0.16, 0.52)
		}
	}

	// 2. Vertical construction-yellow open-truss lattice mast (y = 1.05 .. 22.0).
	mastBaseY := 1.05
	mastTopY := 22.0
	mastHalf := 0.85
	bays := 11
	bayH := (mastTopY - mastBaseY) / float64(bays)
	chordT := 0.16
	braceT := 0.085

	// 4 main vertical corner chords.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.paintYellow.addBox(
				mcrnbV3(sx*mastHalf, (mastBaseY+mastTopY)*0.5, sz*mastHalf),
				chordT, mastTopY-mastBaseY, chordT,
			)
		}
	}

	// Lattice bays: horizontal girts + alternating diagonal cross-braces on all 4 faces.
	for i := 0; i <= bays; i++ {
		y := mastBaseY + float64(i)*bayH
		b.paintYellow.addStrut(mcrnbV3(-mastHalf, y, -mastHalf), mcrnbV3(mastHalf, y, -mastHalf), braceT*1.1)
		b.paintYellow.addStrut(mcrnbV3(-mastHalf, y, mastHalf), mcrnbV3(mastHalf, y, mastHalf), braceT*1.1)
		b.paintYellow.addStrut(mcrnbV3(-mastHalf, y, -mastHalf), mcrnbV3(-mastHalf, y, mastHalf), braceT*1.1)
		b.paintYellow.addStrut(mcrnbV3(mastHalf, y, -mastHalf), mcrnbV3(mastHalf, y, mastHalf), braceT*1.1)

		if i < bays {
			y0 := y
			y1 := y + bayH
			if i%2 == 0 {
				b.paintYellow.addStrut(mcrnbV3(-mastHalf, y0, mastHalf), mcrnbV3(mastHalf, y1, mastHalf), braceT)
				b.paintYellow.addStrut(mcrnbV3(mastHalf, y0, -mastHalf), mcrnbV3(-mastHalf, y1, -mastHalf), braceT)
				b.paintYellow.addStrut(mcrnbV3(mastHalf, y0, -mastHalf), mcrnbV3(mastHalf, y1, mastHalf), braceT)
				b.paintYellow.addStrut(mcrnbV3(-mastHalf, y0, mastHalf), mcrnbV3(-mastHalf, y1, -mastHalf), braceT)
			} else {
				b.paintYellow.addStrut(mcrnbV3(mastHalf, y0, mastHalf), mcrnbV3(-mastHalf, y1, mastHalf), braceT)
				b.paintYellow.addStrut(mcrnbV3(-mastHalf, y0, -mastHalf), mcrnbV3(mastHalf, y1, -mastHalf), braceT)
				b.paintYellow.addStrut(mcrnbV3(mastHalf, y0, mastHalf), mcrnbV3(mastHalf, y1, -mastHalf), braceT)
				b.paintYellow.addStrut(mcrnbV3(-mastHalf, y0, -mastHalf), mcrnbV3(-mastHalf, y1, mastHalf), braceT)
			}
			// Internal rest platform every 3 bays.
			if i > 0 && i%3 == 0 {
				b.steelDark.addBox(mcrnbV3(0, y0, 0), mastHalf*1.85, 0.06, mastHalf*1.85)
			}
		}
	}

	// Internal vertical steel access ladder with rungs.
	ladX := -0.32
	ladZ := 0.0
	b.steelDark.addBox(mcrnbV3(ladX, (mastBaseY+mastTopY)*0.5, ladZ-0.20), 0.04, mastTopY-mastBaseY, 0.04)
	b.steelDark.addBox(mcrnbV3(ladX, (mastBaseY+mastTopY)*0.5, ladZ+0.20), 0.04, mastTopY-mastBaseY, 0.04)
	for ry := mastBaseY + 0.4; ry < mastTopY-0.3; ry += 0.48 {
		b.steelDark.addBox(mcrnbV3(ladX, ry, ladZ), 0.03, 0.03, 0.40)
	}

	// Hydraulic telescoping climbing collar near mast top (y = 19.0 .. 21.2).
	collarY := 20.1
	collarHalf := 1.15
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.paintYellow.addBox(mcrnbV3(sx*collarHalf, collarY, sz*collarHalf), 0.14, 2.2, 0.14)
		}
	}
	for _, cy := range []float64{collarY - 1.05, collarY + 1.05} {
		b.paintYellow.addBox(mcrnbV3(0, cy, collarHalf), collarHalf*2.1, 0.16, 0.14)
		b.paintYellow.addBox(mcrnbV3(0, cy, -collarHalf), collarHalf*2.1, 0.16, 0.14)
		b.paintYellow.addBox(mcrnbV3(collarHalf, cy, 0), 0.14, 0.16, collarHalf*2.1)
		b.paintYellow.addBox(mcrnbV3(-collarHalf, cy, 0), 0.14, 0.16, collarHalf*2.1)
	}
	// Twin chrome climbing hydraulic rams.
	for _, sx := range []float64{-0.98, 0.98} {
		b.paintYellow.addCylinder(mcrnbV3(sx, 19.1, -1.08), mcrnbV3(sx, 20.4, -1.08), 0.09, 0.09, 10, true)
		b.steelChrome.addCylinder(mcrnbV3(sx, 20.4, -1.08), mcrnbV3(sx, 21.4, -1.08), 0.055, 0.055, 10, true)
	}

	// 3. Slewing Assembly (rotated around Y by yawRad).
	f := mcrnbNewYawFrame(0, 0, yawRad)

	// Circular slew bearing ring & turntable platform.
	f.addCylinder(b.steelDark, mcrnbV3(0, mastTopY, 0), mcrnbV3(0, mastTopY+0.55, 0), 1.12, 1.12, 20, true)
	f.addBox(b.paintYellow, 0, mastTopY+0.78, 0, 2.15, 0.45, 2.30)

	// Side-mounted glazed operator cab with catwalk.
	mcrnbAddOperatorCab(b, f, 1.85, mastTopY+0.50, 0.55, 1.45, 2.15, 2.05)
	f.addBox(b.steelDark, 1.12, mastTopY+0.54, 0.55, 0.55, 0.08, 1.80)

	// 4. Cathead apex pyramid tower (y = 23.0 .. 27.8) + aviation mast beacon.
	jibBaseY := mastTopY + 1.0
	apexY := jibBaseY + 4.8
	apexPt := mcrnbV3(0, apexY, 0)
	for _, sx := range []float64{-0.75, 0.75} {
		for _, sz := range []float64{-0.85, 0.85} {
			f.addStrut(b.paintYellow, mcrnbV3(sx, jibBaseY, sz), apexPt, 0.14)
		}
	}
	// Mid-height cathead collar.
	midY := (jibBaseY + apexY) * 0.5
	f.addStrut(b.paintYellow, mcrnbV3(-0.38, midY, -0.43), mcrnbV3(0.38, midY, -0.43), 0.08)
	f.addStrut(b.paintYellow, mcrnbV3(-0.38, midY, 0.43), mcrnbV3(0.38, midY, 0.43), 0.08)
	f.addStrut(b.paintYellow, mcrnbV3(-0.38, midY, -0.43), mcrnbV3(-0.38, midY, 0.43), 0.08)
	f.addStrut(b.paintYellow, mcrnbV3(0.38, midY, -0.43), mcrnbV3(0.38, midY, 0.43), 0.08)

	// Apex sheave head & red aviation warning beacon mast.
	f.addBox(b.steelDark, 0, apexY+0.12, 0, 0.58, 0.42, 0.72)
	f.addCylinder(b.steelDark, mcrnbV3(0, apexY+0.32, 0), mcrnbV3(0, apexY+1.05, 0), 0.045, 0.035, 8, true)
	b.beaconRed.addEllipsoid(f.pt(0, apexY+1.16, 0), 0.16, 0.20, 0.16, 8, 12)

	// 5. Main triangular lattice horizontal jib (z = 0.8 .. 24.4).
	jibStartZ := 0.8
	jibLen := 23.6
	jibEndZ := jibStartZ + jibLen
	jibBays := 12
	jibBayLen := jibLen / float64(jibBays)
	jibHalfW := 0.68
	jibTopY := jibBaseY + 1.55

	// Bottom twin chords & single top apex chord.
	f.addStrut(b.paintYellow, mcrnbV3(-jibHalfW, jibBaseY, jibStartZ), mcrnbV3(-jibHalfW, jibBaseY, jibEndZ), 0.13)
	f.addStrut(b.paintYellow, mcrnbV3(jibHalfW, jibBaseY, jibStartZ), mcrnbV3(jibHalfW, jibBaseY, jibEndZ), 0.13)
	f.addStrut(b.paintYellow, mcrnbV3(0, jibTopY, jibStartZ), mcrnbV3(0, jibTopY, jibEndZ-0.9), 0.13)
	// Tapered nose cap.
	f.addStrut(b.paintYellow, mcrnbV3(0, jibTopY, jibEndZ-0.9), mcrnbV3(-jibHalfW, jibBaseY, jibEndZ), 0.11)
	f.addStrut(b.paintYellow, mcrnbV3(0, jibTopY, jibEndZ-0.9), mcrnbV3(jibHalfW, jibBaseY, jibEndZ), 0.11)

	for i := 0; i <= jibBays; i++ {
		z0 := jibStartZ + float64(i)*jibBayLen
		// Bottom cross-tie.
		f.addStrut(b.paintYellow, mcrnbV3(-jibHalfW, jibBaseY, z0), mcrnbV3(jibHalfW, jibBaseY, z0), 0.08)
		if i < jibBays {
			z1 := z0 + jibBayLen
			zm := (z0 + z1) * 0.5
			if zm <= jibEndZ-0.9 {
				// Triangular side diagonal webs.
				f.addStrut(b.paintYellow, mcrnbV3(-jibHalfW, jibBaseY, z0), mcrnbV3(0, jibTopY, zm), 0.075)
				f.addStrut(b.paintYellow, mcrnbV3(jibHalfW, jibBaseY, z0), mcrnbV3(0, jibTopY, zm), 0.075)
				f.addStrut(b.paintYellow, mcrnbV3(0, jibTopY, zm), mcrnbV3(-jibHalfW, jibBaseY, z1), 0.075)
				f.addStrut(b.paintYellow, mcrnbV3(0, jibTopY, zm), mcrnbV3(jibHalfW, jibBaseY, z1), 0.075)
			}
			// Bottom horizontal X-brace.
			if i%2 == 0 {
				f.addStrut(b.paintYellow, mcrnbV3(-jibHalfW, jibBaseY, z0), mcrnbV3(jibHalfW, jibBaseY, z1), 0.06)
			} else {
				f.addStrut(b.paintYellow, mcrnbV3(jibHalfW, jibBaseY, z0), mcrnbV3(-jibHalfW, jibBaseY, z1), 0.06)
			}
		}
	}

	// Cathead apex pendant tie-rods to jib suspension points.
	for _, zTie := range []float64{10.6, 18.4} {
		f.addStrut(b.steelChrome, mcrnbV3(0, apexY+0.05, 0.20), mcrnbV3(0, jibTopY+0.04, zTie), 0.055)
		f.addBox(b.steelDark, 0, jibTopY+0.06, zTie, 0.24, 0.16, 0.28)
	}

	// Underslung boom work floodlights & jib nose warning beacon.
	for _, zLight := range []float64{6.5, 13.5, 20.5} {
		f.addBox(b.steelDark, 0, jibBaseY-0.14, zLight, 0.36, 0.14, 0.22)
		f.addBox(b.floodlight, 0, jibBaseY-0.22, zLight, 0.30, 0.04, 0.18)
	}
	f.addBox(b.steelDark, 0, jibBaseY+0.12, jibEndZ+0.12, 0.42, 0.26, 0.28)
	b.beaconRed.addEllipsoid(f.pt(0, jibBaseY+0.34, jibEndZ+0.12), 0.13, 0.15, 0.13, 8, 10)

	// 6. Counter-jib (z = -0.8 .. -9.6) with winch house & concrete ballast slabs.
	cjEndZ := -9.6
	f.addBox(b.paintYellow, -0.78, jibBaseY+0.12, -5.1, 0.20, 0.36, 8.8)
	f.addBox(b.paintYellow, 0.78, jibBaseY+0.12, -5.1, 0.20, 0.36, 8.8)
	f.addBox(b.steelDark, 0, jibBaseY-0.02, -5.1, 1.45, 0.08, 8.6)
	// Counter-jib handrails.
	for _, sx := range []float64{-0.82, 0.82} {
		f.addStrut(b.steelDark, mcrnbV3(sx, jibBaseY+1.05, -0.9), mcrnbV3(sx, jibBaseY+1.05, cjEndZ), 0.045)
		for zPost := -1.2; zPost >= cjEndZ; zPost -= 1.6 {
			f.addStrut(b.steelDark, mcrnbV3(sx, jibBaseY+0.25, zPost), mcrnbV3(sx, jibBaseY+1.05, zPost), 0.04)
		}
	}
	// Counter-jib pendant tie-rods from cathead apex.
	for _, sx := range []float64{-0.68, 0.68} {
		f.addStrut(b.steelChrome, mcrnbV3(sx*0.22, apexY+0.05, -0.20), mcrnbV3(sx, jibBaseY+0.25, cjEndZ+0.4), 0.055)
	}

	// Hoist machinery house & cable winch drum.
	f.addBox(b.steelDark, 0, jibBaseY+0.82, -3.2, 1.38, 1.25, 2.25)
	f.addCylinder(b.steelChrome, mcrnbV3(-0.48, jibBaseY+0.78, -2.5), mcrnbV3(0.48, jibBaseY+0.78, -2.5), 0.36, 0.36, 14, true)

	// 5 rear concrete counterweight ballast slabs.
	for i := 0; i < 5; i++ {
		zSlab := -5.4 - float64(i)*0.82
		f.addBox(b.concrete, 0, jibBaseY+0.95, zSlab, 1.46, 2.05, 0.66)
		f.addBox(b.steelDark, 0, jibBaseY+2.02, zSlab, 0.42, 0.10, 0.14)
	}

	// 7. Steel hoist trolley, wire cables & striped hook block.
	trolleyZ := 11.5 + rng.float64()*6.5
	hookTopY := 8.5 + rng.float64()*4.5

	// Trolley carriage riding bottom chords.
	f.addBox(b.steelDark, 0, jibBaseY-0.18, trolleyZ, 1.52, 0.24, 1.35)
	f.addBox(b.paintYellow, 0, jibBaseY-0.34, trolleyZ, 1.10, 0.18, 0.95)
	for _, sx := range []float64{-jibHalfW, jibHalfW} {
		for _, dz := range []float64{-0.45, 0.45} {
			f.addCylinder(b.steelChrome,
				mcrnbV3(sx-0.08, jibBaseY+0.04, trolleyZ+dz),
				mcrnbV3(sx+0.08, jibBaseY+0.04, trolleyZ+dz),
				0.12, 0.12, 10, true)
		}
	}

	// Horizontal trolley haul rope and twin vertical hoist wire cables.
	f.addStrut(b.steelDark, mcrnbV3(0, jibBaseY+0.25, -2.0), mcrnbV3(0, jibBaseY-0.08, trolleyZ), 0.03)
	for _, dx := range []float64{-0.16, 0.16} {
		f.addCylinder(b.steelDark,
			mcrnbV3(dx, jibBaseY-0.38, trolleyZ),
			mcrnbV3(dx, hookTopY, trolleyZ),
			0.028, 0.028, 8, false)
	}

	mcrnbAddStripedHookBlock(b, f, 0, hookTopY, trolleyZ, 1.15)
}

// -----------------------------------------------------------------------------
// Style 2: All-Terrain Mobile Telescopic Boom Crane
// -----------------------------------------------------------------------------

func mcrnbBuildMobile(b *mcrnbSceneBuffers, rng *mcrnbRNG, yawRad float64) {
	// 1. 4-axle heavy rubber-tired crane carrier truck (grounded at y = 0).
	wheelR := 0.62
	wheelW := 0.44
	axleHalfX := 1.24
	axleZs := []float64{3.95, 2.25, -1.75, -3.45}

	for _, az := range axleZs {
		// Heavy steel axle housing.
		b.steelDark.addCylinder(
			mcrnbV3(-axleHalfX, wheelR, az),
			mcrnbV3(axleHalfX, wheelR, az),
			0.14, 0.14, 10, true,
		)
		for _, sx := range []float64{-1, 1} {
			xIn := sx * (axleHalfX - wheelW*0.5)
			xOut := sx * (axleHalfX + wheelW*0.5)
			// Heavy rubber tire.
			b.rubber.addCylinder(mcrnbV3(xIn, wheelR, az), mcrnbV3(xOut, wheelR, az), wheelR, wheelR, 18, true)
			// Recessed chrome wheel rim & dark planetary hub.
			b.steelChrome.addCylinder(
				mcrnbV3(sx*(axleHalfX+wheelW*0.42), wheelR, az),
				mcrnbV3(sx*(axleHalfX+wheelW*0.52), wheelR, az),
				wheelR*0.54, wheelR*0.54, 14, true,
			)
			b.steelDark.addCylinder(
				mcrnbV3(sx*(axleHalfX+wheelW*0.50), wheelR, az),
				mcrnbV3(sx*(axleHalfX+wheelW*0.57), wheelR, az),
				wheelR*0.24, wheelR*0.22, 10, true,
			)
		}
	}

	// Main welded chassis frame, wheel arches, fuel tanks & carrier deck.
	b.steelDark.addBox(mcrnbV3(0, 1.22, 0.20), 2.35, 0.56, 10.6)
	b.paintYellow.addBox(mcrnbV3(0, 1.58, 0.05), 2.76, 0.34, 10.2)
	b.paintBlue.addBox(mcrnbV3(0, 1.48, 0.05), 2.82, 0.14, 7.6)

	// Side tool lockers and mudguards between axles.
	for _, sx := range []float64{-1, 1} {
		b.steelDark.addBox(mcrnbV3(sx*1.18, 1.04, 0.25), 0.42, 0.56, 2.35)
		b.steelChrome.addCylinder(mcrnbV3(sx*1.05, 0.96, 0.25), mcrnbV3(sx*1.05, 0.96, -0.45), 0.22, 0.22, 10, true)
	}

	// Front & rear bumpers with headlights, hazard stripes, and taillights.
	mcrnbAddHazardBumper(b, mcrnbV3(0, 0.92, 5.56), 2.78, 0.34, 0.28, 8)
	mcrnbAddHazardBumper(b, mcrnbV3(0, 0.96, -5.12), 2.76, 0.32, 0.26, 8)
	for _, sx := range []float64{-1.02, 1.02} {
		b.floodlight.addBox(mcrnbV3(sx, 1.18, 5.56), 0.32, 0.16, 0.08)
		b.beaconRed.addBox(mcrnbV3(sx, 1.24, -5.14), 0.30, 0.14, 0.06)
	}

	// Forward low-profile truck driving cab (z = 3.55 .. 5.45).
	b.paintYellow.addBox(mcrnbV3(0, 2.18, 4.45), 2.66, 1.18, 1.92)
	b.paintBlue.addBox(mcrnbV3(0, 1.82, 4.45), 2.70, 0.26, 1.96)
	b.glass.addBox(mcrnbV3(0, 2.36, 5.42), 2.34, 0.62, 0.05)
	b.glass.addBox(mcrnbV3(-1.34, 2.36, 4.55), 0.05, 0.58, 1.15)
	b.glass.addBox(mcrnbV3(1.34, 2.36, 4.55), 0.05, 0.58, 1.15)
	b.cabGlow.addBox(mcrnbV3(0, 2.52, 4.45), 2.10, 0.08, 1.35)
	// Roof warning beacons on truck cab.
	for _, sx := range []float64{-0.95, 0.95} {
		b.beaconRed.addEllipsoid(mcrnbV3(sx, 2.86, 4.65), 0.11, 0.12, 0.11, 6, 10)
	}

	// 2. Deployed hydraulic outriggers (4 corners, stabilizer pads resting at y = 0).
	outriggerZs := []float64{1.15, -4.45}
	outriggerReachX := 3.15
	for _, oz := range outriggerZs {
		// Outrigger housing box under chassis.
		b.paintYellow.addBox(mcrnbV3(0, 1.18, oz), 3.10, 0.44, 0.54)
		for _, sx := range []float64{-1, 1} {
			// Telescoping steel outrigger beam.
			b.steelDark.addBox(mcrnbV3(sx*2.15, 1.18, oz), 2.15, 0.30, 0.36)
			// Vertical hydraulic jack housing + chrome piston rod.
			b.paintYellow.addCylinder(
				mcrnbV3(sx*outriggerReachX, 0.62, oz),
				mcrnbV3(sx*outriggerReachX, 1.52, oz),
				0.18, 0.18, 12, true,
			)
			b.steelChrome.addCylinder(
				mcrnbV3(sx*outriggerReachX, 0.14, oz),
				mcrnbV3(sx*outriggerReachX, 0.64, oz),
				0.10, 0.10, 10, true,
			)
			// Ground contact stabilizer pad at y = 0.
			b.rubber.addBox(mcrnbV3(sx*outriggerReachX, 0.04, oz), 0.96, 0.08, 0.96)
			b.steelDark.addBox(mcrnbV3(sx*outriggerReachX, 0.12, oz), 0.78, 0.09, 0.78)
		}
	}

	// 3. Slewing Upperworks Superstructure (pivots at z = -0.75, rotated by yawRad).
	turntableZ := -0.75
	turntableY := 1.75
	f := mcrnbNewYawFrame(0, turntableZ, yawRad)

	// Circular slew ring.
	f.addCylinder(b.steelDark, mcrnbV3(0, turntableY, 0), mcrnbV3(0, turntableY+0.36, 0), 1.08, 1.08, 20, true)

	// Upper rotating machinery deck & rear engine compartment.
	deckY := turntableY + 0.36
	f.addBox(b.paintYellow, 0, deckY+0.42, -0.85, 2.55, 0.84, 4.95)
	f.addBox(b.paintBlue, 0, deckY+0.78, -1.65, 2.60, 0.24, 3.25)
	// Rear machinery hood & hoist winch drum.
	f.addBox(b.steelDark, 0, deckY+1.16, -2.05, 1.92, 0.72, 2.15)
	f.addCylinder(b.steelChrome, mcrnbV3(-0.62, deckY+1.06, -1.45), mcrnbV3(0.62, deckY+1.06, -1.45), 0.34, 0.34, 14, true)
	// Vertical exhaust stack.
	f.addCylinder(b.steelChrome, mcrnbV3(-1.05, deckY+0.84, -2.55), mcrnbV3(-1.05, deckY+2.45, -2.55), 0.09, 0.08, 10, true)

	// Rear removable concrete ballast counterweight slabs.
	for i := 0; i < 3; i++ {
		f.addBox(b.concrete, 0, deckY+0.55+float64(i)*0.48, -3.65, 2.48, 0.42, 0.96)
	}
	f.addBox(b.steelDark, 0, deckY+1.05, -3.65, 2.56, 1.38, 0.14)

	// Side-mounted crane operator cab.
	mcrnbAddOperatorCab(b, f, 1.18, deckY+0.12, 0.85, 1.12, 1.85, 2.15)

	// 4. Multi-stage angled telescoping hydraulic boom.
	elevDeg := 48.0 + rng.float64()*8.0
	elevRad := elevDeg * math.Pi / 180.0
	cosE := math.Cos(elevRad)
	sinE := math.Sin(elevRad)

	// Boom pivot near rear of turntable.
	boomPivot := mcrnbV3(0, deckY+1.35, -1.85)
	boomDirLocal := mcrnbV3(0, sinE, cosE)
	boomUpLocal := mcrnbV3(0, cosE, -sinE)

	ux := f.dir(1, 0, 0)
	uy := f.dir(boomUpLocal.x, boomUpLocal.y, boomUpLocal.z)
	uz := f.dir(boomDirLocal.x, boomDirLocal.y, boomDirLocal.z)

	type mcrnbStage struct {
		start float64
		len   float64
		w     float64
		h     float64
	}
	stages := []mcrnbStage{
		{start: 0.0, len: 6.4, w: 0.96, h: 1.14},
		{start: 6.1, len: 4.8, w: 0.78, h: 0.94},
		{start: 10.6, len: 4.2, w: 0.62, h: 0.76},
		{start: 14.5, len: 3.4, w: 0.48, h: 0.60},
	}

	// Boom heel pivot brackets.
	for _, sx := range []float64{-0.56, 0.56} {
		f.addBox(b.steelDark, sx, deckY+1.02, -1.85, 0.16, 0.92, 0.85)
	}
	f.addCylinder(b.steelChrome, mcrnbV3(-0.68, deckY+1.35, -1.85), mcrnbV3(0.68, deckY+1.35, -1.85), 0.12, 0.12, 10, true)

	for idx, st := range stages {
		midDist := st.start + st.len*0.5
		cLocal := boomPivot.add(boomDirLocal.mul(midDist))
		b.paintYellow.addOrientedBox(f.pt(cLocal.x, cLocal.y, cLocal.z), ux, uy, uz, st.w, st.h, st.len)
		// Dark steel wear-pad collar at stage lip.
		lipLocal := boomPivot.add(boomDirLocal.mul(st.start + st.len - 0.16))
		b.steelDark.addOrientedBox(f.pt(lipLocal.x, lipLocal.y, lipLocal.z), ux, uy, uz, st.w*1.08, st.h*1.08, 0.28)
		// Boom side floodlight on stage 0 and stage 2.
		if idx == 0 || idx == 2 {
			flLocal := boomPivot.add(boomDirLocal.mul(st.start + st.len*0.7)).add(boomUpLocal.mul(-st.h * 0.56))
			b.steelDark.addOrientedBox(f.pt(flLocal.x, flLocal.y, flLocal.z), ux, uy, uz, 0.34, 0.16, 0.24)
			flFace := flLocal.add(boomUpLocal.mul(-0.09))
			b.floodlight.addOrientedBox(f.pt(flFace.x, flFace.y, flFace.z), ux, uy, uz, 0.28, 0.04, 0.18)
		}
	}

	// Twin heavy hydraulic luffing lift rams under base boom section.
	for _, sx := range []float64{-0.36, 0.36} {
		ramBase := mcrnbV3(sx, deckY+0.55, 0.55)
		ramAttach := boomPivot.add(boomDirLocal.mul(4.8)).add(boomUpLocal.mul(-0.56))
		ramAttach.x = sx
		ramMid := ramBase.add(ramAttach.sub(ramBase).mul(0.56))
		f.addCylinder(b.paintYellow, ramBase, ramMid, 0.16, 0.16, 12, true)
		f.addCylinder(b.steelChrome, ramMid, ramAttach, 0.10, 0.10, 12, true)
	}

	// Boom tip sheave head & red aviation warning beacon.
	tipDist := 17.9
	tipLocal := boomPivot.add(boomDirLocal.mul(tipDist))
	b.steelDark.addOrientedBox(f.pt(tipLocal.x, tipLocal.y, tipLocal.z), ux, uy, uz, 0.62, 0.78, 0.72)
	f.addCylinder(b.steelChrome,
		mcrnbV3(-0.36, tipLocal.y, tipLocal.z),
		mcrnbV3(0.36, tipLocal.y, tipLocal.z),
		0.26, 0.26, 12, true)
	beaconPos := tipLocal.add(boomUpLocal.mul(0.56))
	b.beaconRed.addEllipsoid(f.pt(beaconPos.x, beaconPos.y, beaconPos.z), 0.14, 0.16, 0.14, 8, 10)

	// Hoist wire cable along top of boom and dropping vertically to hook block.
	winchTop := mcrnbV3(0, deckY+1.42, -1.45)
	sheaveTop := tipLocal.add(boomUpLocal.mul(0.34))
	f.addStrut(b.steelDark, winchTop, sheaveTop, 0.032)

	dropZ := tipLocal.z + 0.18
	hookTopY := tipLocal.y - (5.8 + rng.float64()*2.8)
	if hookTopY < 3.0 {
		hookTopY = 3.0
	}
	for _, dx := range []float64{-0.12, 0.12} {
		f.addCylinder(b.steelDark,
			mcrnbV3(dx, tipLocal.y-0.18, dropZ),
			mcrnbV3(dx, hookTopY, dropZ),
			0.026, 0.026, 8, false)
	}
	mcrnbAddStripedHookBlock(b, f, 0, hookTopY, dropZ, 1.05)
}

// -----------------------------------------------------------------------------
// Style 3: Shipyard / Warehouse Rail Gantry Crane
// -----------------------------------------------------------------------------

func mcrnbBuildGantry(b *mcrnbSceneBuffers, rng *mcrnbRNG, yawRad float64) {
	railSpanX := 6.2
	railLenZ := 16.4
	bridgeY := 11.4

	// 1. Twin parallel steel crane rails on concrete sleeper foundations (y = 0 .. 0.42).
	for _, sx := range []float64{-1, 1} {
		rx := sx * railSpanX
		// Concrete foundation beam grounded at y = 0.
		b.concrete.addBox(mcrnbV3(rx, 0.11, 0), 1.35, 0.22, railLenZ)
		// Steel rail base flange, web, and head.
		b.steelDark.addBox(mcrnbV3(rx, 0.26, 0), 0.34, 0.08, railLenZ-0.2)
		b.steelDark.addBox(mcrnbV3(rx, 0.34, 0), 0.12, 0.10, railLenZ-0.2)
		b.steelChrome.addBox(mcrnbV3(rx, 0.41, 0), 0.20, 0.06, railLenZ-0.2)
		// End rail stops.
		for _, sz := range []float64{-1, 1} {
			b.paintYellow.addBox(mcrnbV3(rx, 0.52, sz*(railLenZ*0.5-0.35)), 0.44, 0.34, 0.38)
		}
	}

	// 2. Twin straddle-leg A-frame steel rail bogie assemblies.
	sillLenZ := 9.2
	sillY := 1.18
	for _, sx := range []float64{-1, 1} {
		rx := sx * railSpanX

		// 4 flanged steel rail wheels per bogie riding at y = 0.44.
		for _, wz := range []float64{-3.6, -2.1, 2.1, 3.6} {
			b.steelChrome.addCylinder(mcrnbV3(rx-0.18, 0.78, wz), mcrnbV3(rx+0.18, 0.78, wz), 0.34, 0.34, 14, true)
			b.steelDark.addCylinder(mcrnbV3(rx-0.24, 0.78, wz), mcrnbV3(rx+0.24, 0.78, wz), 0.16, 0.16, 10, true)
			// Bogie wheel housing skirt.
			b.steelDark.addBox(mcrnbV3(rx, 0.92, wz), 0.86, 0.44, 1.05)
		}

		// Heavy horizontal sill beam & concrete ballast blocks inside sill.
		b.paintBlue.addBox(mcrnbV3(rx, sillY+0.22, 0), 1.08, 0.78, sillLenZ)
		b.concrete.addBox(mcrnbV3(rx, sillY+0.15, 0), 0.88, 0.52, 2.8)

		// Hazard-striped end bumpers at both ends of each bogie sill.
		for _, sz := range []float64{-1, 1} {
			mcrnbAddHazardBumper(b, mcrnbV3(rx, sillY+0.14, sz*(sillLenZ*0.5+0.22)), 1.12, 0.48, 0.36, 6)
		}

		// Inclined A-frame box-girder legs rising to overhead bridge.
		for _, sz := range []float64{-1, 1} {
			legBot := mcrnbV3(rx, sillY+0.50, sz*3.85)
			legTop := mcrnbV3(rx, bridgeY, sz*1.05)
			b.paintBlue.addStrut(legBot, legTop, 0.74)
			// Yellow warning band near leg base.
			legLow := legBot.add(legTop.sub(legBot).mul(0.14))
			b.paintYellow.addStrut(legBot, legLow, 0.78)
		}

		// Portal horizontal tie-beams between the A-frame legs.
		b.paintBlue.addBox(mcrnbV3(rx, 6.2, 0), 0.62, 0.48, 5.2)
		b.paintBlue.addBox(mcrnbV3(rx, bridgeY-0.4, 0), 0.96, 0.86, 3.2)

		// Side access ladder up the +X leg.
		if sx > 0 {
			ladZ := 0.0
			b.steelDark.addBox(mcrnbV3(rx+0.55, 6.2, ladZ-0.22), 0.05, 10.2, 0.05)
			b.steelDark.addBox(mcrnbV3(rx+0.55, 6.2, ladZ+0.22), 0.05, 10.2, 0.05)
			for ly := 1.6; ly <= bridgeY-0.4; ly += 0.45 {
				b.steelDark.addBox(mcrnbV3(rx+0.55, ly, ladZ), 0.04, 0.04, 0.44)
			}
		}
	}

	// 3. Overhead twin box-girder bridge with cantilevered ends (x = -9.4 .. +9.4).
	bridgeSpanX := 18.8
	for _, sz := range []float64{-1, 1} {
		gz := sz * 1.15
		b.paintBlue.addBox(mcrnbV3(0, bridgeY+0.72, gz), bridgeSpanX, 1.32, 0.78)
		b.paintYellow.addBox(mcrnbV3(0, bridgeY+1.44, gz), bridgeSpanX+0.12, 0.14, 0.86)
		// Trolley rail along top inner flange.
		b.steelChrome.addBox(mcrnbV3(0, bridgeY+1.54, gz-sz*0.24), bridgeSpanX-0.6, 0.10, 0.12)
		// End stop buffers with hazard stripes.
		for _, sx := range []float64{-1, 1} {
			mcrnbAddHazardBumper(b, mcrnbV3(sx*(bridgeSpanX*0.5+0.14), bridgeY+0.72, gz), 0.24, 1.18, 0.78, 5)
		}
	}

	// Bridge cross-diaphragms, upper service walkway & safety handrails.
	for _, cx := range []float64{-8.8, -6.2, -3.1, 0, 3.1, 6.2, 8.8} {
		b.steelDark.addBox(mcrnbV3(cx, bridgeY+0.18, 0), 0.34, 0.28, 2.25)
	}
	b.steelDark.addBox(mcrnbV3(0, bridgeY+1.48, -1.85), bridgeSpanX-0.4, 0.08, 0.62)
	b.steelDark.addStrut(mcrnbV3(-bridgeSpanX*0.49, bridgeY+2.45, -2.12), mcrnbV3(bridgeSpanX*0.49, bridgeY+2.45, -2.12), 0.045)
	for px := -8.8; px <= 8.81; px += 2.2 {
		b.steelDark.addStrut(mcrnbV3(px, bridgeY+1.48, -2.12), mcrnbV3(px, bridgeY+2.45, -2.12), 0.04)
	}

	// Bridge-mounted down-facing work floodlights & top aviation beacons.
	for _, fx := range []float64{-5.0, 0.0, 5.0} {
		b.steelDark.addBox(mcrnbV3(fx, bridgeY-0.06, 1.15), 0.42, 0.16, 0.26)
		b.floodlight.addBox(mcrnbV3(fx, bridgeY-0.16, 1.15), 0.34, 0.05, 0.20)
	}
	for _, sx := range []float64{-1, 1} {
		bx := sx * railSpanX
		b.steelDark.addCylinder(mcrnbV3(bx, bridgeY+1.50, 1.15), mcrnbV3(bx, bridgeY+2.25, 1.15), 0.05, 0.04, 8, true)
		b.beaconRed.addEllipsoid(mcrnbV3(bx, bridgeY+2.38, 1.15), 0.15, 0.18, 0.15, 8, 12)
	}

	// 4. Bridge Hoist Trolley & Underslung Slewing Cab + Spreader Assembly (rotated by yawRad).
	trolleyX := (rng.float64() - 0.5) * 7.2
	trolleyY := bridgeY + 1.66

	// Bridge trolley carriage & twin hoist winch drums.
	b.paintYellow.addBox(mcrnbV3(trolleyX, trolleyY+0.34, 0), 2.85, 0.56, 2.55)
	b.steelDark.addBox(mcrnbV3(trolleyX, trolleyY+0.86, 0), 2.20, 0.62, 1.75)
	b.steelChrome.addCylinder(mcrnbV3(trolleyX-0.72, trolleyY+0.82, 0), mcrnbV3(trolleyX+0.72, trolleyY+0.82, 0), 0.34, 0.34, 14, true)
	for _, dx := range []float64{-1.05, 1.05} {
		for _, dz := range []float64{-0.91, 0.91} {
			b.steelChrome.addCylinder(
				mcrnbV3(trolleyX+dx, trolleyY+0.02, dz-0.12),
				mcrnbV3(trolleyX+dx, trolleyY+0.02, dz+0.12),
				0.20, 0.20, 12, true,
			)
		}
	}

	// Underslung slewing frame pivoted below the trolley at (trolleyX, 0).
	f := mcrnbNewYawFrame(trolleyX, 0, yawRad)
	slewY := bridgeY - 0.25
	f.addCylinder(b.steelDark, mcrnbV3(0, slewY, 0), mcrnbV3(0, slewY+0.45, 0), 0.92, 0.92, 18, true)

	// Underslung slewing hoist girder & glazed operator cab.
	f.addBox(b.paintYellow, 0, slewY-0.28, 0.55, 1.35, 0.42, 3.60)
	f.addBox(b.concrete, 0, slewY-0.30, -1.15, 1.18, 0.48, 0.72)
	mcrnbAddOperatorCab(b, f, 1.25, slewY-2.15, 0.35, 1.28, 1.92, 1.85)
	// Cab suspension struts to slewing girder.
	f.addStrut(b.steelDark, mcrnbV3(0.45, slewY-0.25, 0.35), mcrnbV3(1.15, slewY-0.25, 0.35), 0.14)

	// Hoist wire cables & yellow-and-black striped hook block suspended from slewing girder.
	hookTopY := 4.4 + rng.float64()*2.6
	for _, dx := range []float64{-0.22, 0.22} {
		f.addCylinder(b.steelDark,
			mcrnbV3(dx, slewY-0.48, 1.45),
			mcrnbV3(dx, hookTopY, 1.45),
			0.032, 0.032, 8, false)
	}
	mcrnbAddStripedHookBlock(b, f, 0, hookTopY, 1.45, 1.25)
}

// -----------------------------------------------------------------------------
// Procedural Mesh Primitives & Grounding
// -----------------------------------------------------------------------------

type mcrnbVec3 struct {
	x, y, z float64
}

func mcrnbV3(x, y, z float64) mcrnbVec3 {
	return mcrnbVec3{x: x, y: y, z: z}
}

func (v mcrnbVec3) add(o mcrnbVec3) mcrnbVec3 {
	return mcrnbVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mcrnbVec3) sub(o mcrnbVec3) mcrnbVec3 {
	return mcrnbVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mcrnbVec3) mul(s float64) mcrnbVec3 {
	return mcrnbVec3{v.x * s, v.y * s, v.z * s}
}

func (v mcrnbVec3) cross(o mcrnbVec3) mcrnbVec3 {
	return mcrnbVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mcrnbVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mcrnbVec3) norm() mcrnbVec3 {
	l := v.len()
	if l < 1e-12 {
		return mcrnbVec3{0, 1, 0}
	}
	return mcrnbVec3{v.x / l, v.y / l, v.z / l}
}

type mcrnbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcrnbSubmesh) addVert(p, n mcrnbVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcrnbSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcrnbSubmesh) addQuad(p0, p1, p2, p3, n mcrnbVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mcrnbSubmesh) addBox(center mcrnbVec3, sx, sy, sz float64) {
	s.addOrientedBox(center, mcrnbV3(1, 0, 0), mcrnbV3(0, 1, 0), mcrnbV3(0, 0, 1), sx, sy, sz)
}

func (s *mcrnbSubmesh) addOrientedBox(center, ux, uy, uz mcrnbVec3, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	ex := ux.mul(sx * 0.5)
	ey := uy.mul(sy * 0.5)
	ez := uz.mul(sz * 0.5)

	c000 := center.sub(ex).sub(ey).sub(ez)
	c100 := center.add(ex).sub(ey).sub(ez)
	c110 := center.add(ex).add(ey).sub(ez)
	c010 := center.sub(ex).add(ey).sub(ez)
	c001 := center.sub(ex).sub(ey).add(ez)
	c101 := center.add(ex).sub(ey).add(ez)
	c111 := center.add(ex).add(ey).add(ez)
	c011 := center.sub(ex).add(ey).add(ez)

	// +Z, -Z, +X, -X, +Y, -Y faces with outward CCW winding.
	s.addQuad(c001, c101, c111, c011, uz, 0, 0, sx, sy)
	s.addQuad(c100, c000, c010, c110, uz.mul(-1), 0, 0, sx, sy)
	s.addQuad(c101, c100, c110, c111, ux, 0, 0, sz, sy)
	s.addQuad(c000, c001, c011, c010, ux.mul(-1), 0, 0, sz, sy)
	s.addQuad(c011, c111, c110, c010, uy, 0, 0, sx, sz)
	s.addQuad(c000, c100, c101, c001, uy.mul(-1), 0, 0, sx, sz)
}

func (s *mcrnbSubmesh) addStrut(a, b mcrnbVec3, thickness float64) {
	diff := b.sub(a)
	length := diff.len()
	if length < 1e-7 || thickness <= 1e-9 {
		return
	}
	uz := diff.mul(1.0 / length)
	up := mcrnbV3(0, 1, 0)
	if math.Abs(uz.y) > 0.95 {
		up = mcrnbV3(1, 0, 0)
	}
	ux := up.cross(uz).norm()
	uy := uz.cross(ux).norm()
	center := a.add(b).mul(0.5)
	s.addOrientedBox(center, ux, uy, uz, thickness, thickness, length)
}

func (s *mcrnbSubmesh) addCylinder(a, b mcrnbVec3, rBot, rTop float64, segs int, caps bool) {
	diff := b.sub(a)
	height := diff.len()
	if height < 1e-7 || segs < 3 {
		return
	}
	axis := diff.mul(1.0 / height)
	up := mcrnbV3(0, 1, 0)
	if math.Abs(axis.y) > 0.95 {
		up = mcrnbV3(1, 0, 0)
	}
	u := up.cross(axis).norm()
	v := axis.cross(u).norm()

	slope := (rBot - rTop) / height
	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * uf
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.mul(ca).add(v.mul(sa))
		n := radial.add(axis.mul(slope)).norm()
		pBot := a.add(radial.mul(rBot))
		pTop := b.add(radial.mul(rTop))
		s.addVert(pBot, n, uf, 0)
		s.addVert(pTop, n, uf, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTri(i0, i2, i1)
		s.addTri(i1, i2, i3)
	}

	if caps {
		if rBot > 1e-7 {
			nBot := axis.mul(-1)
			cIdx := s.addVert(a, nBot, 0.5, 0.5)
			ringStart := uint32(len(s.positions))
			for i := 0; i <= segs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				p := a.add(u.mul(ca * rBot)).add(v.mul(sa * rBot))
				s.addVert(p, nBot, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				s.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
			}
		}
		if rTop > 1e-7 {
			nTop := axis
			cIdx := s.addVert(b, nTop, 0.5, 0.5)
			ringStart := uint32(len(s.positions))
			for i := 0; i <= segs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				p := b.add(u.mul(ca * rTop)).add(v.mul(sa * rTop))
				s.addVert(p, nTop, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				s.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
			}
		}
	}
}

func (s *mcrnbSubmesh) addEllipsoid(center mcrnbVec3, rx, ry, rz float64, stacks, slices int) {
	if rx <= 1e-9 || ry <= 1e-9 || rz <= 1e-9 || stacks < 3 || slices < 3 {
		return
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(slices + 1)
	for st := 0; st <= stacks; st++ {
		vf := float64(st) / float64(stacks)
		phi := math.Pi * vf
		cp, sp := math.Cos(phi), math.Sin(phi)
		for sl := 0; sl <= slices; sl++ {
			uf := float64(sl) / float64(slices)
			theta := 2.0 * math.Pi * uf
			ct, stn := math.Cos(theta), math.Sin(theta)
			pos := mcrnbV3(
				center.x+rx*sp*ct,
				center.y+ry*cp,
				center.z+rz*sp*stn,
			)
			n := mcrnbV3(sp*ct/rx, cp/ry, sp*stn/rz).norm()
			s.addVert(pos, n, uf, vf)
		}
	}
	for st := 0; st < stacks; st++ {
		row0 := baseIdx + uint32(st)*stride
		row1 := row0 + stride
		for sl := 0; sl < slices; sl++ {
			i0 := row0 + uint32(sl)
			i1 := i0 + 1
			i2 := row1 + uint32(sl)
			i3 := i2 + 1
			if st > 0 {
				s.addTri(i0, i1, i2)
			}
			if st < stacks-1 {
				s.addTri(i1, i3, i2)
			}
		}
	}
}

// addHook builds a curved forged steel J-hook hanging downward from origin.
func (s *mcrnbSubmesh) addHook(origin, forward, right mcrnbVec3, scale float64) {
	up := mcrnbV3(0, 1, 0)
	// Control points along a classic crane J-hook profile.
	pts := []struct {
		dy, df, r float64
	}{
		{0.00, 0.00, 0.11},
		{-0.28, -0.05, 0.115},
		{-0.58, -0.26, 0.13},
		{-0.88, -0.20, 0.135},
		{-1.02, 0.10, 0.125},
		{-0.90, 0.42, 0.105},
		{-0.60, 0.52, 0.08},
		{-0.40, 0.36, 0.055},
	}
	_ = right
	for i := 0; i < len(pts)-1; i++ {
		p0 := origin.add(up.mul(pts[i].dy * scale)).add(forward.mul(pts[i].df * scale))
		p1 := origin.add(up.mul(pts[i+1].dy * scale)).add(forward.mul(pts[i+1].df * scale))
		s.addCylinder(p0, p1, pts[i].r*scale, pts[i+1].r*scale, 10, true)
	}
}

func mcrnbGroundAndFit(subs []*mcrnbSubmesh, targetW, targetD, targetH float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, sub := range subs {
		for _, p := range sub.positions {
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
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 && curW > 1e-9 {
		sx = targetW / curW
	}
	if targetH > 0 && curH > 1e-9 {
		sy = targetH / curH
	}
	if targetD > 0 && curD > 1e-9 {
		sz = targetD / curD
	}
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6

	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if nonUniform {
				n := sub.normals[i]
				nn := mcrnbV3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz).norm()
				sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG and Utilities
// -----------------------------------------------------------------------------

type mcrnbRNG struct {
	state uint64
}

func mcrnbNewRNG(seed int64) *mcrnbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrnbRNG{state: s}
}

func (r *mcrnbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrnbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcrnbSRGB(r, g, b uint8) [3]float32 {
	return [3]float32{
		float32(mcrnbSRGBToLinear(float64(r) / 255.0)),
		float32(mcrnbSRGBToLinear(float64(g) / 255.0)),
		float32(mcrnbSRGBToLinear(float64(b) / 255.0)),
	}
}

func mcrnbSRGBToLinear(c float64) float64 {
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

func mcrnbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrnbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrnbCleanZero(v[0]), mcrnbCleanZero(v[1]), mcrnbCleanZero(v[2])}
}

func mcrnbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrnbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcraneboom-*.tmp")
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
