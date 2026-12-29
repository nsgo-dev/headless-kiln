package meshdr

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mdrgsDefaultStyle  = "guardian"
	mdrgsDefaultHeight = 3.2
	mdrgsDefaultPlinth = true
	mdrgsDefaultGlow   = true
	mdrgsDefaultSeed   = int64(1)

	mdrgsMinHeight = 0.4
	mdrgsMaxHeight = 25.0
	mdrgsMinDim    = 0.2
	mdrgsMaxDim    = 25.0
)

var MeshdragonstatueCommand = &clikit.Command{
	Name:    "meshdragonstatue",
	Summary: "Generate procedural fantasy dragon statue, imperial bronze dragon pillar, and heraldic dragon bust GLBs (guardian, imperial, bust)",
	Define:  mdrgsDefine,
}

type mdrgsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Plinth bool
	Glow   bool
	Seed   int64
}

type mdrgsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Plinth    bool       `json:"plinth"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdrgsResult struct {
	clikit.Result
	mdrgsReport
}

func mdrgsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		plinth  bool
		glow    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdrgsDefaultStyle, "monument `style`: guardian, imperial, or bust")
	fs.Float64Var(&width, "width", 0, "target X width in `metres` (0 preserves style proportion)")
	fs.Float64Var(&depth, "depth", 0, "target Z depth in `metres` (0 preserves style proportion)")
	fs.Float64Var(&height, "height", mdrgsDefaultHeight, "total monument height in `metres`")
	fs.BoolVar(&plinth, "plinth", mdrgsDefaultPlinth, "include carved pedestal plinth or heraldic shield base")
	fs.BoolVar(&glow, "lit", mdrgsDefaultGlow, "include emissive ruby/jade eyes and glowing pearl orb")
	fs.Int64Var(&seed, "seed", mdrgsDefaultSeed, "deterministic PRNG `seed` for horn curl, tail coil, and wing pitch variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dragonstatue takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dragonstatue needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "guardian", "imperial", "bust":
		default:
			return clikit.Usagef("-style must be guardian, imperial, or bust, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < mdrgsMinHeight || height > mdrgsMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mdrgsMinHeight, mdrgsMaxHeight, height)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 || (width > 0 && (width < mdrgsMinDim || width > mdrgsMaxDim)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mdrgsMinDim, mdrgsMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 || (depth > 0 && (depth < mdrgsMinDim || depth > mdrgsMaxDim)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mdrgsMinDim, mdrgsMaxDim, depth)
		}

		opts := mdrgsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Plinth: plinth,
			Glow:   glow,
			Seed:   seed,
		}

		rep, err := mdrgsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdrgsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdragonstatue"},
			mdrgsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, plinth=%t, glow=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Plinth, rep.Glow,
				rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Materials, submesh buckets, and top-level builder
// -----------------------------------------------------------------------------

type mdrgsMatSpec struct {
	name      string
	color     [3]float64 // linear RGB
	roughness float32
	metallic  float32
	emissive  [3]float64 // linear RGB
}

type mdrgsBuckets struct {
	granite *mdrgsSubmesh
	bronze  *mdrgsSubmesh
	basalt  *mdrgsSubmesh
	gilded  *mdrgsSubmesh
	ruby    *mdrgsSubmesh
	jade    *mdrgsSubmesh
}

func mdrgsNewBuckets() *mdrgsBuckets {
	return &mdrgsBuckets{
		granite: &mdrgsSubmesh{},
		bronze:  &mdrgsSubmesh{},
		basalt:  &mdrgsSubmesh{},
		gilded:  &mdrgsSubmesh{},
		ruby:    &mdrgsSubmesh{},
		jade:    &mdrgsSubmesh{},
	}
}

func mdrgsBuild(opts mdrgsOptions) (*scenemodel.Built, mdrgsReport, error) {
	b := mdrgsNewBuckets()
	rng := mdrgsNewRNG(opts.Seed)

	switch opts.Style {
	case "guardian":
		mdrgsBuildGuardian(opts, rng, b)
	case "imperial":
		mdrgsBuildImperial(opts, rng, b)
	case "bust":
		mdrgsBuildBust(opts, rng, b)
	default:
		return nil, mdrgsReport{}, fmt.Errorf("gen mesh dragonstatue: unsupported style %q", opts.Style)
	}

	allBuckets := []*mdrgsSubmesh{b.granite, b.bronze, b.basalt, b.gilded, b.ruby, b.jade}
	mdrgsFitAndGround(allBuckets, opts.Width, opts.Height, opts.Depth)

	rubyCol := mdrgsSRGBHex(0xe8, 0x1e, 0x2c)
	jadeCol := mdrgsSRGBHex(0x36, 0xeb, 0xa8)

	specs := []struct {
		mesh *mdrgsSubmesh
		spec mdrgsMatSpec
	}{
		{
			mesh: b.granite,
			spec: mdrgsMatSpec{
				name:      "dragon_weathered_granite",
				color:     mdrgsSRGBHex(0x7c, 0x79, 0x72),
				roughness: 0.84,
				metallic:  0.04,
			},
		},
		{
			mesh: b.bronze,
			spec: mdrgsMatSpec{
				name:      "dragon_patinated_bronze",
				color:     mdrgsSRGBHex(0x6e, 0x5c, 0x3b),
				roughness: 0.38,
				metallic:  0.84,
			},
		},
		{
			mesh: b.basalt,
			spec: mdrgsMatSpec{
				name:      "dragon_dark_basalt",
				color:     mdrgsSRGBHex(0x2c, 0x2f, 0x34),
				roughness: 0.78,
				metallic:  0.08,
			},
		},
		{
			mesh: b.gilded,
			spec: mdrgsMatSpec{
				name:      "dragon_gilded_trim",
				color:     mdrgsSRGBHex(0xcf, 0xa5, 0x42),
				roughness: 0.28,
				metallic:  0.92,
			},
		},
		{
			mesh: b.ruby,
			spec: mdrgsMatSpec{
				name:      "dragon_emissive_ruby",
				color:     rubyCol,
				roughness: 0.14,
				metallic:  0.08,
				emissive:  [3]float64{rubyCol[0] * 2.6, rubyCol[1] * 2.6, rubyCol[2] * 2.6},
			},
		},
		{
			mesh: b.jade,
			spec: mdrgsMatSpec{
				name:      "dragon_emissive_jade_pearl",
				color:     jadeCol,
				roughness: 0.16,
				metallic:  0.06,
				emissive:  [3]float64{jadeCol[0] * 2.4, jadeCol[1] * 2.4, jadeCol[2] * 2.4},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: s.spec.name,
			BaseColor: math3d.Vec4{
				X: float32(s.spec.color[0]),
				Y: float32(s.spec.color[1]),
				Z: float32(s.spec.color[2]),
				W: 1.0,
			},
			Roughness: s.spec.roughness,
			Metallic:  s.spec.metallic,
			Emissive: math3d.Vec3{
				X: float32(s.spec.emissive[0]),
				Y: float32(s.spec.emissive[1]),
				Z: float32(s.spec.emissive[2]),
			},
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dragon_statue")
	if err := root.AddChild(node); err != nil {
		return nil, mdrgsReport{}, fmt.Errorf("gen mesh dragonstatue: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dragon_statue": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dragon_statue",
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

	rep := mdrgsReport{
		Style:     opts.Style,
		Width:     mdrgsCleanZero(bMax[0] - bMin[0]),
		Depth:     mdrgsCleanZero(bMax[2] - bMin[2]),
		Height:    mdrgsCleanZero(bMax[1] - bMin[1]),
		Plinth:    opts.Plinth,
		Glow:      opts.Glow,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mdrgsCleanVec3(bMin),
		BoundsMax: mdrgsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdrgsWriteGLB(outPath string, opts mdrgsOptions) (mdrgsReport, error) {
	built, rep, err := mdrgsBuild(opts)
	if err != nil {
		return mdrgsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdrgsReport{}, fmt.Errorf("gen mesh dragonstatue: export glb: %w", err)
	}
	if err := mdrgsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdrgsReport{}, fmt.Errorf("gen mesh dragonstatue: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Guardian — Western Winged Dragon perched on stepped octagonal plinth
// -----------------------------------------------------------------------------

func mdrgsBuildGuardian(opts mdrgsOptions, rng *mdrgsRNG, b *mdrgsBuckets) {
	wingPitch := (rng.float64() - 0.5) * 0.14
	hornCurl := (rng.float64() - 0.5) * 0.12
	tailTwist := (rng.float64() - 0.5) * 0.20

	baseY := 0.0
	if opts.Plinth {
		// Stepped octagonal carved stone plinth.
		mdrgsAddFrustum(b.basalt, 0, 0.0, 0, 0.88, 0.84, 0.16, 8)
		mdrgsAddFrustum(b.basalt, 0, 0.16, 0, 0.74, 0.70, 0.14, 8)
		mdrgsAddFrustum(b.gilded, 0, 0.29, 0, 0.72, 0.70, 0.035, 8)
		// Main tapered octagonal shaft.
		mdrgsAddFrustum(b.basalt, 0, 0.32, 0, 0.58, 0.52, 0.68, 8)
		// Eight corner buttress pilasters around the shaft.
		for i := 0; i < 8; i++ {
			ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
			px := math.Cos(ang) * 0.56
			pz := math.Sin(ang) * 0.56
			mdrgsAddRotatedBox(b.granite, px, 0.66, pz, 0.09, 0.64, 0.11, 0, -ang, 0)
		}
		// Upper cornice collar and granite perch cap.
		mdrgsAddFrustum(b.gilded, 0, 1.00, 0, 0.56, 0.64, 0.05, 8)
		mdrgsAddFrustum(b.granite, 0, 1.05, 0, 0.66, 0.62, 0.12, 8)
		// Front plinth medallion with glowing ruby sigil.
		mdrgsAddRotatedBox(b.gilded, 0, 0.66, 0.57, 0.22, 0.26, 0.05, 0, 0, 0)
		if opts.Glow {
			mdrgsAddEllipsoid(b.ruby, 0, 0.66, 0.60, 0.06, 0.09, 0.03, 12, 8)
		} else {
			mdrgsAddEllipsoid(b.basalt, 0, 0.66, 0.60, 0.06, 0.09, 0.03, 12, 8)
		}
		baseY = 1.17
	}

	// Perched muscular dragon torso along an ascending curve from rump to chest.
	torsoPts := [][3]float64{
		{0, baseY + 0.16, -0.34},
		{0, baseY + 0.30, -0.18},
		{0, baseY + 0.52, -0.02},
		{0, baseY + 0.74, 0.14},
		{0, baseY + 0.90, 0.22},
	}
	torsoRad := []float64{0.18, 0.25, 0.28, 0.30, 0.22}
	mdrgsAddTube(b.granite, torsoPts, torsoRad, 14, true, true)
	// Sculpted broad chest sternum plate.
	mdrgsAddEllipsoid(b.granite, 0, baseY+0.72, 0.24, 0.28, 0.26, 0.22, 14, 10)
	// Ribbed chest scale bands.
	for i := 0; i < 4; i++ {
		t := float64(i) / 3.0
		y := baseY + 0.48 + t*0.36
		z := 0.22 + t*0.14
		mdrgsAddRotatedBox(b.gilded, 0, y, z, 0.22-t*0.03, 0.032, 0.08, -0.35, 0, 0)
	}

	// Muscular hindquarters / haunches and clawed feet gripping plinth.
	for _, side := range []float64{-1, 1} {
		// Thigh mass.
		mdrgsAddEllipsoid(b.granite, side*0.26, baseY+0.26, -0.16, 0.16, 0.20, 0.22, 12, 8)
		// Lower leg to ankle.
		hindPts := [][3]float64{
			{side * 0.28, baseY + 0.26, -0.18},
			{side * 0.34, baseY + 0.14, -0.26},
			{side * 0.32, baseY + 0.05, -0.10},
		}
		mdrgsAddTube(b.granite, hindPts, []float64{0.11, 0.08, 0.07}, 10, true, true)
		// Foreleg planted near the front rim of the perch.
		forePts := [][3]float64{
			{side * 0.27, baseY + 0.68, 0.16},
			{side * 0.34, baseY + 0.42, 0.26},
			{side * 0.29, baseY + 0.14, 0.34},
			{side * 0.28, baseY + 0.04, 0.40},
		}
		mdrgsAddTube(b.granite, forePts, []float64{0.11, 0.09, 0.075, 0.07}, 10, true, true)
		// 3 curved talons on each forepaw and hindpaw.
		for _, paw := range [][3]float64{
			{side * 0.28, baseY + 0.03, 0.43},
			{side * 0.32, baseY + 0.03, -0.06},
		} {
			for c := -1; c <= 1; c++ {
				dx := float64(c) * 0.045
				clawPts := [][3]float64{
					{paw[0] + dx, paw[1] + 0.02, paw[2]},
					{paw[0] + dx*1.3, paw[1] + 0.01, paw[2] + 0.08},
					{paw[0] + dx*1.4, paw[1] - 0.05, paw[2] + 0.11},
				}
				mdrgsAddTube(b.gilded, clawPts, []float64{0.024, 0.016, 0.004}, 6, true, true)
			}
		}
	}

	// Arched S-curve neck rising from chest to proud forward-gazing head.
	neckPts := [][3]float64{
		{0, baseY + 0.86, 0.18},
		{0, baseY + 1.06, 0.06},
		{0, baseY + 1.28, 0.02},
		{0, baseY + 1.48, 0.14},
		{0, baseY + 1.56, 0.30},
	}
	neckRad := []float64{0.20, 0.165, 0.14, 0.125, 0.115}
	mdrgsAddTube(b.granite, neckPts, neckRad, 12, true, true)

	// Sculpted dragon head at top of neck.
	headY := baseY + 1.58
	headZ := 0.36
	mdrgsAddGuardianHead(b, 0, headY, headZ, 1.0, hornCurl, opts.Glow)

	// Dorsal ridge spines along the neck and back.
	spinePts := [][3]float64{
		{0, baseY + 1.52, 0.18},
		{0, baseY + 1.38, 0.02},
		{0, baseY + 1.18, -0.05},
		{0, baseY + 0.98, 0.00},
		{0, baseY + 0.76, -0.08},
		{0, baseY + 0.56, -0.18},
		{0, baseY + 0.36, -0.30},
	}
	for i, sp := range spinePts {
		sz := 0.11 - float64(i)*0.006
		mdrgsAddSpineFin(b.granite, sp[0], sp[1], sp[2], sz*0.32, sz*1.2, sz*0.9, -0.45)
		mdrgsAddSpineFin(b.gilded, sp[0], sp[1]+sz*0.45, sp[2]-sz*0.18, sz*0.14, sz*0.55, sz*0.36, -0.45)
	}

	// Swept-back ribbed bat-like wings (left & right).
	for _, side := range []float64{-1, 1} {
		sh := [3]float64{side * 0.22, baseY + 0.86, 0.04}
		el := [3]float64{side * 0.56, baseY + 1.16 + wingPitch*0.3, -0.16}
		wr := [3]float64{side * 0.84, baseY + 1.62 + wingPitch, -0.06}

		// Wing arm bones.
		mdrgsAddTube(b.granite, [][3]float64{sh, el, wr}, []float64{0.085, 0.068, 0.055}, 10, true, true)
		// Gilded wing-wrist thumb claw spur.
		spurTip := [3]float64{wr[0] + side*0.09, wr[1] + 0.14, wr[2] + 0.10}
		mdrgsAddTube(b.gilded, [][3]float64{wr, spurTip}, []float64{0.032, 0.005}, 6, true, true)

		// Four radiating wing finger ribs.
		fTips := [][3]float64{
			{side * 1.42, baseY + 1.88 + wingPitch*1.2, -0.34},
			{side * 1.38, baseY + 1.38 + wingPitch*0.8, -0.52},
			{side * 1.06, baseY + 0.96 + wingPitch*0.4, -0.58},
			{side * 0.66, baseY + 0.68, -0.48},
		}
		flank := [3]float64{side * 0.24, baseY + 0.54, -0.18}
		for _, tip := range fTips {
			mid := [3]float64{
				(wr[0]+tip[0])*0.5 + side*0.04,
				(wr[1]+tip[1])*0.5 + 0.06,
				(wr[2]+tip[2])*0.5 + 0.02,
			}
			mdrgsAddTube(b.granite, [][3]float64{wr, mid, tip}, []float64{0.038, 0.026, 0.012}, 8, true, true)
		}
		// Solid double-sided scalloped wing membrane slabs between fingers.
		memThick := 0.024
		for i := 0; i < len(fTips)-1; i++ {
			mdrgsAddWingMembrane(b.granite, wr, fTips[i], fTips[i+1], memThick, side)
		}
		// Inner wing membrane connecting innermost finger back to flank and elbow.
		mdrgsAddWingMembrane(b.granite, wr, fTips[len(fTips)-1], flank, memThick, side)
		mdrgsAddWingMembrane(b.granite, sh, el, wr, memThick, side)
		mdrgsAddWingMembrane(b.granite, sh, wr, flank, memThick, side)
	}

	// Coiled tail wrapping down around the octagonal pedestal.
	var tailPts [][3]float64
	var tailRad []float64
	if opts.Plinth {
		const nSeg = 22
		for i := 0; i < nSeg; i++ {
			t := float64(i) / float64(nSeg-1)
			var p [3]float64
			if t < 0.22 {
				u := t / 0.22
				p = [3]float64{
					math.Sin(u*math.Pi*0.5) * 0.22,
					baseY + 0.14 - u*0.24,
					-0.36 - u*0.28,
				}
			} else {
				u := (t - 0.22) / 0.78
				ang := -math.Pi*0.5 + u*(math.Pi*1.45+tailTwist)
				rad := 0.65 + (1.0-u)*0.02 + u*0.14
				p = [3]float64{
					math.Cos(ang) * rad,
					baseY - 0.10 - u*0.86,
					math.Sin(ang) * rad,
				}
			}
			tailPts = append(tailPts, p)
			tailRad = append(tailRad, 0.13*(1.0-t*0.78)+0.022)
		}
	} else {
		const nSeg = 16
		for i := 0; i < nSeg; i++ {
			t := float64(i) / float64(nSeg-1)
			ang := -math.Pi*0.5 + t*(math.Pi*1.2+tailTwist)
			rad := 0.36 + t*0.30
			p := [3]float64{
				math.Cos(ang) * rad,
				baseY + 0.14*(1.0-t) + 0.04,
				math.Sin(ang) * rad,
			}
			tailPts = append(tailPts, p)
			tailRad = append(tailRad, 0.12*(1.0-t*0.78)+0.02)
		}
	}
	mdrgsAddTube(b.granite, tailPts, tailRad, 10, true, true)
	// Barbed gilded spade tip at the tail end.
	endP := tailPts[len(tailPts)-1]
	prevP := tailPts[len(tailPts)-2]
	dir := mdrgsNorm3(mdrgsSub3(endP, prevP))
	mdrgsAddSpadeTip(b.gilded, endP, dir, 0.18, 0.11, 0.03)
}

func mdrgsAddGuardianHead(b *mdrgsBuckets, cx, cy, cz, scale, hornCurl float64, glow bool) {
	// Cranium.
	mdrgsAddEllipsoid(b.granite, cx, cy+0.02*scale, cz, 0.14*scale, 0.12*scale, 0.17*scale, 12, 8)
	// Heavy brow ridges.
	for _, side := range []float64{-1, 1} {
		mdrgsAddRotatedBox(b.granite, cx+side*0.095*scale, cy+0.075*scale, cz+0.08*scale,
			0.055*scale, 0.04*scale, 0.15*scale, 0.12, side*0.18, -side*0.20)
	}
	// Elongated upper snout.
	snoutPts := [][3]float64{
		{cx, cy + 0.02*scale, cz + 0.10*scale},
		{cx, cy + 0.00*scale, cz + 0.28*scale},
		{cx, cy - 0.01*scale, cz + 0.42*scale},
	}
	mdrgsAddTube(b.granite, snoutPts, []float64{0.105 * scale, 0.082 * scale, 0.056 * scale}, 10, true, true)
	// Snout nasal crest.
	mdrgsAddSpineFin(b.gilded, cx, cy+0.05*scale, cz+0.36*scale, 0.025*scale, 0.08*scale, 0.07*scale, -0.3)

	// Open lower jaw.
	jawPts := [][3]float64{
		{cx, cy - 0.06*scale, cz + 0.06*scale},
		{cx, cy - 0.11*scale, cz + 0.24*scale},
		{cx, cy - 0.12*scale, cz + 0.38*scale},
	}
	mdrgsAddTube(b.granite, jawPts, []float64{0.078 * scale, 0.062 * scale, 0.042 * scale}, 8, true, true)

	// Sculpted fangs.
	for _, side := range []float64{-1, 1} {
		for _, fz := range []float64{0.26, 0.35} {
			mdrgsAddFrustum(b.gilded, cx+side*0.048*scale, cy-0.065*scale, cz+fz*scale,
				0.004*scale, 0.015*scale, 0.048*scale, 6)
			mdrgsAddFrustum(b.gilded, cx+side*0.042*scale, cy-0.095*scale, cz+(fz-0.02)*scale,
				0.012*scale, 0.003*scale, 0.036*scale, 6)
		}
	}

	// Swept-back curved twin primary horns + secondary cheek horns.
	for _, side := range []float64{-1, 1} {
		hPts := [][3]float64{
			{cx + side*0.08*scale, cy + 0.09*scale, cz - 0.02*scale},
			{cx + side*0.18*scale, cy + 0.20*scale, cz - 0.18*scale},
			{cx + side*(0.24+hornCurl*0.4)*scale, cy + 0.30*scale, cz - 0.38*scale},
			{cx + side*(0.22+hornCurl*0.6)*scale, cy + 0.36*scale, cz - 0.54*scale},
		}
		mdrgsAddTube(b.gilded, hPts, []float64{0.042 * scale, 0.032 * scale, 0.020 * scale, 0.005 * scale}, 8, true, true)

		// Lower cheek horn.
		cPts := [][3]float64{
			{cx + side*0.11*scale, cy - 0.02*scale, cz - 0.02*scale},
			{cx + side*0.19*scale, cy - 0.04*scale, cz - 0.16*scale},
			{cx + side*0.21*scale, cy - 0.03*scale, cz - 0.27*scale},
		}
		mdrgsAddTube(b.granite, cPts, []float64{0.028 * scale, 0.018 * scale, 0.005 * scale}, 6, true, true)

		// Glowing ruby gem eyes (or dark basalt sockets when glow=false).
		eyeBucket := b.basalt
		if glow {
			eyeBucket = b.ruby
		}
		mdrgsAddEllipsoid(eyeBucket, cx+side*0.092*scale, cy+0.035*scale, cz+0.12*scale,
			0.026*scale, 0.020*scale, 0.030*scale, 10, 8)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Imperial — Coiled Eastern Bronze Dragon spiraling up a temple pillar
// -----------------------------------------------------------------------------

func mdrgsBuildImperial(opts mdrgsOptions, rng *mdrgsRNG, b *mdrgsBuckets) {
	coilPhase := (rng.float64() - 0.5) * 0.25
	whiskerWave := (rng.float64() - 0.5) * 0.16

	baseY := 0.0
	if opts.Plinth {
		// Stepped circular/octagonal dark basalt temple base with gilded lotus collar.
		mdrgsAddFrustum(b.basalt, 0, 0.0, 0, 0.72, 0.68, 0.14, 16)
		mdrgsAddFrustum(b.basalt, 0, 0.14, 0, 0.58, 0.54, 0.12, 16)
		mdrgsAddFrustum(b.gilded, 0, 0.26, 0, 0.55, 0.50, 0.04, 16)
		// Sculpted bronze cloud-scroll volutes around the pillar foot.
		for i := 0; i < 6; i++ {
			ang := float64(i)*math.Pi/3.0 + coilPhase*0.4
			cx := math.Cos(ang) * 0.44
			cz := math.Sin(ang) * 0.44
			mdrgsAddTorus(b.bronze, cx, 0.34, cz, 0.11, 0.042, 14, 8, ang+math.Pi*0.5)
			mdrgsAddEllipsoid(b.bronze, cx*1.12, 0.31, cz*1.12, 0.09, 0.06, 0.09, 10, 6)
		}
		baseY = 0.30
	}

	// Tall carved temple pillar core with gilded collar bands and flared capital.
	pillarH := 2.45
	mdrgsAddFrustum(b.basalt, 0, baseY, 0, 0.27, 0.24, pillarH, 16)
	for _, bandY := range []float64{baseY + 0.08, baseY + pillarH*0.5, baseY + pillarH - 0.12} {
		mdrgsAddTorus(b.gilded, 0, bandY, 0, 0.275, 0.026, 20, 8, 0)
	}
	// Ornate flared temple pillar capital.
	capY := baseY + pillarH
	mdrgsAddFrustum(b.basalt, 0, capY, 0, 0.25, 0.42, 0.16, 12)
	mdrgsAddFrustum(b.gilded, 0, capY+0.16, 0, 0.44, 0.42, 0.05, 12)
	mdrgsAddFrustum(b.basalt, 0, capY+0.21, 0, 0.40, 0.34, 0.08, 12)

	// Continuous sinuous helical Eastern bronze dragon body coiling 1.85 turns up the pillar.
	const nCoil = 48
	coilPts := make([][3]float64, nCoil)
	coilRad := make([]float64, nCoil)
	for i := 0; i < nCoil; i++ {
		t := float64(i) / float64(nCoil-1)
		ang := coilPhase + t*math.Pi*3.70
		// Radial undulation gives an organic serpentine feel.
		rad := 0.37 + 0.045*math.Sin(t*math.Pi*4.0)
		if t > 0.85 {
			// Arch neck forward at the top toward the viewer (+Z).
			u := (t - 0.85) / 0.15
			ang = coilPhase + 0.85*math.Pi*3.70 + u*(math.Pi*0.5-math.Mod(coilPhase+0.85*math.Pi*3.70, 2*math.Pi))
			rad = 0.37 + u*0.18
		}
		y := baseY + 0.16 + t*(pillarH-0.18) + 0.03*math.Sin(t*math.Pi*6.0)
		coilPts[i] = [3]float64{math.Cos(ang) * rad, y, math.Sin(ang) * rad}
		// Taper smoothly from tail tip up to thick mid-body and sleek neck.
		profile := math.Sin(math.Pow(t, 0.65) * math.Pi * 0.92)
		coilRad[i] = 0.038 + 0.092*profile
	}
	mdrgsAddTube(b.bronze, coilPts, coilRad, 14, true, true)

	// Gilded dorsal crest fins along the outer spine of the helical dragon.
	for i := 3; i < nCoil-2; i += 2 {
		p := coilPts[i]
		out := mdrgsNorm3([3]float64{p[0], 0.15, p[2]})
		finPos := [3]float64{p[0] + out[0]*coilRad[i]*0.95, p[1] + 0.03, p[2] + out[2]*coilRad[i]*0.95}
		yaw := math.Atan2(out[0], out[2])
		mdrgsAddRotatedBox(b.gilded, finPos[0], finPos[1], finPos[2], 0.022, 0.075, 0.065, 0.25, yaw, 0)
	}

	// Flaming tufted tail plume at the base of the coil.
	tail0 := coilPts[0]
	tailDir := mdrgsNorm3(mdrgsSub3(coilPts[0], coilPts[1]))
	mdrgsAddSpadeTip(b.gilded, tail0, tailDir, 0.22, 0.10, 0.03)

	// Eastern imperial dragon head emerging near the top front of the pillar.
	headP := coilPts[nCoil-1]
	hx, hy, hz := headP[0], headP[1]+0.04, headP[2]+0.08
	// Cranium & snout facing +Z slightly downward toward the pearl.
	mdrgsAddEllipsoid(b.bronze, hx, hy+0.03, hz, 0.135, 0.115, 0.165, 12, 8)
	snoutPts := [][3]float64{
		{hx, hy + 0.02, hz + 0.10},
		{hx, hy - 0.01, hz + 0.26},
		{hx, hy - 0.02, hz + 0.37},
	}
	mdrgsAddTube(b.bronze, snoutPts, []float64{0.105, 0.092, 0.075}, 10, true, true)
	// Flared Eastern dragon nostrils.
	for _, side := range []float64{-1, 1} {
		mdrgsAddEllipsoid(b.gilded, hx+side*0.055, hy+0.025, hz+0.34, 0.030, 0.024, 0.034, 8, 6)
	}
	// Open lower jaw with beard tufts and fangs.
	jawPts := [][3]float64{
		{hx, hy - 0.06, hz + 0.05},
		{hx, hy - 0.13, hz + 0.22},
		{hx, hy - 0.14, hz + 0.34},
	}
	mdrgsAddTube(b.bronze, jawPts, []float64{0.072, 0.058, 0.044}, 8, true, true)
	// Flowing chin beard.
	beardPts := [][3]float64{
		{hx, hy - 0.15, hz + 0.24},
		{hx, hy - 0.26, hz + 0.28},
		{hx, hy - 0.35, hz + 0.22},
	}
	mdrgsAddTube(b.gilded, beardPts, []float64{0.042, 0.028, 0.008}, 8, true, true)

	// Stag-like branched imperial antler horns, flowing mane plumes, and long curved whiskers.
	for _, side := range []float64{-1, 1} {
		antlerMain := [][3]float64{
			{hx + side*0.07, hy + 0.10, hz - 0.02},
			{hx + side*0.16, hy + 0.24, hz - 0.16},
			{hx + side*0.24, hy + 0.40, hz - 0.30},
			{hx + side*0.22, hy + 0.50, hz - 0.36},
		}
		mdrgsAddTube(b.gilded, antlerMain, []float64{0.030, 0.022, 0.015, 0.005}, 8, true, true)
		// Antler fork tine.
		tine := [][3]float64{
			{hx + side*0.16, hy + 0.24, hz - 0.16},
			{hx + side*0.26, hy + 0.30, hz - 0.14},
			{hx + side*0.32, hy + 0.38, hz - 0.16},
		}
		mdrgsAddTube(b.gilded, tine, []float64{0.018, 0.012, 0.004}, 6, true, true)

		// Long sinuous curving whisker / barbel trailing from snout.
		whisker := [][3]float64{
			{hx + side*0.075, hy - 0.01, hz + 0.30},
			{hx + side*0.22, hy - 0.04 + whiskerWave*0.4, hz + 0.34},
			{hx + side*0.36, hy - 0.14 - whiskerWave*0.3, hz + 0.22},
			{hx + side*0.44, hy - 0.28 + whiskerWave*0.5, hz + 0.06},
		}
		mdrgsAddTube(b.gilded, whisker, []float64{0.015, 0.012, 0.009, 0.004}, 6, true, true)

		// Flowing flame-like mane plumes behind skull.
		mane := [][3]float64{
			{hx + side*0.11, hy + 0.02, hz - 0.06},
			{hx + side*0.20, hy + 0.06, hz - 0.22},
			{hx + side*0.24, hy + 0.12, hz - 0.36},
		}
		mdrgsAddTube(b.bronze, mane, []float64{0.045, 0.032, 0.010}, 6, true, true)

		// Glowing jade gem eyes.
		eyeBucket := b.basalt
		if opts.Glow {
			eyeBucket = b.jade
		}
		mdrgsAddEllipsoid(eyeBucket, hx+side*0.088, hy+0.045, hz+0.12, 0.025, 0.020, 0.028, 10, 8)
	}

	// Four grasping limbs: lower pair gripping the pillar, upper pair clutching the glowing pearl orb.
	pearlPos := [3]float64{hx, hy - 0.44, hz + 0.26}
	for _, side := range []float64{-1, 1} {
		// Upper forelimb reaching from upper coil toward the pearl orb.
		src := coilPts[nCoil-8]
		arm := [][3]float64{
			{src[0] + side*0.08, src[1], src[2]},
			{hx + side*0.34, hy - 0.32, hz + 0.06},
			{pearlPos[0] + side*0.16, pearlPos[1] - 0.02, pearlPos[2] - 0.02},
		}
		mdrgsAddTube(b.bronze, arm, []float64{0.062, 0.048, 0.040}, 8, true, true)
		// Three gilded imperial claws curved around the pearl.
		for c := -1; c <= 1; c++ {
			cy := pearlPos[1] + float64(c)*0.055
			claw := [][3]float64{
				{pearlPos[0] + side*0.16, cy, pearlPos[2] - 0.02},
				{pearlPos[0] + side*0.13, cy, pearlPos[2] + 0.07},
			}
			mdrgsAddTube(b.gilded, claw, []float64{0.016, 0.004}, 6, true, true)
		}

		// Lower hindlimb gripping the mid-pillar.
		hSrc := coilPts[16]
		leg := [][3]float64{
			hSrc,
			{hSrc[0]*1.15 + side*0.12, hSrc[1] - 0.14, hSrc[2] * 1.15},
			{hSrc[0]*0.72 + side*0.06, hSrc[1] - 0.26, hSrc[2] * 0.72},
		}
		mdrgsAddTube(b.bronze, leg, []float64{0.060, 0.046, 0.038}, 8, true, true)
	}

	// Glowing jade pearl orb with gilded equatorial ring.
	pearlBucket := b.bronze
	if opts.Glow {
		pearlBucket = b.jade
	}
	mdrgsAddEllipsoid(pearlBucket, pearlPos[0], pearlPos[1], pearlPos[2], 0.125, 0.125, 0.125, 16, 12)
	mdrgsAddTorus(b.gilded, pearlPos[0], pearlPos[1], pearlPos[2], 0.145, 0.014, 18, 6, 0.3)
}

// -----------------------------------------------------------------------------
// Style 3: Bust — Gatehouse Dragon Head Trophy Bust on Heraldic Shield Plinth
// -----------------------------------------------------------------------------

func mdrgsBuildBust(opts mdrgsOptions, rng *mdrgsRNG, b *mdrgsBuckets) {
	hornCurl := (rng.float64() - 0.5) * 0.15
	jawOpen := 0.04 + rng.float64()*0.04

	baseY := 0.0
	if opts.Plinth {
		// Stepped stone trophy pedestal base.
		mdrgsAddFrustum(b.basalt, 0, 0.0, 0.04, 0.62, 0.58, 0.12, 8)
		mdrgsAddFrustum(b.gilded, 0, 0.12, 0.04, 0.56, 0.52, 0.035, 8)
		mdrgsAddFrustum(b.granite, 0, 0.155, 0.04, 0.50, 0.44, 0.14, 8)
		// Upright Gothic heraldic heater shield backing plate.
		mdrgsAddHeraldicShield(b.basalt, b.gilded, 0, 1.02, -0.18, 0.64, 0.86, 0.09)
		baseY = 0.30
	}

	// Thick muscular arched neck emerging forward from the heraldic mount.
	neckPts := [][3]float64{
		{0, baseY + 0.40, -0.14},
		{0, baseY + 0.56, 0.06},
		{0, baseY + 0.78, 0.22},
		{0, baseY + 0.96, 0.32},
	}
	neckRad := []float64{0.28, 0.25, 0.22, 0.19}
	mdrgsAddTube(b.granite, neckPts, neckRad, 16, true, true)

	// Overlapping armored throat scales along the front of the neck.
	for i := 0; i < 5; i++ {
		t := float64(i) / 4.0
		sy := baseY + 0.36 + t*0.48
		sz := 0.14 + t*0.24
		mdrgsAddRotatedBox(b.gilded, 0, sy, sz, 0.24-t*0.04, 0.042, 0.09, -0.40, 0, 0)
	}
	// Flanking gilded collar scrolls where the neck meets the shield.
	for _, side := range []float64{-1, 1} {
		mdrgsAddTorus(b.gilded, side*0.29, baseY+0.44, -0.06, 0.11, 0.032, 14, 8, side*0.5)
	}

	// Monumental roaring dragon head.
	hx, hy, hz := 0.0, baseY+1.04, 0.42
	// Sculpted broad cranium and flared cheek plates.
	mdrgsAddEllipsoid(b.granite, hx, hy+0.04, hz, 0.22, 0.19, 0.26, 16, 10)
	for _, side := range []float64{-1, 1} {
		mdrgsAddRotatedBox(b.granite, hx+side*0.17, hy+0.11, hz+0.12, 0.08, 0.06, 0.24, 0.10, side*0.20, -side*0.22)
		mdrgsAddRotatedBox(b.granite, hx+side*0.19, hy-0.05, hz+0.04, 0.07, 0.09, 0.18, 0, side*0.25, side*0.18)
	}

	// Upper roaring snout.
	snoutPts := [][3]float64{
		{hx, hy + 0.05, hz + 0.14},
		{hx, hy + 0.04, hz + 0.42},
		{hx, hy + 0.02, hz + 0.64},
	}
	mdrgsAddTube(b.granite, snoutPts, []float64{0.165, 0.132, 0.092}, 12, true, true)
	// Nasal bridge horn & flared nostrils.
	mdrgsAddSpineFin(b.gilded, hx, hy+0.12, hz+0.55, 0.035, 0.13, 0.10, -0.25)
	for _, side := range []float64{-1, 1} {
		mdrgsAddEllipsoid(b.granite, hx+side*0.072, hy+0.06, hz+0.58, 0.042, 0.034, 0.048, 8, 6)
	}

	// Wide-open lowered mandible.
	jawPts := [][3]float64{
		{hx, hy - 0.10, hz + 0.06},
		{hx, hy - 0.24 - jawOpen, hz + 0.34},
		{hx, hy - 0.27 - jawOpen*1.2, hz + 0.56},
	}
	mdrgsAddTube(b.granite, jawPts, []float64{0.125, 0.096, 0.066}, 10, true, true)
	// Sculpted curled tongue inside the open maw.
	tonguePts := [][3]float64{
		{hx, hy - 0.14, hz + 0.18},
		{hx, hy - 0.18 - jawOpen*0.5, hz + 0.36},
		{hx, hy - 0.16 - jawOpen*0.5, hz + 0.50},
	}
	mdrgsAddTube(b.basalt, tonguePts, []float64{0.055, 0.042, 0.020}, 8, true, true)

	// Upper and lower rows of curved gilded fangs.
	for _, side := range []float64{-1, 1} {
		for _, fz := range []float64{0.34, 0.46, 0.56} {
			mdrgsAddFrustum(b.gilded, hx+side*0.078, hy-0.11, hz+fz, 0.005, 0.024, 0.095, 6)
			mdrgsAddFrustum(b.gilded, hx+side*0.066, hy-0.21-jawOpen, hz+fz-0.03, 0.020, 0.005, 0.075, 6)
		}
	}

	// Dramatic sweeping primary horns, secondary crown spikes, and jaw horns.
	for _, side := range []float64{-1, 1} {
		pHorn := [][3]float64{
			{hx + side*0.13, hy + 0.14, hz - 0.04},
			{hx + side*0.30, hy + 0.32, hz - 0.24},
			{hx + side*(0.44+hornCurl*0.5), hy + 0.52, hz - 0.42},
			{hx + side*(0.40+hornCurl*0.7), hy + 0.68, hz - 0.50},
		}
		mdrgsAddTube(b.gilded, pHorn, []float64{0.068, 0.052, 0.034, 0.008}, 10, true, true)

		// Secondary mid-crown horn.
		sHorn := [][3]float64{
			{hx + side*0.18, hy + 0.04, hz - 0.06},
			{hx + side*0.34, hy + 0.08, hz - 0.24},
			{hx + side*0.42, hy + 0.14, hz - 0.38},
		}
		mdrgsAddTube(b.granite, sHorn, []float64{0.046, 0.030, 0.007}, 8, true, true)

		// Lower jaw flare horn.
		jHorn := [][3]float64{
			{hx + side*0.16, hy - 0.10, hz - 0.02},
			{hx + side*0.28, hy - 0.15, hz - 0.16},
			{hx + side*0.32, hy - 0.18, hz - 0.26},
		}
		mdrgsAddTube(b.gilded, jHorn, []float64{0.036, 0.022, 0.006}, 6, true, true)

		// Glowing ruby gem eyes.
		eyeBucket := b.basalt
		if opts.Glow {
			eyeBucket = b.ruby
		}
		mdrgsAddEllipsoid(eyeBucket, hx+side*0.145, hy+0.065, hz+0.19, 0.042, 0.032, 0.048, 12, 8)
	}

	// Emissive throat ember core visible inside the roaring mouth.
	if opts.Glow {
		mdrgsAddEllipsoid(b.ruby, hx, hy-0.08, hz+0.18, 0.065, 0.055, 0.065, 10, 8)
	}

	// Sculpted dorsal neck crest spines behind the skull.
	for i := 0; i < 4; i++ {
		t := float64(i) / 3.0
		sy := hy + 0.16 - t*0.34
		sz := hz - 0.16 - t*0.28
		mdrgsAddSpineFin(b.granite, hx, sy, sz, 0.042, 0.18-t*0.03, 0.13-t*0.02, -0.55)
		mdrgsAddSpineFin(b.gilded, hx, sy+0.06, sz-0.03, 0.018, 0.09, 0.055, -0.55)
	}
}

// -----------------------------------------------------------------------------
// Geometry container, scaling, and procedural primitives
// -----------------------------------------------------------------------------

type mdrgsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdrgsSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdrgsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdrgsSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdrgsSubmesh) addFlatTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := mdrgsSub3(p1, p0)
	e2 := mdrgsSub3(p2, p0)
	nx, ny, nz := mdrgsCross3(e1[0], e1[1], e1[2], e2[0], e2[1], e2[2])
	nx, ny, nz = mdrgsNormalize3(nx, ny, nz)
	a := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, uv0[0], uv0[1])
	b := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uv1[0], uv1[1])
	c := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uv2[0], uv2[1])
	m.addTri(a, b, c)
}

func (m *mdrgsSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64) {
	m.addFlatTri(p0, p1, p2, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1})
	m.addFlatTri(p0, p2, p3, [2]float64{0, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

// mdrgsFitAndGround scales all submeshes to target height (and optional explicit width/depth),
// centers X/Z around the origin, and grounds the minimum Y to exactly 0.
func mdrgsFitAndGround(buckets []*mdrgsSubmesh, targetW, targetH, targetD float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	any := false
	for _, b := range buckets {
		for _, p := range b.positions {
			any = true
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
	if !any {
		return
	}

	spanX := maxX - minX
	spanY := maxY - minY
	spanZ := maxZ - minZ
	if spanY < 1e-6 {
		spanY = 1
	}

	sy := targetH / spanY
	sx := sy
	sz := sy
	if targetW > 0 && spanX > 1e-6 {
		sx = targetW / spanX
	}
	if targetD > 0 && spanZ > 1e-6 {
		sz = targetD / spanZ
	}

	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, b := range buckets {
		for i := range b.positions {
			p := b.positions[i]
			b.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := b.normals[i]
			nx, ny, nz := mdrgsNormalize3(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ)
			b.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

func mdrgsAddFrustum(m *mdrgsSubmesh, cx, y0, cz, rBot, rTop, height float64, segs int) {
	if segs < 3 || height <= 1e-6 {
		return
	}
	y1 := y0 + height
	slope := (rBot - rTop) / height
	ringBot := make([]uint32, segs+1)
	ringTop := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mdrgsNormalize3(ca, slope, sa)
		ringBot[s] = m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, nx, ny, nz, u, 0)
		ringTop[s] = m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for s := 0; s < segs; s++ {
		m.addTri(ringBot[s], ringTop[s], ringTop[s+1])
		m.addTri(ringBot[s], ringTop[s+1], ringBot[s+1])
	}
	if rBot > 1e-6 {
		cBot := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[s] = m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, 0, -1, 0, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cBot, capRing[s], capRing[s+1])
		}
	}
	if rTop > 1e-6 {
		cTop := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[s] = m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cTop, capRing[s+1], capRing[s])
		}
	}
}

func mdrgsAddEllipsoid(m *mdrgsSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 3 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			nx, ny, nz := mdrgsNormalize3(dx/math.Max(rx, 1e-6), dy/math.Max(ry, 1e-6), dz/math.Max(rz, 1e-6))
			grid[r][s] = m.addVertex(cx+dx*rx, cy+dy*ry, cz+dz*rz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a, b := grid[r][s], grid[r+1][s]
			c, d := grid[r+1][s+1], grid[r][s+1]
			if r > 0 {
				m.addTri(a, d, b)
			}
			if r < rings-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

func mdrgsAddRotatedBox(m *mdrgsSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	rot := func(x, y, z float64) [3]float64 {
		// Apply X, Y, Z Euler rotations.
		cxr, sxr := math.Cos(rx), math.Sin(rx)
		y, z = y*cxr-z*sxr, y*sxr+z*cxr
		cyr, syr := math.Cos(ry), math.Sin(ry)
		x, z = x*cyr+z*syr, -x*syr+z*cyr
		czr, szr := math.Cos(rz), math.Sin(rz)
		x, y = x*czr-y*szr, x*szr+y*czr
		return [3]float64{cx + x, cy + y, cz + z}
	}
	v000 := rot(-hx, -hy, -hz)
	v100 := rot(hx, -hy, -hz)
	v110 := rot(hx, hy, -hz)
	v010 := rot(-hx, hy, -hz)
	v001 := rot(-hx, -hy, hz)
	v101 := rot(hx, -hy, hz)
	v111 := rot(hx, hy, hz)
	v011 := rot(-hx, hy, hz)

	m.addFlatQuad(v001, v101, v111, v011) // +Z
	m.addFlatQuad(v100, v000, v010, v110) // -Z
	m.addFlatQuad(v101, v100, v110, v111) // +X
	m.addFlatQuad(v000, v001, v011, v010) // -X
	m.addFlatQuad(v011, v111, v110, v010) // +Y
	m.addFlatQuad(v000, v100, v101, v001) // -Y
}

func mdrgsAddTorus(m *mdrgsSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int, yaw float64) {
	if majSegs < 6 || minSegs < 4 {
		return
	}
	cyw, syw := math.Cos(yaw), math.Sin(yaw)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		a := u * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			b := v * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			r := majorR + minorR*cb
			lx := r * ca
			ly := minorR * sb
			lz := r * sa
			nx := cb * ca
			ny := sb
			nz := cb * sa
			wx := lx*cyw + lz*syw
			wz := -lx*syw + lz*cyw
			wnx := nx*cyw + nz*syw
			wnz := -nx*syw + nz*cyw
			grid[i][j] = m.addVertex(cx+wx, cy+ly, cz+wz, wnx, ny, wnz, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a, b := grid[i][j], grid[i+1][j]
			c, d := grid[i+1][j+1], grid[i][j+1]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

func mdrgsAddTube(m *mdrgsSubmesh, pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || len(pts) != len(radii) || segs < 3 {
		return
	}
	n := len(pts)
	t0 := mdrgsNorm3(mdrgsSub3(pts[1], pts[0]))
	tangent := t0
	uAxis, vAxis := mdrgsOrthoBasis(tangent)

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		var curT [3]float64
		if i == 0 {
			curT = mdrgsSub3(pts[1], pts[0])
		} else if i == n-1 {
			curT = mdrgsSub3(pts[n-1], pts[n-2])
		} else {
			curT = mdrgsSub3(pts[i+1], pts[i-1])
		}
		newT := mdrgsNorm3(curT)
		if i > 0 {
			dot := uAxis[0]*newT[0] + uAxis[1]*newT[1] + uAxis[2]*newT[2]
			ux, uy, uz := mdrgsNormalize3(uAxis[0]-newT[0]*dot, uAxis[1]-newT[1]*dot, uAxis[2]-newT[2]*dot)
			uAxis = [3]float64{ux, uy, uz}
			vx, vy, vz := mdrgsCross3(newT[0], newT[1], newT[2], uAxis[0], uAxis[1], uAxis[2])
			vx, vy, vz = mdrgsNormalize3(vx, vy, vz)
			vAxis = [3]float64{vx, vy, vz}
		}
		tangent = newT

		p := pts[i]
		r := radii[i]
		vCoord := float64(i) / float64(n-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := uAxis[0]*ca + vAxis[0]*sa
			ny := uAxis[1]*ca + vAxis[1]*sa
			nz := uAxis[2]*ca + vAxis[2]*sa
			rings[i][s] = m.addVertex(p[0]+nx*r, p[1]+ny*r, p[2]+nz*r, nx, ny, nz, uCoord, vCoord)
		}
	}
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			a, b := rings[i][s], rings[i][s+1]
			c, d := rings[i+1][s+1], rings[i+1][s]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
	if capStart && radii[0] > 1e-6 {
		p := pts[0]
		cIdx := m.addVertex(p[0], p[1], p[2], -t0[0], -t0[1], -t0[2], 0.5, 0.5)
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, rings[0][s+1], rings[0][s])
		}
	}
	if capEnd && radii[n-1] > 1e-6 {
		p := pts[n-1]
		cIdx := m.addVertex(p[0], p[1], p[2], tangent[0], tangent[1], tangent[2], 0.5, 0.5)
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, rings[n-1][s], rings[n-1][s+1])
		}
	}
}

// mdrgsAddWingMembrane creates a solid thin double-sided triangular slab with a gentle scalloped curve.
func mdrgsAddWingMembrane(m *mdrgsSubmesh, p0, p1, p2 [3]float64, thickness, side float64) {
	e1 := mdrgsSub3(p1, p0)
	e2 := mdrgsSub3(p2, p0)
	nx, ny, nz := mdrgsCross3(e1[0], e1[1], e1[2], e2[0], e2[1], e2[2])
	nx, ny, nz = mdrgsNormalize3(nx, ny, nz)
	if side < 0 {
		nx, ny, nz = -nx, -ny, -nz
	}
	off := [3]float64{nx * thickness * 0.5, ny * thickness * 0.5, nz * thickness * 0.5}

	a0 := mdrgsAdd3(p0, off)
	a1 := mdrgsAdd3(p1, off)
	a2 := mdrgsAdd3(p2, off)
	b0 := mdrgsSub3(p0, off)
	b1 := mdrgsSub3(p1, off)
	b2 := mdrgsSub3(p2, off)

	// Front and back faces.
	if side >= 0 {
		m.addFlatTri(a0, a1, a2, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
		m.addFlatTri(b0, b2, b1, [2]float64{0, 0}, [2]float64{0.5, 1}, [2]float64{1, 0})
		m.addFlatQuad(a0, b0, b1, a1)
		m.addFlatQuad(a1, b1, b2, a2)
		m.addFlatQuad(a2, b2, b0, a0)
	} else {
		m.addFlatTri(a0, a2, a1, [2]float64{0, 0}, [2]float64{0.5, 1}, [2]float64{1, 0})
		m.addFlatTri(b0, b1, b2, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
		m.addFlatQuad(a0, a1, b1, b0)
		m.addFlatQuad(a1, a2, b2, b1)
		m.addFlatQuad(a2, a0, b0, b2)
	}
}

// mdrgsAddSpineFin builds a sculpted faceted triangular dorsal ridge fin.
func mdrgsAddSpineFin(m *mdrgsSubmesh, cx, cy, cz, w, h, d, pitch float64) {
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	tx := func(x, y, z float64) [3]float64 {
		ry := y*cp - z*sp
		rz := y*sp + z*cp
		return [3]float64{cx + x, cy + ry, cz + rz}
	}
	baseF := tx(0, 0, d*0.5)
	baseB := tx(0, 0, -d*0.5)
	baseL := tx(-w*0.5, 0, 0)
	baseR := tx(w*0.5, 0, 0)
	tip := tx(0, h, -d*0.25)

	m.addFlatTri(baseF, baseR, tip, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	m.addFlatTri(baseR, baseB, tip, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	m.addFlatTri(baseB, baseL, tip, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	m.addFlatTri(baseL, baseF, tip, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	m.addFlatQuad(baseF, baseL, baseB, baseR)
}

// mdrgsAddSpadeTip adds a barbed diamond/spade tail blade oriented along dir.
func mdrgsAddSpadeTip(m *mdrgsSubmesh, origin, dir [3]float64, length, width, thick float64) {
	d := mdrgsNorm3(dir)
	u, v := mdrgsOrthoBasis(d)
	pt := func(fd, fu, fv float64) [3]float64 {
		return [3]float64{
			origin[0] + d[0]*fd + u[0]*fu + v[0]*fv,
			origin[1] + d[1]*fd + u[1]*fu + v[1]*fv,
			origin[2] + d[2]*fd + u[2]*fu + v[2]*fv,
		}
	}
	pBase := pt(0, 0, 0)
	pTip := pt(length, 0, 0)
	pL := pt(length*0.35, -width, 0)
	pR := pt(length*0.35, width, 0)
	pTop := pt(length*0.35, 0, thick)
	pBot := pt(length*0.35, 0, -thick)

	m.addFlatTri(pBase, pTop, pR, [2]float64{0, 0}, [2]float64{0.5, 0.5}, [2]float64{1, 0.5})
	m.addFlatTri(pBase, pL, pTop, [2]float64{0, 0}, [2]float64{0, 0.5}, [2]float64{0.5, 0.5})
	m.addFlatTri(pTop, pTip, pR, [2]float64{0.5, 0.5}, [2]float64{0.5, 1}, [2]float64{1, 0.5})
	m.addFlatTri(pL, pTip, pTop, [2]float64{0, 0.5}, [2]float64{0.5, 1}, [2]float64{0.5, 0.5})

	m.addFlatTri(pBase, pR, pBot, [2]float64{0, 0}, [2]float64{1, 0.5}, [2]float64{0.5, 0.5})
	m.addFlatTri(pBase, pBot, pL, [2]float64{0, 0}, [2]float64{0.5, 0.5}, [2]float64{0, 0.5})
	m.addFlatTri(pBot, pR, pTip, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
	m.addFlatTri(pL, pBot, pTip, [2]float64{0, 0.5}, [2]float64{0.5, 0.5}, [2]float64{0.5, 1})
}

// mdrgsAddHeraldicShield builds an extruded Gothic heater shield with a raised gilded border and bosses.
func mdrgsAddHeraldicShield(body, trim *mdrgsSubmesh, cx, cy, cz, halfW, halfH, thick float64) {
	// 10-vertex symmetric heater shield silhouette (CCW in XY facing +Z).
	outline := [][2]float64{
		{0, halfH},
		{-halfW * 0.92, halfH * 0.96},
		{-halfW, halfH * 0.55},
		{-halfW * 0.92, -halfH * 0.05},
		{-halfW * 0.56, -halfH * 0.62},
		{0, -halfH},
		{halfW * 0.56, -halfH * 0.62},
		{halfW * 0.92, -halfH * 0.05},
		{halfW, halfH * 0.55},
		{halfW * 0.92, halfH * 0.96},
	}
	n := len(outline)
	zF := cz + thick*0.5
	zB := cz - thick*0.5

	cF := body.addVertex(cx, cy, zF, 0, 0, 1, 0.5, 0.5)
	cB := body.addVertex(cx, cy, zB, 0, 0, -1, 0.5, 0.5)
	fRing := make([]uint32, n)
	bRing := make([]uint32, n)
	for i, pt := range outline {
		u := 0.5 + pt[0]/(2*halfW)
		v := 0.5 + pt[1]/(2*halfH)
		fRing[i] = body.addVertex(cx+pt[0], cy+pt[1], zF, 0, 0, 1, u, v)
		bRing[i] = body.addVertex(cx+pt[0], cy+pt[1], zB, 0, 0, -1, u, v)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		body.addTri(cF, fRing[i], fRing[j])
		body.addTri(cB, bRing[j], bRing[i])
		p0 := [3]float64{cx + outline[i][0], cy + outline[i][1], zF}
		p1 := [3]float64{cx + outline[j][0], cy + outline[j][1], zF}
		p2 := [3]float64{cx + outline[j][0], cy + outline[j][1], zB}
		p3 := [3]float64{cx + outline[i][0], cy + outline[i][1], zB}
		body.addFlatQuad(p0, p3, p2, p1)
	}

	// Raised gilded heraldic rim tube along the shield perimeter + corner rivets.
	rimPts := make([][3]float64, n+1)
	rimRad := make([]float64, n+1)
	for i := 0; i <= n; i++ {
		pt := outline[i%n]
		rimPts[i] = [3]float64{cx + pt[0]*1.01, cy + pt[1]*1.01, zF + 0.01}
		rimRad[i] = 0.032
	}
	mdrgsAddTube(trim, rimPts, rimRad, 8, false, false)
	for _, idx := range []int{1, 5, 9} {
		pt := outline[idx]
		mdrgsAddEllipsoid(trim, cx+pt[0]*0.86, cy+pt[1]*0.86, zF+0.025, 0.038, 0.038, 0.028, 8, 6)
	}
}

// -----------------------------------------------------------------------------
// Math, deterministic PRNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

func mdrgsAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mdrgsSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mdrgsCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mdrgsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mdrgsNorm3(v [3]float64) [3]float64 {
	x, y, z := mdrgsNormalize3(v[0], v[1], v[2])
	return [3]float64{x, y, z}
}

func mdrgsOrthoBasis(dir [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mdrgsCross3(ref[0], ref[1], ref[2], dir[0], dir[1], dir[2])
	ux, uy, uz = mdrgsNormalize3(ux, uy, uz)
	vx, vy, vz := mdrgsCross3(dir[0], dir[1], dir[2], ux, uy, uz)
	vx, vy, vz = mdrgsNormalize3(vx, vy, vz)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

type mdrgsRNG struct {
	state uint64
}

func mdrgsNewRNG(seed int64) *mdrgsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdrgsRNG{state: s}
}

func (r *mdrgsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdrgsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mdrgsSRGBHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mdrgsSRGBToLinear(float64(r) / 255.0),
		mdrgsSRGBToLinear(float64(g) / 255.0),
		mdrgsSRGBToLinear(float64(b) / 255.0),
	}
}

func mdrgsSRGBToLinear(c float64) float64 {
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

func mdrgsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdrgsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdrgsCleanZero(v[0]), mdrgsCleanZero(v[1]), mdrgsCleanZero(v[2])}
}

func mdrgsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdragonstatue-*.tmp")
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
