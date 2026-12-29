package meshsk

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mskpqDefaultStyle    = "quarterpipe"
	mskpqDefaultWidth    = 3.6
	mskpqDefaultDepth    = 3.2
	mskpqDefaultHeight   = 1.2
	mskpqDefaultRails    = true
	mskpqDefaultSegments = 16
	mskpqDefaultSeed     = int64(1)
)

var MeshskateparkCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshskatepark",
	Summary: "Generate procedural modular skatepark obstacle GLBs (quarterpipe, funbox, plaza), and a vert half-pipe, a poured concrete skate bowl and a street funbox",
	Define:  mskpqDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"halfpipe", "halfpipe"}, {"bowl", "concrete"}, {"street-funbox", "funbox"}},
	Command: msktbCommand,
})

type mskpqOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Rails    bool
	Segments int
	Seed     int64
}

type mskpqResult struct {
	clikit.Result
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Rails     bool       `json:"rails"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mskpqDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		rails    bool
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mskpqDefaultStyle, "skatepark obstacle `style`: quarterpipe, funbox, or plaza; kiln gen kit skatepark makes ramps, rails and a whole plaza")
	fs.Float64Var(&width, "width", mskpqDefaultWidth, "overall obstacle `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", mskpqDefaultDepth, "overall obstacle `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mskpqDefaultHeight, "overall obstacle `height` along Y in meters (> 0)")
	fs.BoolVar(&rails, "rails", mskpqDefaultRails, "include galvanized steel grind rails and safety guardrails")
	fs.IntVar(&segments, "segments", mskpqDefaultSegments, "curve smoothness `segments` for transitions and round steel pipes (6..48)")
	fs.Int64Var(&seed, "seed", mskpqDefaultSeed, "deterministic PRNG `seed` for subtle structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh skatepark takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh skatepark needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "quarterpipe", "funbox", "plaza":
		default:
			return clikit.Usagef("-style must be quarterpipe, funbox, or plaza, got %q", style)
		}

		if !mskpqIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mskpqIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mskpqIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := mskpqOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Rails:    rails,
			Segments: segments,
			Seed:     seed,
		}

		doc, err := mskpqWriteGLB(outPath, opts)
		if err != nil {
			return err
		}
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshskatepark"}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, rails=%t, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Rails, doc.Segments, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mskpqSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mskpqMeshSet struct {
	deck     *mskpqSubmesh
	concrete *mskpqSubmesh
	steel    *mskpqSubmesh
	edge     *mskpqSubmesh
	timber   *mskpqSubmesh
	toeplate *mskpqSubmesh
}

func mskpqNewMeshSet() *mskpqMeshSet {
	return &mskpqMeshSet{
		deck:     &mskpqSubmesh{},
		concrete: &mskpqSubmesh{},
		steel:    &mskpqSubmesh{},
		edge:     &mskpqSubmesh{},
		timber:   &mskpqSubmesh{},
		toeplate: &mskpqSubmesh{},
	}
}

func (ms *mskpqMeshSet) all() []*mskpqSubmesh {
	return []*mskpqSubmesh{
		ms.deck, ms.concrete, ms.steel, ms.edge, ms.timber, ms.toeplate,
	}
}

func mskpqBuildModel(opts mskpqOptions) (*scenemodel.Built, mskpqResult, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mskpqDefaultStyle
	}
	switch style {
	case "quarterpipe", "funbox", "plaza":
	default:
		return nil, mskpqResult{}, fmt.Errorf("gen mesh skatepark: unsupported style %q", opts.Style)
	}
	if !mskpqIsFinite(opts.Width) || opts.Width <= 0 {
		return nil, mskpqResult{}, fmt.Errorf("gen mesh skatepark: width must be finite and > 0, got %v", opts.Width)
	}
	if !mskpqIsFinite(opts.Depth) || opts.Depth <= 0 {
		return nil, mskpqResult{}, fmt.Errorf("gen mesh skatepark: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mskpqIsFinite(opts.Height) || opts.Height <= 0 {
		return nil, mskpqResult{}, fmt.Errorf("gen mesh skatepark: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Segments < 6 || opts.Segments > 48 {
		return nil, mskpqResult{}, fmt.Errorf("gen mesh skatepark: segments must be in [6, 48], got %d", opts.Segments)
	}

	ms := mskpqNewMeshSet()
	rng := mskpqNewRNG(opts.Seed)

	switch style {
	case "quarterpipe":
		mskpqBuildQuarterPipe(ms, rng, opts.Width, opts.Depth, opts.Height, opts.Rails, opts.Segments)
	case "funbox":
		mskpqBuildFunbox(ms, rng, opts.Width, opts.Depth, opts.Height, opts.Rails, opts.Segments)
	case "plaza":
		mskpqBuildPlaza(ms, rng, opts.Width, opts.Depth, opts.Height, opts.Rails, opts.Segments)
	}

	// Ground cleanly so the lowest vertex rests at y = 0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	yOff := float32(minY)
	for _, sm := range ms.all() {
		for i := range sm.positions {
			p := sm.positions[i]
			sm.positions[i] = math3d.Vec3{
				X: p.X,
				Y: p.Y - yOff,
				Z: p.Z,
			}
		}
	}

	makeMat := func(name, hex string, rough, metal float32) scenemodel.Material {
		rgb := mskpqMustHexLinear(hex)
		return scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(rgb[0]),
				Y: float32(rgb[1]),
				Z: float32(rgb[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	entries := []struct {
		mesh *mskpqSubmesh
		mat  scenemodel.Material
	}{
		{ms.deck, makeMat("skatepark_skatelite_deck", "#b89b72", 0.62, 0.02)},
		{ms.concrete, makeMat("skatepark_concrete", "#9e9c96", 0.86, 0.02)},
		{ms.steel, makeMat("skatepark_galvanized_steel", "#c8cdd2", 0.26, 0.90)},
		{ms.edge, makeMat("skatepark_safety_edge", "#d9a826", 0.38, 0.32)},
		{ms.timber, makeMat("skatepark_timber_frame", "#735338", 0.78, 0.0)},
		{ms.toeplate, makeMat("skatepark_steel_toeplate", "#545a61", 0.36, 0.84)},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   authorwinding.FaceOutward(e.mesh.positions, e.mesh.normals, e.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("skatepark_" + style)
	if err := root.AddChild(node); err != nil {
		return nil, mskpqResult{}, fmt.Errorf("gen mesh skatepark: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"skatepark_" + style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "skatepark_" + style,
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

	rep := mskpqResult{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Rails:     opts.Rails,
		Segments:  opts.Segments,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mskpqCleanVec3(bMin),
		BoundsMax: mskpqCleanVec3(bMax),
	}
	return built, rep, nil
}

func mskpqWriteGLB(outPath string, opts mskpqOptions) (mskpqResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mskpqResult{}, errors.New("gen mesh skatepark: output path is required")
	}

	built, rep, err := mskpqBuildModel(opts)
	if err != nil {
		return mskpqResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mskpqResult{}, fmt.Errorf("gen mesh skatepark: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mskpqResult{}, fmt.Errorf("gen mesh skatepark: mkdir: %w", err)
	}
	if err := mskpqWriteFileAtomic(outPath, glbBytes); err != nil {
		return mskpqResult{}, fmt.Errorf("gen mesh skatepark: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Quarter-Pipe Ramp ---

func mskpqBuildQuarterPipe(ms *mskpqMeshSet, rng *mskpqRNG, width, depth, height float64, withRails bool, segs int) {
	halfW := width * 0.5
	halfD := depth * 0.5

	deckDepth := mskpqClamp(depth*0.28, depth*0.18, depth*0.45)
	toeDepth := mskpqClamp(depth*0.06, 0.08, 0.22)
	transDepth := depth - deckDepth - toeDepth
	if transDepth < depth*0.35 {
		transDepth = depth * 0.45
		deckDepth = depth * 0.45
		toeDepth = depth * 0.10
	}

	zToeTip := -halfD
	zTransStart := zToeTip + toeDepth
	zDeckFront := zTransStart + transDepth
	zBack := halfD

	toeH := mskpqClamp(height*0.025, 0.012, 0.032)
	deckThick := mskpqClamp(height*0.032, 0.024, 0.048)
	copingR := mskpqClamp(height*0.032, 0.024, 0.045)
	sideWallT := mskpqClamp(width*0.022, 0.038, 0.075)
	ribT := mskpqClamp(width*0.016, 0.032, 0.055)

	// Sample quarter-pipe curve from (zTransStart, toeH) up to (zDeckFront, height).
	curveZ := make([]float64, segs+1)
	curveY := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		theta := t * (math.Pi * 0.5)
		curveZ[i] = zTransStart + transDepth*math.Sin(theta)
		curveY[i] = height - (height-toeH)*math.Cos(theta)
	}

	// Curved skatelite/birch riding surface divided into slight plank bands across X.
	plankCount := int(math.Round(width / 0.9))
	if plankCount < 2 {
		plankCount = 2
	}
	if plankCount > 8 {
		plankCount = 8
	}
	innerW := width - 2*sideWallT
	if innerW < width*0.6 {
		innerW = width * 0.85
		sideWallT = (width - innerW) * 0.5
	}
	plankW := innerW / float64(plankCount)

	for p := 0; p < plankCount; p++ {
		gap := 0.003
		x0 := -innerW*0.5 + float64(p)*plankW + gap
		x1 := -innerW*0.5 + float64(p+1)*plankW - gap
		jitter := (rng.float64() - 0.5) * 0.002

		for i := 0; i < segs; i++ {
			z0, y0 := curveZ[i], curveY[i]+jitter
			z1, y1 := curveZ[i+1], curveY[i+1]+jitter

			// Outward normal of the riding surface points toward (-Z, +Y).
			dz := z1 - z0
			dy := y1 - y0
			segLen := math.Hypot(dz, dy)
			if segLen < 1e-8 {
				continue
			}
			nz := -dy / segLen
			ny := dz / segLen

			// Offset underside inward by deckThick.
			z0b := z0 - nz*deckThick
			y0b := math.Max(0, y0-ny*deckThick)
			z1b := z1 - nz*deckThick
			y1b := math.Max(0, y1-ny*deckThick)

			v0 := float32(i) / float32(segs)
			v1 := float32(i+1) / float32(segs)

			// Top riding face (facing -Z / +Y).
			mskpqAddQuad(ms.deck,
				math3d.Vec3{X: float32(x1), Y: float32(y0), Z: float32(z0)},
				math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)},
				math3d.Vec3{X: float32(x0), Y: float32(y1), Z: float32(z1)},
				math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z1)},
				1, v0, 0, v1,
			)
			// Underside face (facing +Z / -Y).
			mskpqAddQuad(ms.deck,
				math3d.Vec3{X: float32(x0), Y: float32(y1b), Z: float32(z1b)},
				math3d.Vec3{X: float32(x1), Y: float32(y1b), Z: float32(z1b)},
				math3d.Vec3{X: float32(x1), Y: float32(y0b), Z: float32(z0b)},
				math3d.Vec3{X: float32(x0), Y: float32(y0b), Z: float32(z0b)},
				0, v1, 1, v0,
			)
		}

		// Upper flat deck plank.
		deckJitter := (rng.float64() - 0.5) * 0.002
		mskpqAddBox(ms.deck, (x0+x1)*0.5, height-deckThick*0.5+deckJitter, (zDeckFront+zBack)*0.5,
			x1-x0, deckThick, zBack-zDeckFront)
	}

	// Grounded concrete foundation pad under the ramp footprint for crisp silhouette.
	padH := 0.018
	mskpqAddBox(ms.concrete, 0, padH*0.5, (zTransStart+zBack)*0.5, width*0.98, padH, zBack-zTransStart)

	// Beveled galvanized/dark steel entry toe-plate at the front edge.
	toeProfile := [][2]float64{
		{zToeTip, 0},
		{zTransStart + 0.04, 0},
		{zTransStart + 0.04, toeH + 0.004},
		{zTransStart, toeH + 0.003},
		{zToeTip, 0.003},
	}
	mskpqAddPrismX(ms.toeplate, -halfW, halfW, toeProfile)

	// Countersunk bolt heads along the toe-plate.
	boltCount := int(math.Max(4, math.Round(width/0.55)))
	for b := 0; b < boltCount; b++ {
		bx := -halfW*0.88 + (width*0.88)*float64(b)/float64(boltCount-1)
		mskpqAddBox(ms.steel, bx, toeH*0.55+0.005, zToeTip+toeDepth*0.62, 0.018, 0.006, 0.018)
	}

	// Galvanized steel coping pipe seated proud at the lip of the transition.
	copingZ := zDeckFront - copingR*0.28
	copingY := height - copingR*0.22
	mskpqAddCylinderX(ms.steel, -halfW-0.015, halfW+0.015, copingY, copingZ, copingR, segs)

	// Exposed timber rib side cheeks and internal structural ribs.
	ribProfile := make([][2]float64, 0, segs+4)
	ribProfile = append(ribProfile, [2]float64{zTransStart, 0})
	ribProfile = append(ribProfile, [2]float64{zBack, 0})
	ribProfile = append(ribProfile, [2]float64{zBack, height - deckThick*0.4})
	ribProfile = append(ribProfile, [2]float64{zDeckFront, height - deckThick*0.4})
	for i := segs; i >= 0; i-- {
		ribProfile = append(ribProfile, [2]float64{curveZ[i], math.Max(0.002, curveY[i]-deckThick*0.4)})
	}

	// Left and right full outer timber cheek walls.
	mskpqAddPrismX(ms.timber, -halfW, -halfW+sideWallT, ribProfile)
	mskpqAddPrismX(ms.timber, halfW-sideWallT, halfW, ribProfile)

	// Internal vertical structural ribs.
	internalRibs := int(math.Round(width / 0.85))
	if internalRibs < 2 {
		internalRibs = 2
	}
	if internalRibs > 7 {
		internalRibs = 7
	}
	for r := 1; r < internalRibs; r++ {
		rx := -innerW*0.5 + innerW*float64(r)/float64(internalRibs)
		mskpqAddPrismX(ms.timber, rx-ribT*0.5, rx+ribT*0.5, ribProfile)
	}

	// Horizontal timber cross-stringers along the underside and rear frame.
	sillH := 0.075
	mskpqAddBox(ms.timber, 0, sillH*0.5+padH, zBack-0.06, innerW, sillH, 0.09)
	mskpqAddBox(ms.timber, 0, height-deckThick-sillH*0.5, zBack-0.06, innerW, sillH, 0.09)
	mskpqAddBox(ms.timber, 0, height-deckThick-sillH*0.5, zDeckFront+0.08, innerW, sillH, 0.08)

	// Rear vertical timber framing studs and plywood backing panel.
	mskpqAddBox(ms.timber, 0, height*0.5, zBack-0.025, innerW, height-0.04, 0.032)
	studCount := internalRibs + 1
	for s := 0; s <= studCount; s++ {
		sx := -innerW*0.48 + (innerW*0.96)*float64(s)/float64(studCount)
		mskpqAddBox(ms.timber, sx, height*0.5, zBack-0.055, 0.055, height-0.06, 0.065)
	}

	// Safety-yellow painted edge trim strips on outer cheek top edges.
	mskpqAddBox(ms.edge, -halfW+sideWallT*0.5, height+0.008, (zDeckFront+zBack)*0.5, sideWallT+0.008, 0.024, zBack-zDeckFront)
	mskpqAddBox(ms.edge, halfW-sideWallT*0.5, height+0.008, (zDeckFront+zBack)*0.5, sideWallT+0.008, 0.024, zBack-zDeckFront)

	// Optional tubular steel safety guardrail around the upper deck.
	if withRails {
		railH := mskpqClamp(height*0.72, 0.72, 1.05)
		railR := 0.022
		midH := railH * 0.52
		zRail := zBack - 0.065
		xLeft := -halfW + 0.065
		xRight := halfW - 0.065
		sideReturn := deckDepth * 0.68
		zReturn := zBack - sideReturn

		// Top continuous U-shaped guardrail.
		topPts := []math3d.Vec3{
			{X: float32(xLeft), Y: float32(height + railH), Z: float32(zReturn)},
			{X: float32(xLeft), Y: float32(height + railH), Z: float32(zRail)},
			{X: float32(xRight), Y: float32(height + railH), Z: float32(zRail)},
			{X: float32(xRight), Y: float32(height + railH), Z: float32(zReturn)},
		}
		mskpqAddTube(ms.steel, topPts, railR, segs)

		// Mid guardrail.
		midPts := []math3d.Vec3{
			{X: float32(xLeft), Y: float32(height + midH), Z: float32(zReturn)},
			{X: float32(xLeft), Y: float32(height + midH), Z: float32(zRail)},
			{X: float32(xRight), Y: float32(height + midH), Z: float32(zRail)},
			{X: float32(xRight), Y: float32(height + midH), Z: float32(zReturn)},
		}
		mskpqAddTube(ms.steel, midPts, railR*0.82, segs)

		// Vertical stanchion posts + bolted steel deck flange plates.
		postCount := int(math.Max(3, math.Round(width/1.15)+1))
		for i := 0; i < postCount; i++ {
			px := xLeft + (xRight-xLeft)*float64(i)/float64(postCount-1)
			mskpqAddCylinderY(ms.steel, px, height, height+railH, zRail, railR*0.88, railR*0.88, segs)
			mskpqAddBox(ms.toeplate, px, height+0.008, zRail, 0.095, 0.016, 0.095)
		}
		// Front side-return posts.
		for _, sx := range []float64{xLeft, xRight} {
			mskpqAddCylinderY(ms.steel, sx, height, height+railH, zReturn, railR*0.88, railR*0.88, segs)
			mskpqAddBox(ms.toeplate, sx, height+0.008, zReturn, 0.095, 0.016, 0.095)
		}
	}
}

// --- Style 2: Pyramid Funbox with Hubba Ledge & Flat-Down Grind Rail ---

func mskpqBuildFunbox(ms *mskpqMeshSet, rng *mskpqRNG, width, depth, height float64, withRails bool, segs int) {
	halfW := width * 0.5
	halfD := depth * 0.5

	topW := width * 0.44
	topD := depth * 0.34
	halfTopW := topW * 0.5
	halfTopD := topD * 0.5

	// Main poured-concrete truncated pyramid core grounded at y = 0.
	mskpqAddFrustum(ms.concrete,
		-halfW, halfW, -halfD, halfD,
		-halfTopW, halfTopW, -halfTopD, halfTopD,
		0, height,
	)

	// Skatelite / birch riding deck overlay on the flat top deck.
	deckThick := 0.022
	jitter := (rng.float64() - 0.5) * 0.002
	mskpqAddBox(ms.deck, 0, height+deckThick*0.5+jitter, 0, topW*0.94, deckThick, topD*0.94)

	// Front (-Z) and back (+Z) launch bank skatelite panels.
	bankRun := halfD - halfTopD
	bankLen := math.Hypot(bankRun, height)
	bankNZ := -height / bankLen
	bankNY := bankRun / bankLen
	panelT := 0.018

	addBankPanel := func(signZ float64) {
		zBot := signZ * halfD
		zTop := signZ * halfTopD
		xBot := halfW * 0.86
		xTop := halfTopW * 0.92
		nz := signZ * (-bankNZ)
		ny := bankNY

		p0 := math3d.Vec3{X: float32(-xBot), Y: float32(0.01 + ny*panelT), Z: float32(zBot + nz*panelT)}
		p1 := math3d.Vec3{X: float32(xBot), Y: float32(0.01 + ny*panelT), Z: float32(zBot + nz*panelT)}
		p2 := math3d.Vec3{X: float32(xTop), Y: float32(height + ny*panelT), Z: float32(zTop + nz*panelT)}
		p3 := math3d.Vec3{X: float32(-xTop), Y: float32(height + ny*panelT), Z: float32(zTop + nz*panelT)}
		if signZ < 0 {
			mskpqAddQuad(ms.deck, p1, p0, p3, p2, 1, 0, 0, 1)
		} else {
			mskpqAddQuad(ms.deck, p0, p1, p2, p3, 1, 0, 0, 1)
		}
	}
	addBankPanel(-1)
	addBankPanel(1)

	// Timber trim stringers along the top deck perimeter edges.
	trimH := 0.024
	mskpqAddBox(ms.timber, 0, height+trimH*0.4, -halfTopD, topW*0.96, trimH, 0.045)
	mskpqAddBox(ms.timber, 0, height+trimH*0.4, halfTopD, topW*0.96, trimH, 0.045)

	// Steel transition toe-plates at the foot of front and back launch banks.
	toeW := width * 0.88
	toeDepth := mskpqClamp(depth*0.045, 0.08, 0.16)
	frontToe := [][2]float64{
		{-halfD - toeDepth, 0},
		{-halfD + 0.03, 0},
		{-halfD + 0.03, 0.016},
		{-halfD - toeDepth, 0.003},
	}
	mskpqAddPrismX(ms.toeplate, -toeW*0.5, toeW*0.5, frontToe)

	backToe := [][2]float64{
		{halfD - 0.03, 0},
		{halfD + toeDepth, 0},
		{halfD + toeDepth, 0.003},
		{halfD - 0.03, 0.016},
	}
	mskpqAddPrismX(ms.toeplate, -toeW*0.5, toeW*0.5, backToe)

	// Angled concrete hubba grind ledge along the +X side of the funbox.
	hubbaW := mskpqClamp(width*0.11, 0.24, 0.44)
	hubbaX0 := halfTopW - hubbaW*0.65
	hubbaX1 := hubbaX0 + hubbaW
	hubbaRise := mskpqClamp(height*0.36, 0.26, 0.52)
	zHubbaFront := -halfD * 0.92
	zHubbaBack := halfD * 0.92

	hubbaProfile := [][2]float64{
		{zHubbaFront, 0},
		{zHubbaBack, 0},
		{zHubbaBack, hubbaRise * 0.55},
		{halfTopD, height + hubbaRise},
		{-halfTopD, height + hubbaRise},
		{zHubbaFront, hubbaRise * 0.55},
	}
	mskpqAddPrismX(ms.concrete, hubbaX0, hubbaX1, hubbaProfile)

	// Painted safety-yellow angle-iron coping along the hubba grind edges.
	edgeThick := 0.028
	edgeOffset := 0.006
	// Flat top hubba coping bars (left & right top edges).
	for _, ex := range []float64{hubbaX0 + edgeThick*0.4, hubbaX1 - edgeThick*0.4} {
		mskpqAddBox(ms.edge, ex, height+hubbaRise+edgeOffset, 0, edgeThick, edgeThick, topD+0.02)
	}
	// Front & back sloped hubba coping bars.
	for _, ex := range []float64{hubbaX0 + edgeThick*0.4, hubbaX1 - edgeThick*0.4} {
		mskpqAddBeam(ms.edge,
			math3d.Vec3{X: float32(ex), Y: float32(hubbaRise*0.55 + edgeOffset), Z: float32(zHubbaFront)},
			math3d.Vec3{X: float32(ex), Y: float32(height + hubbaRise + edgeOffset), Z: float32(-halfTopD)},
			edgeThick, edgeThick,
		)
		mskpqAddBeam(ms.edge,
			math3d.Vec3{X: float32(ex), Y: float32(height + hubbaRise + edgeOffset), Z: float32(halfTopD)},
			math3d.Vec3{X: float32(ex), Y: float32(hubbaRise*0.55 + edgeOffset), Z: float32(zHubbaBack)},
			edgeThick, edgeThick,
		)
	}

	// Optional central-left galvanized round steel flat-down grind rail.
	if withRails {
		railX := -halfTopW * 0.42
		railR := mskpqClamp(height*0.026, 0.022, 0.036)
		railClear := mskpqClamp(height*0.34, 0.28, 0.48)
		zStart := -halfD * 0.90
		zEnd := halfD * 0.90

		yStartBank := mskpqBankHeightAtZ(zStart, halfTopD, halfD, height)
		yEndBank := mskpqBankHeightAtZ(zEnd, halfTopD, halfD, height)

		railPts := []math3d.Vec3{
			{X: float32(railX), Y: float32(yStartBank + railClear*0.85), Z: float32(zStart)},
			{X: float32(railX), Y: float32(height + railClear), Z: float32(-halfTopD)},
			{X: float32(railX), Y: float32(height + railClear), Z: float32(halfTopD)},
			{X: float32(railX), Y: float32(yEndBank + railClear*0.85), Z: float32(zEnd)},
		}
		mskpqAddTube(ms.steel, railPts, railR, segs)

		// Vertical steel support stanchions and bolted steel base plates.
		postZs := []float64{zStart + 0.06, -halfTopD, halfTopD, zEnd - 0.06}
		for _, pz := range postZs {
			baseY := mskpqBankHeightAtZ(pz, halfTopD, halfD, height)
			topY := height + railClear
			if pz < -halfTopD {
				t := (pz - zStart) / (-halfTopD - zStart)
				topY = (yStartBank + railClear*0.85) + t*((height+railClear)-(yStartBank+railClear*0.85))
			} else if pz > halfTopD {
				t := (pz - halfTopD) / (zEnd - halfTopD)
				topY = (height + railClear) + t*((yEndBank+railClear*0.85)-(height+railClear))
			}
			mskpqAddCylinderY(ms.steel, railX, math.Max(0, baseY-0.02), topY, pz, railR*0.78, railR*0.78, segs)
			mskpqAddBox(ms.toeplate, railX, math.Max(0.01, baseY+0.008), pz, 0.11, 0.02, 0.11)
		}
	}
}

func mskpqBankHeightAtZ(z, halfTopD, halfD, height float64) float64 {
	az := math.Abs(z)
	if az <= halfTopD {
		return height
	}
	if az >= halfD {
		return 0
	}
	return height * (halfD - az) / (halfD - halfTopD)
}

// --- Style 3: Urban Concrete Street-Skate Plaza Module ---

func mskpqBuildPlaza(ms *mskpqMeshSet, rng *mskpqRNG, width, depth, height float64, withRails bool, segs int) {
	halfW := width * 0.5
	halfD := depth * 0.5

	// Split depth: rear flat plaza deck (+Z) and front 4-step stair + kicker bank (-Z).
	deckDepth := mskpqClamp(depth*0.36, depth*0.25, depth*0.48)
	stairDepth := depth - deckDepth
	zStairBot := -halfD
	zStairTop := zStairBot + stairDepth
	zBack := halfD

	// Split width: left hubba ledge, center 4-step stair set, right banked kicker & curb.
	hubbaW := mskpqClamp(width*0.14, 0.28, 0.56)
	kickerW := mskpqClamp(width*0.30, width*0.24, width*0.38)
	stairW := width - hubbaW - kickerW
	if stairW < width*0.35 {
		stairW = width * 0.50
		hubbaW = width * 0.16
		kickerW = width * 0.34
	}

	xLeft := -halfW
	xHubbaRight := xLeft + hubbaW
	xStairRight := xHubbaRight + stairW
	xRight := halfW

	// Rear full-width poured-concrete upper plaza deck.
	mskpqAddBox(ms.concrete, 0, height*0.5, (zStairTop+zBack)*0.5, width, height, deckDepth)

	// Subtle skatelite/timber expansion-joint deck inlay panel on the upper landing.
	inlayJitter := (rng.float64() - 0.5) * 0.002
	mskpqAddBox(ms.deck, (xHubbaRight+xStairRight)*0.5, height+0.008+inlayJitter, (zStairTop+zBack)*0.5,
		stairW*0.82, 0.016, deckDepth*0.72)

	// 4-step concrete stair set descending toward -Z.
	const steps = 4
	stepRise := height / float64(steps)
	stepRun := stairDepth / float64(steps)
	for s := 0; s < steps; s++ {
		stepH := stepRise * float64(s+1)
		z0 := zStairBot + float64(s)*stepRun
		z1 := z0 + stepRun
		mskpqAddBox(ms.concrete, (xHubbaRight+xStairRight)*0.5, stepH*0.5, (z0+z1)*0.5, stairW, stepH, stepRun)

		// Dark steel anti-slip nosing strip along each stair step edge.
		mskpqAddBox(ms.toeplate, (xHubbaRight+xStairRight)*0.5, stepH+0.004, z0+0.022, stairW-0.02, 0.014, 0.044)
	}

	// Sloped concrete hubba grind ledge flanking the left (-X) side of the stairs.
	hubbaRise := mskpqClamp(height*0.34, 0.26, 0.48)
	hubbaProfile := [][2]float64{
		{zStairBot, 0},
		{zBack, 0},
		{zBack, height + hubbaRise},
		{zStairTop, height + hubbaRise},
		{zStairBot, stepRise + hubbaRise*0.65},
	}
	mskpqAddPrismX(ms.concrete, xLeft, xHubbaRight, hubbaProfile)

	// Timber formwork reveal strips recessed on outer left hubba wall.
	mskpqAddBox(ms.timber, xLeft-0.008, (height+hubbaRise)*0.35, (zStairTop+zBack)*0.5, 0.016, 0.045, deckDepth*0.86)
	mskpqAddBox(ms.timber, xLeft-0.008, (height+hubbaRise)*0.68, (zStairTop+zBack)*0.5, 0.016, 0.045, deckDepth*0.86)

	// Painted safety-yellow angle-iron coping along the hubba grind ledge edges.
	edgeT := 0.030
	for _, ex := range []float64{xLeft + edgeT*0.45, xHubbaRight - edgeT*0.45} {
		mskpqAddBox(ms.edge, ex, height+hubbaRise+0.006, (zStairTop+zBack)*0.5, edgeT, edgeT, deckDepth+0.01)
		mskpqAddBeam(ms.edge,
			math3d.Vec3{X: float32(ex), Y: float32(stepRise + hubbaRise*0.65 + 0.006), Z: float32(zStairBot)},
			math3d.Vec3{X: float32(ex), Y: float32(height + hubbaRise + 0.006), Z: float32(zStairTop)},
			edgeT, edgeT,
		)
	}

	// Banked kicker ramp on the right (+X) side of the stairs.
	curbW := mskpqClamp(kickerW*0.24, 0.16, 0.30)
	bankW := kickerW - curbW
	xBankRight := xStairRight + bankW

	bankProfile := [][2]float64{
		{zStairBot, 0},
		{zStairTop, 0},
		{zStairTop, height},
		{zStairBot, 0.018},
	}
	mskpqAddPrismX(ms.concrete, xStairRight, xBankRight, bankProfile)

	// Steel entry toe-plate at the foot of the banked kicker.
	toeDepth := mskpqClamp(depth*0.045, 0.08, 0.15)
	kickerToe := [][2]float64{
		{zStairBot - toeDepth, 0},
		{zStairBot + 0.03, 0},
		{zStairBot + 0.03, 0.020},
		{zStairBot - toeDepth, 0.003},
	}
	mskpqAddPrismX(ms.toeplate, xStairRight, xBankRight, kickerToe)

	// Raised street kicker curb along the far-right (+X) edge with safety-yellow angle-iron coping.
	curbRise := mskpqClamp(height*0.24, 0.18, 0.34)
	curbProfile := [][2]float64{
		{zStairBot, 0},
		{zBack, 0},
		{zBack, height + curbRise},
		{zStairTop, height + curbRise},
		{zStairBot, curbRise * 0.85},
	}
	mskpqAddPrismX(ms.concrete, xBankRight, xRight, curbProfile)
	mskpqAddBox(ms.edge, xBankRight+edgeT*0.45, height+curbRise+0.005, (zStairTop+zBack)*0.5, edgeT, edgeT, deckDepth+0.01)
	mskpqAddBeam(ms.edge,
		math3d.Vec3{X: float32(xBankRight + edgeT*0.45), Y: float32(curbRise*0.85 + 0.005), Z: float32(zStairBot)},
		math3d.Vec3{X: float32(xBankRight + edgeT*0.45), Y: float32(height + curbRise + 0.005), Z: float32(zStairTop)},
		edgeT, edgeT,
	)

	// Optional center cylindrical steel stair handrail + rear plaza flatbar rail.
	if withRails {
		railX := (xHubbaRight + xStairRight) * 0.5
		railR := mskpqClamp(height*0.025, 0.022, 0.034)
		railH := mskpqClamp(height*0.68, 0.68, 0.92)
		zTopRun := zStairTop + deckDepth*0.26
		zBotRun := zStairBot - 0.14

		handrailPts := []math3d.Vec3{
			{X: float32(railX), Y: float32(height + railH), Z: float32(zTopRun)},
			{X: float32(railX), Y: float32(height + railH), Z: float32(zStairTop)},
			{X: float32(railX), Y: float32(stepRise + railH), Z: float32(zStairBot + stepRun*0.4)},
			{X: float32(railX), Y: float32(stepRise + railH), Z: float32(zBotRun)},
		}
		mskpqAddTube(ms.steel, handrailPts, railR, segs)

		// Vertical handrail posts mounted on upper deck, mid-stair, and bottom step.
		posts := [][3]float64{
			{railX, height, zTopRun - 0.04},
			{railX, stepRise * 3.0, zStairBot + stepRun*2.5},
			{railX, stepRise * 1.0, zStairBot + stepRun*0.45},
		}
		for i, p := range posts {
			topY := height + railH
			if i == 1 {
				topY = stepRise*3.0 + railH
			} else if i == 2 {
				topY = stepRise + railH
			}
			mskpqAddCylinderY(ms.steel, p[0], p[1], topY, p[2], railR*0.80, railR*0.80, segs)
			mskpqAddBox(ms.toeplate, p[0], p[1]+0.008, p[2], 0.10, 0.016, 0.10)
		}

		// Low flatbar rail along the rear edge of the upper plaza deck.
		rearRailZ := zBack - 0.12
		rearRailH := mskpqClamp(height*0.32, 0.28, 0.42)
		rx0 := xHubbaRight + 0.15
		rx1 := xBankRight - 0.15
		if rx1-rx0 > 0.4 {
			mskpqAddCylinderX(ms.steel, rx0, rx1, height+rearRailH, rearRailZ, railR*0.85, segs)
			for _, px := range []float64{rx0 + 0.08, rx1 - 0.08} {
				mskpqAddCylinderY(ms.steel, px, height, height+rearRailH, rearRailZ, railR*0.75, railR*0.75, segs)
				mskpqAddBox(ms.toeplate, px, height+0.008, rearRailZ, 0.09, 0.016, 0.09)
			}
		}
	}
}

// --- Geometry Primitives ---

func mskpqAddTri(m *mskpqSubmesh, a, b, c math3d.Vec3, uva, uvb, uvc math3d.Vec2) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := math3d.Vec3{
		X: ab.Y*ac.Z - ab.Z*ac.Y,
		Y: ab.Z*ac.X - ab.X*ac.Z,
		Z: ab.X*ac.Y - ab.Y*ac.X,
	}
	l := float32(math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z)))
	if l < 1e-8 {
		return
	}
	n.X /= l
	n.Y /= l
	n.Z /= l

	base := uint32(len(m.positions))
	m.positions = append(m.positions, a, b, c)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, uva, uvb, uvc)
	m.indices = append(m.indices, base, base+1, base+2)
}

func mskpqAddQuad(m *mskpqSubmesh, a, b, c, d math3d.Vec3, u0, v0, u1, v1 float32) {
	uva := math3d.Vec2{X: u0, Y: v0}
	uvb := math3d.Vec2{X: u1, Y: v0}
	uvc := math3d.Vec2{X: u1, Y: v1}
	uvd := math3d.Vec2{X: u0, Y: v1}
	mskpqAddTri(m, a, b, c, uva, uvb, uvc)
	mskpqAddTri(m, a, c, d, uva, uvc, uvd)
}

func mskpqAddBox(m *mskpqSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	x0, x1 := float32(cx-sx*0.5), float32(cx+sx*0.5)
	y0, y1 := float32(cy-sy*0.5), float32(cy+sy*0.5)
	z0, z1 := float32(cz-sz*0.5), float32(cz+sz*0.5)

	p000 := math3d.Vec3{X: x0, Y: y0, Z: z0}
	p100 := math3d.Vec3{X: x1, Y: y0, Z: z0}
	p110 := math3d.Vec3{X: x1, Y: y1, Z: z0}
	p010 := math3d.Vec3{X: x0, Y: y1, Z: z0}
	p001 := math3d.Vec3{X: x0, Y: y0, Z: z1}
	p101 := math3d.Vec3{X: x1, Y: y0, Z: z1}
	p111 := math3d.Vec3{X: x1, Y: y1, Z: z1}
	p011 := math3d.Vec3{X: x0, Y: y1, Z: z1}

	// +Z face
	mskpqAddQuad(m, p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z face
	mskpqAddQuad(m, p100, p000, p010, p110, 0, 0, 1, 1)
	// +X face
	mskpqAddQuad(m, p101, p100, p110, p111, 0, 0, 1, 1)
	// -X face
	mskpqAddQuad(m, p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y face
	mskpqAddQuad(m, p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y face
	mskpqAddQuad(m, p000, p100, p101, p001, 0, 0, 1, 1)
}

func mskpqAddFrustum(m *mskpqSubmesh, bx0, bx1, bz0, bz1, tx0, tx1, tz0, tz1, y0, y1 float64) {
	b00 := math3d.Vec3{X: float32(bx0), Y: float32(y0), Z: float32(bz0)}
	b10 := math3d.Vec3{X: float32(bx1), Y: float32(y0), Z: float32(bz0)}
	b11 := math3d.Vec3{X: float32(bx1), Y: float32(y0), Z: float32(bz1)}
	b01 := math3d.Vec3{X: float32(bx0), Y: float32(y0), Z: float32(bz1)}

	t00 := math3d.Vec3{X: float32(tx0), Y: float32(y1), Z: float32(tz0)}
	t10 := math3d.Vec3{X: float32(tx1), Y: float32(y1), Z: float32(tz0)}
	t11 := math3d.Vec3{X: float32(tx1), Y: float32(y1), Z: float32(tz1)}
	t01 := math3d.Vec3{X: float32(tx0), Y: float32(y1), Z: float32(tz1)}

	// Top (+Y)
	mskpqAddQuad(m, t01, t11, t10, t00, 0, 0, 1, 1)
	// Bottom (-Y)
	mskpqAddQuad(m, b00, b10, b11, b01, 0, 0, 1, 1)
	// +Z bank
	mskpqAddQuad(m, b01, b11, t11, t01, 0, 0, 1, 1)
	// -Z bank
	mskpqAddQuad(m, b10, b00, t00, t10, 0, 0, 1, 1)
	// +X bank
	mskpqAddQuad(m, b11, b10, t10, t11, 0, 0, 1, 1)
	// -X bank
	mskpqAddQuad(m, b00, b01, t01, t00, 0, 0, 1, 1)
}

// mskpqAddPrismX extrudes a 2D polygon in the (Z, Y) plane along X from x0 to x1.
// Profile points must form a simple polygon; fan triangulation uses the polygon centroid
// (for concave quarter-pipe cheeks, it triangulates cleanly from the bottom-back corner).
func mskpqAddPrismX(m *mskpqSubmesh, x0, x1 float64, profile [][2]float64) {
	n := len(profile)
	if n < 3 || x1 <= x0 {
		return
	}

	// Ensure counter-clockwise orientation in (Z, Y) so signed area > 0.
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += profile[i][0]*profile[j][1] - profile[j][0]*profile[i][1]
	}
	pts := make([][2]float64, n)
	if area < 0 {
		for i := 0; i < n; i++ {
			pts[i] = profile[n-1-i]
		}
	} else {
		copy(pts, profile)
	}

	// Find bounds for clean UVs.
	minZ, maxZ := pts[0][0], pts[0][0]
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts {
		if p[0] < minZ {
			minZ = p[0]
		}
		if p[0] > maxZ {
			maxZ = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	spanZ := math.Max(1e-5, maxZ-minZ)
	spanY := math.Max(1e-5, maxY-minY)
	uvOf := func(p [2]float64) math3d.Vec2 {
		return math3d.Vec2{
			X: float32((p[0] - minZ) / spanZ),
			Y: float32((p[1] - minY) / spanY),
		}
	}

	// Pick the bottom-back vertex (max Z, min Y) as fan anchor so concave quarter-pipe
	// profiles stay strictly inside the polygon.
	anchorIdx := 0
	for i := 1; i < n; i++ {
		if pts[i][0] > pts[anchorIdx][0]-1e-6 && pts[i][1] <= pts[anchorIdx][1]+1e-6 {
			anchorIdx = i
		}
	}

	// Side walls around perimeter.
	fx0, fx1 := float32(x0), float32(x1)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		pi, pj := pts[i], pts[j]
		a := math3d.Vec3{X: fx0, Y: float32(pi[1]), Z: float32(pi[0])}
		b := math3d.Vec3{X: fx1, Y: float32(pi[1]), Z: float32(pi[0])}
		c := math3d.Vec3{X: fx1, Y: float32(pj[1]), Z: float32(pj[0])}
		d := math3d.Vec3{X: fx0, Y: float32(pj[1]), Z: float32(pj[0])}
		// In (Z, Y) CCW: edge pi->pj has outward normal (+dY in Z, -dZ in Y).
		// (b-a) = (+X), (c-a) = (+X, dY, dZ) => (b-a)x(c-a) = (0, -dZ, +dY) => outward!
		mskpqAddQuad(m, a, b, c, d, 0, 0, 1, 1)
	}

	// End caps at x0 (normal -X) and x1 (normal +X).
	pa := pts[anchorIdx]
	uvA := uvOf(pa)
	for k := 1; k < n-1; k++ {
		i1 := (anchorIdx + k) % n
		i2 := (anchorIdx + k + 1) % n
		p1, p2 := pts[i1], pts[i2]

		// +X cap: (p1-pa)x(p2-pa) in (Z, Y) gives +X when ordered (pa, p2, p1).
		mskpqAddTri(m,
			math3d.Vec3{X: fx1, Y: float32(pa[1]), Z: float32(pa[0])},
			math3d.Vec3{X: fx1, Y: float32(p2[1]), Z: float32(p2[0])},
			math3d.Vec3{X: fx1, Y: float32(p1[1]), Z: float32(p1[0])},
			uvA, uvOf(p2), uvOf(p1),
		)
		// -X cap: opposite winding (pa, p1, p2).
		mskpqAddTri(m,
			math3d.Vec3{X: fx0, Y: float32(pa[1]), Z: float32(pa[0])},
			math3d.Vec3{X: fx0, Y: float32(p1[1]), Z: float32(p1[0])},
			math3d.Vec3{X: fx0, Y: float32(p2[1]), Z: float32(p2[0])},
			uvA, uvOf(p1), uvOf(p2),
		)
	}
}

// mskpqAddBeam builds a rectangular beam connecting p0 to p1 with cross-section w x h.
func mskpqAddBeam(m *mskpqSubmesh, p0, p1 math3d.Vec3, w, h float64) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	t := math3d.Vec3{X: float32(dx / length), Y: float32(dy / length), Z: float32(dz / length)}
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(t.Y)) > 0.95 {
		up = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mskpqNorm(mskpqCross(t, up))
	v := mskpqNorm(mskpqCross(u, t))

	hw := float32(w * 0.5)
	hh := float32(h * 0.5)

	corner := func(base math3d.Vec3, su, sv float32) math3d.Vec3 {
		return math3d.Vec3{
			X: base.X + u.X*su + v.X*sv,
			Y: base.Y + u.Y*su + v.Y*sv,
			Z: base.Z + u.Z*su + v.Z*sv,
		}
	}

	a0 := corner(p0, -hw, -hh)
	b0 := corner(p0, hw, -hh)
	c0 := corner(p0, hw, hh)
	d0 := corner(p0, -hw, hh)

	a1 := corner(p1, -hw, -hh)
	b1 := corner(p1, hw, -hh)
	c1 := corner(p1, hw, hh)
	d1 := corner(p1, -hw, hh)

	// Four longitudinal faces.
	mskpqAddQuad(m, a0, b0, b1, a1, 0, 0, 1, 1)
	mskpqAddQuad(m, b0, c0, c1, b1, 0, 0, 1, 1)
	mskpqAddQuad(m, c0, d0, d1, c1, 0, 0, 1, 1)
	mskpqAddQuad(m, d0, a0, a1, d1, 0, 0, 1, 1)
	// End caps.
	mskpqAddQuad(m, d0, c0, b0, a0, 0, 0, 1, 1)
	mskpqAddQuad(m, a1, b1, c1, d1, 0, 0, 1, 1)
}

func mskpqAddCylinderY(m *mskpqSubmesh, cx, y0, y1, cz, rBot, rTop float64, segs int) {
	if y1 <= y0 || segs < 6 {
		return
	}
	bot := make([]math3d.Vec3, segs)
	top := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = math3d.Vec3{X: float32(cx + rBot*ca), Y: float32(y0), Z: float32(cz + rBot*sa)}
		top[i] = math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)}
	}
	cBot := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	cTop := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		mskpqAddQuad(m, bot[ni], bot[i], top[i], top[ni], u0, 0, u1, 1)
		mskpqAddTri(m, cTop, top[ni], top[i], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		mskpqAddTri(m, cBot, bot[i], bot[ni], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
	}
}

func mskpqAddCylinderX(m *mskpqSubmesh, x0, x1, cy, cz, radius float64, segs int) {
	if x1 <= x0 || radius <= 0 || segs < 6 {
		return
	}
	left := make([]math3d.Vec3, segs)
	right := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		left[i] = math3d.Vec3{X: float32(x0), Y: float32(cy + radius*ca), Z: float32(cz + radius*sa)}
		right[i] = math3d.Vec3{X: float32(x1), Y: float32(cy + radius*ca), Z: float32(cz + radius*sa)}
	}
	cLeft := math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)}
	cRight := math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		mskpqAddQuad(m, left[i], right[i], right[ni], left[ni], u0, 0, u1, 1)
		mskpqAddTri(m, cRight, right[ni], right[i], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		mskpqAddTri(m, cLeft, left[i], left[ni], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
	}
}

func mskpqAddTube(m *mskpqSubmesh, pts []math3d.Vec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 || segs < 6 {
		return
	}
	rings := make([][]math3d.Vec3, len(pts))
	var prevU math3d.Vec3
	for i, p := range pts {
		var tangent math3d.Vec3
		switch {
		case i == 0:
			tangent = mskpqNorm(mskpqSub(pts[1], pts[0]))
		case i == len(pts)-1:
			tangent = mskpqNorm(mskpqSub(pts[i], pts[i-1]))
		default:
			t0 := mskpqNorm(mskpqSub(pts[i], pts[i-1]))
			t1 := mskpqNorm(mskpqSub(pts[i+1], pts[i]))
			sum := math3d.Vec3{X: t0.X + t1.X, Y: t0.Y + t1.Y, Z: t0.Z + t1.Z}
			if mskpqLen(sum) < 1e-5 {
				tangent = t0
			} else {
				tangent = mskpqNorm(sum)
			}
		}

		var uAxis math3d.Vec3
		if i == 0 {
			ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
			if math.Abs(float64(tangent.Y)) > 0.92 {
				ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
			}
			uAxis = mskpqNorm(mskpqCross(tangent, ref))
		} else {
			dot := prevU.X*tangent.X + prevU.Y*tangent.Y + prevU.Z*tangent.Z
			proj := math3d.Vec3{
				X: prevU.X - tangent.X*dot,
				Y: prevU.Y - tangent.Y*dot,
				Z: prevU.Z - tangent.Z*dot,
			}
			if mskpqLen(proj) < 1e-5 {
				ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
				if math.Abs(float64(tangent.Y)) > 0.92 {
					ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
				}
				uAxis = mskpqNorm(mskpqCross(tangent, ref))
			} else {
				uAxis = mskpqNorm(proj)
			}
		}
		vAxis := mskpqNorm(mskpqCross(tangent, uAxis))
		prevU = uAxis

		ring := make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca := float32(math.Cos(ang) * radius)
			sa := float32(math.Sin(ang) * radius)
			ring[s] = math3d.Vec3{
				X: p.X + uAxis.X*ca + vAxis.X*sa,
				Y: p.Y + uAxis.Y*ca + vAxis.Y*sa,
				Z: p.Z + uAxis.Z*ca + vAxis.Z*sa,
			}
		}
		rings[i] = ring
	}

	for i := 0; i < len(rings)-1; i++ {
		r0, r1 := rings[i], rings[i+1]
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			mskpqAddQuad(m, r0[s], r0[sn], r1[sn], r1[s], u0, 0, u1, 1)
		}
	}
	// End caps.
	last := len(rings) - 1
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		mskpqAddTri(m, pts[0], rings[0][sn], rings[0][s], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		mskpqAddTri(m, pts[last], rings[last][s], rings[last][sn], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1})
	}
}

// --- Vector, PRNG, Color, and Atomic I/O Helpers ---

func mskpqSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mskpqCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mskpqLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
}

func mskpqNorm(v math3d.Vec3) math3d.Vec3 {
	l := mskpqLen(v)
	if l < 1e-10 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mskpqClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mskpqRNG struct {
	state uint64
}

func mskpqNewRNG(seed int64) *mskpqRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mskpqRNG{state: s}
}

func (r *mskpqRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mskpqRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mskpqIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mskpqCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mskpqCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mskpqCleanZero(v[0]), mskpqCleanZero(v[1]), mskpqCleanZero(v[2])}
}

func mskpqMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mskpqSRGBToLinear(float64(r) / 255.0),
		mskpqSRGBToLinear(float64(g) / 255.0),
		mskpqSRGBToLinear(float64(b) / 255.0),
	}
}

func mskpqSRGBToLinear(c float64) float64 {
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

func mskpqWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshskatepark-*.tmp")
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
