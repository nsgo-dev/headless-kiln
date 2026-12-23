package meshga

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	mgrgpDefaultStyle  = "horned"
	mgrgpDefaultWidth  = 0.0
	mgrgpDefaultDepth  = 0.0
	mgrgpDefaultHeight = 0.0
	mgrgpDefaultWings  = 0.65
	mgrgpDefaultLit    = false
	mgrgpDefaultSeed   = int64(1)
)

var MeshgargoyleperchCommand = &clikit.Command{
	Name:    "meshgargoyleperch",
	Summary: "Generate procedural gothic stone gargoyle perches, dragon-chimera parapet waterspouts, and mossy abbey statues",
	Define:  mgrgpDefine,
}

type mgrgpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Wings  float64
	Lit    bool
	Seed   int64
}

type mgrgpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Wings     float64    `json:"wings"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgrgpResult struct {
	clikit.Result
	mgrgpReport
}

func mgrgpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		wings   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgrgpDefaultStyle, "gargoyle perch `style`: horned, chimera, or mossy")
	fs.Float64Var(&width, "width", mgrgpDefaultWidth, "target overall width along X in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", mgrgpDefaultDepth, "target overall depth along Z in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", mgrgpDefaultHeight, "target overall height along Y in `metres` (0 uses style default)")
	fs.Float64Var(&wings, "wings", mgrgpDefaultWings, "wing spread opening `factor` from 0.0 (folded) to 1.0 (wide open)")
	fs.BoolVar(&lit, "lit", mgrgpDefaultLit, "enable eerie glowing eye sockets and perched corbel lantern glow")
	fs.Int64Var(&seed, "seed", mgrgpDefaultSeed, "deterministic PRNG `seed` for weathering, moss, and stone variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gargoyleperch takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gargoyleperch needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "horned", "chimera", "mossy":
		default:
			return clikit.Usagef("-style must be horned, chimera, or mossy, got %q", style)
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
		if math.IsNaN(wings) || math.IsInf(wings, 0) || wings < 0 || wings > 1 {
			return clikit.Usagef("-wings must be finite and in [0, 1], got %v", wings)
		}

		opts := mgrgpOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Wings:  wings,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mgrgpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrgpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgargoyleperch"},
			mgrgpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, wings=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Wings, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mgrgpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgrgpParts struct {
	stoneMain   *mgrgpSubmesh
	stoneTrim   *mgrgpSubmesh
	stoneDark   *mgrgpSubmesh
	hornBone    *mgrgpSubmesh
	moss        *mgrgpSubmesh
	patina      *mgrgpSubmesh
	wroughtIron *mgrgpSubmesh
	eyeGlow     *mgrgpSubmesh
}

func mgrgpNewParts() *mgrgpParts {
	return &mgrgpParts{
		stoneMain:   &mgrgpSubmesh{},
		stoneTrim:   &mgrgpSubmesh{},
		stoneDark:   &mgrgpSubmesh{},
		hornBone:    &mgrgpSubmesh{},
		moss:        &mgrgpSubmesh{},
		patina:      &mgrgpSubmesh{},
		wroughtIron: &mgrgpSubmesh{},
		eyeGlow:     &mgrgpSubmesh{},
	}
}

func (p *mgrgpParts) all() []*mgrgpSubmesh {
	return []*mgrgpSubmesh{
		p.stoneMain,
		p.stoneTrim,
		p.stoneDark,
		p.hornBone,
		p.moss,
		p.patina,
		p.wroughtIron,
		p.eyeGlow,
	}
}

func mgrgpBuild(opts mgrgpOptions) (*scenemodel.Built, mgrgpReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgrgpDefaultStyle
	}
	switch style {
	case "horned", "chimera", "mossy":
	default:
		return nil, mgrgpReport{}, fmt.Errorf("gen mesh gargoyleperch: invalid style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return nil, mgrgpReport{}, fmt.Errorf("gen mesh gargoyleperch: invalid width %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return nil, mgrgpReport{}, fmt.Errorf("gen mesh gargoyleperch: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, mgrgpReport{}, fmt.Errorf("gen mesh gargoyleperch: invalid height %v", opts.Height)
	}
	if math.IsNaN(opts.Wings) || math.IsInf(opts.Wings, 0) || opts.Wings < 0 || opts.Wings > 1 {
		return nil, mgrgpReport{}, fmt.Errorf("gen mesh gargoyleperch: invalid wings %v", opts.Wings)
	}

	rng := mgrgpNewRNG(opts.Seed)
	mp := mgrgpNewParts()

	switch style {
	case "horned":
		mgrgpBuildHorned(mp, opts.Wings, opts.Lit, rng)
	case "chimera":
		mgrgpBuildChimera(mp, opts.Wings, opts.Lit, rng)
	case "mossy":
		mgrgpBuildMossy(mp, opts.Wings, opts.Lit, rng)
	}

	// Ground geometry at Y = 0 and apply optional dimension scaling.
	allMeshes := mp.all()
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range allMeshes {
		for _, v := range sm.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}
	if math.IsInf(rawMin[1], 1) {
		rawMin = [3]float64{}
		rawMax = [3]float64{}
	}

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}

	shiftY := -rawMin[1]
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sm := range allMeshes {
		for i := range sm.positions {
			sm.positions[i].X = float32(float64(sm.positions[i].X) * sx)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) + shiftY) * sy)
			sm.positions[i].Z = float32(float64(sm.positions[i].Z) * sz)
			if nonUniform {
				nx := float64(sm.normals[i].X) * invSX
				ny := float64(sm.normals[i].Y) * invSY
				nz := float64(sm.normals[i].Z) * invSZ
				nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nLen > 1e-12 {
					sm.normals[i] = math3d.Vec3{
						X: float32(nx / nLen),
						Y: float32(ny / nLen),
						Z: float32(nz / nLen),
					}
				}
			}
		}
	}

	makeMat := func(name, hex string, rough, metal float32) scenemodel.Material {
		col := mgrgpMustHexLinear(hex)
		return scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	// Style-tuned stone, horn, moss, patina, and emissive eye/lantern palettes.
	stoneMainHex := "#565450"
	stoneTrimHex := "#747068"
	stoneDarkHex := "#2d2c2a"
	hornHex := "#232120"
	mossHex := "#3c592a"
	patinaHex := "#476053"
	patinaMetal := float32(0.18)
	glowHex := "#ffae24"
	glowName := "gargoyle_amber_glow"
	switch style {
	case "chimera":
		stoneMainHex = "#635d54"
		stoneTrimHex = "#81796c"
		stoneDarkHex = "#34302b"
		hornHex = "#2a2521"
		patinaHex = "#3c6858"
		patinaMetal = 0.52
		glowHex = "#ff4e1c"
		glowName = "gargoyle_ember_glow"
	case "mossy":
		stoneMainHex = "#4f524a"
		stoneTrimHex = "#686b60"
		stoneDarkHex = "#262924"
		hornHex = "#282a25"
		mossHex = "#345f26"
		patinaHex = "#384d3b"
		patinaMetal = 0.08
		glowHex = "#2ef08a"
		glowName = "gargoyle_spectral_glow"
	}

	var eyeMat scenemodel.Material
	if opts.Lit {
		col := mgrgpMustHexLinear(glowHex)
		const emissiveStrength = float32(3.2)
		eyeMat = scenemodel.Material{
			Name: glowName,
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Emissive: math3d.Vec3{
				X: float32(col[0]) * emissiveStrength,
				Y: float32(col[1]) * emissiveStrength,
				Z: float32(col[2]) * emissiveStrength,
			},
			Roughness: 0.16,
			Metallic:  0.04,
		}
	} else {
		eyeMat = makeMat("gargoyle_obsidian_socket", "#171819", 0.32, 0.08)
	}

	matDefs := []struct {
		sm  *mgrgpSubmesh
		mat scenemodel.Material
	}{
		{mp.stoneMain, makeMat("gargoyle_limestone", stoneMainHex, 0.86, 0.0)},
		{mp.stoneTrim, makeMat("gargoyle_ashlar_trim", stoneTrimHex, 0.80, 0.0)},
		{mp.stoneDark, makeMat("gargoyle_recess_basalt", stoneDarkHex, 0.90, 0.02)},
		{mp.hornBone, makeMat("gargoyle_horn_slate", hornHex, 0.64, 0.06)},
		{mp.moss, makeMat("gargoyle_abbey_moss", mossHex, 0.95, 0.0)},
		{mp.patina, makeMat("gargoyle_weather_patina", patinaHex, 0.62, patinaMetal)},
		{mp.wroughtIron, makeMat("gargoyle_wrought_iron", "#26282b", 0.54, 0.82)},
		{mp.eyeGlow, eyeMat},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sm.positions) == 0 || len(md.sm.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: md.sm.positions,
				Normals:   md.sm.normals,
				UVs:       md.sm.uvs,
				Indices:   md.sm.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gargoyle_perch_" + style)
	if err := root.AddChild(node); err != nil {
		return nil, mgrgpReport{}, fmt.Errorf("gen mesh gargoyleperch: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gargoyle_perch_" + style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gargoyle_perch_" + style,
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

	bMin = mgrgpCleanVec3(bMin)
	bMax = mgrgpCleanVec3(bMax)
	rep := mgrgpReport{
		Style:     style,
		Width:     mgrgpCleanZero(bMax[0] - bMin[0]),
		Depth:     mgrgpCleanZero(bMax[2] - bMin[2]),
		Height:    mgrgpCleanZero(bMax[1] - bMin[1]),
		Wings:     opts.Wings,
		Lit:       opts.Lit,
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

func mgrgpWriteGLB(outPath string, opts mgrgpOptions) (mgrgpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrgpReport{}, errors.New("gen mesh gargoyleperch: output path is required")
	}
	built, rep, err := mgrgpBuild(opts)
	if err != nil {
		return mgrgpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrgpReport{}, fmt.Errorf("gen mesh gargoyleperch: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrgpReport{}, fmt.Errorf("gen mesh gargoyleperch: mkdir: %w", err)
	}
	if err := mgrgpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrgpReport{}, fmt.Errorf("gen mesh gargoyleperch: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Shared Gothic Corbel Pedestal & Architectural Elements ---

// mgrgpAddGothicCorbelPlinth builds a stepped gothic stone corbel/parapet pedestal
// grounded at y = 0 and returns the top perch Y elevation.
func mgrgpAddGothicCorbelPlinth(mp *mgrgpParts, w, d, h float64, weathered bool, rng *mgrgpRNG) float64 {
	// Grounded stepped footing base.
	footH := h * 0.14
	mgrgpAddBox(mp.stoneMain, 0, footH*0.5, 0, w*1.08, footH, d*1.08)
	mgrgpAddBox(mp.stoneTrim, 0, footH+0.022, 0, w*1.02, 0.044, d*1.02)

	// Main shaft dado with recessed gothic lancet/trefoil panels.
	shaftBase := footH + 0.044
	shaftH := h * 0.54
	shaftTop := shaftBase + shaftH
	shaftW := w * 0.88
	shaftD := d * 0.88
	mgrgpAddBox(mp.stoneMain, 0, shaftBase+shaftH*0.5, 0, shaftW, shaftH, shaftD)

	// Corner octagonal colonnettes framing the pedestal shaft.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (shaftW*0.5 + 0.008)
			cz := sz * (shaftD*0.5 + 0.008)
			mgrgpAddCylinder(mp.stoneTrim, mgrgpVec3{cx, shaftBase, cz}, mgrgpVec3{cx, shaftTop, cz}, 0.032, 0.030, 8)
			// Base ring and foliate capital ring.
			mgrgpAddCylinder(mp.stoneTrim, mgrgpVec3{cx, shaftBase, cz}, mgrgpVec3{cx, shaftBase + 0.038, cz}, 0.044, 0.034, 8)
			mgrgpAddCylinder(mp.stoneTrim, mgrgpVec3{cx, shaftTop - 0.042, cz}, mgrgpVec3{cx, shaftTop, cz}, 0.034, 0.048, 8)
		}
	}

	// Pointed trefoil gothic arch relief moldings on front (+Z) and both sides (±X).
	panelW := shaftW * 0.66
	panelH := shaftH * 0.78
	panelBaseY := shaftBase + shaftH*0.10
	mgrgpAddTrefoilPanel(mp, mgrgpVec3{0, panelBaseY, shaftD * 0.5}, mgrgpVec3{1, 0, 0}, mgrgpVec3{0, 0, 1}, panelW, panelH)
	mgrgpAddTrefoilPanel(mp, mgrgpVec3{-shaftW * 0.5, panelBaseY, 0}, mgrgpVec3{0, 0, 1}, mgrgpVec3{-1, 0, 0}, shaftD*0.64, panelH)
	mgrgpAddTrefoilPanel(mp, mgrgpVec3{shaftW * 0.5, panelBaseY, 0}, mgrgpVec3{0, 0, -1}, mgrgpVec3{1, 0, 0}, shaftD*0.64, panelH)

	// Stepped projecting corbel brackets beneath the upper cornice.
	corbelBase := shaftTop
	corbelH := h * 0.17
	corbelTop := corbelBase + corbelH
	mgrgpAddBox(mp.stoneDark, 0, corbelBase+corbelH*0.30, 0.02, shaftW*0.98, corbelH*0.60, shaftD*1.04)
	mgrgpAddBox(mp.stoneMain, 0, corbelBase+corbelH*0.76, 0.04, w*1.02, corbelH*0.48, d*1.10)

	// Carved scroll corbel ribs under the front overhanging lip.
	for _, frac := range []float64{-0.34, 0.0, 0.34} {
		bx := frac * w
		pts := []mgrgpVec3{
			{bx, shaftTop - 0.06, shaftD * 0.48},
			{bx, corbelBase + corbelH*0.35, shaftD*0.5 + 0.065},
			{bx, corbelTop - 0.015, d*0.55 + 0.03},
		}
		radii := []float64{0.028, 0.034, 0.026}
		mgrgpAddCurvedTube(mp.stoneTrim, pts, radii, 8, true)
	}

	// Heavy overhanging top cornice ledge with beveled cap.
	capBase := corbelTop
	capH := h - capBase
	if capH < 0.075 {
		capH = 0.075
	}
	capW := w * 1.12
	capD := d * 1.18
	capZOff := 0.045
	mgrgpAddBox(mp.stoneTrim, 0, capBase+capH*0.42, capZOff, capW, capH*0.62, capD)
	mgrgpAddBox(mp.stoneMain, 0, capBase+capH*0.84, capZOff, capW*0.95, capH*0.34, capD*0.95)
	topY := capBase + capH*1.01

	// Rear parapet masonry tie-straps & forged iron anchor bolts (-Z).
	for _, sx := range []float64{-1, 1} {
		ix := sx * (shaftW * 0.28)
		mgrgpAddBox(mp.wroughtIron, ix, shaftBase+shaftH*0.58, -shaftD*0.5-0.010, 0.032, shaftH*0.52, 0.016)
		mgrgpAddCylinder(mp.wroughtIron,
			mgrgpVec3{ix, shaftBase + shaftH*0.76, -shaftD*0.5 - 0.028},
			mgrgpVec3{ix, shaftBase + shaftH*0.76, -shaftD*0.5 + 0.005},
			0.014, 0.014, 6)
	}

	// Subtle seed-driven stone weathering notches/blocks along the plinth base.
	chipCount := 3
	if weathered {
		chipCount = 7
	}
	for i := 0; i < chipCount; i++ {
		cx := (rng.float64() - 0.5) * shaftW * 0.85
		cy := shaftBase + rng.float64()*shaftH*0.85
		cz := shaftD*0.5 + 0.004
		mgrgpAddBox(mp.stoneDark, cx, cy, cz, 0.026+rng.float64()*0.03, 0.012+rng.float64()*0.014, 0.010)
	}

	return topY
}

// mgrgpAddTrefoilPanel carves a recessed gothic pointed trefoil arch relief on a plinth face.
func mgrgpAddTrefoilPanel(mp *mgrgpParts, origin, right, out mgrgpVec3, w, h float64) {
	up := mgrgpVec3{0, 1, 0}
	// Recessed dark backing niche.
	center := origin.add(up.scale(h * 0.46)).add(out.scale(0.004))
	mgrgpAddOrientedBox(mp.stoneDark, center, right, up, out, w*0.84, h*0.84, 0.012)

	// Side jamb moldings.
	springY := h * 0.54
	for _, sgn := range []float64{-1, 1} {
		p0 := origin.add(right.scale(sgn * w * 0.46)).add(out.scale(0.014))
		p1 := p0.add(up.scale(springY))
		mgrgpAddCylinder(mp.stoneTrim, p0, p1, 0.016, 0.015, 8)
	}

	// Pointed gothic outer arch ribs meeting at apex.
	for _, sgn := range []float64{-1, 1} {
		pts := make([]mgrgpVec3, 0, 9)
		radii := make([]float64, 0, 9)
		for i := 0; i <= 8; i++ {
			t := float64(i) / 8.0
			ang := t * (math.Pi * 0.5)
			xOff := sgn * (w * 0.46) * math.Cos(ang)
			yOff := springY + (h-springY)*math.Sin(ang) + 0.028*math.Sin(t*math.Pi)
			pts = append(pts, origin.add(right.scale(xOff)).add(up.scale(yOff)).add(out.scale(0.015)))
			radii = append(radii, 0.015-0.002*t)
		}
		mgrgpAddCurvedTube(mp.stoneTrim, pts, radii, 7, true)
	}

	// Inner trefoil cusps (two side foils + crown foil).
	cuspR := w * 0.18
	for _, sgn := range []float64{-1, 1} {
		c := origin.add(right.scale(sgn * w * 0.24)).add(up.scale(springY + 0.02)).add(out.scale(0.016))
		mgrgpAddSphere(mp.stoneTrim, c.x, c.y, c.z, cuspR*0.42, cuspR*0.42, cuspR*0.42, 6, 8)
	}
	apex := origin.add(up.scale(h * 0.86)).add(out.scale(0.017))
	mgrgpAddSphere(mp.stoneTrim, apex.x, apex.y, apex.z, cuspR*0.48, cuspR*0.48, cuspR*0.48, 6, 8)

	// Bottom sill bar.
	sillC := origin.add(up.scale(0.014)).add(out.scale(0.014))
	mgrgpAddOrientedBox(mp.stoneTrim, sillC, right, up, out, w*0.96, 0.026, 0.024)
}

// mgrgpAddPerchedLantern mounts a small wrought-iron gothic lantern sconce on the plinth corner.
func mgrgpAddPerchedLantern(mp *mgrgpParts, base mgrgpVec3) {
	// Iron pedestal foot and cage posts.
	mgrgpAddCylinder(mp.wroughtIron, base, base.add(mgrgpVec3{0, 0.024, 0}), 0.048, 0.040, 6)
	lanternBase := base.y + 0.024
	lanternH := 0.135
	lanternTop := lanternBase + lanternH

	// Glowing (when lit) or dark smoked glass inner lantern core.
	mgrgpAddCylinder(mp.eyeGlow,
		mgrgpVec3{base.x, lanternBase + 0.014, base.z},
		mgrgpVec3{base.x, lanternTop - 0.016, base.z},
		0.026, 0.032, 8)

	// Four forged iron vertical corner mullions around the lantern glass.
	for i := 0; i < 4; i++ {
		ang := (float64(i)*0.5 + 0.25) * math.Pi
		dx := math.Cos(ang) * 0.038
		dz := math.Sin(ang) * 0.038
		mgrgpAddCylinder(mp.wroughtIron,
			mgrgpVec3{base.x + dx*0.86, lanternBase, base.z + dz*0.86},
			mgrgpVec3{base.x + dx*1.04, lanternTop, base.z + dz*1.04},
			0.006, 0.006, 6)
	}

	// Pointed gothic lantern cap & finial ring.
	mgrgpAddCylinder(mp.wroughtIron,
		mgrgpVec3{base.x, lanternTop, base.z},
		mgrgpVec3{base.x, lanternTop + 0.068, base.z},
		0.052, 0.006, 6)
	mgrgpAddSphere(mp.wroughtIron, base.x, lanternTop+0.078, base.z, 0.012, 0.014, 0.012, 6, 8)
}

// --- Shared Sculpted Gargoyle Anatomy Builders ---

// mgrgpAddBatWings builds symmetrical swept multi-ribbed stone bat/dragon wings
// modulated by wings in [0.0, 1.0]. If chippedRight is true, the right wing's outer
// tip is weathered/chipped for the ancient mossy abbey style.
func mgrgpAddBatWings(mp *mgrgpParts, shoulderL, shoulderR mgrgpVec3, wings float64, scale float64, chimeraSweep bool, chippedRight bool, rng *mgrgpRNG) {
	// Spread angles smoothly interpolate from tightly folded (wings=0) to dramatically wide (wings=1).
	spreadRad := (14.0 + wings*64.0) * math.Pi / 180.0
	liftRad := (16.0 + wings*38.0) * math.Pi / 180.0
	fanSpan := 0.42 + wings*0.68

	for _, side := range []float64{-1, 1} {
		sh := shoulderL
		if side > 0 {
			sh = shoulderR
		}
		jitter := (rng.float64() - 0.5) * 0.02

		// Upper wing arm (humerus) sweeping backward, outward, and upward.
		outX := side * (0.14 + 0.24*math.Sin(spreadRad)) * scale
		upY := (0.12 + 0.22*math.Sin(liftRad)) * scale
		backZ := -(0.18 + 0.10*(1.0-wings)) * scale
		if chimeraSweep {
			backZ -= 0.12 * scale
			upY *= 0.88
		}
		elbow := sh.add(mgrgpVec3{outX * 0.58, upY * 0.55, backZ * 0.65})
		wrist := sh.add(mgrgpVec3{outX * 1.15, upY*1.32 + jitter, backZ * 1.05})

		// Leading-edge wing arm bones.
		mgrgpAddCylinder(mp.stoneMain, sh, elbow, 0.044*scale, 0.036*scale, 10)
		mgrgpAddSphere(mp.stoneMain, elbow.x, elbow.y, elbow.z, 0.040*scale, 0.038*scale, 0.038*scale, 7, 10)
		mgrgpAddCylinder(mp.stoneMain, elbow, wrist, 0.036*scale, 0.028*scale, 10)
		mgrgpAddSphere(mp.stoneTrim, wrist.x, wrist.y, wrist.z, 0.032*scale, 0.032*scale, 0.032*scale, 7, 10)

		// Curved wing-thumb claw projecting from the wrist apex.
		thumbTip := wrist.add(mgrgpVec3{side * 0.03 * scale, 0.075 * scale, 0.055 * scale})
		mgrgpAddSpike(mp.hornBone, wrist, thumbTip, 0.016*scale, 6)

		// Four radiating finger ribs fanning outward and back from the wrist.
		ribLenFactors := []float64{0.62, 0.54, 0.44, 0.34}
		ribPaths := make([][]mgrgpVec3, 4)

		for rIdx := 0; rIdx < 4; rIdx++ {
			fFrac := float64(rIdx) / 3.0 // 0 = leading outer tip, 3 = inner trailing rib
			lenScale := ribLenFactors[rIdx] * scale
			if chippedRight && side > 0 && rIdx == 0 {
				lenScale *= 0.68 // Weathered broken stone wingtip
			}

			// Compute rib direction fanning from outer-high to inner-low-back.
			lat := side * (0.28 + (1.0-fFrac)*0.78*fanSpan) * math.Sin(spreadRad+0.25)
			elev := (0.36 - fFrac*0.76) * (0.45 + 0.65*wings)
			rear := -(0.28 + fFrac*0.58 + (1.0-wings)*0.22)
			if chimeraSweep {
				rear -= 0.18
			}
			dir := mgrgpVec3{lat, elev, rear}.norm()

			pts := make([]mgrgpVec3, 5)
			radii := make([]float64, 5)
			for s := 0; s < 5; s++ {
				t := float64(s) / 4.0
				// Graceful downward arch along the finger bone.
				archDrop := -0.075 * scale * t * t * (0.6 + 0.4*fFrac)
				p := wrist.add(dir.scale(lenScale * t)).add(mgrgpVec3{0, archDrop, 0})
				pts[s] = p
				r := (0.022 - 0.003*float64(rIdx)) * scale * (1.0 - 0.68*t)
				if r < 0.005*scale {
					r = 0.005 * scale
				}
				radii[s] = r
			}
			ribPaths[rIdx] = pts
			mgrgpAddCurvedTube(mp.stoneMain, pts, radii, 7, true)

			// Chipped fracture stub on the mossy broken wingtip.
			if chippedRight && side > 0 && rIdx == 0 {
				mgrgpAddSphere(mp.stoneDark, pts[4].x, pts[4].y, pts[4].z, 0.018*scale, 0.014*scale, 0.016*scale, 6, 8)
			}
		}

		// Sculpted leathery stone membrane panels between adjacent finger ribs.
		memThick := 0.012 * scale
		for rIdx := 0; rIdx < 3; rIdx++ {
			mgrgpAddWingMembrane(mp.stoneDark, ribPaths[rIdx], ribPaths[rIdx+1], memThick, 0.16)
		}
		// Inner membrane connecting the innermost finger rib to the flank/hip.
		flankPath := []mgrgpVec3{
			wrist,
			elbow.lerp(sh, 0.35),
			sh.add(mgrgpVec3{side * 0.02 * scale, -0.08 * scale, -0.10 * scale}),
			sh.add(mgrgpVec3{side * 0.02 * scale, -0.18 * scale, -0.22 * scale}),
			sh.add(mgrgpVec3{side * 0.01 * scale, -0.26 * scale, -0.30 * scale}),
		}
		mgrgpAddWingMembrane(mp.stoneDark, ribPaths[3], flankPath, memThick, 0.12)
	}
}

// mgrgpAddWingMembrane creates a solid thin double-sided scalloped membrane panel
// between two matching 5-point rib polylines.
func mgrgpAddWingMembrane(sm *mgrgpSubmesh, ribA, ribB []mgrgpVec3, thickness, scallop float64) {
	n := len(ribA)
	if n < 2 || len(ribB) != n {
		return
	}
	const cols = 4
	grid := make([][]mgrgpVec3, n)
	for i := 0; i < n; i++ {
		grid[i] = make([]mgrgpVec3, cols+1)
		for j := 0; j <= cols; j++ {
			u := float64(j) / float64(cols)
			p := ribA[i].lerp(ribB[i], u)
			// Scallop inward near the trailing edge and bow slightly between ribs.
			arch := math.Sin(u * math.Pi)
			if i == n-1 && n >= 2 {
				backA := ribA[n-2].sub(ribA[n-1])
				backB := ribB[n-2].sub(ribB[n-1])
				inward := backA.lerp(backB, u)
				p = p.add(inward.scale(scallop * arch))
			}
			grid[i][j] = p
		}
	}

	halfT := thickness * 0.5
	for i := 0; i < n-1; i++ {
		for j := 0; j < cols; j++ {
			p00 := grid[i][j]
			p10 := grid[i+1][j]
			p11 := grid[i+1][j+1]
			p01 := grid[i][j+1]

			nrm := p10.sub(p00).cross(p01.sub(p00)).norm()
			if nrm.len() < 1e-6 {
				nrm = mgrgpVec3{0, 1, 0}
			}
			off := nrm.scale(halfT)

			// Front face (+nrm)
			mgrgpAddQuadWithNormal(sm, p00.add(off), p10.add(off), p11.add(off), p01.add(off), nrm)
			// Back face (-nrm)
			mgrgpAddQuadWithNormal(sm, p00.sub(off), p01.sub(off), p11.sub(off), p10.sub(off), nrm.scale(-1))
		}
	}
}

// mgrgpAddClawedFoot places a 3- or 4-taloned stone claw gripping a surface.
func mgrgpAddClawedFoot(mp *mgrgpParts, ankle mgrgpVec3, fwdDir mgrgpVec3, clawCount int, scale float64) {
	fwd := fwdDir.norm()
	right := mgrgpVec3{0, 1, 0}.cross(fwd).norm()
	if right.len() < 1e-6 {
		right = mgrgpVec3{1, 0, 0}
	}
	// Knuckle pad.
	mgrgpAddSphere(mp.stoneMain, ankle.x, ankle.y, ankle.z, 0.048*scale, 0.032*scale, 0.052*scale, 7, 10)

	for i := 0; i < clawCount; i++ {
		frac := 0.0
		if clawCount > 1 {
			frac = float64(i)/float64(clawCount-1)*2.0 - 1.0
		}
		spread := frac * 0.52
		dir := fwd.scale(math.Cos(spread)).add(right.scale(math.Sin(spread))).norm()
		mid := ankle.add(dir.scale(0.068 * scale)).add(mgrgpVec3{0, -0.008 * scale, 0})
		tip := mid.add(dir.scale(0.048 * scale)).add(mgrgpVec3{0, -0.042 * scale, 0})
		mgrgpAddCylinder(mp.stoneMain, ankle, mid, 0.017*scale, 0.013*scale, 7)
		mgrgpAddSpike(mp.hornBone, mid, tip, 0.013*scale, 6)
	}
}

// mgrgpAddGargoyleHead sculpts a fierce horned gothic gargoyle head with snarling jaw,
// fangs, pointed ears, brow ridge, and eye sockets (glowing when lit=true).
func mgrgpAddGargoyleHead(mp *mgrgpParts, neckTop mgrgpVec3, scale float64, style string, rng *mgrgpRNG) {
	// Cranium & heavy protruding brow ridge.
	headC := neckTop.add(mgrgpVec3{0, 0.055 * scale, 0.065 * scale})
	mgrgpAddSphere(mp.stoneMain, headC.x, headC.y, headC.z, 0.105*scale, 0.102*scale, 0.120*scale, 10, 14)

	// Sculpted frowning brow ridge & cheekbones.
	browC := headC.add(mgrgpVec3{0, 0.046 * scale, 0.095 * scale})
	mgrgpAddBox(mp.stoneTrim, browC.x, browC.y, browC.z, 0.165*scale, 0.034*scale, 0.055*scale)
	for _, sgn := range []float64{-1, 1} {
		// Angled scowling supraorbital brow horns/ridges.
		p0 := headC.add(mgrgpVec3{sgn * 0.020 * scale, 0.038 * scale, 0.115 * scale})
		p1 := headC.add(mgrgpVec3{sgn * 0.088 * scale, 0.064 * scale, 0.088 * scale})
		mgrgpAddCylinder(mp.stoneTrim, p0, p1, 0.019*scale, 0.015*scale, 8)

		// Cheekbone zygomatic arch.
		ck := headC.add(mgrgpVec3{sgn * 0.082 * scale, -0.014 * scale, 0.068 * scale})
		mgrgpAddSphere(mp.stoneMain, ck.x, ck.y, ck.z, 0.036*scale, 0.028*scale, 0.045*scale, 7, 10)

		// Recessed orbital socket + glowing/dark eye orb.
		sock := headC.add(mgrgpVec3{sgn * 0.048 * scale, 0.016 * scale, 0.102 * scale})
		mgrgpAddSphere(mp.stoneDark, sock.x, sock.y, sock.z, 0.026*scale, 0.020*scale, 0.018*scale, 7, 10)
		eye := sock.add(mgrgpVec3{0, -0.002 * scale, 0.012 * scale})
		mgrgpAddSphere(mp.eyeGlow, eye.x, eye.y, eye.z, 0.017*scale, 0.013*scale, 0.013*scale, 7, 10)

		// Pointed swept bat/fiend ears.
		earBase := headC.add(mgrgpVec3{sgn * 0.095 * scale, 0.020 * scale, -0.010 * scale})
		earTip := headC.add(mgrgpVec3{sgn * 0.185 * scale, 0.115 * scale, -0.075 * scale})
		mgrgpAddSpike(mp.stoneMain, earBase, earTip, 0.030*scale, 6)
	}

	// Upper snout / muzzle.
	snoutLen := 0.12 * scale
	if style == "chimera" {
		snoutLen = 0.19 * scale
	}
	snoutC := headC.add(mgrgpVec3{0, -0.010 * scale, 0.115*scale + snoutLen*0.35})
	mgrgpAddBox(mp.stoneMain, snoutC.x, snoutC.y, snoutC.z, 0.112*scale, 0.056*scale, snoutLen)
	// Flared nostrils on snout tip.
	for _, sgn := range []float64{-1, 1} {
		nc := snoutC.add(mgrgpVec3{sgn * 0.030 * scale, 0.016 * scale, snoutLen * 0.42})
		mgrgpAddSphere(mp.stoneTrim, nc.x, nc.y, nc.z, 0.020*scale, 0.018*scale, 0.022*scale, 6, 8)
		mgrgpAddSphere(mp.stoneDark, nc.x, nc.y-0.004*scale, nc.z+0.014*scale, 0.010*scale, 0.009*scale, 0.009*scale, 6, 8)
	}

	// Open snarling lower jaw + dark mouth cavity + fangs.
	jawC := headC.add(mgrgpVec3{0, -0.088 * scale, 0.095*scale + snoutLen*0.28})
	jawDir := mgrgpVec3{0, -0.26, 0.96}.norm()
	jawUp := mgrgpVec3{0, 0.96, 0.26}.norm()
	mgrgpAddOrientedBox(mp.stoneMain, jawC, mgrgpVec3{1, 0, 0}, jawUp, jawDir, 0.098*scale, 0.036*scale, snoutLen*0.92)
	// Dark interior gullet cavity.
	mgrgpAddBox(mp.stoneDark, headC.x, headC.y-0.048*scale, headC.z+0.105*scale, 0.082*scale, 0.046*scale, snoutLen*0.72)

	// Upper and lower fangs.
	for _, sgn := range []float64{-1, 1} {
		ufBase := snoutC.add(mgrgpVec3{sgn * 0.036 * scale, -0.026 * scale, snoutLen * 0.32})
		mgrgpAddSpike(mp.hornBone, ufBase, ufBase.add(mgrgpVec3{0, -0.036 * scale, 0.006 * scale}), 0.010*scale, 5)
		lfBase := jawC.add(mgrgpVec3{sgn * 0.030 * scale, 0.016 * scale, snoutLen * 0.26})
		mgrgpAddSpike(mp.hornBone, lfBase, lfBase.add(mgrgpVec3{0, 0.030 * scale, 0.004 * scale}), 0.009*scale, 5)
	}

	// Chimera drainage waterspout liner protruding from the roaring mouth.
	if style == "chimera" {
		spoutP0 := headC.add(mgrgpVec3{0, -0.052 * scale, 0.06 * scale})
		spoutP1 := headC.add(mgrgpVec3{0, -0.072 * scale, 0.14*scale + snoutLen*1.08})
		mgrgpAddCylinder(mp.patina, spoutP0, spoutP1, 0.032*scale, 0.026*scale, 10)
		// Hollow dark spout bore.
		mgrgpAddSphere(mp.stoneDark, spoutP1.x, spoutP1.y, spoutP1.z+0.004*scale, 0.018*scale, 0.018*scale, 0.012*scale, 6, 8)
	}

	// Swept sculpted horns (style-dependent silhouette).
	for _, sgn := range []float64{-1, 1} {
		hJitter := (rng.float64() - 0.5) * 0.015
		pts := make([]mgrgpVec3, 0, 10)
		radii := make([]float64, 0, 10)
		steps := 9
		if style == "mossy" && sgn < 0 {
			steps = 5 // Ancient chipped/broken left horn tip
		}
		for i := 0; i <= steps; i++ {
			t := float64(i) / 9.0
			var p mgrgpVec3
			switch style {
			case "chimera":
				// Long swept-back dragon horns.
				p = headC.add(mgrgpVec3{
					sgn * (0.055 + 0.13*t) * scale,
					(0.075 + 0.15*t - 0.04*t*t + hJitter) * scale,
					(0.015 - 0.28*t) * scale,
				})
			default:
				// Classic curved ram-fiend horns sweeping back, outward, and curling down.
				ang := t * math.Pi * 1.15
				p = headC.add(mgrgpVec3{
					sgn * (0.058 + 0.135*math.Sin(ang*0.72) + 0.04*t) * scale,
					(0.075 + 0.115*math.Sin(ang) - 0.035*t + hJitter) * scale,
					(0.025 - 0.175*t - 0.055*(1.0-math.Cos(ang))) * scale,
				})
			}
			pts = append(pts, p)
			r := (0.030*(1.0-0.78*t) + 0.005) * scale
			radii = append(radii, r)
		}
		mgrgpAddCurvedTube(mp.hornBone, pts, radii, 8, true)
	}
}

// --- Style 1: Horned (Classic Notre-Dame Crouching Horned Fiend) ---

func mgrgpBuildHorned(mp *mgrgpParts, wings float64, lit bool, rng *mgrgpRNG) {
	_ = lit
	// Stepped gothic cathedral corbel plinth.
	topY := mgrgpAddGothicCorbelPlinth(mp, 0.62, 0.72, 0.58, false, rng)

	// Perched wrought-iron gothic lantern sconce on the front-left corner of the cornice.
	mgrgpAddPerchedLantern(mp, mgrgpVec3{-0.27, topY, 0.36})

	// Crouching muscular stone torso along curved S-spine leaning forward over +Z.
	spinePts := []mgrgpVec3{
		{0, topY + 0.14, -0.20},
		{0, topY + 0.25, -0.14},
		{0, topY + 0.39, -0.05},
		{0, topY + 0.51, 0.06},
		{0, topY + 0.58, 0.16},
		{0, topY + 0.64, 0.22},
	}
	spineRadii := []float64{0.125, 0.135, 0.148, 0.155, 0.118, 0.076}
	mgrgpAddCurvedTube(mp.stoneMain, spinePts, spineRadii, 12, true)

	// Muscular chest / pectoral mass and hunched shoulder blades.
	mgrgpAddSphere(mp.stoneMain, 0, topY+0.47, 0.12, 0.165, 0.135, 0.145, 10, 14)
	for _, sgn := range []float64{-1, 1} {
		mgrgpAddSphere(mp.stoneMain, sgn*0.135, topY+0.52, 0.07, 0.088, 0.082, 0.092, 8, 12)
		// Sculpted ribcage ridges.
		for r := 0; r < 3; r++ {
			ry := topY + 0.34 + float64(r)*0.042
			rz := 0.02 + float64(r)*0.032
			mgrgpAddSphere(mp.stoneTrim, sgn*0.115, ry, rz, 0.046, 0.018, 0.055, 6, 8)
		}
	}

	// Pronounced vertebral spine knobs along the hunched back.
	for i := 1; i <= 4; i++ {
		p := spinePts[i]
		knobBase := p.add(mgrgpVec3{0, 0.095, -0.065})
		knobTip := knobBase.add(mgrgpVec3{0, 0.065, -0.055})
		mgrgpAddSpike(mp.hornBone, knobBase, knobTip, 0.022, 6)
	}

	// Powerful crouched haunches, hind legs, and rear claws gripping the plinth.
	for _, sgn := range []float64{-1, 1} {
		hip := mgrgpVec3{sgn * 0.13, topY + 0.20, -0.16}
		knee := mgrgpVec3{sgn * 0.18, topY + 0.24, -0.01}
		hock := mgrgpVec3{sgn * 0.17, topY + 0.10, -0.14}
		foot := mgrgpVec3{sgn * 0.16, topY + 0.026, -0.05}

		mgrgpAddSphere(mp.stoneMain, hip.x, hip.y, hip.z, 0.098, 0.096, 0.110, 8, 12)
		mgrgpAddCylinder(mp.stoneMain, hip, knee, 0.078, 0.056, 10)
		mgrgpAddSphere(mp.stoneMain, knee.x, knee.y, knee.z, 0.056, 0.056, 0.056, 7, 10)
		mgrgpAddCylinder(mp.stoneMain, knee, hock, 0.052, 0.038, 10)
		mgrgpAddCylinder(mp.stoneMain, hock, foot, 0.038, 0.034, 9)
		mgrgpAddClawedFoot(mp, foot, mgrgpVec3{sgn * 0.15, 0, 1}, 3, 0.88)
	}

	// Muscular forelimbs braced on the front parapet edge (+Z) with talons curling over the lip.
	for _, sgn := range []float64{-1, 1} {
		sh := mgrgpVec3{sgn * 0.165, topY + 0.50, 0.10}
		el := mgrgpVec3{sgn * 0.215, topY + 0.29, 0.18}
		wr := mgrgpVec3{sgn * 0.165, topY + 0.030, 0.34}

		mgrgpAddCylinder(mp.stoneMain, sh, el, 0.064, 0.050, 10)
		mgrgpAddSphere(mp.stoneMain, el.x, el.y, el.z, 0.050, 0.048, 0.050, 7, 10)
		mgrgpAddCylinder(mp.stoneMain, el, wr, 0.048, 0.038, 10)
		mgrgpAddClawedFoot(mp, wr, mgrgpVec3{sgn * 0.08, -0.12, 1}, 4, 0.96)
	}

	// Curled barbed stone tail wrapping around the right haunch and plinth side.
	tailJitter := (rng.float64() - 0.5) * 0.03
	tailPts := []mgrgpVec3{
		{0, topY + 0.14, -0.26},
		{0.10, topY + 0.10, -0.34},
		{0.25, topY + 0.06, -0.28},
		{0.31, topY + 0.04, -0.10 + tailJitter},
		{0.29, topY + 0.05, 0.10},
		{0.24, topY + 0.09, 0.22},
	}
	tailRadii := []float64{0.044, 0.038, 0.032, 0.026, 0.020, 0.014}
	mgrgpAddCurvedTube(mp.stoneMain, tailPts, tailRadii, 8, true)
	// Spade-shaped barbed demon tail tip.
	tailEnd := tailPts[len(tailPts)-1]
	mgrgpAddSpike(mp.hornBone, tailEnd, tailEnd.add(mgrgpVec3{-0.03, 0.045, 0.075}), 0.028, 4)

	// Swept multi-ribbed stone bat wings modulated by -wings.
	shL := mgrgpVec3{-0.115, topY + 0.53, 0.02}
	shR := mgrgpVec3{0.115, topY + 0.53, 0.02}
	mgrgpAddBatWings(mp, shL, shR, wings, 1.0, false, false, rng)

	// Fierce sculpted horned head.
	mgrgpAddGargoyleHead(mp, spinePts[len(spinePts)-1], 1.0, "horned", rng)

	// Subtle weathered patina streaks below the cornice lip.
	for i := 0; i < 4; i++ {
		px := -0.22 + float64(i)*0.15 + (rng.float64()-0.5)*0.03
		mgrgpAddBox(mp.patina, px, topY-0.14, 0.355, 0.024, 0.16, 0.012)
	}
}

// --- Style 2: Chimera (Extended Horizontal Cathedral Waterspout Gargoyle) ---

func mgrgpBuildChimera(mp *mgrgpParts, wings float64, lit bool, rng *mgrgpRNG) {
	_ = lit
	// Cantilevered parapet corbel pedestal with elongated horizontal projection.
	topY := mgrgpAddGothicCorbelPlinth(mp, 0.56, 0.92, 0.54, false, rng)

	// Rear parapet masonry abutment wall block and bronze-lined rainwater drainage trough.
	mgrgpAddBox(mp.stoneMain, 0, topY+0.20, -0.40, 0.54, 0.40, 0.24)
	mgrgpAddBox(mp.stoneTrim, 0, topY+0.42, -0.40, 0.58, 0.055, 0.28)
	// Drainage channel walls & patina-lined gutter entering the chimera's back.
	mgrgpAddBox(mp.patina, 0, topY+0.12, -0.26, 0.13, 0.024, 0.42)
	for _, sgn := range []float64{-1, 1} {
		mgrgpAddBox(mp.stoneTrim, sgn*0.095, topY+0.16, -0.28, 0.042, 0.10, 0.34)
	}

	// Perched wrought-iron lantern sconce on the front-right corbel corner.
	mgrgpAddPerchedLantern(mp, mgrgpVec3{0.25, topY, 0.44})

	// Stretched horizontal lion-dragon body lunging far past the front cornice (+Z).
	bodyPts := []mgrgpVec3{
		{0, topY + 0.18, -0.26},
		{0, topY + 0.24, -0.08},
		{0, topY + 0.30, 0.12},
		{0, topY + 0.36, 0.32},
		{0, topY + 0.40, 0.50},
		{0, topY + 0.42, 0.64},
	}
	bodyRadii := []float64{0.118, 0.112, 0.125, 0.145, 0.115, 0.080}
	mgrgpAddCurvedTube(mp.stoneMain, bodyPts, bodyRadii, 12, true)

	// Broad muscular chest & lion mane collar radiating around the neck/shoulders.
	chestC := mgrgpVec3{0, topY + 0.36, 0.38}
	mgrgpAddSphere(mp.stoneMain, chestC.x, chestC.y, chestC.z, 0.155, 0.135, 0.165, 10, 14)

	const maneTufts = 12
	for i := 0; i < maneTufts; i++ {
		ang := float64(i) / float64(maneTufts) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		base := mgrgpVec3{ca * 0.105, topY + 0.39 + sa*0.095, 0.48}
		tip := mgrgpVec3{ca * 0.175, topY + 0.41 + sa*0.165, 0.34 + (rng.float64()-0.5)*0.03}
		mgrgpAddSpike(mp.stoneTrim, base, tip, 0.038, 6)
	}

	// Crested row of sharp curved dorsal spines running along the entire horizontal back.
	for i := 0; i < 6; i++ {
		t := float64(i) / 5.0
		z := -0.22 + t*0.64
		y := topY + 0.29 + t*0.18
		base := mgrgpVec3{0, y, z}
		tip := mgrgpVec3{0, y + 0.085 + 0.025*math.Sin(t*math.Pi), z - 0.065}
		mgrgpAddSpike(mp.hornBone, base, tip, 0.024, 5)
	}

	// Braced hind legs on the rear plinth & extended forelimbs gripping the projecting cornice lip.
	for _, sgn := range []float64{-1, 1} {
		// Hind limb.
		hip := mgrgpVec3{sgn * 0.12, topY + 0.21, -0.20}
		knee := mgrgpVec3{sgn * 0.16, topY + 0.20, -0.04}
		foot := mgrgpVec3{sgn * 0.15, topY + 0.026, -0.10}
		mgrgpAddSphere(mp.stoneMain, hip.x, hip.y, hip.z, 0.088, 0.088, 0.100, 8, 10)
		mgrgpAddCylinder(mp.stoneMain, hip, knee, 0.068, 0.050, 10)
		mgrgpAddCylinder(mp.stoneMain, knee, foot, 0.046, 0.034, 10)
		mgrgpAddClawedFoot(mp, foot, mgrgpVec3{sgn * 0.1, 0, 1}, 3, 0.85)

		// Forelimb braced forward near the overhang.
		sh := mgrgpVec3{sgn * 0.15, topY + 0.34, 0.34}
		el := mgrgpVec3{sgn * 0.19, topY + 0.20, 0.24}
		paw := mgrgpVec3{sgn * 0.145, topY + 0.028, 0.44}
		mgrgpAddCylinder(mp.stoneMain, sh, el, 0.058, 0.046, 10)
		mgrgpAddCylinder(mp.stoneMain, el, paw, 0.044, 0.036, 10)
		mgrgpAddClawedFoot(mp, paw, mgrgpVec3{sgn * 0.05, -0.15, 1}, 4, 0.92)
	}

	// Sinuous coiled dragon tail arching over the rear parapet abutment.
	tailPts := []mgrgpVec3{
		{0, topY + 0.18, -0.32},
		{-0.12, topY + 0.24, -0.44},
		{-0.22, topY + 0.38, -0.38},
		{-0.16, topY + 0.50, -0.24},
		{-0.04, topY + 0.54, -0.18 + (rng.float64()-0.5)*0.02},
	}
	tailRadii := []float64{0.042, 0.035, 0.028, 0.022, 0.014}
	mgrgpAddCurvedTube(mp.stoneMain, tailPts, tailRadii, 8, true)
	tailEnd := tailPts[len(tailPts)-1]
	mgrgpAddSpike(mp.hornBone, tailEnd, tailEnd.add(mgrgpVec3{0.07, 0.03, 0.04}), 0.026, 4)

	// Swept aerodynamic dragon wings modulated by -wings.
	shL := mgrgpVec3{-0.12, topY + 0.40, 0.26}
	shR := mgrgpVec3{0.12, topY + 0.40, 0.26}
	mgrgpAddBatWings(mp, shL, shR, wings, 1.06, true, false, rng)

	// Fierce dragon-chimera head with open drainage waterspout mouth.
	mgrgpAddGargoyleHead(mp, bodyPts[len(bodyPts)-1], 1.04, "chimera", rng)
}

// --- Style 3: Mossy (Weathered Ancient Abbey Gargoyle) ---

func mgrgpBuildMossy(mp *mgrgpParts, wings float64, lit bool, rng *mgrgpRNG) {
	_ = lit
	// Weathered, cracked ancient abbey corbel plinth.
	topY := mgrgpAddGothicCorbelPlinth(mp, 0.66, 0.74, 0.56, true, rng)

	// Ancient iron lantern sconce tilted slightly on the front-left cornice.
	mgrgpAddPerchedLantern(mp, mgrgpVec3{-0.29, topY, 0.35})

	// Stockier, heavy-set ancient crouching abbey guardian.
	spinePts := []mgrgpVec3{
		{0, topY + 0.14, -0.18},
		{0, topY + 0.25, -0.12},
		{0, topY + 0.37, -0.02},
		{0, topY + 0.48, 0.08},
		{0, topY + 0.54, 0.16},
		{0, topY + 0.59, 0.21},
	}
	spineRadii := []float64{0.138, 0.150, 0.162, 0.168, 0.128, 0.084}
	mgrgpAddCurvedTube(mp.stoneMain, spinePts, spineRadii, 12, true)

	// Broad weathered torso & hunched shoulders.
	mgrgpAddSphere(mp.stoneMain, 0, topY+0.44, 0.11, 0.180, 0.145, 0.155, 10, 14)
	for _, sgn := range []float64{-1, 1} {
		mgrgpAddSphere(mp.stoneMain, sgn*0.145, topY+0.49, 0.06, 0.096, 0.088, 0.098, 8, 12)
	}

	// Crouched hind haunches & heavy forelimbs gripping the mossy cornice.
	for _, sgn := range []float64{-1, 1} {
		hip := mgrgpVec3{sgn * 0.14, topY + 0.19, -0.15}
		knee := mgrgpVec3{sgn * 0.19, topY + 0.22, 0.00}
		foot := mgrgpVec3{sgn * 0.17, topY + 0.026, -0.04}
		mgrgpAddSphere(mp.stoneMain, hip.x, hip.y, hip.z, 0.105, 0.102, 0.115, 8, 12)
		mgrgpAddCylinder(mp.stoneMain, hip, knee, 0.082, 0.060, 10)
		mgrgpAddCylinder(mp.stoneMain, knee, foot, 0.056, 0.038, 10)
		mgrgpAddClawedFoot(mp, foot, mgrgpVec3{sgn * 0.14, 0, 1}, 3, 0.90)

		sh := mgrgpVec3{sgn * 0.175, topY + 0.47, 0.09}
		el := mgrgpVec3{sgn * 0.225, topY + 0.27, 0.17}
		wr := mgrgpVec3{sgn * 0.175, topY + 0.030, 0.34}
		mgrgpAddCylinder(mp.stoneMain, sh, el, 0.068, 0.054, 10)
		mgrgpAddSphere(mp.stoneMain, el.x, el.y, el.z, 0.054, 0.052, 0.054, 7, 10)
		mgrgpAddCylinder(mp.stoneMain, el, wr, 0.052, 0.040, 10)
		mgrgpAddClawedFoot(mp, wr, mgrgpVec3{sgn * 0.06, -0.12, 1}, 4, 0.98)
	}

	// Curled ancient stone tail tucked snugly against the left plinth flank.
	tailPts := []mgrgpVec3{
		{0, topY + 0.13, -0.25},
		{-0.13, topY + 0.09, -0.32},
		{-0.26, topY + 0.05, -0.22},
		{-0.30, topY + 0.04, -0.04},
		{-0.26, topY + 0.06, 0.12},
	}
	tailRadii := []float64{0.046, 0.039, 0.033, 0.026, 0.018}
	mgrgpAddCurvedTube(mp.stoneMain, tailPts, tailRadii, 8, true)

	// Swept multi-ribbed wings with weathered chipped right wingtip.
	shL := mgrgpVec3{-0.125, topY + 0.50, 0.02}
	shR := mgrgpVec3{0.125, topY + 0.50, 0.02}
	mgrgpAddBatWings(mp, shL, shR, wings, 0.98, false, true, rng)

	// Ancient weathered horned head (left horn tip chipped).
	mgrgpAddGargoyleHead(mp, spinePts[len(spinePts)-1], 1.02, "mossy", rng)

	// Lush emerald-olive moss cushions encrusted across plinth ledges, shoulders, back, and brow.
	mossClusters := []struct {
		cx, cy, cz, rx, ry, rz float64
	}{
		// Plinth cornice & footing moss pillows
		{0.26, topY + 0.015, 0.36, 0.10, 0.038, 0.09},
		{-0.18, topY + 0.015, -0.30, 0.12, 0.042, 0.10},
		{0.31, topY + 0.012, -0.16, 0.09, 0.035, 0.12},
		{-0.28, 0.095, 0.34, 0.11, 0.040, 0.09},
		{0.25, 0.095, 0.32, 0.10, 0.036, 0.08},
		// Hunched back, shoulder & brow moss patches
		{0.0, topY + 0.52, -0.06, 0.12, 0.045, 0.11},
		{-0.14, topY + 0.55, 0.04, 0.085, 0.036, 0.085},
		{0.13, topY + 0.54, 0.02, 0.080, 0.034, 0.080},
		{0.02, topY + 0.72, 0.24, 0.065, 0.026, 0.055},
		// Haunch & tail crevices
		{-0.20, topY + 0.25, -0.16, 0.075, 0.035, 0.085},
		{0.18, topY + 0.24, -0.14, 0.070, 0.032, 0.080},
	}
	for _, mc := range mossClusters {
		jx := (rng.float64() - 0.5) * 0.03
		jz := (rng.float64() - 0.5) * 0.03
		mgrgpAddSphere(mp.moss, mc.cx+jx, mc.cy, mc.cz+jz, mc.rx, mc.ry, mc.rz, 7, 10)
		// Secondary organic moss lobe.
		mgrgpAddSphere(mp.moss, mc.cx+jx+mc.rx*0.45, mc.cy-mc.ry*0.18, mc.cz+jz-mc.rz*0.35, mc.rx*0.68, mc.ry*0.75, mc.rz*0.68, 6, 8)
	}

	// Patina damp streaks running down the plinth faces and dark stone cracks.
	for i := 0; i < 6; i++ {
		px := -0.26 + float64(i)*0.105 + (rng.float64()-0.5)*0.025
		ph := 0.16 + rng.float64()*0.18
		mgrgpAddBox(mp.patina, px, topY-0.08-ph*0.5, 0.34, 0.028, ph, 0.014)
	}
	// Carved diagonal stone fracture fissures on the plinth side and chest.
	mgrgpAddCylinder(mp.stoneDark,
		mgrgpVec3{0.295, topY - 0.06, 0.12},
		mgrgpVec3{0.295, topY - 0.32, -0.08},
		0.009, 0.006, 6)
	mgrgpAddCylinder(mp.stoneDark,
		mgrgpVec3{-0.04, topY + 0.48, 0.25},
		mgrgpVec3{0.08, topY + 0.36, 0.22},
		0.008, 0.005, 6)
}

// --- Math & Geometry Primitives ---

type mgrgpVec3 struct {
	x, y, z float64
}

func (v mgrgpVec3) add(o mgrgpVec3) mgrgpVec3 { return mgrgpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mgrgpVec3) sub(o mgrgpVec3) mgrgpVec3 { return mgrgpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mgrgpVec3) scale(s float64) mgrgpVec3 { return mgrgpVec3{v.x * s, v.y * s, v.z * s} }
func (v mgrgpVec3) dot(o mgrgpVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mgrgpVec3) len() float64              { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mgrgpVec3) lerp(o mgrgpVec3, t float64) mgrgpVec3 {
	return mgrgpVec3{v.x + (o.x-v.x)*t, v.y + (o.y-v.y)*t, v.z + (o.z-v.z)*t}
}
func (v mgrgpVec3) cross(o mgrgpVec3) mgrgpVec3 {
	return mgrgpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mgrgpVec3) norm() mgrgpVec3 {
	l := v.len()
	if l < 1e-12 {
		return mgrgpVec3{0, 1, 0}
	}
	return mgrgpVec3{v.x / l, v.y / l, v.z / l}
}

func (sm *mgrgpSubmesh) addVert(p, n mgrgpVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func mgrgpAddQuadWithNormal(sm *mgrgpSubmesh, a, b, c, d, n mgrgpVec3) {
	i0 := sm.addVert(a, n, 0, 0)
	i1 := sm.addVert(b, n, 1, 0)
	i2 := sm.addVert(c, n, 1, 1)
	i3 := sm.addVert(d, n, 0, 1)
	sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
}

func mgrgpAddBox(sm *mgrgpSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mgrgpAddOrientedBox(sm, mgrgpVec3{cx, cy, cz}, mgrgpVec3{1, 0, 0}, mgrgpVec3{0, 1, 0}, mgrgpVec3{0, 0, 1}, sx, sy, sz)
}

func mgrgpAddOrientedBox(sm *mgrgpSubmesh, center, uAxis, vAxis, wAxis mgrgpVec3, sx, sy, sz float64) {
	u := uAxis.norm().scale(sx * 0.5)
	v := vAxis.norm().scale(sy * 0.5)
	w := wAxis.norm().scale(sz * 0.5)
	nu, nv, nw := uAxis.norm(), vAxis.norm(), wAxis.norm()

	p000 := center.sub(u).sub(v).sub(w)
	p100 := center.add(u).sub(v).sub(w)
	p110 := center.add(u).add(v).sub(w)
	p010 := center.sub(u).add(v).sub(w)
	p001 := center.sub(u).sub(v).add(w)
	p101 := center.add(u).sub(v).add(w)
	p111 := center.add(u).add(v).add(w)
	p011 := center.sub(u).add(v).add(w)

	mgrgpAddQuadWithNormal(sm, p001, p101, p111, p011, nw)           // +w
	mgrgpAddQuadWithNormal(sm, p100, p000, p010, p110, nw.scale(-1)) // -w
	mgrgpAddQuadWithNormal(sm, p101, p100, p110, p111, nu)           // +u
	mgrgpAddQuadWithNormal(sm, p000, p001, p011, p010, nu.scale(-1)) // -u
	mgrgpAddQuadWithNormal(sm, p011, p111, p110, p010, nv)           // +v
	mgrgpAddQuadWithNormal(sm, p000, p100, p101, p001, nv.scale(-1)) // -v
}

func mgrgpAddCylinder(sm *mgrgpSubmesh, p0, p1 mgrgpVec3, r0, r1 float64, segs int) {
	axis := p1.sub(p0)
	if axis.len() < 1e-9 {
		return
	}
	dir := axis.norm()
	ref := mgrgpVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = mgrgpVec3{1, 0, 0}
	}
	uAxis := dir.cross(ref).norm()
	mgrgpAddCylinderWithBasis(sm, p0, p1, r0, r1, segs, uAxis)
}

func mgrgpAddCylinderWithBasis(sm *mgrgpSubmesh, p0, p1 mgrgpVec3, r0, r1 float64, segs int, uAxis mgrgpVec3) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-9 {
		return
	}
	dir := axis.norm()
	u := uAxis.sub(dir.scale(uAxis.dot(dir))).norm()
	v := dir.cross(u).norm()

	dr := r0 - r1
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		sideNorm := radial.scale(h).add(dir.scale(dr)).norm()
		sm.addVert(p0.add(radial.scale(r0)), sideNorm, frac, 0)
		sm.addVert(p1.add(radial.scale(r1)), sideNorm, frac, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sm.indices = append(sm.indices, a, c, d, a, d, b)
	}

	// Bottom cap (-dir)
	if r0 > 1e-7 {
		centerIdx := sm.addVert(p0, dir.scale(-1), 0.5, 0.5)
		ringBase := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			sm.addVert(p0.add(radial.scale(r0)), dir.scale(-1), 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, centerIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	// Top cap (+dir)
	if r1 > 1e-7 {
		centerIdx := sm.addVert(p1, dir, 0.5, 0.5)
		ringBase := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			sm.addVert(p1.add(radial.scale(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, centerIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func mgrgpAddSpike(sm *mgrgpSubmesh, base, tip mgrgpVec3, baseRadius float64, segs int) {
	mgrgpAddCylinder(sm, base, tip, baseRadius, baseRadius*0.08, segs)
}

func mgrgpAddSphere(sm *mgrgpSubmesh, cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 6 {
		latSegs = 6
	}
	if lonSegs < 8 {
		lonSegs = 8
	}
	base := uint32(len(sm.positions))
	stride := uint32(lonSegs + 1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			pos := mgrgpVec3{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			norm := mgrgpVec3{nx / rx, ny / ry, nz / rz}.norm()
			sm.addVert(pos, norm, u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			if i > 0 {
				sm.indices = append(sm.indices, a, d, b)
			}
			if i < latSegs-1 {
				sm.indices = append(sm.indices, d, c, b)
			}
		}
	}
}

func mgrgpAddCurvedTube(sm *mgrgpSubmesh, pts []mgrgpVec3, radii []float64, segs int, capEnds bool) {
	n := len(pts)
	if n < 2 || len(radii) != n {
		return
	}
	if segs < 6 {
		segs = 6
	}
	tangents := make([]mgrgpVec3, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case i == n-1:
			tangents[i] = pts[n-1].sub(pts[n-2]).norm()
		default:
			tangents[i] = pts[i+1].sub(pts[i-1]).norm()
		}
	}

	ref := mgrgpVec3{1, 0, 0}
	if math.Abs(tangents[0].dot(ref)) > 0.9 {
		ref = mgrgpVec3{0, 1, 0}
	}
	uAxis := tangents[0].cross(ref).norm()
	vAxis := tangents[0].cross(uAxis).norm()

	base := uint32(len(sm.positions))
	stride := uint32(segs + 1)
	for i := 0; i < n; i++ {
		if i > 0 {
			t := tangents[i]
			uAxis = uAxis.sub(t.scale(uAxis.dot(t))).norm()
			vAxis = t.cross(uAxis).norm()
		}
		vCoord := float64(i) / float64(n-1)
		r := radii[i]
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(ca).add(vAxis.scale(sa))
			sm.addVert(pts[i].add(radial.scale(r)), radial, uCoord, vCoord)
		}
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}
	if capEnds {
		startN := tangents[0].scale(-1)
		c0 := sm.addVert(pts[0], startN, 0.5, 0.5)
		rb0 := uint32(len(sm.positions))
		ref0 := mgrgpVec3{1, 0, 0}
		if math.Abs(tangents[0].dot(ref0)) > 0.9 {
			ref0 = mgrgpVec3{0, 1, 0}
		}
		u0 := tangents[0].cross(ref0).norm()
		v0 := tangents[0].cross(u0).norm()
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u0.scale(ca).add(v0.scale(sa))
			sm.addVert(pts[0].add(radial.scale(radii[0])), startN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sm.indices = append(sm.indices, c0, rb0+uint32(j+1), rb0+uint32(j))
		}

		endN := tangents[n-1]
		c1 := sm.addVert(pts[n-1], endN, 0.5, 0.5)
		rb1 := uint32(len(sm.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(ca).add(vAxis.scale(sa))
			sm.addVert(pts[n-1].add(radial.scale(radii[n-1])), endN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sm.indices = append(sm.indices, c1, rb1+uint32(j), rb1+uint32(j+1))
		}
	}
}

// --- Deterministic PRNG & Utility Helpers ---

type mgrgpRNG struct {
	state uint64
}

func mgrgpNewRNG(seed int64) *mgrgpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgrgpRNG{state: s}
}

func (r *mgrgpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgrgpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mgrgpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgrgpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgrgpCleanZero(v[0]), mgrgpCleanZero(v[1]), mgrgpCleanZero(v[2])}
}

func mgrgpMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mgrgpSRGBToLinear(float64(r) / 255.0),
		mgrgpSRGBToLinear(float64(g) / 255.0),
		mgrgpSRGBToLinear(float64(b) / 255.0),
	}
}

func mgrgpSRGBToLinear(c float64) float64 {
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

func mgrgpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshgargoyleperch-*.tmp")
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
