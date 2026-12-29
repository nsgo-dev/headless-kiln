package meshdu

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mdgcDefaultStyle  = "medieval"
	mdgcDefaultWidth  = 3.2
	mdgcDefaultDepth  = 3.0
	mdgcDefaultHeight = 3.0
	mdgcDefaultOpen   = 0.0
	mdgcDefaultSeed   = int64(1)
)

var MeshdungeoncellCommand = &clikit.Command{
	Name:    "meshdungeoncell",
	Summary: "Generate procedural medieval stone dungeon cell, hanging iron gibbet cage, and sci-fi detention cell GLBs",
	Define:  mdgcDefine,
}

type mdgcResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdgcOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	open   float64
	seed   int64
}

type mdgcReport struct {
	style     string
	width     float64
	depth     float64
	height    float64
	open      float64
	seed      int64
	vertices  int
	triangles int
	submeshes int
	boundsMin [3]float64
	boundsMax [3]float64
}

func mdgcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdgcDefaultStyle, "cell `style`: medieval, cage, or scifi")
	fs.Float64Var(&width, "width", mdgcDefaultWidth, "cell `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mdgcDefaultDepth, "cell `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mdgcDefaultHeight, "cell `height` in meters (> 0)")
	fs.Float64Var(&open, "open", mdgcDefaultOpen, "door `open` fraction in [0, 1]")
	fs.Int64Var(&seed, "seed", mdgcDefaultSeed, "deterministic PRNG `seed` for stone and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dungeoncell takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dungeoncell needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "medieval", "cage", "scifi":
		default:
			return clikit.Usagef("-style must be medieval, cage, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mdgcOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			open:   open,
			seed:   seed,
		}

		built, rep, err := mdgcBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh dungeoncell: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh dungeoncell: mkdir: %w", err)
		}
		if err := mdgcWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh dungeoncell: write %s: %w", outPath, err)
		}

		doc := mdgcResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshdungeoncell"},
			Output:    outPath,
			Style:     rep.style,
			Width:     rep.width,
			Depth:     rep.depth,
			Height:    rep.height,
			Open:      rep.open,
			Seed:      rep.seed,
			Vertices:  rep.vertices,
			Triangles: rep.triangles,
			Submeshes: rep.submeshes,
			BoundsMin: rep.boundsMin,
			BoundsMax: rep.boundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Open, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mdgcMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdgcMeshSet struct {
	stone         *mdgcMesh
	mortar        *mdgcMesh
	forgedIron    *mdgcMesh
	rustedIron    *mdgcMesh
	agedOak       *mdgcMesh
	strawLinen    *mdgcMesh
	torchFlame    *mdgcMesh
	titanium      *mdgcMesh
	darkComposite *mdgcMesh
	synthPad      *mdgcMesh
	laserBar      *mdgcMesh
	securityLight *mdgcMesh
	statusAmber   *mdgcMesh
}

func mdgcNewMeshSet() *mdgcMeshSet {
	return &mdgcMeshSet{
		stone:         &mdgcMesh{},
		mortar:        &mdgcMesh{},
		forgedIron:    &mdgcMesh{},
		rustedIron:    &mdgcMesh{},
		agedOak:       &mdgcMesh{},
		strawLinen:    &mdgcMesh{},
		torchFlame:    &mdgcMesh{},
		titanium:      &mdgcMesh{},
		darkComposite: &mdgcMesh{},
		synthPad:      &mdgcMesh{},
		laserBar:      &mdgcMesh{},
		securityLight: &mdgcMesh{},
		statusAmber:   &mdgcMesh{},
	}
}

type mdgcPartEntry struct {
	sub *mdgcMesh
	mat scenemodel.Material
}

func mdgcBuild(opts mdgcOptions) (*scenemodel.Built, mdgcReport, error) {
	ms := mdgcNewMeshSet()
	rng := mdgcNewRNG(opts.seed)

	switch opts.style {
	case "medieval":
		mdgcBuildMedieval(ms, opts, rng)
	case "cage":
		mdgcBuildCage(ms, opts, rng)
	case "scifi":
		mdgcBuildSciFi(ms, opts, rng)
	default:
		return nil, mdgcReport{}, fmt.Errorf("gen mesh dungeoncell: unknown style %q", opts.style)
	}

	entries := []mdgcPartEntry{
		{
			sub: ms.stone,
			mat: scenemodel.Material{
				Name:      "dungeon_stone",
				BaseColor: mdgcHexVec4(0x63, 0x60, 0x5a, 1.0),
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.mortar,
			mat: scenemodel.Material{
				Name:      "dungeon_mortar",
				BaseColor: mdgcHexVec4(0x3a, 0x38, 0x34, 1.0),
				Roughness: 0.94,
				Metallic:  0.00,
			},
		},
		{
			sub: ms.forgedIron,
			mat: scenemodel.Material{
				Name:      "forged_iron",
				BaseColor: mdgcHexVec4(0x2d, 0x30, 0x34, 1.0),
				Roughness: 0.48,
				Metallic:  0.86,
			},
		},
		{
			sub: ms.rustedIron,
			mat: scenemodel.Material{
				Name:      "rusted_iron",
				BaseColor: mdgcHexVec4(0x5a, 0x39, 0x2a, 1.0),
				Roughness: 0.72,
				Metallic:  0.62,
			},
		},
		{
			sub: ms.agedOak,
			mat: scenemodel.Material{
				Name:      "aged_oak",
				BaseColor: mdgcHexVec4(0x5e, 0x42, 0x2b, 1.0),
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.strawLinen,
			mat: scenemodel.Material{
				Name:      "straw_linen",
				BaseColor: mdgcHexVec4(0xb5, 0x9c, 0x62, 1.0),
				Roughness: 0.90,
				Metallic:  0.00,
			},
		},
		{
			sub: ms.torchFlame,
			mat: scenemodel.Material{
				Name:      "torch_flame",
				BaseColor: mdgcHexVec4(0xff, 0x9b, 0x2e, 1.0),
				Emissive:  math3d.Vec3{X: 2.6, Y: 1.15, Z: 0.22},
				Roughness: 0.20,
				Metallic:  0.00,
			},
		},
		{
			sub: ms.titanium,
			mat: scenemodel.Material{
				Name:      "brushed_titanium",
				BaseColor: mdgcHexVec4(0x8c, 0x96, 0xa2, 1.0),
				Roughness: 0.34,
				Metallic:  0.82,
			},
		},
		{
			sub: ms.darkComposite,
			mat: scenemodel.Material{
				Name:      "dark_composite",
				BaseColor: mdgcHexVec4(0x2b, 0x31, 0x3a, 1.0),
				Roughness: 0.58,
				Metallic:  0.28,
			},
		},
		{
			sub: ms.synthPad,
			mat: scenemodel.Material{
				Name:      "synth_pad",
				BaseColor: mdgcHexVec4(0x3a, 0x44, 0x52, 1.0),
				Roughness: 0.74,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.laserBar,
			mat: scenemodel.Material{
				Name:        "laser_bar",
				BaseColor:   mdgcHexVec4(0x28, 0xe4, 0xff, 0.58),
				Emissive:    math3d.Vec3{X: 0.25, Y: 1.95, Z: 2.60},
				Roughness:   0.12,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: ms.securityLight,
			mat: scenemodel.Material{
				Name:      "security_light",
				BaseColor: mdgcHexVec4(0xd8, 0xf3, 0xff, 1.0),
				Emissive:  math3d.Vec3{X: 1.65, Y: 2.05, Z: 2.35},
				Roughness: 0.15,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.statusAmber,
			mat: scenemodel.Material{
				Name:      "status_amber",
				BaseColor: mdgcHexVec4(0xff, 0xa8, 0x24, 1.0),
				Emissive:  math3d.Vec3{X: 2.20, Y: 1.10, Z: 0.12},
				Roughness: 0.22,
				Metallic:  0.10,
			},
		},
	}

	// Ground the assembled mesh cleanly on y = 0.
	minY := math.Inf(1)
	for _, e := range entries {
		for _, p := range e.sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		dy := float32(-minY)
		for _, e := range entries {
			for i := range e.sub.positions {
				e.sub.positions[i].Y += dy
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "dungeon_cell_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mdgcReport{}, fmt.Errorf("gen mesh dungeoncell: build scene graph: %w", err)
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

	rep := mdgcReport{
		style:     opts.style,
		width:     opts.width,
		depth:     opts.depth,
		height:    opts.height,
		open:      opts.open,
		seed:      opts.seed,
		vertices:  totalVerts,
		triangles: totalTris,
		submeshes: len(parts),
		boundsMin: mdgcCleanVec3(bMin),
		boundsMax: mdgcCleanVec3(bMax),
	}
	return built, rep, nil
}

// ============================================================================
// Style 1: Medieval Vaulted Stone Dungeon Prison Cell
// ============================================================================

func mdgcBuildMedieval(ms *mdgcMeshSet, opts mdgcOptions, rng *mdgcRNG) {
	W, D, H := opts.width, opts.depth, opts.height
	wallT := math.Max(0.18, math.Min(0.32, W*0.085))
	floorH := 0.08
	innerW := math.Max(0.8, W-2*wallT)
	innerD := math.Max(0.8, D-wallT)
	springY := floorH + (H-floorH)*0.66
	vaultRise := math.Max(0.25, H-springY-wallT*0.45)

	// 1. Mortar floor slab & rough flagstones.
	ms.mortar.addBox(0, floorH*0.5, 0, W, floorH, D)
	tileCols := mdgcMaxInt(4, int(math.Round(innerW/0.46)))
	tileRows := mdgcMaxInt(4, int(math.Round(innerD/0.46)))
	tileW := innerW / float64(tileCols)
	tileD := innerD / float64(tileRows)
	for r := 0; r < tileRows; r++ {
		for c := 0; c < tileCols; c++ {
			cx := -innerW*0.5 + (float64(c)+0.5)*tileW
			cz := -D*0.5 + wallT + (float64(r)+0.5)*tileD
			// Leave small gap for floor drain near front center.
			if r == tileRows-2 && c == tileCols/2 {
				continue
			}
			jitH := (rng.float64() - 0.5) * 0.012
			jitX := (rng.float64() - 0.5) * 0.012
			jitZ := (rng.float64() - 0.5) * 0.012
			sh := 0.045 + jitH
			ms.stone.addBox(cx+jitX, floorH+sh*0.5-0.01, cz+jitZ, tileW-0.022, sh, tileD-0.022)
		}
	}

	// Floor drainage grate inset.
	drainX := -innerW*0.5 + (float64(tileCols/2)+0.5)*tileW
	drainZ := -D*0.5 + wallT + (float64(tileRows-2)+0.5)*tileD
	drainW := tileW * 0.92
	drainD := tileD * 0.92
	ms.forgedIron.addBox(drainX, floorH+0.015, drainZ-drainD*0.46, drainW, 0.03, 0.03)
	ms.forgedIron.addBox(drainX, floorH+0.015, drainZ+drainD*0.46, drainW, 0.03, 0.03)
	ms.forgedIron.addBox(drainX-drainW*0.46, floorH+0.015, drainZ, 0.03, 0.03, drainD)
	ms.forgedIron.addBox(drainX+drainW*0.46, floorH+0.015, drainZ, 0.03, 0.03, drainD)
	for i := 0; i < 4; i++ {
		gx := drainX - drainW*0.32 + float64(i)*drainW*0.64/3.0
		ms.rustedIron.addBox(gx, floorH+0.016, drainZ, 0.018, 0.02, drainD*0.88)
	}

	// 2. Mortar wall cores + coursed ashlar stone blocks on Back, Left, Right walls.
	wallH := springY - floorH
	backZ := -D*0.5 + wallT*0.5
	leftX := -W*0.5 + wallT*0.5
	rightX := W*0.5 - wallT*0.5

	// Backing mortar planes to prevent light leaks between blocks.
	ms.mortar.addBox(0, floorH+wallH*0.5, backZ-0.01, W-0.02, wallH, wallT*0.85)
	ms.mortar.addBox(leftX-0.01, floorH+wallH*0.5, 0, wallT*0.85, wallH, D-0.02)
	ms.mortar.addBox(rightX+0.01, floorH+wallH*0.5, 0, wallT*0.85, wallH, D-0.02)

	courses := mdgcMaxInt(5, int(math.Round(wallH/0.28)))
	courseH := wallH / float64(courses)
	// High ventilation window opening on back wall (top 2 courses, middle).
	winW := math.Min(0.62, innerW*0.24)
	winMinY := floorH + wallH - courseH*2.2
	winMaxY := floorH + wallH - courseH*0.35

	// Back wall ashlar blocks.
	backCols := mdgcMaxInt(5, int(math.Round(W/0.48)))
	for row := 0; row < courses; row++ {
		cy := floorH + (float64(row)+0.5)*courseH
		stagger := 0.0
		if row%2 == 1 {
			stagger = 0.5
		}
		bw := W / float64(backCols)
		for col := 0; col <= backCols; col++ {
			x0 := -W*0.5 + (float64(col)-stagger)*bw
			x1 := x0 + bw
			if x0 < -W*0.5 {
				x0 = -W * 0.5
			}
			if x1 > W*0.5 {
				x1 = W * 0.5
			}
			if x1-x0 < 0.08 {
				continue
			}
			cx := (x0 + x1) * 0.5
			// Skip blocks overlapping the high ventilation slit.
			if cy > winMinY && cy < winMaxY && math.Abs(cx) < winW*0.55 {
				continue
			}
			protrude := (rng.float64() - 0.5) * 0.028
			ms.stone.addBox(cx, cy, backZ+protrude*0.5, (x1-x0)-0.016, courseH-0.014, wallT+math.Abs(protrude))
		}
	}

	// Ventilation slit stone sill/lintel & iron bars.
	ms.stone.addBox(0, winMinY, backZ+0.02, winW+0.14, 0.06, wallT+0.06)
	ms.stone.addBox(0, winMaxY, backZ+0.02, winW+0.14, 0.06, wallT+0.06)
	for i := -1; i <= 1; i++ {
		bx := float64(i) * (winW * 0.28)
		ms.forgedIron.addCylinder(bx, winMinY+0.02, backZ+0.02, bx, winMaxY-0.02, backZ+0.02, 0.014, 8)
	}

	// Left and right wall ashlar blocks.
	sideCols := mdgcMaxInt(5, int(math.Round(D/0.48)))
	for _, side := range []float64{-1, 1} {
		wx := side * (W*0.5 - wallT*0.5)
		for row := 0; row < courses; row++ {
			cy := floorH + (float64(row)+0.5)*courseH
			stagger := 0.0
			if row%2 == 1 {
				stagger = 0.5
			}
			bd := D / float64(sideCols)
			for col := 0; col <= sideCols; col++ {
				z0 := -D*0.5 + (float64(col)-stagger)*bd
				z1 := z0 + bd
				if z0 < -D*0.5 {
					z0 = -D * 0.5
				}
				if z1 > D*0.5 {
					z1 = D * 0.5
				}
				if z1-z0 < 0.08 {
					continue
				}
				cz := (z0 + z1) * 0.5
				protrude := (rng.float64() - 0.5) * 0.026
				ms.stone.addBox(wx-side*protrude*0.5, cy, cz, wallT+math.Abs(protrude), courseH-0.014, (z1-z0)-0.016)
			}
		}
	}

	// Front flanking stone piers & threshold.
	pierW := wallT * 1.15
	frontZ := D*0.5 - wallT*0.45
	ms.stone.addBox(-W*0.5+pierW*0.5, floorH+wallH*0.5, frontZ, pierW, wallH, wallT*1.1)
	ms.stone.addBox(W*0.5-pierW*0.5, floorH+wallH*0.5, frontZ, pierW, wallH, wallT*1.1)
	ms.stone.addBox(0, floorH+0.03, frontZ, innerW+0.04, 0.06, wallT*0.95)

	// 3. Barrel-vaulted stone ceiling + transverse arch ribs + front keystone.
	vaultSegs := 14
	vaultRx := innerW * 0.5
	vaultThick := wallT * 0.65
	for i := 0; i < vaultSegs; i++ {
		t0 := math.Pi * float64(i) / float64(vaultSegs)
		t1 := math.Pi * float64(i+1) / float64(vaultSegs)
		tm := (t0 + t1) * 0.5
		cx := -math.Cos(tm) * (vaultRx + vaultThick*0.4)
		cy := springY + math.Sin(tm)*(vaultRise+vaultThick*0.35)
		segLen := math.Hypot(
			(math.Cos(t1)-math.Cos(t0))*(vaultRx+vaultThick*0.4),
			(math.Sin(t1)-math.Sin(t0))*(vaultRise+vaultThick*0.35),
		)
		ang := math.Atan2(
			(math.Sin(t1)-math.Sin(t0))*vaultRise,
			-(math.Cos(t1)-math.Cos(t0))*vaultRx,
		)
		ms.stone.addRotatedBoxZ(cx, cy, 0, segLen+0.03, vaultThick, D, ang)
	}

	// Back lunette tympanum closing the back of the barrel vault.
	lunetteSlices := 8
	for i := 0; i < lunetteSlices; i++ {
		f0 := float64(i) / float64(lunetteSlices)
		f1 := float64(i+1) / float64(lunetteSlices)
		fm := (f0 + f1) * 0.5
		ly := springY + fm*vaultRise
		halfSpan := vaultRx * math.Sqrt(math.Max(0, 1.0-fm*fm))
		if halfSpan > 0.06 {
			ms.stone.addBox(0, ly, backZ, halfSpan*2+0.08, (vaultRise/float64(lunetteSlices))+0.03, wallT*0.92)
		}
	}

	// Transverse stone vault ribs (front, middle, back).
	ribZs := []float64{-D*0.5 + wallT*0.8, 0, frontZ}
	for _, rz := range ribZs {
		for i := 0; i < vaultSegs; i++ {
			t0 := math.Pi * float64(i) / float64(vaultSegs)
			t1 := math.Pi * float64(i+1) / float64(vaultSegs)
			tm := (t0 + t1) * 0.5
			cx := -math.Cos(tm) * (vaultRx - 0.02)
			cy := springY + math.Sin(tm)*(vaultRise-0.02)
			segLen := math.Hypot(
				(math.Cos(t1)-math.Cos(t0))*vaultRx,
				(math.Sin(t1)-math.Sin(t0))*vaultRise,
			)
			ang := math.Atan2(
				(math.Sin(t1)-math.Sin(t0))*vaultRise,
				-(math.Cos(t1)-math.Cos(t0))*vaultRx,
			)
			ms.stone.addRotatedBoxZ(cx, cy, rz, segLen+0.02, 0.14, 0.18, ang)
		}
	}
	// Carved keystone at front arch apex.
	ms.stone.addBox(0, springY+vaultRise+0.01, frontZ+0.02, 0.22, 0.28, 0.24)

	// 4. Front Wrought-Iron Barred Wall & Hinged Barred Door.
	grilleZ := frontZ
	grilleBot := floorH + 0.06
	grilleTop := springY - 0.02
	grilleH := grilleTop - grilleBot
	openW := W - 2*pierW
	doorW := math.Max(0.72, math.Min(1.12, openW*0.40))
	doorLeftX := -doorW * 0.5
	doorRightX := doorW * 0.5
	doorH := math.Min(grilleH-0.06, math.Max(1.65, grilleH*0.92))
	doorTopY := grilleBot + doorH

	// Main fixed iron perimeter frame & transom bars.
	ms.forgedIron.addBox(0, grilleBot+0.025, grilleZ, openW, 0.05, 0.06)
	ms.forgedIron.addBox(0, grilleTop-0.025, grilleZ, openW, 0.05, 0.06)
	ms.forgedIron.addBox(doorLeftX-0.03, grilleBot+grilleH*0.5, grilleZ, 0.06, grilleH, 0.065)
	ms.forgedIron.addBox(doorRightX+0.03, grilleBot+grilleH*0.5, grilleZ, 0.06, grilleH, 0.065)
	ms.forgedIron.addBox(0, doorTopY+0.025, grilleZ, doorW+0.12, 0.05, 0.06)

	// Fixed side grilles (left and right of doorway) + horizontal flat bars.
	barSpacing := 0.125
	leftSpanStart := -openW*0.5 + 0.06
	leftSpanEnd := doorLeftX - 0.07
	if leftSpanEnd > leftSpanStart {
		midX := (leftSpanStart + leftSpanEnd) * 0.5
		spanW := leftSpanEnd - leftSpanStart + 0.04
		ms.forgedIron.addBox(midX, grilleBot+grilleH*0.33, grilleZ, spanW, 0.042, 0.048)
		ms.forgedIron.addBox(midX, grilleBot+grilleH*0.67, grilleZ, spanW, 0.042, 0.048)
		nBars := mdgcMaxInt(2, int(math.Round((leftSpanEnd-leftSpanStart)/barSpacing)))
		for i := 0; i <= nBars; i++ {
			bx := mdgcLerp(leftSpanStart, leftSpanEnd, float64(i)/float64(nBars))
			ms.forgedIron.addCylinder(bx, grilleBot+0.03, grilleZ, bx, grilleTop-0.03, grilleZ, 0.015, 8)
		}
	}
	rightSpanStart := doorRightX + 0.07
	rightSpanEnd := openW*0.5 - 0.06
	if rightSpanEnd > rightSpanStart {
		midX := (rightSpanStart + rightSpanEnd) * 0.5
		spanW := rightSpanEnd - rightSpanStart + 0.04
		ms.forgedIron.addBox(midX, grilleBot+grilleH*0.33, grilleZ, spanW, 0.042, 0.048)
		ms.forgedIron.addBox(midX, grilleBot+grilleH*0.67, grilleZ, spanW, 0.042, 0.048)
		nBars := mdgcMaxInt(2, int(math.Round((rightSpanEnd-rightSpanStart)/barSpacing)))
		for i := 0; i <= nBars; i++ {
			bx := mdgcLerp(rightSpanStart, rightSpanEnd, float64(i)/float64(nBars))
			ms.forgedIron.addCylinder(bx, grilleBot+0.03, grilleZ, bx, grilleTop-0.03, grilleZ, 0.015, 8)
		}
	}

	// Lunette iron bars above the front header bar filling the arch opening.
	archBars := mdgcMaxInt(5, int(math.Round(openW/0.22)))
	for i := 1; i < archBars; i++ {
		bx := -openW*0.5 + float64(i)*openW/float64(archBars)
		u := bx / vaultRx
		if math.Abs(u) >= 0.96 {
			continue
		}
		topY := springY + vaultRise*math.Sqrt(1.0-u*u) - 0.04
		if topY > grilleTop+0.04 {
			ms.forgedIron.addCylinder(bx, grilleTop, grilleZ, bx, topY, grilleZ, 0.013, 8)
		}
	}

	// Hinged Barred Cell Door (pivots outward around left jamb hinge).
	hingeX := doorLeftX
	hingeZ := grilleZ
	doorAngle := -opts.open * (105.0 * math.Pi / 180.0) // Swings outward toward +Z
	doorXf := mdgcPivotY{px: hingeX, pz: hingeZ, angle: doorAngle}

	// Door outer rails & stiles in local coords (x in [0, doorW], z = 0).
	doorXf.addBox(ms.forgedIron, 0.025, grilleBot+doorH*0.5, 0, 0.045, doorH-0.02, 0.048)
	doorXf.addBox(ms.forgedIron, doorW-0.025, grilleBot+doorH*0.5, 0, 0.045, doorH-0.02, 0.048)
	doorXf.addBox(ms.forgedIron, doorW*0.5, grilleBot+0.04, 0, doorW, 0.05, 0.048)
	doorXf.addBox(ms.forgedIron, doorW*0.5, doorTopY-0.04, 0, doorW, 0.05, 0.048)
	doorXf.addBox(ms.forgedIron, doorW*0.5, grilleBot+doorH*0.5, 0, doorW, 0.05, 0.052)

	// Door vertical bars.
	doorBars := mdgcMaxInt(4, int(math.Round((doorW-0.12)/barSpacing)))
	for i := 1; i < doorBars; i++ {
		lx := 0.05 + float64(i)*(doorW-0.10)/float64(doorBars)
		doorXf.addCylinder(ms.forgedIron, lx, grilleBot+0.04, 0, lx, doorTopY-0.04, 0, 0.015, 8)
	}

	// Forged strap hinges on hinge side.
	for _, hy := range []float64{grilleBot + doorH*0.22, grilleBot + doorH*0.78} {
		doorXf.addBox(ms.rustedIron, 0.09, hy, 0.028, 0.18, 0.05, 0.018)
		ms.forgedIron.addCylinder(hingeX-0.01, hy-0.045, hingeZ+0.028, hingeX-0.01, hy+0.045, hingeZ+0.028, 0.018, 8)
	}

	// Heavy iron lockbox, deadbolt, and ring handle on latch side of door.
	lockY := grilleBot + doorH*0.5
	doorXf.addBox(ms.forgedIron, doorW-0.11, lockY, 0.032, 0.18, 0.22, 0.065)
	doorXf.addBox(ms.rustedIron, doorW-0.11, lockY, 0.068, 0.04, 0.07, 0.012) // keyhole escutcheon
	doorXf.addBox(ms.rustedIron, doorW+0.01, lockY, 0.01, 0.09, 0.032, 0.026) // deadbolt tongue
	doorXf.addTorus(ms.rustedIron, doorW-0.18, lockY-0.14, 0.058, 0.045, 0.010, 12, 8)

	// 5. Wall-Mounted Shackle Chains on Back Stone Wall.
	shackleY := floorH + math.Min(1.55, wallH*0.68)
	shackleZ := backZ + wallT*0.5 + 0.02
	for _, sx := range []float64{-innerW * 0.22, innerW * 0.22} {
		// Iron anchor plate & wall ring.
		ms.forgedIron.addBox(sx, shackleY, shackleZ, 0.14, 0.14, 0.025)
		ms.rustedIron.addTorus(sx, shackleY, shackleZ+0.03, 0.038, 0.009, 10, 6)
		// Hanging chain of alternating links down to open wrist manacle.
		nLinks := 7
		linkStep := 0.052
		for l := 0; l < nLinks; l++ {
			ly := shackleY - 0.05 - float64(l)*linkStep
			lz := shackleZ + 0.035 + math.Sin(float64(l)*0.45)*0.012
			lx := sx + (rng.float64()-0.5)*0.008
			if l%2 == 0 {
				ms.rustedIron.addChainLinkXY(lx, ly, lz, 0.018, 0.030, 0.007, 10, 6)
			} else {
				ms.rustedIron.addChainLinkZY(lx, ly, lz, 0.018, 0.030, 0.007, 10, 6)
			}
		}
		cuffY := shackleY - 0.05 - float64(nLinks)*linkStep - 0.035
		ms.forgedIron.addTorus(sx, cuffY, shackleZ+0.04, 0.048, 0.012, 14, 8)
	}

	// 6. Wooden Plank Cot with Straw Pallet along Left Wall.
	cotW := math.Min(0.78, innerW*0.30)
	cotL := math.Min(1.85, innerD*0.66)
	cotH := 0.44
	cotX := -innerW*0.5 + cotW*0.5 + 0.06
	cotZ := -D*0.5 + wallT + cotL*0.5 + 0.10

	// 4 oak legs + side rails + headboard.
	for _, dx := range []float64{-cotW*0.5 + 0.045, cotW*0.5 - 0.045} {
		for _, dz := range []float64{-cotL*0.5 + 0.045, cotL*0.5 - 0.045} {
			legH := cotH
			if dz < 0 {
				legH = cotH + 0.24 // taller headboard posts
			}
			ms.agedOak.addBox(cotX+dx, floorH+legH*0.5, cotZ+dz, 0.075, legH, 0.075)
		}
	}
	ms.agedOak.addBox(cotX-cotW*0.5+0.03, floorH+cotH-0.06, cotZ, 0.05, 0.09, cotL-0.06)
	ms.agedOak.addBox(cotX+cotW*0.5-0.03, floorH+cotH-0.06, cotZ, 0.05, 0.09, cotL-0.06)
	ms.agedOak.addBox(cotX, floorH+cotH+0.12, cotZ-cotL*0.5+0.04, cotW-0.04, 0.18, 0.04)
	// Slatted oak planks.
	nPlanks := 7
	for i := 0; i < nPlanks; i++ {
		pz := cotZ - cotL*0.44 + float64(i)*(cotL*0.88)/float64(nPlanks-1)
		ms.agedOak.addBox(cotX, floorH+cotH+0.015, pz, cotW-0.04, 0.03, cotL/float64(nPlanks)-0.025)
	}
	// Straw pallet mattress & rolled pillow.
	ms.strawLinen.addChamferedBox(cotX, floorH+cotH+0.095, cotZ+0.04, cotW-0.08, 0.13, cotL-0.14, 0.035)
	ms.strawLinen.addCylinder(cotX-cotW*0.36, floorH+cotH+0.20, cotZ-cotL*0.34, cotX+cotW*0.36, floorH+cotH+0.20, cotZ-cotL*0.34, 0.075, 10)

	// 7. Wooden Slop Bucket in Back-Right Corner.
	bktX := innerW*0.5 - 0.28
	bktZ := -D*0.5 + wallT + 0.30
	bktH := 0.36
	bktRBot := 0.13
	bktRTop := 0.165
	ms.agedOak.addFrustum(bktX, floorH+0.01, bktZ, bktRBot, bktRTop, bktH, 14)
	ms.agedOak.addCylinder(bktX, floorH+0.01, bktZ, bktX, floorH+0.04, bktZ, bktRBot-0.01, 14)
	// Two forged rusted-iron hoops.
	ms.rustedIron.addFrustum(bktX, floorH+0.08, bktZ, mdgcLerp(bktRBot, bktRTop, 0.22)+0.006, mdgcLerp(bktRBot, bktRTop, 0.30)+0.006, 0.03, 14)
	ms.rustedIron.addFrustum(bktX, floorH+bktH-0.08, bktZ, mdgcLerp(bktRBot, bktRTop, 0.78)+0.006, mdgcLerp(bktRBot, bktRTop, 0.86)+0.006, 0.03, 14)
	// Bucket iron bail handle.
	ms.rustedIron.addArchTube(bktX, floorH+bktH+0.01, bktZ, bktRTop+0.01, 0.14, 0.008, 10, 6)

	// 8. Iron Wall Torch Sconce with Emissive Flame on Right Wall.
	torchX := rightX - wallT*0.5 - 0.02
	torchY := floorH + math.Min(1.75, wallH*0.74)
	torchZ := D * 0.14
	// Backplate & mounting bracket.
	ms.forgedIron.addBox(torchX, torchY, torchZ, 0.025, 0.24, 0.09)
	ms.forgedIron.addBox(torchX-0.08, torchY-0.02, torchZ, 0.16, 0.028, 0.032)
	ms.forgedIron.addBox(torchX-0.14, torchY+0.03, torchZ, 0.09, 0.024, 0.09)
	// Angled wooden torch shaft leaning out into the cell.
	tBotX, tBotY := torchX-0.10, torchY-0.16
	tTopX, tTopY := torchX-0.21, torchY+0.20
	ms.agedOak.addCylinder(tBotX, tBotY, torchZ, tTopX, tTopY, torchZ, 0.022, 8)
	// Iron sconce basket around torch head.
	ms.forgedIron.addFrustum(tTopX, tTopY-0.05, torchZ, 0.028, 0.058, 0.08, 10)
	// Sculpted multi-layered emissive flame.
	ms.torchFlame.addFlame(tTopX, tTopY+0.02, torchZ, 0.055, 0.22, 10)
	ms.torchFlame.addFlame(tTopX-0.018, tTopY+0.03, torchZ+0.015, 0.032, 0.15, 8)
	ms.torchFlame.addFlame(tTopX+0.016, tTopY+0.03, torchZ-0.014, 0.030, 0.14, 8)
}

// ============================================================================
// Style 2: Hanging Medieval Iron Gibbet / Prisoner Cage
// ============================================================================

func mdgcBuildCage(ms *mdgcMeshSet, opts mdgcOptions, rng *mdgcRNG) {
	W, D, H := opts.width, opts.depth, opts.height
	beamT := math.Max(0.14, math.Min(0.24, math.Min(W, D)*0.065))

	// 1. Heavy Timber Gallows Frame grounded cleanly on y = 0.
	postX := -W * 0.34
	footH := beamT * 0.85
	// Stone anchor pads under timber footings.
	padH := 0.10
	ms.stone.addBox(postX, padH*0.5, 0, beamT*3.2, padH, D*0.72)
	// Cross-footing timber sill beams.
	ms.agedOak.addBox(postX, padH+footH*0.5, 0, beamT*1.3, footH, D*0.66)
	ms.agedOak.addBox(postX+W*0.14, padH+footH*0.5, 0, W*0.42, footH, beamT*1.3)

	// Main vertical gallows post.
	postTopY := H - beamT*0.5
	postH := postTopY - (padH + footH)
	ms.agedOak.addBox(postX, padH+footH+postH*0.5, 0, beamT, postH, beamT)

	// Lower diagonal foot braces (fore/aft + inward).
	braceY := padH + footH
	ms.agedOak.addBeamBetween(postX, braceY+beamT*0.2, -D*0.26, postX, braceY+H*0.20, -beamT*0.35, beamT*0.65)
	ms.agedOak.addBeamBetween(postX, braceY+beamT*0.2, D*0.26, postX, braceY+H*0.20, beamT*0.35, beamT*0.65)
	ms.agedOak.addBeamBetween(postX+W*0.24, braceY+beamT*0.2, 0, postX+beamT*0.35, braceY+H*0.22, 0, beamT*0.65)

	// Overhead cantilevered crossbeam extending past x = 0.
	crossStartX := postX - beamT*0.85
	crossEndX := W * 0.16
	crossLen := crossEndX - crossStartX
	crossMidX := (crossStartX + crossEndX) * 0.5
	ms.agedOak.addBox(crossMidX, H-beamT*0.5, 0, crossLen, beamT, beamT)

	// Upper diagonal knee brace supporting the cantilever.
	ms.agedOak.addBeamBetween(postX+beamT*0.35, H-beamT*0.5-H*0.24, 0, postX+W*0.22, H-beamT*0.7, 0, beamT*0.68)

	// Forged iron brackets, strap bands, and bolt heads at the timber joint.
	ms.forgedIron.addBox(postX, H-beamT*0.5, beamT*0.52, beamT*1.35, beamT*1.25, 0.025)
	ms.forgedIron.addBox(postX, H-beamT*0.5, -beamT*0.52, beamT*1.35, beamT*1.25, 0.025)
	// Iron end-cap collar at suspension point x = 0.
	ms.forgedIron.addBox(0, H-beamT*0.5, 0, beamT*0.9, beamT*1.12, beamT*1.14)
	for _, bx := range []float64{-beamT * 0.35, beamT * 0.35} {
		for _, bz := range []float64{-beamT * 0.58, beamT * 0.58} {
			ms.rustedIron.addBox(postX+bx, H-beamT*0.5, bz, 0.032, 0.032, 0.022)
		}
	}

	// 2. Heavy Link Suspension Chain from crossbeam (x = 0) down to cage crown.
	chainTopY := H - beamT
	cageR := math.Max(0.38, math.Min(0.68, math.Min(W, D)*0.22))
	cageBotY := H * 0.20
	cageBodyH := math.Min(H*0.48, math.Max(1.05, H*0.46))
	cageTopY := cageBotY + cageBodyH
	crownH := cageR * 0.45
	crownApexY := cageTopY + crownH

	// Eyebolt shackle under crossbeam.
	ms.forgedIron.addCylinder(0, chainTopY+0.02, 0, 0, chainTopY-0.06, 0, 0.024, 8)
	ms.rustedIron.addTorus(0, chainTopY-0.09, 0, 0.048, 0.013, 12, 8)

	// Heavy iron chain links connecting eyebolt to cage crown ring.
	chainSpan := math.Max(0.18, (chainTopY-0.12)-(crownApexY+0.07))
	linkStep := 0.068
	nLinks := mdgcMaxInt(3, int(math.Round(chainSpan/linkStep)))
	actualStep := chainSpan / float64(nLinks)
	for i := 0; i < nLinks; i++ {
		ly := (chainTopY - 0.13) - (float64(i)+0.5)*actualStep
		jitX := (rng.float64() - 0.5) * 0.004
		jitZ := (rng.float64() - 0.5) * 0.004
		if i%2 == 0 {
			ms.rustedIron.addChainLinkXY(jitX, ly, jitZ, 0.024, actualStep*0.62, 0.011, 10, 6)
		} else {
			ms.rustedIron.addChainLinkZY(jitX, ly, jitZ, 0.024, actualStep*0.62, 0.011, 10, 6)
		}
	}

	// Central forged suspension ring at cage crown apex.
	ms.forgedIron.addTorus(0, crownApexY+0.04, 0, 0.065, 0.016, 14, 8)
	ms.forgedIron.addCylinder(0, crownApexY-0.03, 0, 0, crownApexY+0.03, 0, 0.075, 12)

	// 3. Hanging Iron Gibbet Cage Body (12-sided forged bar cage with riveted hoops).
	nBars := 12
	// Door occupies 2 front bays centered at +Z (angle = pi/2 in XZ where x=cos, z=sin).
	// Bar indices around circle: ang(i) = 2*pi*i/nBars.
	// With nBars=12, i=3 is +Z (90 deg). Door spans between bar i=2 (60 deg) and bar i=4 (120 deg),
	// hinged at bar i=4 (left when looking from +Z) and latching at bar i=2 (right).
	hingeIdx := 4
	latchIdx := 2

	// Riveted horizontal hoop bands (excluding door opening gap between latchIdx and hingeIdx).
	hoopYs := []float64{
		cageBotY,
		cageBotY + cageBodyH*0.34,
		cageBotY + cageBodyH*0.68,
		cageTopY,
	}
	for hIdx, hy := range hoopYs {
		isDoorGap := hIdx == 1 || hIdx == 2
		for i := 0; i < nBars; i++ {
			if isDoorGap && (i == latchIdx || i == latchIdx+1) {
				continue
			}
			a0 := 2.0 * math.Pi * float64(i) / float64(nBars)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(nBars)
			x0, z0 := math.Cos(a0)*cageR, math.Sin(a0)*cageR
			x1, z1 := math.Cos(a1)*cageR, math.Sin(a1)*cageR
			ms.forgedIron.addStrapSegment(x0, hy, z0, x1, hy, z1, 0.052, 0.018)
			// Forged rivet head at each bar intersection.
			rx, rz := math.Cos(a0)*(cageR+0.014), math.Sin(a0)*(cageR+0.014)
			ms.rustedIron.addBox(rx, hy, rz, 0.016, 0.016, 0.016)
		}
	}

	// Fixed vertical iron bars (skip bar i=3 which belongs to the hinged door).
	for i := 0; i < nBars; i++ {
		if i == 3 {
			continue
		}
		a := 2.0 * math.Pi * float64(i) / float64(nBars)
		bx, bz := math.Cos(a)*cageR, math.Sin(a)*cageR
		ms.forgedIron.addCylinder(bx, cageBotY-0.02, bz, bx, cageTopY+0.02, bz, 0.014, 8)
		// Curved iron crown rib rising to central suspension hub.
		midX, midZ := bx*0.58, bz*0.58
		midY := cageTopY + crownH*0.68
		ms.forgedIron.addCylinder(bx, cageTopY, bz, midX, midY, midZ, 0.014, 8)
		ms.forgedIron.addCylinder(midX, midY, midZ, 0, crownApexY, 0, 0.014, 8)
	}
	// Crown rib above door center (bar 3) still connects top hoop to crown apex.
	{
		a := 2.0 * math.Pi * 3.0 / float64(nBars)
		bx, bz := math.Cos(a)*cageR, math.Sin(a)*cageR
		midX, midZ := bx*0.58, bz*0.58
		midY := cageTopY + crownH*0.68
		ms.forgedIron.addCylinder(bx, cageTopY, bz, midX, midY, midZ, 0.014, 8)
		ms.forgedIron.addCylinder(midX, midY, midZ, 0, crownApexY, 0, 0.014, 8)
	}

	// Slatted iron & oak floor grid at cage bottom.
	for i := -3; i <= 3; i++ {
		off := float64(i) * (cageR * 0.26)
		halfChord := math.Sqrt(math.Max(0, cageR*cageR-off*off))
		if halfChord > 0.05 {
			ms.forgedIron.addBox(0, cageBotY-0.01, off, halfChord*2, 0.022, 0.024)
			ms.agedOak.addBox(off, cageBotY+0.018, 0, 0.085, 0.026, halfChord*1.92)
		}
	}

	// 4. Hinged Latch Door on Front of Cage (pivoting outward around hinge bar).
	hingeAng := 2.0 * math.Pi * float64(hingeIdx) / float64(nBars)
	hingeX, hingeZ := math.Cos(hingeAng)*cageR, math.Sin(hingeAng)*cageR
	doorAngle := -opts.open * (100.0 * math.Pi / 180.0)
	doorXf := mdgcPivotY{px: hingeX, pz: hingeZ, angle: doorAngle}

	doorBot := cageBotY + 0.04
	doorTop := cageTopY - 0.04
	// Build door frame along the 2-bay arc (indices 4 -> 3 -> 2) in local coords relative to hinge.
	ptForIdx := func(idx int) (float64, float64) {
		a := 2.0 * math.Pi * float64(idx) / float64(nBars)
		return math.Cos(a)*cageR - hingeX, math.Sin(a)*cageR - hingeZ
	}
	p4x, p4z := ptForIdx(4)
	p3x, p3z := ptForIdx(3)
	p2x, p2z := ptForIdx(2)

	// Door vertical bars (hinge stile, center bar, latch stile).
	doorXf.addCylinder(ms.forgedIron, p4x, doorBot, p4z, p4x, doorTop, p4z, 0.015, 8)
	doorXf.addCylinder(ms.forgedIron, p3x, doorBot, p3z, p3x, doorTop, p3z, 0.014, 8)
	doorXf.addCylinder(ms.forgedIron, p2x, doorBot, p2z, p2x, doorTop, p2z, 0.015, 8)

	// Door horizontal hoop rails (bottom, mid-low, mid-high, top).
	for _, ry := range []float64{doorBot + 0.03, cageBotY + cageBodyH*0.34, cageBotY + cageBodyH*0.68, doorTop - 0.03} {
		doorXf.addStrapSegment(ms.forgedIron, p4x, ry, p4z, p3x, ry, p3z, 0.044, 0.016)
		doorXf.addStrapSegment(ms.forgedIron, p3x, ry, p3z, p2x, ry, p2z, 0.044, 0.016)
	}

	// Forged iron hasp latch & padlock on latch edge of cage door.
	latchY := cageBotY + cageBodyH*0.50
	doorXf.addBox(ms.rustedIron, p2x, latchY, p2z+0.025, 0.09, 0.045, 0.022)
	doorXf.addBox(ms.forgedIron, p2x+0.01, latchY-0.06, p2z+0.035, 0.065, 0.08, 0.032) // heavy iron padlock body
	doorXf.addTorus(ms.rustedIron, p2x+0.01, latchY-0.01, p2z+0.035, 0.024, 0.007, 10, 6)

	// 5. Interior Details: crumpled straw pallet & draped ankle shackle chain.
	ms.strawLinen.addChamferedBox(-cageR*0.18, cageBotY+0.065, -cageR*0.18, cageR*0.68, 0.065, cageR*0.58, 0.022)
	for l := 0; l < 5; l++ {
		ang := float64(l) * 0.45
		cx := cageR*0.15 + float64(l)*0.045
		cz := -cageR*0.05 + math.Sin(ang)*0.035
		ms.rustedIron.addChainLinkXY(cx, cageBotY+0.045, cz, 0.016, 0.026, 0.007, 8, 6)
	}
	ms.forgedIron.addTorus(cageR*0.38, cageBotY+0.055, -cageR*0.02, 0.045, 0.011, 12, 6)
}

// ============================================================================
// Style 3: High-Security Sci-Fi Detention Brig Cell
// ============================================================================

func mdgcBuildSciFi(ms *mdgcMeshSet, opts mdgcOptions, rng *mdgcRNG) {
	W, D, H := opts.width, opts.depth, opts.height
	wallT := math.Max(0.16, math.Min(0.28, W*0.075))
	floorH := 0.10
	ceilT := 0.14
	innerW := math.Max(1.0, W-2*wallT)
	innerD := math.Max(1.0, D-wallT)
	innerH := math.Max(1.8, H-floorH-ceilT)
	chamfer := math.Min(0.38, math.Min(innerW, innerH)*0.16)

	// 1. Ribbed Sci-Fi Floor Deck with Recessed Anti-Slip Grates.
	ms.darkComposite.addBox(0, floorH*0.5, 0, W, floorH, D)
	// Perimeter titanium deck trim strips.
	ms.titanium.addBox(0, floorH+0.008, -D*0.5+wallT+0.12, innerW, 0.016, 0.22)
	ms.titanium.addBox(0, floorH+0.008, D*0.5-0.16, innerW, 0.016, 0.26)
	ms.titanium.addBox(-innerW*0.5+0.12, floorH+0.008, 0, 0.22, 0.016, innerD)
	ms.titanium.addBox(innerW*0.5-0.12, floorH+0.008, 0, 0.22, 0.016, innerD)

	// Central recessed grating ribs.
	grateRibs := mdgcMaxInt(6, int(math.Round(innerD/0.24)))
	for i := 0; i < grateRibs; i++ {
		gz := -D*0.5 + wallT + 0.30 + float64(i)*(innerD-0.56)/float64(mdgcMaxInt(1, grateRibs-1))
		ms.titanium.addBox(0, floorH+0.012, gz, innerW-0.52, 0.018, 0.045)
	}

	// 2. Chamfered Titanium Bulkhead Walls (Back, Left, Right) & Ceiling.
	backZ := -D*0.5 + wallT*0.5
	leftX := -W*0.5 + wallT*0.5
	rightX := W*0.5 - wallT*0.5
	ceilY := H - ceilT*0.5

	// Outer hull shells.
	ms.titanium.addBox(0, floorH+innerH*0.5, backZ, W, innerH, wallT)
	ms.titanium.addBox(leftX, floorH+innerH*0.5, 0, wallT, innerH, D)
	ms.titanium.addBox(rightX, floorH+innerH*0.5, 0, wallT, innerH, D)
	ms.titanium.addBox(0, ceilY, 0, W, ceilT, D)

	// Angled upper & lower bulkhead chamfers (classic sci-fi octagonal corridor profile).
	cDiag := chamfer * math.Sqrt2
	for _, side := range []float64{-1, 1} {
		// Upper wall-to-ceiling chamfer.
		ms.titanium.addRotatedBoxZ(
			side*(innerW*0.5-chamfer*0.35),
			floorH+innerH-chamfer*0.35,
			0,
			cDiag, chamfer*0.48, D-wallT*0.2,
			-side*math.Pi*0.25,
		)
		// Lower wall-to-floor kick chamfer.
		ms.darkComposite.addRotatedBoxZ(
			side*(innerW*0.5-chamfer*0.28),
			floorH+chamfer*0.28,
			0,
			cDiag*0.8, chamfer*0.36, D-wallT*0.2,
			side*math.Pi*0.25,
		)
	}

	// Structural dark-composite bulkhead ribs & recessed armor panels along side & back walls.
	nRibs := mdgcMaxInt(3, int(math.Round(innerD/0.85)))
	for i := 0; i < nRibs; i++ {
		rz := -D*0.5 + wallT + 0.25 + float64(i)*(innerD-0.50)/float64(mdgcMaxInt(1, nRibs-1))
		// Left rib, right rib, ceiling cross-rib.
		ms.darkComposite.addBox(-innerW*0.5+0.035, floorH+innerH*0.5, rz, 0.07, innerH-chamfer*0.5, 0.10)
		ms.darkComposite.addBox(innerW*0.5-0.035, floorH+innerH*0.5, rz, 0.07, innerH-chamfer*0.5, 0.10)
		ms.darkComposite.addBox(0, floorH+innerH-0.035, rz, innerW-chamfer*1.1, 0.07, 0.10)
	}
	// Back wall armor panels with subtle seeded relief.
	for i := -1; i <= 1; i++ {
		px := float64(i) * (innerW * 0.29)
		relief := 0.025 + rng.float64()*0.012
		ms.darkComposite.addBox(px, floorH+innerH*0.52, backZ+wallT*0.5+relief*0.5, innerW*0.24, innerH*0.68, relief)
		ms.titanium.addBox(px, floorH+innerH*0.52, backZ+wallT*0.5+relief+0.008, innerW*0.20, innerH*0.58, 0.016)
	}

	// 3. Front Armored Bulkhead Doorway & Laser Containment System.
	frontZ := D*0.5 - wallT*0.5
	jambW := math.Max(0.32, (W-innerW*0.58)*0.5)
	doorOpenW := math.Max(0.90, W-2*jambW)
	doorH := math.Min(innerH-0.18, math.Max(1.95, innerH*0.86))
	headerH := (floorH + innerH) - (floorH + doorH)

	// Left & right armored bulkhead jambs + overhead emitter header.
	ms.titanium.addBox(-W*0.5+jambW*0.5, floorH+innerH*0.5, frontZ, jambW, innerH, wallT*1.15)
	ms.titanium.addBox(W*0.5-jambW*0.5, floorH+innerH*0.5, frontZ, jambW, innerH, wallT*1.15)
	ms.titanium.addBox(0, floorH+doorH+headerH*0.5, frontZ, doorOpenW+0.08, headerH, wallT*1.15)
	// Dark inner doorway bezel trim.
	ms.darkComposite.addBox(-doorOpenW*0.5+0.02, floorH+doorH*0.5, frontZ, 0.05, doorH, wallT*1.22)
	ms.darkComposite.addBox(doorOpenW*0.5-0.02, floorH+doorH*0.5, frontZ, 0.05, doorH, wallT*1.22)
	ms.darkComposite.addBox(0, floorH+doorH-0.02, frontZ, doorOpenW, 0.05, wallT*1.22)
	ms.darkComposite.addBox(0, floorH+0.025, frontZ, doorOpenW, 0.05, wallT*1.22)

	// Articulated Armored Laser-Containment Door Frame (swings outward around left hinge when -open > 0).
	hingeX := -doorOpenW*0.5 + 0.04
	hingeZ := frontZ + wallT*0.45
	doorAngle := -opts.open * (105.0 * math.Pi / 180.0)
	doorXf := mdgcPivotY{px: hingeX, pz: hingeZ, angle: doorAngle}
	leafW := doorOpenW - 0.08
	leafH := doorH - 0.06

	// Sleek perimeter emitter frame on the hinged door leaf.
	doorXf.addBox(ms.darkComposite, 0.035, floorH+0.03+leafH*0.5, 0, 0.07, leafH, 0.075)
	doorXf.addBox(ms.darkComposite, leafW-0.035, floorH+0.03+leafH*0.5, 0, 0.07, leafH, 0.075)
	doorXf.addBox(ms.titanium, leafW*0.5, floorH+0.07, 0, leafW, 0.08, 0.085)
	doorXf.addBox(ms.titanium, leafW*0.5, floorH+0.03+leafH-0.04, 0, leafW, 0.08, 0.085)
	// Lower armored kickplate on the containment gate.
	doorXf.addBox(ms.titanium, leafW*0.5, floorH+0.20, 0, leafW-0.12, 0.22, 0.045)
	// Amber status beacons on emitter header.
	doorXf.addBox(ms.statusAmber, leafW*0.18, floorH+0.03+leafH-0.04, 0.048, 0.14, 0.026, 0.014)
	doorXf.addBox(ms.statusAmber, leafW*0.82, floorH+0.03+leafH-0.04, 0.048, 0.14, 0.026, 0.014)

	// Glowing Translucent Cyan Laser Containment Bars (vertical & horizontal field grid).
	beamBotY := floorH + 0.32
	beamTopY := floorH + 0.03 + leafH - 0.09
	nBeams := mdgcMaxInt(5, int(math.Round((leafW-0.16)/0.15)))
	for i := 0; i < nBeams; i++ {
		bx := 0.12 + float64(i)*(leafW-0.24)/float64(mdgcMaxInt(1, nBeams-1))
		// Emitter nozzle & receiver cup.
		doorXf.addCylinder(ms.darkComposite, bx, beamTopY, 0, bx, beamTopY+0.035, 0, 0.022, 8)
		doorXf.addCylinder(ms.darkComposite, bx, beamBotY-0.035, 0, bx, beamBotY, 0, 0.022, 8)
		doorXf.addCylinder(ms.statusAmber, bx, beamTopY-0.008, 0, bx, beamTopY+0.006, 0, 0.018, 8)
		// Translucent glowing laser bar.
		doorXf.addCylinder(ms.laserBar, bx, beamBotY, 0, bx, beamTopY, 0, 0.015, 10)
	}
	// Two horizontal laser lock cross-beams.
	for _, fy := range []float64{0.35, 0.70} {
		ly := mdgcLerp(beamBotY, beamTopY, fy)
		doorXf.addCylinder(ms.laserBar, 0.07, ly, 0, leafW-0.07, ly, 0, 0.011, 8)
	}

	// 4. Cantilevered Metal Bunk along Left Bulkhead Wall (no floor legs).
	bunkW := math.Min(0.82, innerW*0.30)
	bunkL := math.Min(1.92, innerD*0.66)
	bunkY := floorH + 0.52
	bunkX := -innerW*0.5 + bunkW*0.5 + 0.02
	bunkZ := -D*0.5 + wallT + bunkL*0.5 + 0.14

	// Heavy angled cantilever support gussets anchored to left wall.
	for _, dz := range []float64{-bunkL * 0.34, bunkL * 0.34} {
		ms.darkComposite.addBeamBetween(-innerW*0.5+0.02, bunkY-0.24, bunkZ+dz, bunkX+bunkW*0.32, bunkY-0.02, bunkZ+dz, 0.075)
		ms.titanium.addBox(-innerW*0.5+0.035, bunkY-0.12, bunkZ+dz, 0.05, 0.34, 0.14)
	}
	// Chamfered titanium bunk chassis & synthetic pad.
	ms.titanium.addChamferedBox(bunkX, bunkY, bunkZ, bunkW, 0.09, bunkL, 0.025)
	ms.synthPad.addChamferedBox(bunkX+0.01, bunkY+0.085, bunkZ, bunkW-0.08, 0.095, bunkL-0.10, 0.03)
	ms.synthPad.addCylinder(bunkX-bunkW*0.34, bunkY+0.155, bunkZ-bunkL*0.36, bunkX+bunkW*0.34, bunkY+0.155, bunkZ-bunkL*0.36, 0.06, 10)

	// 5. Wall Keypad / Biometric Security Terminal on Front-Right Exterior Jamb.
	kpX := doorOpenW*0.5 + jambW*0.5
	kpY := floorH + math.Min(1.38, innerH*0.54)
	kpZ := frontZ + wallT*0.58 + 0.025
	// Angled housing bezel.
	ms.darkComposite.addChamferedBox(kpX, kpY, kpZ, 0.22, 0.34, 0.055, 0.015)
	// Glowing cyan display screen.
	ms.securityLight.addBox(kpX, kpY+0.08, kpZ+0.028, 0.15, 0.09, 0.012)
	// Amber status LED strip above screen.
	ms.statusAmber.addBox(kpX, kpY+0.145, kpZ+0.028, 0.12, 0.015, 0.012)
	// 3x4 tactile keypad buttons.
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			bx := kpX + (float64(col)-1.0)*0.042
			by := kpY - 0.01 - float64(row)*0.034
			ms.titanium.addBox(bx, by, kpZ+0.030, 0.026, 0.020, 0.012)
		}
	}

	// 6. Overhead Recessed Security Strip Light & Corner Surveillance Dome.
	lightLen := innerD * 0.68
	lightY := floorH + innerH - 0.02
	// Recessed dark housing & protective louvers.
	ms.darkComposite.addBox(0, lightY+0.01, 0, 0.34, 0.06, lightLen+0.08)
	ms.securityLight.addBox(0, lightY-0.012, 0, 0.24, 0.028, lightLen)
	for i := -2; i <= 2; i++ {
		lz := float64(i) * (lightLen * 0.20)
		ms.darkComposite.addBox(0, lightY-0.024, lz, 0.28, 0.016, 0.022)
	}

	// Corner ceiling security camera dome (back-right upper corner).
	camX := innerW*0.5 - chamfer*0.95
	camY := floorH + innerH - 0.08
	camZ := -D*0.5 + wallT + 0.22
	ms.darkComposite.addCylinder(camX, camY+0.04, camZ, camX, camY-0.02, camZ, 0.09, 12)
	ms.titanium.addFrustum(camX, camY-0.07, camZ, 0.055, 0.085, 0.06, 12)
	ms.statusAmber.addCylinder(camX-0.03, camY-0.055, camZ+0.045, camX-0.05, camY-0.075, camZ+0.065, 0.016, 8)

	// Compact recessed wall sanitary unit in back-right corner.
	sanX := innerW*0.5 - 0.26
	sanZ := -D*0.5 + wallT + 0.24
	ms.titanium.addChamferedBox(sanX, floorH+0.34, sanZ, 0.42, 0.68, 0.40, 0.03)
	ms.darkComposite.addCylinder(sanX, floorH+0.68, sanZ+0.02, sanX, floorH+0.71, sanZ+0.02, 0.14, 12)
}

// ============================================================================
// Pivot Transform Helper (Y-axis rotation for hinged doors)
// ============================================================================

type mdgcPivotY struct {
	px, pz float64
	angle  float64
}

func (p mdgcPivotY) point(lx, ly, lz float64) (float64, float64, float64) {
	c, s := math.Cos(p.angle), math.Sin(p.angle)
	wx := p.px + lx*c + lz*s
	wz := p.pz - lx*s + lz*c
	return wx, ly, wz
}

func (p mdgcPivotY) dir(nx, ny, nz float64) (float64, float64, float64) {
	c, s := math.Cos(p.angle), math.Sin(p.angle)
	return nx*c + nz*s, ny, -nx*s + nz*c
}

func (p mdgcPivotY) addBox(m *mdgcMesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n  [3]float64
		vs [4][3]float64
		uS float64
		vS float64
	}
	faces := []face{
		{n: [3]float64{0, 0, 1}, vs: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, uS: sx, vS: sy},
		{n: [3]float64{0, 0, -1}, vs: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, uS: sx, vS: sy},
		{n: [3]float64{1, 0, 0}, vs: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, uS: sz, vS: sy},
		{n: [3]float64{-1, 0, 0}, vs: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, uS: sz, vS: sy},
		{n: [3]float64{0, 1, 0}, vs: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, uS: sx, vS: sz},
		{n: [3]float64{0, -1, 0}, vs: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, uS: sx, vS: sz},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := p.dir(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			wx, wy, wz := p.point(cx+f.vs[i][0], cy+f.vs[i][1], cz+f.vs[i][2])
			idx[i] = m.addVertex(wx, wy, wz, nx, ny, nz, uvs[i][0]*f.uS, uvs[i][1]*f.vS)
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (p mdgcPivotY) addCylinder(m *mdgcMesh, x0, y0, z0, x1, y1, z1, r float64, segs int) {
	wx0, wy0, wz0 := p.point(x0, y0, z0)
	wx1, wy1, wz1 := p.point(x1, y1, z1)
	m.addCylinder(wx0, wy0, wz0, wx1, wy1, wz1, r, segs)
}

func (p mdgcPivotY) addStrapSegment(m *mdgcMesh, x0, y0, z0, x1, y1, z1, h, thick float64) {
	wx0, wy0, wz0 := p.point(x0, y0, z0)
	wx1, wy1, wz1 := p.point(x1, y1, z1)
	m.addStrapSegment(wx0, wy0, wz0, wx1, wy1, wz1, h, thick)
}

func (p mdgcPivotY) addTorus(m *mdgcMesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	start := len(m.positions)
	m.addTorus(cx, cy, cz, majorR, minorR, majSegs, minSegs)
	for i := start; i < len(m.positions); i++ {
		pos := m.positions[i]
		wx, wy, wz := p.point(float64(pos.X), float64(pos.Y), float64(pos.Z))
		m.positions[i] = math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)}
		nor := m.normals[i]
		nx, ny, nz := p.dir(float64(nor.X), float64(nor.Y), float64(nor.Z))
		nx, ny, nz = mdgcNormalize3(nx, ny, nz)
		m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

// ============================================================================
// Procedural Mesh Primitives
// ============================================================================

func (m *mdgcMesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdgcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdgcMesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mdgcMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdgcMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n  [3]float64
		vs [4][3]float64
		uS float64
		vS float64
	}
	faces := []face{
		{n: [3]float64{0, 0, 1}, vs: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, uS: sx, vS: sy},
		{n: [3]float64{0, 0, -1}, vs: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, uS: sx, vS: sy},
		{n: [3]float64{1, 0, 0}, vs: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, uS: sz, vS: sy},
		{n: [3]float64{-1, 0, 0}, vs: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, uS: sz, vS: sy},
		{n: [3]float64{0, 1, 0}, vs: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, uS: sx, vS: sz},
		{n: [3]float64{0, -1, 0}, vs: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, uS: sx, vS: sz},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = m.addVertex(
				cx+f.vs[i][0], cy+f.vs[i][1], cz+f.vs[i][2],
				f.n[0], f.n[1], f.n[2],
				uvs[i][0]*f.uS, uvs[i][1]*f.vS,
			)
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (m *mdgcMesh) addRotatedBoxZ(cx, cy, cz, sx, sy, sz, angleZ float64) {
	start := len(m.positions)
	m.addBox(0, 0, 0, sx, sy, sz)
	c, s := math.Cos(angleZ), math.Sin(angleZ)
	for i := start; i < len(m.positions); i++ {
		p := m.positions[i]
		x, y := float64(p.X), float64(p.Y)
		m.positions[i] = math3d.Vec3{
			X: float32(cx + x*c - y*s),
			Y: float32(cy + x*s + y*c),
			Z: float32(cz + float64(p.Z)),
		}
		n := m.normals[i]
		nx, ny := float64(n.X), float64(n.Y)
		rx, ry, rz := mdgcNormalize3(nx*c-ny*s, nx*s+ny*c, float64(n.Z))
		m.normals[i] = math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)}
	}
}

func (m *mdgcMesh) addChamferedBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.28)
	if b <= 1e-4 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	// Core body + slightly inset top/bottom/side bevel slabs for clean chamfered silhouette.
	m.addBox(cx, cy, cz, sx-2*b, sy, sz-2*b)
	m.addBox(cx, cy, cz, sx, sy-2*b, sz-2*b)
	m.addBox(cx, cy, cz, sx-2*b, sy-2*b, sz)
}

func (m *mdgcMesh) addBeamBetween(x0, y0, z0, x1, y1, z1, thickness float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-6 || thickness <= 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	ux, uy, uz := mdgcOrthoBasisX(ax, ay, az)
	vx, vy, vz := mdgcCross(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mdgcNormalize3(vx, vy, vz)
	ht := thickness * 0.5

	corners := [4][2]float64{{-ht, -ht}, {ht, -ht}, {ht, ht}, {-ht, ht}}
	sideNorms := [4][2]float64{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

	for f := 0; f < 4; f++ {
		c0 := corners[f]
		c1 := corners[(f+1)%4]
		sn := sideNorms[f]
		nx := sn[0]*ux + sn[1]*vx
		ny := sn[0]*uy + sn[1]*vy
		nz := sn[0]*uz + sn[1]*vz
		v0 := m.addVertex(x0+c0[0]*ux+c0[1]*vx, y0+c0[0]*uy+c0[1]*vy, z0+c0[0]*uz+c0[1]*vz, nx, ny, nz, 0, 0)
		v1 := m.addVertex(x0+c1[0]*ux+c1[1]*vx, y0+c1[0]*uy+c1[1]*vy, z0+c1[0]*uz+c1[1]*vz, nx, ny, nz, thickness, 0)
		v2 := m.addVertex(x1+c1[0]*ux+c1[1]*vx, y1+c1[0]*uy+c1[1]*vy, z1+c1[0]*uz+c1[1]*vz, nx, ny, nz, thickness, length)
		v3 := m.addVertex(x1+c0[0]*ux+c0[1]*vx, y1+c0[0]*uy+c0[1]*vy, z1+c0[0]*uz+c0[1]*vz, nx, ny, nz, 0, length)
		m.addQuad(v0, v1, v2, v3)
	}
	// End caps.
	var cap0, cap1 [4]uint32
	for i := 0; i < 4; i++ {
		c := corners[i]
		cap0[i] = m.addVertex(x0+c[0]*ux+c[1]*vx, y0+c[0]*uy+c[1]*vy, z0+c[0]*uz+c[1]*vz, -ax, -ay, -az, c[0]+ht, c[1]+ht)
		cap1[i] = m.addVertex(x1+c[0]*ux+c[1]*vx, y1+c[0]*uy+c[1]*vy, z1+c[0]*uz+c[1]*vz, ax, ay, az, c[0]+ht, c[1]+ht)
	}
	m.addQuad(cap0[0], cap0[3], cap0[2], cap0[1])
	m.addQuad(cap1[0], cap1[1], cap1[2], cap1[3])
}

func (m *mdgcMesh) addStrapSegment(x0, y0, z0, x1, y1, z1, h, thick float64) {
	dx, dz := x1-x0, z1-z0
	segLen := math.Hypot(dx, dz)
	if segLen <= 1e-6 {
		return
	}
	tx, tz := dx/segLen, dz/segLen
	// Outward normal in XZ.
	nx, nz := tz, -tx
	cx, cy, cz := (x0+x1)*0.5, (y0+y1)*0.5, (z0+z1)*0.5
	hl, hh, ht := segLen*0.5+thick*0.25, h*0.5, thick*0.5

	pt := func(lt, ly, ln float64) (float64, float64, float64) {
		return cx + lt*tx + ln*nx, cy + ly, cz + lt*tz + ln*nz
	}
	// 6 faces of oriented rectangular strap.
	addFace := func(pts [4][3]float64, fnx, fny, fnz, uS, vS float64) {
		uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			wx, wy, wz := pt(pts[i][0], pts[i][1], pts[i][2])
			idx[i] = m.addVertex(wx, wy, wz, fnx, fny, fnz, uvs[i][0]*uS, uvs[i][1]*vS)
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
	// Outer face (+n)
	addFace([4][3]float64{{-hl, -hh, ht}, {hl, -hh, ht}, {hl, hh, ht}, {-hl, hh, ht}}, nx, 0, nz, segLen, h)
	// Inner face (-n)
	addFace([4][3]float64{{hl, -hh, -ht}, {-hl, -hh, -ht}, {-hl, hh, -ht}, {hl, hh, -ht}}, -nx, 0, -nz, segLen, h)
	// Top face (+y)
	addFace([4][3]float64{{-hl, hh, ht}, {hl, hh, ht}, {hl, hh, -ht}, {-hl, hh, -ht}}, 0, 1, 0, segLen, thick)
	// Bottom face (-y)
	addFace([4][3]float64{{-hl, -hh, -ht}, {hl, -hh, -ht}, {hl, -hh, ht}, {-hl, -hh, ht}}, 0, -1, 0, segLen, thick)
	// End caps
	addFace([4][3]float64{{hl, -hh, ht}, {hl, -hh, -ht}, {hl, hh, -ht}, {hl, hh, ht}}, tx, 0, tz, thick, h)
	addFace([4][3]float64{{-hl, -hh, -ht}, {-hl, -hh, ht}, {-hl, hh, ht}, {-hl, hh, -ht}}, -tx, 0, -tz, thick, h)
}

func (m *mdgcMesh) addCylinder(x0, y0, z0, x1, y1, z1, r float64, segs int) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-6 || r <= 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	ux, uy, uz := mdgcOrthoBasisX(ax, ay, az)
	vx, vy, vz := mdgcCross(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mdgcNormalize3(vx, vy, vz)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		uCoord := float64(s) / float64(segs)
		ang := uCoord * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ca*ux + sa*vx
		ny := ca*uy + sa*vy
		nz := ca*uz + sa*vz
		ring0[s] = m.addVertex(x0+nx*r, y0+ny*r, z0+nz*r, nx, ny, nz, uCoord*2*math.Pi*r, 0)
		ring1[s] = m.addVertex(x1+nx*r, y1+ny*r, z1+nz*r, nx, ny, nz, uCoord*2*math.Pi*r, length)
	}
	for s := 0; s < segs; s++ {
		m.addQuad(ring0[s], ring0[s+1], ring1[s+1], ring1[s])
	}

	// Bottom and top caps.
	c0 := m.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
	c1 := m.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
	cap0 := make([]uint32, segs+1)
	cap1 := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		ang := 2.0 * math.Pi * float64(s) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := (ca*ux + sa*vx) * r
		ry := (ca*uy + sa*vy) * r
		rz := (ca*uz + sa*vz) * r
		cap0[s] = m.addVertex(x0+rx, y0+ry, z0+rz, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		cap1[s] = m.addVertex(x1+rx, y1+ry, z1+rz, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for s := 0; s < segs; s++ {
		m.addTri(c0, cap0[s+1], cap0[s])
		m.addTri(c1, cap1[s], cap1[s+1])
	}
}

func (m *mdgcMesh) addFrustum(cx, yBot, cz, rBot, rTop, h float64, segs int) {
	if h <= 1e-6 || segs < 3 {
		return
	}
	yTop := yBot + h
	slope := (rBot - rTop) / h
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mdgcNormalize3(ca, slope, sa)
		ring0[s] = m.addVertex(cx+ca*rBot, yBot, cz+sa*rBot, nx, ny, nz, u, 0)
		ring1[s] = m.addVertex(cx+ca*rTop, yTop, cz+sa*rTop, nx, ny, nz, u, h)
	}
	for s := 0; s < segs; s++ {
		m.addQuad(ring0[s], ring1[s], ring1[s+1], ring0[s+1])
	}
}

func (m *mdgcMesh) addTorus(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 4 || minSegs < 4 {
		return
	}
	rings := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ring := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + r*st
			pz := cz + minorR*sp
			nx, ny, nz := cp*ct, cp*st, sp
			ring[j] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

func (m *mdgcMesh) addChainLinkXY(cx, cy, cz, rx, ry, tubeR float64, majSegs, minSegs int) {
	rings := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		t := u * 2.0 * math.Pi
		ct, st := math.Cos(t), math.Sin(t)
		// Point on ellipse in XY plane, tangent in XY.
		ex, ey := rx*ct, ry*st
		tx, ty := -rx*st, ry*ct
		// Outward normal in XY plane.
		ox, oy, _ := mdgcNormalize3(ty, -tx, 0)
		ring := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx, ny, nz := cp*ox, cp*oy, sp
			ring[j] = m.addVertex(cx+ex+tubeR*nx, cy+ey+tubeR*ny, cz+tubeR*nz, nx, ny, nz, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

func (m *mdgcMesh) addChainLinkZY(cx, cy, cz, rz, ry, tubeR float64, majSegs, minSegs int) {
	rings := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		t := u * 2.0 * math.Pi
		ct, st := math.Cos(t), math.Sin(t)
		ez, ey := rz*ct, ry*st
		tz, ty := -rz*st, ry*ct
		_, oy, oz := mdgcNormalize3(0, -tz, ty)
		ring := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx, ny, nz := sp, cp*oy, cp*oz
			ring[j] = m.addVertex(cx+tubeR*nx, cy+ey+tubeR*ny, cz+ez+tubeR*nz, nx, ny, nz, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}
}

func (m *mdgcMesh) addArchTube(cx, cy, cz, rx, ry, tubeR float64, segs, radSegs int) {
	rings := make([][]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		t := u * math.Pi
		ct, st := math.Cos(t), math.Sin(t)
		px := cx + rx*ct
		py := cy + ry*st
		tx, ty := -rx*st, ry*ct
		ox, oy, _ := mdgcNormalize3(ty, -tx, 0)
		ring := make([]uint32, radSegs+1)
		for j := 0; j <= radSegs; j++ {
			v := float64(j) / float64(radSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx, ny, nz := cp*ox, cp*oy, sp
			ring[j] = m.addVertex(px+tubeR*nx, py+tubeR*ny, cz+tubeR*nz, nx, ny, nz, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < radSegs; j++ {
			m.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

func (m *mdgcMesh) addFlame(cx, yBot, cz, maxR, h float64, segs int) {
	// Teardrop / flame profile swept around Y axis.
	levels := [][2]float64{
		{0.00, 0.25},
		{0.18, 0.92},
		{0.42, 1.00},
		{0.70, 0.58},
		{0.90, 0.22},
	}
	rings := make([][]uint32, len(levels))
	for li, lv := range levels {
		fy, fr := lv[0], lv[1]*maxR
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, ny, nz := mdgcNormalize3(ca, 0.35*(fy-0.3), sa)
			ring[s] = m.addVertex(cx+ca*fr, yBot+fy*h, cz+sa*fr, nx, ny, nz, u, fy)
		}
		rings[li] = ring
	}
	for li := 0; li < len(levels)-1; li++ {
		for s := 0; s < segs; s++ {
			m.addQuad(rings[li][s], rings[li+1][s], rings[li+1][s+1], rings[li][s+1])
		}
	}
	apex := m.addVertex(cx, yBot+h, cz, 0, 1, 0, 0.5, 1.0)
	topRing := rings[len(rings)-1]
	for s := 0; s < segs; s++ {
		m.addTri(topRing[s], apex, topRing[s+1])
	}
}

// ============================================================================
// Math, Color, RNG, and Atomic I/O Utilities
// ============================================================================

func mdgcOrthoBasisX(ax, ay, az float64) (float64, float64, float64) {
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mdgcCross(rx, ry, rz, ax, ay, az)
	return mdgcNormalize3(ux, uy, uz)
}

func mdgcCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mdgcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mdgcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mdgcMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mdgcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdgcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdgcCleanZero(v[0]), mdgcCleanZero(v[1]), mdgcCleanZero(v[2])}
}

func mdgcHexVec4(r, g, b uint8, a float32) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mdgcSRGBToLinear(float64(r) / 255.0)),
		Y: float32(mdgcSRGBToLinear(float64(g) / 255.0)),
		Z: float32(mdgcSRGBToLinear(float64(b) / 255.0)),
		W: a,
	}
}

func mdgcSRGBToLinear(c float64) float64 {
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

type mdgcRNG struct {
	state uint64
}

func mdgcNewRNG(seed int64) *mdgcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdgcRNG{state: s}
}

func (r *mdgcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdgcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mdgcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdungeoncell-*.tmp")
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
