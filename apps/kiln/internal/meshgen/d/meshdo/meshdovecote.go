package meshdo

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mdvcDefaultStyle = "stone"
	mdvcDefaultBirds = true
	mdvcDefaultSeed  = int64(1)
)

var MeshdovecoteCommand = &clikit.Command{
	Name:    "meshdovecote",
	Summary: "Generate procedural medieval stone manor dovecote tower, English timber post pigeon house, and fantasy messenger-raven rookery turret GLBs",
	Define:  mdvcDefine,
}

type mdvcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Birds  bool
	Seed   int64
}

type mdvcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Birds     bool       `json:"birds"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdvcResult struct {
	clikit.Result
	mdvcReport
}

func mdvcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		birds   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdvcDefaultStyle, "dovecote `style`: stone, post, or rookery")
	fs.Float64Var(&width, "width", 0, "overall X `width` in meters (0 uses style default; else 0.3..30.0)")
	fs.Float64Var(&depth, "depth", 0, "overall Z `depth` in meters (0 uses style default; else 0.3..30.0)")
	fs.Float64Var(&height, "height", 0, "overall Y `height` in meters (0 uses style default; else 0.5..40.0)")
	fs.BoolVar(&birds, "birds", mdvcDefaultBirds, "include perched dove or raven silhouettes on ledges and roost bars")
	fs.Int64Var(&seed, "seed", mdvcDefaultSeed, "deterministic PRNG `seed` for weathering and perch placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dovecote takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dovecote needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mdvcValidStyle(style) {
			return clikit.Usagef("-style must be stone, post, or rookery, got %q", style)
		}

		if !mdvcIsFinite(width) || width < 0 || (width > 0 && (width < 0.3 || width > 30.0)) {
			return clikit.Usagef("-width must be 0 or in [0.3, 30.0], got %v", width)
		}
		if !mdvcIsFinite(depth) || depth < 0 || (depth > 0 && (depth < 0.3 || depth > 30.0)) {
			return clikit.Usagef("-depth must be 0 or in [0.3, 30.0], got %v", depth)
		}
		if !mdvcIsFinite(height) || height < 0 || (height > 0 && (height < 0.5 || height > 40.0)) {
			return clikit.Usagef("-height must be 0 or in [0.5, 40.0], got %v", height)
		}

		opts := mdvcOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Birds:  birds,
			Seed:   seed,
		}

		rep, err := mdvcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdvcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdovecote"},
			mdvcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, birds=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Birds, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdvcValidStyle(s string) bool {
	switch s {
	case "stone", "post", "rookery":
		return true
	default:
		return false
	}
}

func mdvcDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "post":
		return 1.35, 1.35, 3.20
	case "rookery":
		return 2.60, 2.60, 5.40
	default: // stone
		return 3.60, 3.60, 6.80
	}
}

type mdvcNormalizedOpts struct {
	style  string
	width  float64
	depth  float64
	height float64
	birds  bool
	seed   int64
}

func mdvcNormalizeOptions(opts mdvcOptions) (mdvcNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdvcDefaultStyle
	}
	if !mdvcValidStyle(style) {
		return mdvcNormalizedOpts{}, fmt.Errorf("gen mesh dovecote: unsupported style %q", opts.Style)
	}
	defW, defD, defH := mdvcDefaultDims(style)
	w := opts.Width
	if w == 0 {
		w = defW
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}
	if !mdvcIsFinite(w) || w < 0.3 || w > 30.0 {
		return mdvcNormalizedOpts{}, fmt.Errorf("gen mesh dovecote: width must be in [0.3, 30.0], got %v", w)
	}
	if !mdvcIsFinite(d) || d < 0.3 || d > 30.0 {
		return mdvcNormalizedOpts{}, fmt.Errorf("gen mesh dovecote: depth must be in [0.3, 30.0], got %v", d)
	}
	if !mdvcIsFinite(h) || h < 0.5 || h > 40.0 {
		return mdvcNormalizedOpts{}, fmt.Errorf("gen mesh dovecote: height must be in [0.5, 40.0], got %v", h)
	}
	return mdvcNormalizedOpts{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		birds:  opts.Birds,
		seed:   opts.Seed,
	}, nil
}

type mdvcBuffers struct {
	limestone   *mdvcSubmesh
	slate       *mdvcSubmesh
	paintedWood *mdvcSubmesh
	oak         *mdvcSubmesh
	copper      *mdvcSubmesh
	iron        *mdvcSubmesh
	recess      *mdvcSubmesh
	lanternGlow *mdvcSubmesh
	bird        *mdvcSubmesh
}

func mdvcNewBuffers() *mdvcBuffers {
	return &mdvcBuffers{
		limestone:   &mdvcSubmesh{},
		slate:       &mdvcSubmesh{},
		paintedWood: &mdvcSubmesh{},
		oak:         &mdvcSubmesh{},
		copper:      &mdvcSubmesh{},
		iron:        &mdvcSubmesh{},
		recess:      &mdvcSubmesh{},
		lanternGlow: &mdvcSubmesh{},
		bird:        &mdvcSubmesh{},
	}
}

func mdvcAllSubmeshes(b *mdvcBuffers) []*mdvcSubmesh {
	return []*mdvcSubmesh{
		b.limestone,
		b.slate,
		b.paintedWood,
		b.oak,
		b.copper,
		b.iron,
		b.recess,
		b.lanternGlow,
		b.bird,
	}
}

func mdvcBuildModel(opts mdvcOptions) (*scenemodel.Built, mdvcReport, error) {
	cfg, err := mdvcNormalizeOptions(opts)
	if err != nil {
		return nil, mdvcReport{}, err
	}

	bufs := mdvcNewBuffers()
	rng := mdvcNewRNG(cfg.seed)

	switch cfg.style {
	case "stone":
		mdvcBuildStoneColombier(cfg, rng, bufs)
	case "post":
		mdvcBuildPostPigeonHouse(cfg, rng, bufs)
	case "rookery":
		mdvcBuildRavenRookery(cfg, rng, bufs)
	}

	allSubs := mdvcAllSubmeshes(bufs)
	mdvcGroundAndFit(allSubs, cfg.width, cfg.depth, cfg.height)

	type mdvcSlot struct {
		sub *mdvcSubmesh
		mat scenemodel.Material
	}

	stoneCol := mdvcSRGB(0xc4, 0xba, 0xa3)  // warm French mortared limestone
	slateCol := mdvcSRGB(0x36, 0x3e, 0x48)  // dark roof slate
	paintCol := mdvcSRGB(0xe5, 0xe7, 0xdc)  // cottage white/sage painted timber
	oakCol := mdvcSRGB(0x5b, 0x41, 0x2b)    // aged oak
	copperCol := mdvcSRGB(0x52, 0x8b, 0x77) // weathered verdigris copper
	ironCol := mdvcSRGB(0x26, 0x28, 0x2d)   // dark forged iron
	recessCol := mdvcSRGB(0x16, 0x15, 0x14) // deep interior shadow recess
	glowCol := mdvcSRGB(0xff, 0xb8, 0x4d)   // warm amber lantern glass
	birdCol := mdvcSRGB(0xd8, 0xd6, 0xd0)   // manor dove plumage
	birdRough := float32(0.76)

	switch cfg.style {
	case "post":
		paintCol = mdvcSRGB(0xd8, 0xe2, 0xd2) // soft sage-tinted cream timber
		slateCol = mdvcSRGB(0x40, 0x4a, 0x52) // garden shingle slate
		oakCol = mdvcSRGB(0x69, 0x4b, 0x30)   // warm garden oak
		copperCol = mdvcSRGB(0x63, 0x98, 0x82)
	case "rookery":
		stoneCol = mdvcSRGB(0x6a, 0x6b, 0x6e)  // dark weathered castle stone
		slateCol = mdvcSRGB(0x26, 0x2b, 0x34)  // charcoal gothic slate
		oakCol = mdvcSRGB(0x3a, 0x2a, 0x1e)    // dark weathered rookery timber
		copperCol = mdvcSRGB(0x8e, 0x6e, 0x42) // aged brass scroll tube caps
		birdCol = mdvcSRGB(0x18, 0x1a, 0x22)   // obsidian raven plumage
		birdRough = 0.48
	}

	slots := []mdvcSlot{
		{
			sub: bufs.limestone,
			mat: scenemodel.Material{
				Name:      "dovecote_limestone",
				BaseColor: math3d.Vec4{X: stoneCol[0], Y: stoneCol[1], Z: stoneCol[2], W: 1},
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			sub: bufs.slate,
			mat: scenemodel.Material{
				Name:      "dovecote_slate",
				BaseColor: math3d.Vec4{X: slateCol[0], Y: slateCol[1], Z: slateCol[2], W: 1},
				Roughness: 0.58,
				Metallic:  0.04,
			},
		},
		{
			sub: bufs.paintedWood,
			mat: scenemodel.Material{
				Name:      "dovecote_painted_timber",
				BaseColor: math3d.Vec4{X: paintCol[0], Y: paintCol[1], Z: paintCol[2], W: 1},
				Roughness: 0.52,
				Metallic:  0.02,
			},
		},
		{
			sub: bufs.oak,
			mat: scenemodel.Material{
				Name:      "dovecote_oak",
				BaseColor: math3d.Vec4{X: oakCol[0], Y: oakCol[1], Z: oakCol[2], W: 1},
				Roughness: 0.74,
				Metallic:  0.02,
			},
		},
		{
			sub: bufs.copper,
			mat: scenemodel.Material{
				Name:      "dovecote_copper",
				BaseColor: math3d.Vec4{X: copperCol[0], Y: copperCol[1], Z: copperCol[2], W: 1},
				Roughness: 0.34,
				Metallic:  0.82,
			},
		},
		{
			sub: bufs.iron,
			mat: scenemodel.Material{
				Name:      "dovecote_iron",
				BaseColor: math3d.Vec4{X: ironCol[0], Y: ironCol[1], Z: ironCol[2], W: 1},
				Roughness: 0.44,
				Metallic:  0.88,
			},
		},
		{
			sub: bufs.recess,
			mat: scenemodel.Material{
				Name:      "dovecote_recess",
				BaseColor: math3d.Vec4{X: recessCol[0], Y: recessCol[1], Z: recessCol[2], W: 1},
				Roughness: 0.96,
				Metallic:  0.0,
			},
		},
		{
			sub: bufs.lanternGlow,
			mat: scenemodel.Material{
				Name:      "dovecote_lantern_glow",
				BaseColor: math3d.Vec4{X: glowCol[0], Y: glowCol[1], Z: glowCol[2], W: 1},
				Roughness: 0.18,
				Metallic:  0.0,
				Emissive:  math3d.Vec3{X: glowCol[0] * 1.4, Y: glowCol[1] * 1.1, Z: glowCol[2] * 0.5},
			},
		},
		{
			sub: bufs.bird,
			mat: scenemodel.Material{
				Name:      "dovecote_bird",
				BaseColor: math3d.Vec4{X: birdCol[0], Y: birdCol[1], Z: birdCol[2], W: 1},
				Roughness: birdRough,
				Metallic:  0.04,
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
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dovecote")
	if err := root.AddChild(node); err != nil {
		return nil, mdvcReport{}, fmt.Errorf("gen mesh dovecote: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dovecote": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dovecote",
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

	rep := mdvcReport{
		Style:     cfg.style,
		Width:     mdvcCleanZero(bMax[0] - bMin[0]),
		Depth:     mdvcCleanZero(bMax[2] - bMin[2]),
		Height:    mdvcCleanZero(bMax[1] - bMin[1]),
		Birds:     cfg.birds,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdvcCleanVec3(bMin),
		BoundsMax: mdvcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdvcWriteGLB(outPath string, opts mdvcOptions) (mdvcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdvcReport{}, errors.New("gen mesh dovecote: output path is required")
	}

	built, rep, err := mdvcBuildModel(opts)
	if err != nil {
		return mdvcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdvcReport{}, fmt.Errorf("gen mesh dovecote: export glb: %w", err)
	}

	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return mdvcReport{}, fmt.Errorf("gen mesh dovecote: create output directory: %w", err)
		}
	}
	if err := mdvcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdvcReport{}, fmt.Errorf("gen mesh dovecote: write output: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Style 1: Medieval French/English Stone Manor Dovecote Tower ("colombier")
// ============================================================================

func mdvcBuildStoneColombier(cfg mdvcNormalizedOpts, rng *mdvcRNG, b *mdvcBuffers) {
	const segs = 24
	baseR := 1.56
	wallBotR := 1.44
	wallTopR := 1.36
	plinthH := 0.42
	wallTopY := 3.85

	// Stepped circular limestone plinth foundation.
	mdvcAddCylinderY(b.limestone, 0, 0, baseR+0.10, baseR+0.04, 0.22, segs, false, true, true)
	mdvcAddCylinderY(b.limestone, 0, 0.22, baseR, wallBotR+0.05, plinthH-0.22, segs, false, true, true)

	// Main cylindrical mortared limestone drum in subtly varied courses.
	courseCount := 7
	courseH := (wallTopY - plinthH) / float64(courseCount)
	for i := 0; i < courseCount; i++ {
		t0 := float64(i) / float64(courseCount)
		t1 := float64(i+1) / float64(courseCount)
		r0 := wallBotR + (wallTopR-wallBotR)*t0
		r1 := wallBotR + (wallTopR-wallBotR)*t1
		jitter := (rng.float64() - 0.5) * 0.012
		y0 := plinthH + float64(i)*courseH
		mdvcAddCylinderY(b.limestone, 0, y0, r0+jitter, r1+jitter, courseH, segs, true, false, false)
	}
	// Close top of stone drum.
	mdvcAddCylinderY(b.limestone, 0, wallTopY-0.06, wallTopR, wallTopR, 0.06, segs, true, false, true)

	// Stone stringcourse rat-ledge (projecting drip course that deters rodents).
	ratY := 2.48
	mdvcAddCylinderY(b.limestone, 0, ratY-0.06, wallTopR+0.03, wallTopR+0.17, 0.07, segs, false, true, false)
	mdvcAddCylinderY(b.limestone, 0, ratY+0.01, wallTopR+0.17, wallTopR+0.17, 0.08, segs, false, false, true)
	mdvcAddCylinderY(b.limestone, 0, ratY+0.09, wallTopR+0.17, wallTopR+0.04, 0.06, segs, false, false, true)

	// Decorative stone eaves cornice & corbel teeth around the drum rim.
	mdvcAddCylinderY(b.limestone, 0, wallTopY-0.14, wallTopR+0.02, wallTopR+0.13, 0.10, segs, false, true, true)
	mdvcAddCylinderY(b.limestone, 0, wallTopY-0.04, wallTopR+0.14, wallTopR+0.16, 0.09, segs, false, false, true)
	corbelCount := 16
	for i := 0; i < corbelCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(corbelCount)
		nx, nz := math.Cos(ang), math.Sin(ang)
		tx, tz := -nz, nx
		pos := mdvcV3(nx*(wallTopR+0.06), wallTopY-0.21, nz*(wallTopR+0.06))
		mdvcAddOrientedBox(b.limestone, pos, mdvcV3(tx, 0, tz), mdvcV3(0, 1, 0), mdvcV3(nx, 0, nz), 0.14, 0.16, 0.16)
	}

	// Heavy wooden arched door on +Z face with stone voussoir surround & forged iron hinges.
	doorZ := wallBotR - 0.02
	doorW := 0.86
	doorRectH := 1.24
	doorBaseY := plinthH * 0.55
	archR := doorW * 0.5
	archCenterY := doorBaseY + doorRectH

	// Recessed dark shadow frame behind door.
	mdvcAddBox(b.recess, mdvcV3(0, doorBaseY+doorRectH*0.5, doorZ-0.02), doorW+0.04, doorRectH, 0.16)
	// Stone jamb piers left & right.
	mdvcAddBox(b.limestone, mdvcV3(-doorW*0.5-0.09, doorBaseY+doorRectH*0.5, doorZ+0.06), 0.18, doorRectH+0.04, 0.24)
	mdvcAddBox(b.limestone, mdvcV3(doorW*0.5+0.09, doorBaseY+doorRectH*0.5, doorZ+0.06), 0.18, doorRectH+0.04, 0.24)
	// Stone threshold step.
	mdvcAddBox(b.limestone, mdvcV3(0, doorBaseY*0.5, doorZ+0.16), doorW+0.44, doorBaseY+0.04, 0.42)
	// Stone voussoir arch stones.
	mdvcAddArchVoussoirs(b.limestone, mdvcV3(0, archCenterY, doorZ+0.06), mdvcV3(1, 0, 0), mdvcV3(0, 1, 0), mdvcV3(0, 0, 1), archR+0.09, 0.18, 0.24, 9)

	// Recessed oak plank door leaf (vertical planks + arched head).
	plankCount := 5
	plankW := (doorW - 0.06) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -doorW*0.5 + 0.03 + plankW*(float64(i)+0.5)
		extraArch := math.Sqrt(math.Max(0, archR*archR-px*px))
		ph := doorRectH + extraArch*0.92
		mdvcAddBox(b.oak, mdvcV3(px, doorBaseY+ph*0.5, doorZ+0.02), plankW-0.014, ph, 0.08)
	}
	// Forged iron strap hinges & ring handle.
	for _, hy := range []float64{doorBaseY + 0.34, doorBaseY + 1.02} {
		mdvcAddBox(b.iron, mdvcV3(-0.08, hy, doorZ+0.075), doorW*0.72, 0.06, 0.025)
		mdvcAddCylinderBetween(b.iron, mdvcV3(-doorW*0.44, hy-0.05, doorZ+0.085), mdvcV3(-doorW*0.44, hy+0.05, doorZ+0.085), 0.024, 8)
	}
	// Iron ring handle on right side of door.
	ringPos := mdvcV3(doorW*0.30, doorBaseY+0.78, doorZ+0.09)
	mdvcAddBox(b.iron, ringPos, 0.06, 0.09, 0.025)
	mdvcAddTorus(b.iron, ringPos.add(mdvcV3(0, -0.05, 0.02)), mdvcV3(0, 0, 1), 0.045, 0.011, 12, 6)

	// Small barred ventilation arrow-slit window on -X and +X faces below rat-ledge.
	for _, side := range []float64{-1, 1} {
		wx := side * (wallBotR - 0.02)
		wy := 1.72
		mdvcAddBox(b.recess, mdvcV3(wx, wy, 0), 0.14, 0.44, 0.22)
		mdvcAddBox(b.limestone, mdvcV3(wx+side*0.04, wy-0.25, 0), 0.16, 0.08, 0.36)
		mdvcAddBox(b.limestone, mdvcV3(wx+side*0.04, wy+0.25, 0), 0.16, 0.08, 0.36)
		mdvcAddCylinderBetween(b.iron, mdvcV3(wx+side*0.04, wy-0.21, 0), mdvcV3(wx+side*0.04, wy+0.21, 0), 0.012, 6)
	}

	// Steep conical slate roof in overlapping shingled tiers.
	roofBaseY := wallTopY + 0.02
	roofTopY := 5.65
	roofBaseR := wallTopR + 0.38
	roofTopR := 0.56
	tiers := 5
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		y0 := roofBaseY + (roofTopY-roofBaseY)*t0
		y1 := roofBaseY + (roofTopY-roofBaseY)*t1
		r0 := roofBaseR + (roofTopR-roofBaseR)*t0 + 0.045
		r1 := roofBaseR + (roofTopR-roofBaseR)*t1
		mdvcAddCylinderY(b.slate, 0, y0, r0, r1, (y1-y0)+0.03, segs, false, true, i == tiers-1)
	}

	// Louvered wooden glover lantern cupola atop the conical roof.
	cupolaY := roofTopY - 0.04
	cupolaH := 0.72
	cupolaR := 0.54
	cupolaSides := 8
	// Cupola octagonal base sill & top cornice.
	mdvcAddCylinderY(b.oak, 0, cupolaY, cupolaR+0.06, cupolaR+0.06, 0.08, cupolaSides, false, true, true)
	mdvcAddCylinderY(b.oak, 0, cupolaY+cupolaH-0.06, cupolaR+0.07, cupolaR+0.09, 0.08, cupolaSides, false, true, true)
	// Dark interior core of cupola.
	mdvcAddCylinderY(b.recess, 0, cupolaY+0.06, cupolaR-0.07, cupolaR-0.07, cupolaH-0.12, cupolaSides, false, false, false)

	// Corner timber posts, arched bird entry holes on cardinal faces, louvers on diagonal faces.
	for i := 0; i < cupolaSides; i++ {
		ang := 2*math.Pi*float64(i)/float64(cupolaSides) + math.Pi/float64(cupolaSides)
		px, pz := math.Cos(ang)*cupolaR, math.Sin(ang)*cupolaR
		mdvcAddCylinderBetween(b.oak, mdvcV3(px, cupolaY+0.06, pz), mdvcV3(px, cupolaY+cupolaH-0.04, pz), 0.042, 6)

		faceAng := 2 * math.Pi * float64(i) / float64(cupolaSides)
		fnx, fnz := math.Cos(faceAng), math.Sin(faceAng)
		ftx, ftz := -fnz, fnx
		faceR := cupolaR * math.Cos(math.Pi/float64(cupolaSides))
		faceCenter := mdvcV3(fnx*faceR, cupolaY+cupolaH*0.5, fnz*faceR)

		// Protruding wooden alighting ledge on every cupola face.
		ledgePos := mdvcV3(fnx*(faceR+0.08), cupolaY+0.12, fnz*(faceR+0.08))
		mdvcAddOrientedBox(b.oak, ledgePos, mdvcV3(ftx, 0, ftz), mdvcV3(0, 1, 0), mdvcV3(fnx, 0, fnz), 0.34, 0.04, 0.14)

		if i%2 == 0 {
			// Arched bird entry hole framed in oak.
			mdvcAddArchVoussoirs(b.oak, faceCenter.add(mdvcV3(0, 0.08, 0)), mdvcV3(ftx, 0, ftz), mdvcV3(0, 1, 0), mdvcV3(fnx, 0, fnz), 0.11, 0.05, 0.07, 5)
		} else {
			// Angled wooden louver slats.
			for s := 0; s < 4; s++ {
				sy := cupolaY + 0.19 + float64(s)*0.11
				slatPos := mdvcV3(fnx*(faceR+0.01), sy, fnz*(faceR+0.01))
				upTilt := mdvcV3(fnx*0.45, 0.89, fnz*0.45).norm()
				fwdTilt := mdvcV3(fnx*0.89, -0.45, fnz*0.89).norm()
				mdvcAddOrientedBox(b.oak, slatPos, mdvcV3(ftx, 0, ftz), upTilt, fwdTilt, 0.30, 0.022, 0.07)
			}
		}
	}

	// Small conical slate cupola cap.
	capY := cupolaY + cupolaH
	capH := 0.56
	mdvcAddCylinderY(b.slate, 0, capY, cupolaR+0.16, 0.04, capH, cupolaSides, false, true, true)

	// Weathered copper weathervane finial.
	finBaseY := capY + capH - 0.03
	mdvcAddEllipsoid(b.copper, mdvcV3(0, finBaseY+0.06, 0), mdvcV3(1, 0, 0), mdvcV3(0, 1, 0), mdvcV3(0, 0, 1), 0.075, 0.085, 0.075, 10, 8)
	mdvcAddCylinderBetween(b.copper, mdvcV3(0, finBaseY, 0), mdvcV3(0, finBaseY+0.68, 0), 0.018, 8)
	// Cardinal cross-arms.
	mdvcAddCylinderBetween(b.copper, mdvcV3(-0.24, finBaseY+0.28, 0), mdvcV3(0.24, finBaseY+0.28, 0), 0.010, 6)
	mdvcAddCylinderBetween(b.copper, mdvcV3(0, finBaseY+0.28, -0.24), mdvcV3(0, finBaseY+0.28, 0.24), 0.010, 6)
	// Directional arrow vane rotated deterministically by seed.
	vaneAng := rng.float64() * 2 * math.Pi
	vx, vz := math.Cos(vaneAng), math.Sin(vaneAng)
	tx, tz := -vz, vx
	vaneY := finBaseY + 0.48
	mdvcAddCylinderBetween(b.copper, mdvcV3(-vx*0.30, vaneY, -vz*0.30), mdvcV3(vx*0.32, vaneY, vz*0.32), 0.011, 6)
	// Arrowhead & tail pennant.
	mdvcAddOrientedBox(b.copper, mdvcV3(vx*0.26, vaneY, vz*0.26), mdvcV3(vx, 0, vz), mdvcV3(0, 1, 0), mdvcV3(tx, 0, tz), 0.14, 0.07, 0.016)
	mdvcAddOrientedBox(b.copper, mdvcV3(-vx*0.24, vaneY, -vz*0.24), mdvcV3(vx, 0, vz), mdvcV3(0, 1, 0), mdvcV3(tx, 0, tz), 0.18, 0.12, 0.014)

	// Optional perched manor doves on cupola ledges and rat-ledge.
	if cfg.birds {
		for i := 0; i < 4; i++ {
			ang := 2*math.Pi*float64(i)/4.0 + 0.12*(rng.float64()-0.5)
			nx, nz := math.Cos(ang), math.Sin(ang)
			faceR := cupolaR * math.Cos(math.Pi/float64(cupolaSides))
			pos := mdvcV3(nx*(faceR+0.10), cupolaY+0.14, nz*(faceR+0.10))
			yaw := ang + (rng.float64()-0.5)*0.6
			mdvcAddPerchedBird(b.bird, pos, yaw, 0.11, false)
		}
		for i := 0; i < 3; i++ {
			ang := 0.8 + float64(i)*2.1 + (rng.float64()-0.5)*0.25
			nx, nz := math.Cos(ang), math.Sin(ang)
			pos := mdvcV3(nx*(wallTopR+0.12), ratY+0.09, nz*(wallTopR+0.12))
			yaw := ang + 0.4*(rng.float64()-0.5)
			mdvcAddPerchedBird(b.bird, pos, yaw, 0.115, false)
		}
	}
}

// ============================================================================
// Style 2: English Cottage Garden Elevated Octagonal Timber Post Pigeon House
// ============================================================================

func mdvcBuildPostPigeonHouse(cfg mdvcNormalizedOpts, rng *mdvcRNG, b *mdvcBuffers) {
	const oct = 8
	postTopY := 1.72
	postHalf := 0.095

	// Grounded limestone plinth pad + chamfered oak post collar.
	mdvcAddCylinderY(b.limestone, 0, 0, 0.34, 0.28, 0.14, 8, false, true, true)
	mdvcAddBox(b.oak, mdvcV3(0, 0.20, 0), 0.26, 0.14, 0.26)

	// Main sturdy square oak support post.
	mdvcAddBox(b.oak, mdvcV3(0, postTopY*0.5+0.06, 0), postHalf*2, postTopY-0.06, postHalf*2)
	// Decorative iron collar bands around the oak post.
	mdvcAddBox(b.iron, mdvcV3(0, 0.30, 0), postHalf*2+0.025, 0.045, postHalf*2+0.025)
	mdvcAddBox(b.iron, mdvcV3(0, postTopY-0.58, 0), postHalf*2+0.025, 0.045, postHalf*2+0.025)

	// Four diagonal mortised oak knee-braces supporting the underside deck.
	braceBotY := postTopY - 0.54
	braceTopY := postTopY - 0.04
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dx, dz := math.Cos(ang), math.Sin(ang)
		p0 := mdvcV3(dx*(postHalf*0.85), braceBotY, dz*(postHalf*0.85))
		p1 := mdvcV3(dx*0.44, braceTopY, dz*0.44)
		mdvcAddBeam(b.oak, p0, p1, 0.065, 0.075)
	}

	// Molded octagonal timber deck/platform.
	deckR := 0.58
	mdvcAddCylinderY(b.oak, 0, postTopY-0.06, 0.34, deckR-0.04, 0.06, oct, false, true, false)
	mdvcAddCylinderY(b.paintedWood, 0, postTopY, deckR, deckR+0.02, 0.07, oct, false, true, true)

	// Octagonal painted white/sage timber dovecote body (two pigeonhole tiers).
	houseBotY := postTopY + 0.07
	houseH := 0.78
	houseR := 0.48
	mdvcAddCylinderY(b.paintedWood, 0, houseBotY, houseR, houseR, houseH, oct, false, true, true)

	// Horizontal molding bands (baseboard, mid-belt, upper cornice).
	mdvcAddCylinderY(b.paintedWood, 0, houseBotY, houseR+0.028, houseR+0.022, 0.055, oct, false, true, true)
	mdvcAddCylinderY(b.paintedWood, 0, houseBotY+houseH*0.48, houseR+0.026, houseR+0.026, 0.04, oct, false, true, true)
	mdvcAddCylinderY(b.paintedWood, 0, houseBotY+houseH-0.05, houseR+0.022, houseR+0.045, 0.06, oct, false, true, true)

	// Corner pilasters, two rows of arched pigeonholes & tiny wooden alighting ledges.
	faceApothem := houseR * math.Cos(math.Pi/float64(oct))
	for i := 0; i < oct; i++ {
		cornerAng := 2*math.Pi*float64(i)/float64(oct) + math.Pi/float64(oct)
		cx, cz := math.Cos(cornerAng)*(houseR+0.008), math.Sin(cornerAng)*(houseR+0.008)
		mdvcAddCylinderBetween(b.oak, mdvcV3(cx, houseBotY+0.02, cz), mdvcV3(cx, houseBotY+houseH-0.02, cz), 0.022, 6)

		faceAng := 2 * math.Pi * float64(i) / float64(oct)
		nx, nz := math.Cos(faceAng), math.Sin(faceAng)
		tx, tz := -nz, nx
		uAxis := mdvcV3(tx, 0, tz)
		vAxis := mdvcV3(0, 1, 0)
		wAxis := mdvcV3(nx, 0, nz)

		for rowIdx, rowY := range []float64{houseBotY + 0.14, houseBotY + 0.49} {
			// Protruding wooden alighting ledge under each pigeonhole.
			ledgePos := mdvcV3(nx*(faceApothem+0.045), rowY-0.02, nz*(faceApothem+0.045))
			mdvcAddOrientedBox(b.oak, ledgePos, uAxis, vAxis, wAxis, 0.24, 0.024, 0.095)

			// Recessed dark arched pigeonhole opening.
			holeCenter := mdvcV3(nx*(faceApothem+0.004), rowY+0.075, nz*(faceApothem+0.004))
			mdvcAddOrientedBox(b.recess, holeCenter, uAxis, vAxis, wAxis, 0.11, 0.14, 0.022)
			// Arched trim frame around pigeonhole.
			mdvcAddArchVoussoirs(b.oak, holeCenter.add(mdvcV3(0, 0.045, 0)), uAxis, vAxis, wAxis, 0.062, 0.022, 0.032, 5)

			// Optional perched garden doves on select ledges.
			if cfg.birds && ((i+rowIdx)%3 == 0) {
				offsetT := (rng.float64() - 0.5) * 0.05
				birdPos := mdvcV3(nx*(faceApothem+0.065)+tx*offsetT, rowY-0.005, nz*(faceApothem+0.065)+tz*offsetT)
				yaw := faceAng + (rng.float64()-0.5)*0.7
				mdvcAddPerchedBird(b.bird, birdPos, yaw, 0.078, false)
			}
		}
	}

	// Scalloped shingled pagoda-style curved roof (swept flared eaves + rising tiers).
	roofBaseY := houseBotY + houseH
	roofProfile := [][2]float64{
		{0.00, 0.70}, // wide flared eaves
		{0.12, 0.56},
		{0.26, 0.44},
		{0.41, 0.33},
		{0.56, 0.22},
		{0.70, 0.12},
	}
	for i := 0; i < len(roofProfile)-1; i++ {
		y0 := roofBaseY + roofProfile[i][0]
		y1 := roofBaseY + roofProfile[i+1][0]
		r0 := roofProfile[i][1] + 0.025 // slight shingle lip overhang
		r1 := roofProfile[i+1][1]
		mdvcAddCylinderY(b.slate, 0, y0, r0, r1, (y1-y0)+0.015, oct, false, true, i == len(roofProfile)-2)
	}
	// Decorative scalloped eaves trim blocks around bottom roof rim.
	eaveR := 0.67
	for i := 0; i < oct*2; i++ {
		ang := 2 * math.Pi * float64(i) / float64(oct*2)
		nx, nz := math.Cos(ang), math.Sin(ang)
		tx, tz := -nz, nx
		pos := mdvcV3(nx*eaveR, roofBaseY-0.018, nz*eaveR)
		mdvcAddOrientedBox(b.paintedWood, pos, mdvcV3(tx, 0, tz), mdvcV3(0, 1, 0), mdvcV3(nx, 0, nz), 0.11, 0.036, 0.035)
	}

	// Miniature finial turret & weathered copper spire at peak.
	peakY := roofBaseY + roofProfile[len(roofProfile)-1][0]
	mdvcAddCylinderY(b.paintedWood, 0, peakY-0.02, 0.13, 0.11, 0.12, oct, false, true, true)
	mdvcAddCylinderY(b.copper, 0, peakY+0.10, 0.13, 0.02, 0.14, oct, false, true, true)
	mdvcAddEllipsoid(b.copper, mdvcV3(0, peakY+0.26, 0), mdvcV3(1, 0, 0), mdvcV3(0, 1, 0), mdvcV3(0, 0, 1), 0.045, 0.052, 0.045, 10, 8)
	mdvcAddCylinderBetween(b.copper, mdvcV3(0, peakY+0.24, 0), mdvcV3(0, peakY+0.44, 0), 0.010, 6)
}

// ============================================================================
// Style 3: Dark-Fantasy Castle Messenger-Raven Rookery Turret
// ============================================================================

func mdvcBuildRavenRookery(cfg mdvcNormalizedOpts, rng *mdvcRNG, b *mdvcBuffers) {
	const hex = 6
	stoneShaftTopY := 2.05
	corbelTopY := 2.68

	// Heavy weathered stone bastion base & hexagonal masonry pedestal shaft.
	mdvcAddCylinderY(b.limestone, 0, 0, 1.06, 0.96, 0.34, hex, false, true, true)
	mdvcAddCylinderY(b.limestone, 0, 0.34, 0.88, 0.78, stoneShaftTopY-0.34, hex, false, true, true)
	// Stone collar molding below corbels.
	mdvcAddCylinderY(b.limestone, 0, stoneShaftTopY-0.08, 0.82, 0.86, 0.12, hex, false, true, true)

	// Stepped gothic stone corbels flaring outward to carry the cantilevered timber loft.
	corbelCount := 6
	for i := 0; i < corbelCount; i++ {
		ang := 2*math.Pi*float64(i)/float64(corbelCount) + math.Pi/float64(corbelCount)
		nx, nz := math.Cos(ang), math.Sin(ang)
		tx, tz := -nz, nx
		uAxis := mdvcV3(tx, 0, tz)
		vAxis := mdvcV3(0, 1, 0)
		wAxis := mdvcV3(nx, 0, nz)
		// Three stepped corbel blocks stepping outward as they rise.
		for step := 0; step < 3; step++ {
			sy := stoneShaftTopY + 0.10 + float64(step)*0.19
			sr := 0.78 + float64(step)*0.15
			mdvcAddOrientedBox(b.limestone, mdvcV3(nx*sr, sy, nz*sr), uAxis, vAxis, wAxis, 0.24, 0.19, 0.28+float64(step)*0.08)
		}
	}
	// Cantilevered stone floor slab atop corbels.
	mdvcAddCylinderY(b.limestone, 0, corbelTopY-0.10, 1.18, 1.24, 0.14, hex, false, true, true)

	// Dark-oak half-timbered hexagonal rookery loft.
	loftBotY := corbelTopY + 0.04
	loftH := 1.48
	loftR := 1.16
	loftTopY := loftBotY + loftH

	// Recessed dark rookery chamber core + oak sill & eave beams.
	mdvcAddCylinderY(b.recess, 0, loftBotY+0.10, loftR-0.14, loftR-0.14, loftH-0.20, hex, false, false, false)
	mdvcAddCylinderY(b.oak, 0, loftBotY, loftR+0.04, loftR+0.04, 0.14, hex, false, true, true)
	mdvcAddCylinderY(b.oak, 0, loftTopY-0.12, loftR+0.05, loftR+0.08, 0.14, hex, false, true, true)

	// Corner timber posts with forged iron strap bands, arched entry bays, and slatted perch bars.
	faceApothem := loftR * math.Cos(math.Pi/float64(hex))
	for i := 0; i < hex; i++ {
		cAng := 2*math.Pi*float64(i)/float64(hex) + math.Pi/float64(hex)
		cx, cz := math.Cos(cAng)*loftR, math.Sin(cAng)*loftR
		mdvcAddCylinderBetween(b.oak, mdvcV3(cx, loftBotY+0.06, cz), mdvcV3(cx, loftTopY-0.04, cz), 0.085, 6)
		// Forged iron corner straps.
		for _, sy := range []float64{loftBotY + 0.26, loftBotY + loftH*0.52, loftTopY - 0.24} {
			mdvcAddOrientedBox(b.iron, mdvcV3(cx, sy, cz), mdvcV3(-math.Sin(cAng), 0, math.Cos(cAng)), mdvcV3(0, 1, 0), mdvcV3(math.Cos(cAng), 0, math.Sin(cAng)), 0.19, 0.055, 0.19)
		}

		// Face framing, dark-oak parapet, slatted perch bars projecting outward.
		fAng := 2 * math.Pi * float64(i) / float64(hex)
		nx, nz := math.Cos(fAng), math.Sin(fAng)
		tx, tz := -nz, nx
		uAxis := mdvcV3(tx, 0, tz)
		vAxis := mdvcV3(0, 1, 0)
		wAxis := mdvcV3(nx, 0, nz)

		// Lower oak parapet panel with iron X-bracing.
		parapetPos := mdvcV3(nx*(faceApothem-0.02), loftBotY+0.30, nz*(faceApothem-0.02))
		mdvcAddOrientedBox(b.oak, parapetPos, uAxis, vAxis, wAxis, 0.92, 0.36, 0.08)
		pBL := parapetPos.add(uAxis.mul(-0.36)).add(mdvcV3(0, -0.14, 0)).add(wAxis.mul(0.05))
		pTR := parapetPos.add(uAxis.mul(0.36)).add(mdvcV3(0, 0.14, 0)).add(wAxis.mul(0.05))
		pTL := parapetPos.add(uAxis.mul(-0.36)).add(mdvcV3(0, 0.14, 0)).add(wAxis.mul(0.05))
		pBR := parapetPos.add(uAxis.mul(0.36)).add(mdvcV3(0, -0.14, 0)).add(wAxis.mul(0.05))
		mdvcAddBeam(b.iron, pBL, pTR, 0.032, 0.02)
		mdvcAddBeam(b.iron, pTL, pBR, 0.032, 0.02)

		// Arched gothic timber lintel over the raven bay opening.
		archCenter := mdvcV3(nx*(faceApothem-0.01), loftBotY+0.96, nz*(faceApothem-0.01))
		mdvcAddArchVoussoirs(b.oak, archCenter, uAxis, vAxis, wAxis, 0.36, 0.09, 0.10, 7)

		// Projecting slatted perch bars (two parallel horizontal roost rods on iron brackets).
		for _, barOff := range [][2]float64{{0.52, 0.24}, {0.72, 0.36}} {
			by := loftBotY + barOff[0]
			dist := faceApothem + barOff[1]
			barL := mdvcV3(nx*dist-tx*0.44, by, nz*dist-tz*0.44)
			barR := mdvcV3(nx*dist+tx*0.44, by, nz*dist+tz*0.44)
			mdvcAddCylinderBetween(b.oak, barL, barR, 0.024, 8)
			// Supporting forged iron brackets back into timber wall.
			wallL := mdvcV3(nx*(faceApothem-0.02)-tx*0.36, by-0.08, nz*(faceApothem-0.02)-tz*0.36)
			wallR := mdvcV3(nx*(faceApothem-0.02)+tx*0.36, by-0.08, nz*(faceApothem-0.02)+tz*0.36)
			mdvcAddBeam(b.iron, wallL, mdvcV3(nx*dist-tx*0.36, by, nz*dist-tz*0.36), 0.028, 0.028)
			mdvcAddBeam(b.iron, wallR, mdvcV3(nx*dist+tx*0.36, by, nz*dist+tz*0.36), 0.028, 0.028)
		}

		// Optional perched dark raven silhouettes on alternate bays.
		if cfg.birds && i%2 == 0 {
			by := loftBotY + 0.72
			dist := faceApothem + 0.36
			shiftT := (rng.float64() - 0.5) * 0.34
			birdPos := mdvcV3(nx*dist+tx*shiftT, by+0.02, nz*dist+tz*shiftT)
			yaw := fAng + (rng.float64()-0.5)*0.8
			mdvcAddPerchedBird(b.bird, birdPos, yaw, 0.145, true)
		}
	}

	// Hanging message scroll tubes on an iron rack under the +X eaves.
	rackAng := 0.0
	rnx, rnz := math.Cos(rackAng), math.Sin(rackAng)
	rtx, rtz := -rnz, rnx
	rackY := loftTopY - 0.18
	rackDist := faceApothem + 0.24
	rackA := mdvcV3(rnx*rackDist-rtx*0.34, rackY, rnz*rackDist-rtz*0.34)
	rackB := mdvcV3(rnx*rackDist+rtx*0.34, rackY, rnz*rackDist+rtz*0.34)
	mdvcAddCylinderBetween(b.iron, rackA, rackB, 0.016, 6)
	mdvcAddBeam(b.iron, mdvcV3(rnx*faceApothem-rtx*0.30, rackY+0.04, rnz*faceApothem-rtz*0.30), rackA, 0.022, 0.022)
	mdvcAddBeam(b.iron, mdvcV3(rnx*faceApothem+rtx*0.30, rackY+0.04, rnz*faceApothem+rtz*0.30), rackB, 0.022, 0.022)
	for s := -1; s <= 1; s++ {
		tOff := float64(s) * 0.20
		topPt := mdvcV3(rnx*rackDist+rtx*tOff, rackY, rnz*rackDist+rtz*tOff)
		tubeTop := topPt.add(mdvcV3(0, -0.10, 0))
		tubeBot := topPt.add(mdvcV3(0, -0.34, 0))
		// Hanging chain link + leather/oak scroll cylinder + aged brass end caps.
		mdvcAddCylinderBetween(b.iron, topPt, tubeTop, 0.008, 6)
		mdvcAddCylinderBetween(b.oak, tubeTop, tubeBot, 0.036, 10)
		mdvcAddCylinderBetween(b.copper, tubeTop.add(mdvcV3(0, 0.015, 0)), tubeTop.add(mdvcV3(0, -0.025, 0)), 0.041, 10)
		mdvcAddCylinderBetween(b.copper, tubeBot.add(mdvcV3(0, 0.025, 0)), tubeBot.add(mdvcV3(0, -0.015, 0)), 0.041, 10)
	}

	// Hanging forged iron lantern with warm glowing core on the +Z face bracket.
	lanX := 0.0
	lanZ := faceApothem + 0.44
	lanTopY := loftTopY - 0.16
	mdvcAddBeam(b.iron, mdvcV3(lanX, lanTopY, faceApothem-0.02), mdvcV3(lanX, lanTopY, lanZ), 0.036, 0.036)
	mdvcAddBeam(b.iron, mdvcV3(lanX, lanTopY-0.28, faceApothem-0.02), mdvcV3(lanX, lanTopY, lanZ-0.12), 0.028, 0.028)
	// Chain & iron lantern cage.
	mdvcAddCylinderBetween(b.iron, mdvcV3(lanX, lanTopY, lanZ), mdvcV3(lanX, lanTopY-0.18, lanZ), 0.010, 6)
	mdvcAddLantern(b, mdvcV3(lanX, lanTopY-0.36, lanZ))

	// Steep gothic hexagonal slate roof with dormer bird-entry lucarnes & iron finial.
	roofBaseY := loftTopY - 0.02
	roofTopY := 5.15
	roofBaseR := loftR + 0.34
	roofTiers := 4
	for i := 0; i < roofTiers; i++ {
		t0 := float64(i) / float64(roofTiers)
		t1 := float64(i+1) / float64(roofTiers)
		y0 := roofBaseY + (roofTopY-roofBaseY)*t0
		y1 := roofBaseY + (roofTopY-roofBaseY)*t1
		r0 := roofBaseR*(1-t0) + 0.06*(t0) + 0.04
		r1 := roofBaseR*(1-t1) + 0.06*(t1)
		mdvcAddCylinderY(b.slate, 0, y0, r0, r1, (y1-y0)+0.025, hex, false, true, i == roofTiers-1)
	}

	// Iron ridge ribs running up each hexagonal roof edge.
	for i := 0; i < hex; i++ {
		cAng := 2*math.Pi*float64(i)/float64(hex) + math.Pi/float64(hex)
		p0 := mdvcV3(math.Cos(cAng)*(roofBaseR+0.04), roofBaseY, math.Sin(cAng)*(roofBaseR+0.04))
		p1 := mdvcV3(math.Cos(cAng)*0.06, roofTopY, math.Sin(cAng)*0.06)
		mdvcAddBeam(b.iron, p0, p1, 0.035, 0.042)
	}

	// Three gabled dormer bird-entry lucarnes around the mid-roof.
	for i := 0; i < 3; i++ {
		dAng := float64(i)*(2*math.Pi/3.0) + math.Pi/3.0
		nx, nz := math.Cos(dAng), math.Sin(dAng)
		tx, tz := -nz, nx
		uAxis := mdvcV3(tx, 0, tz)
		vAxis := mdvcV3(0, 1, 0)
		wAxis := mdvcV3(nx, 0, nz)
		dPos := mdvcV3(nx*0.76, roofBaseY+0.44, nz*0.76)
		mdvcAddOrientedBox(b.oak, dPos, uAxis, vAxis, wAxis, 0.36, 0.34, 0.34)
		mdvcAddOrientedBox(b.recess, dPos.add(wAxis.mul(0.16)), uAxis, vAxis, wAxis, 0.22, 0.24, 0.04)
		// Pitched dormer gable roof plates (left & right slopes).
		lSlope := uAxis.mul(-0.72).add(vAxis.mul(0.69)).norm()
		rSlope := uAxis.mul(0.72).add(vAxis.mul(0.69)).norm()
		lNorm := uAxis.mul(-0.69).add(vAxis.mul(0.72)).norm()
		rNorm := uAxis.mul(0.69).add(vAxis.mul(0.72)).norm()
		mdvcAddOrientedBox(b.slate, dPos.add(uAxis.mul(-0.11)).add(vAxis.mul(0.24)).add(wAxis.mul(0.03)), lSlope, lNorm, wAxis, 0.30, 0.04, 0.44)
		mdvcAddOrientedBox(b.slate, dPos.add(uAxis.mul(0.11)).add(vAxis.mul(0.24)).add(wAxis.mul(0.03)), rSlope, rNorm, wAxis, 0.30, 0.04, 0.44)

		if cfg.birds && i == 0 {
			mdvcAddPerchedBird(b.bird, dPos.add(vAxis.mul(0.36)).add(wAxis.mul(0.14)), dAng+0.25, 0.14, true)
		}
	}

	// Forged iron gothic spike & raven-roost finial at roof peak.
	mdvcAddCylinderBetween(b.iron, mdvcV3(0, roofTopY-0.06, 0), mdvcV3(0, roofTopY+0.62, 0), 0.022, 8)
	mdvcAddEllipsoid(b.iron, mdvcV3(0, roofTopY+0.06, 0), mdvcV3(1, 0, 0), mdvcV3(0, 1, 0), mdvcV3(0, 0, 1), 0.08, 0.10, 0.08, 8, 6)
	mdvcAddCylinderBetween(b.iron, mdvcV3(-0.22, roofTopY+0.34, 0), mdvcV3(0.22, roofTopY+0.34, 0), 0.014, 6)
	if cfg.birds {
		mdvcAddPerchedBird(b.bird, mdvcV3(0.13, roofTopY+0.35, 0), 0.4, 0.135, true)
	}
}

func mdvcAddLantern(b *mdvcBuffers, center mdvcVec3) {
	// Top iron cap & bottom iron base.
	mdvcAddCylinderYAt(b.iron, center.x, center.y+0.11, center.z, 0.14, 0.03, 0.09, 6, false, true, true)
	mdvcAddCylinderYAt(b.iron, center.x, center.y-0.14, center.z, 0.06, 0.11, 0.05, 6, false, true, true)
	// Warm amber glowing glass core.
	mdvcAddCylinderYAt(b.lanternGlow, center.x, center.y-0.09, center.z, 0.085, 0.095, 0.20, 6, false, true, true)
	// Six vertical iron cage bars around the glass.
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		bx := center.x + math.Cos(ang)*0.105
		bz := center.z + math.Sin(ang)*0.105
		mdvcAddCylinderBetween(b.iron, mdvcV3(bx, center.y-0.10, bz), mdvcV3(bx, center.y+0.11, bz), 0.010, 6)
	}
}

// ============================================================================
// Shared Architectural & Sculptural Detail Helpers
// ============================================================================

func mdvcAddArchVoussoirs(s *mdvcSubmesh, center, u, v, w mdvcVec3, radius, thickness, depth float64, count int) {
	if count < 3 {
		count = 3
	}
	step := math.Pi / float64(count)
	segLen := radius*step*1.08 + 0.01
	for i := 0; i < count; i++ {
		ang := step * (float64(i) + 0.5)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.mul(ca).add(v.mul(sa)).norm()
		tangent := u.mul(-sa).add(v.mul(ca)).norm()
		pos := center.add(radial.mul(radius))
		mdvcAddOrientedBox(s, pos, tangent, radial, w, segLen, thickness, depth)
	}
}

func mdvcAddPerchedBird(s *mdvcSubmesh, feetPos mdvcVec3, yaw, scale float64, raven bool) {
	fwd := mdvcV3(math.Cos(yaw), 0, math.Sin(yaw)).norm()
	right := mdvcV3(-fwd.z, 0, fwd.x).norm()
	up := mdvcV3(0, 1, 0)

	// Two tiny legs gripping the perch.
	legH := 0.30 * scale
	for _, side := range []float64{-0.16, 0.16} {
		f := feetPos.add(right.mul(side * scale))
		t := f.add(up.mul(legH)).add(fwd.mul(0.05 * scale))
		mdvcAddCylinderBetween(s, f, t, 0.032*scale, 5)
	}

	// Body ellipsoid tilted slightly upward toward the chest.
	bodyTilt := fwd.mul(0.86).add(up.mul(0.51)).norm()
	bodyUp := up.mul(0.86).add(fwd.mul(-0.51)).norm()
	bodyCenter := feetPos.add(up.mul(0.58 * scale)).add(fwd.mul(0.06 * scale))
	bodyLen := 0.56 * scale
	bodyRad := 0.28 * scale
	if raven {
		bodyLen = 0.64 * scale
		bodyRad = 0.26 * scale
	}
	mdvcAddEllipsoid(s, bodyCenter, bodyTilt, bodyUp, right, bodyLen, bodyRad, bodyRad*0.92, 8, 6)

	// Folded wings hugging the torso sides.
	for _, side := range []float64{-1, 1} {
		wCenter := bodyCenter.add(right.mul(side * bodyRad * 0.78)).add(bodyTilt.mul(-0.08 * scale))
		mdvcAddEllipsoid(s, wCenter, bodyTilt, bodyUp, right, bodyLen*0.78, bodyRad*0.58, bodyRad*0.26, 6, 5)
	}

	// Head & beak.
	headCenter := bodyCenter.add(fwd.mul(0.42 * scale)).add(up.mul(0.40 * scale))
	headR := 0.19 * scale
	mdvcAddEllipsoid(s, headCenter, fwd, up, right, headR*1.08, headR, headR*0.95, 8, 6)

	beakLen := 0.18 * scale
	if raven {
		beakLen = 0.28 * scale
	}
	beakBase := headCenter.add(fwd.mul(headR * 0.85))
	beakTip := beakBase.add(fwd.mul(beakLen)).add(up.mul(-0.04 * scale))
	mdvcAddConeBetween(s, beakBase, beakTip, 0.068*scale, 0.012*scale, 6)

	// Fanned tail feathers extending downward and back.
	tailDir := fwd.mul(-0.84).add(up.mul(-0.54)).norm()
	tailUp := up.mul(0.84).add(fwd.mul(-0.54)).norm()
	tailLen := 0.55 * scale
	if raven {
		tailLen = 0.68 * scale
	}
	tailCenter := bodyCenter.add(tailDir.mul(bodyLen*0.78 + tailLen*0.35))
	mdvcAddOrientedBox(s, tailCenter, tailDir, tailUp, right, tailLen, 0.045*scale, 0.22*scale)
}

// ============================================================================
// Geometry Builder & Math Primitives
// ============================================================================

type mdvcVec3 struct {
	x, y, z float64
}

func mdvcV3(x, y, z float64) mdvcVec3 {
	return mdvcVec3{x: x, y: y, z: z}
}

func (a mdvcVec3) add(b mdvcVec3) mdvcVec3 {
	return mdvcVec3{x: a.x + b.x, y: a.y + b.y, z: a.z + b.z}
}

func (a mdvcVec3) sub(b mdvcVec3) mdvcVec3 {
	return mdvcVec3{x: a.x - b.x, y: a.y - b.y, z: a.z - b.z}
}

func (a mdvcVec3) mul(s float64) mdvcVec3 {
	return mdvcVec3{x: a.x * s, y: a.y * s, z: a.z * s}
}

func (a mdvcVec3) dot(b mdvcVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func (a mdvcVec3) cross(b mdvcVec3) mdvcVec3 {
	return mdvcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func (a mdvcVec3) len() float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func (a mdvcVec3) norm() mdvcVec3 {
	l := a.len()
	if l < 1e-12 {
		return mdvcVec3{x: 0, y: 1, z: 0}
	}
	return mdvcVec3{x: a.x / l, y: a.y / l, z: a.z / l}
}

func mdvcOrthoBasis(axis mdvcVec3) (u, v, w mdvcVec3) {
	w = axis.norm()
	ref := mdvcV3(0, 1, 0)
	if math.Abs(w.dot(ref)) > 0.92 {
		ref = mdvcV3(1, 0, 0)
	}
	u = ref.cross(w).norm()
	v = w.cross(u).norm()
	return u, v, w
}

type mdvcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mdvcSubmesh) addVert(pos, n mdvcVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(pos.x), Y: float32(pos.y), Z: float32(pos.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mdvcSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mdvcSubmesh) addQuad(p0, p1, p2, p3, n mdvcVec3, uScale, vScale float64) {
	nn := n.norm()
	i0 := s.addVert(p0, nn, 0, 0)
	i1 := s.addVert(p1, nn, uScale, 0)
	i2 := s.addVert(p2, nn, uScale, vScale)
	i3 := s.addVert(p3, nn, 0, vScale)
	if p1.sub(p0).cross(p2.sub(p0)).dot(nn) >= 0 {
		s.addTri(i0, i1, i2)
		s.addTri(i0, i2, i3)
	} else {
		s.addTri(i0, i2, i1)
		s.addTri(i0, i3, i2)
	}
}

func mdvcAddBox(s *mdvcSubmesh, center mdvcVec3, sx, sy, sz float64) {
	mdvcAddOrientedBox(s, center, mdvcV3(1, 0, 0), mdvcV3(0, 1, 0), mdvcV3(0, 0, 1), sx, sy, sz)
}

func mdvcAddOrientedBox(s *mdvcSubmesh, center, u, v, w mdvcVec3, su, sv, sw float64) {
	un := u.norm()
	vn := v.norm()
	wn := w.norm()
	hu, hv, hw := su*0.5, sv*0.5, sw*0.5

	c := func(du, dv, dw float64) mdvcVec3 {
		return center.add(un.mul(du)).add(vn.mul(dv)).add(wn.mul(dw))
	}

	// +W face
	s.addQuad(c(-hu, -hv, hw), c(hu, -hv, hw), c(hu, hv, hw), c(-hu, hv, hw), wn, su, sv)
	// -W face
	s.addQuad(c(hu, -hv, -hw), c(-hu, -hv, -hw), c(-hu, hv, -hw), c(hu, hv, -hw), wn.mul(-1), su, sv)
	// +U face
	s.addQuad(c(hu, -hv, hw), c(hu, -hv, -hw), c(hu, hv, -hw), c(hu, hv, hw), un, sw, sv)
	// -U face
	s.addQuad(c(-hu, -hv, -hw), c(-hu, -hv, hw), c(-hu, hv, hw), c(-hu, hv, -hw), un.mul(-1), sw, sv)
	// +V face
	s.addQuad(c(-hu, hv, hw), c(hu, hv, hw), c(hu, hv, -hw), c(-hu, hv, -hw), vn, su, sw)
	// -V face
	s.addQuad(c(-hu, -hv, -hw), c(hu, -hv, -hw), c(hu, -hv, hw), c(-hu, -hv, hw), vn.mul(-1), su, sw)
}

func mdvcAddBeam(s *mdvcSubmesh, a, b mdvcVec3, width, thickness float64) {
	diff := b.sub(a)
	length := diff.len()
	if length < 1e-6 {
		return
	}
	u, v, w := mdvcOrthoBasis(diff)
	center := a.add(b).mul(0.5)
	mdvcAddOrientedBox(s, center, u, v, w, width, thickness, length)
}

func mdvcAddCylinderY(s *mdvcSubmesh, cx, y0, rBot, rTop, height float64, segs int, smooth, capBot, capTop bool) {
	mdvcAddCylinderYAt(s, cx, y0, 0, rBot, rTop, height, segs, smooth, capBot, capTop)
}

func mdvcAddCylinderYAt(s *mdvcSubmesh, cx, y0, cz, rBot, rTop, height float64, segs int, smooth, capBot, capTop bool) {
	if segs < 3 || height <= 1e-6 {
		return
	}
	y1 := y0 + height
	slopeY := (rBot - rTop) / height

	if smooth {
		baseIdx := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := 2 * math.Pi * t
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mdvcV3(ca, slopeY, sa).norm()
			pBot := mdvcV3(cx+ca*rBot, y0, cz+sa*rBot)
			pTop := mdvcV3(cx+ca*rTop, y1, cz+sa*rTop)
			s.addVert(pBot, n, t*2.0, 0)
			s.addVert(pTop, n, t*2.0, height)
		}
		for i := 0; i < segs; i++ {
			i0 := baseIdx + uint32(i*2)
			i1 := i0 + 1
			i2 := i0 + 2
			i3 := i0 + 3
			s.addTri(i0, i1, i3)
			s.addTri(i0, i3, i2)
		}
	} else {
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			am := 0.5 * (a0 + a1)
			n := mdvcV3(math.Cos(am), slopeY, math.Sin(am)).norm()
			p0 := mdvcV3(cx+math.Cos(a0)*rBot, y0, cz+math.Sin(a0)*rBot)
			p1 := mdvcV3(cx+math.Cos(a1)*rBot, y0, cz+math.Sin(a1)*rBot)
			p2 := mdvcV3(cx+math.Cos(a1)*rTop, y1, cz+math.Sin(a1)*rTop)
			p3 := mdvcV3(cx+math.Cos(a0)*rTop, y1, cz+math.Sin(a0)*rTop)
			segW := 2 * math.Pi * 0.5 * (rBot + rTop) / float64(segs)
			s.addQuad(p0, p1, p2, p3, n, segW, height)
		}
	}

	if capBot && rBot > 1e-6 {
		nBot := mdvcV3(0, -1, 0)
		cIdx := s.addVert(mdvcV3(cx, y0, cz), nBot, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mdvcV3(cx+ca*rBot, y0, cz+sa*rBot), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}

	if capTop && rTop > 1e-6 {
		nTop := mdvcV3(0, 1, 0)
		cIdx := s.addVert(mdvcV3(cx, y1, cz), nTop, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mdvcV3(cx+ca*rTop, y1, cz+sa*rTop), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

func mdvcAddCylinderBetween(s *mdvcSubmesh, a, b mdvcVec3, radius float64, segs int) {
	mdvcAddConeBetween(s, a, b, radius, radius, segs)
}

func mdvcAddConeBetween(s *mdvcSubmesh, a, b mdvcVec3, rA, rB float64, segs int) {
	diff := b.sub(a)
	length := diff.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, w := mdvcOrthoBasis(diff)
	slope := (rA - rB) / length
	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2 * math.Pi * t
		radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		n := radial.add(w.mul(slope)).norm()
		s.addVert(a.add(radial.mul(rA)), n, t, 0)
		s.addVert(b.add(radial.mul(rB)), n, t, length)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTri(i0, i2, i3)
		s.addTri(i0, i3, i1)
	}
	if rA > 1e-6 {
		nA := w.mul(-1)
		cA := s.addVert(a, nA, 0.5, 0.5)
		rStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.mul(ca).add(v.mul(sa))
			s.addVert(a.add(radial.mul(rA)), nA, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cA, rStart+uint32(i+1), rStart+uint32(i))
		}
	}
	if rB > 1e-6 {
		cB := s.addVert(b, w, 0.5, 0.5)
		rStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.mul(ca).add(v.mul(sa))
			s.addVert(b.add(radial.mul(rB)), w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cB, rStart+uint32(i), rStart+uint32(i+1))
		}
	}
}

func mdvcAddTorus(s *mdvcSubmesh, center, axis mdvcVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 4 {
		majorSegs = 4
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	u, v, w := mdvcOrthoBasis(axis)
	baseIdx := uint32(len(s.positions))
	stride := uint32(minorSegs + 1)

	for i := 0; i <= majorSegs; i++ {
		tf := float64(i) / float64(majorSegs)
		a := 2 * math.Pi * tf
		radial := u.mul(math.Cos(a)).add(v.mul(math.Sin(a)))
		ringCenter := center.add(radial.mul(majorR))
		for j := 0; j <= minorSegs; j++ {
			b := 2 * math.Pi * float64(j) / float64(minorSegs)
			cb, sb := math.Cos(b), math.Sin(b)
			n := radial.mul(cb).add(w.mul(sb)).norm()
			pos := ringCenter.add(n.mul(minorR))
			s.addVert(pos, n, tf*2.0, float64(j)/float64(minorSegs))
		}
	}
	for i := 0; i < majorSegs; i++ {
		row0 := baseIdx + uint32(i)*stride
		row1 := row0 + stride
		for j := 0; j < minorSegs; j++ {
			i0 := row0 + uint32(j)
			i1 := i0 + 1
			i2 := row1 + uint32(j)
			i3 := i2 + 1
			s.addTri(i0, i2, i3)
			s.addTri(i0, i3, i1)
		}
	}
}

func mdvcAddEllipsoid(s *mdvcSubmesh, center, u, v, w mdvcVec3, ru, rv, rw float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	un, vn, wn := u.norm(), v.norm(), w.norm()
	baseIdx := uint32(len(s.positions))
	stride := uint32(slices + 1)

	for st := 0; st <= stacks; st++ {
		vf := float64(st) / float64(stacks)
		phi := math.Pi * vf
		sp, cp := math.Sin(phi), math.Cos(phi)
		for sl := 0; sl <= slices; sl++ {
			uf := float64(sl) / float64(slices)
			theta := 2 * math.Pi * uf
			du, dv, dw := sp*math.Cos(theta), cp, sp*math.Sin(theta)
			pos := center.add(un.mul(du * ru)).add(vn.mul(dv * rv)).add(wn.mul(dw * rw))
			n := un.mul(du / math.Max(ru, 1e-6)).add(vn.mul(dv / math.Max(rv, 1e-6))).add(wn.mul(dw / math.Max(rw, 1e-6))).norm()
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

func mdvcGroundAndFit(subs []*mdvcSubmesh, targetW, targetD, targetH float64) {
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
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nn := mdvcV3(float64(n.X)*invX, float64(n.Y)*invY, float64(n.Z)*invZ).norm()
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}
}

// ============================================================================
// Deterministic PRNG & Utilities
// ============================================================================

type mdvcRNG struct {
	state uint64
}

func mdvcNewRNG(seed int64) *mdvcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdvcRNG{state: s}
}

func (r *mdvcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdvcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mdvcSRGB(r, g, b uint8) [3]float32 {
	return [3]float32{
		float32(mdvcSRGBToLinear(float64(r) / 255.0)),
		float32(mdvcSRGBToLinear(float64(g) / 255.0)),
		float32(mdvcSRGBToLinear(float64(b) / 255.0)),
	}
}

func mdvcSRGBToLinear(c float64) float64 {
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

func mdvcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdvcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdvcCleanZero(v[0]), mdvcCleanZero(v[1]), mdvcCleanZero(v[2])}
}

func mdvcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdvcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdovecote-*.tmp")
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
