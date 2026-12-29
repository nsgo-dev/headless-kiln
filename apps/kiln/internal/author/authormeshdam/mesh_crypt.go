package authormeshdam

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mcrpDefaultPreset      = "catacomb"
	mcrpDefaultLength      = 9.0
	mcrpDefaultWidth       = 6.0
	mcrpDefaultHeight      = 4.6
	mcrpDefaultNiches      = 3
	mcrpDefaultSarcophagus = true
	mcrpDefaultCandles     = true
	mcrpDefaultSegments    = 16
	mcrpDefaultSeed        = int64(1)

	mcrpMinDim      = 1.5
	mcrpMaxDim      = 40.0
	mcrpMinNiches   = 0
	mcrpMaxNiches   = 8
	mcrpMinSegments = 6
	mcrpMaxSegments = 48

	// mcrpBed is how far, in metres, a part is let into the one it stands on or lies against where its face would otherwise share a plane with a face of another material, which z-fights.
	mcrpBed = 0.01
)

// MeshCryptOptions configures BuildMeshCrypt and WriteMeshCryptGLB.
type MeshCryptOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	Niches      int
	Sarcophagus bool
	Candles     bool
	Segments    int
	Seed        int64
	StoneColor  string
	TrimColor   string
	IronColor   string
	GoldColor   string
	GlowColor   string
}

// DefaultMeshCryptOptions returns the default procedural burial crypt generator options.
func DefaultMeshCryptOptions() MeshCryptOptions {
	return MeshCryptOptions{
		Preset:      mcrpDefaultPreset,
		Length:      mcrpDefaultLength,
		Width:       mcrpDefaultWidth,
		Height:      mcrpDefaultHeight,
		Niches:      mcrpDefaultNiches,
		Sarcophagus: mcrpDefaultSarcophagus,
		Candles:     mcrpDefaultCandles,
		Segments:    mcrpDefaultSegments,
		Seed:        mcrpDefaultSeed,
	}
}

// MeshCryptReport summarizes a BuildMeshCrypt or WriteMeshCryptGLB run.
type MeshCryptReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Niches      int        `json:"niches"`
	Sarcophagus bool       `json:"sarcophagus"`
	Candles     bool       `json:"candles"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcrpPalette struct {
	stone string
	trim  string
	iron  string
	gold  string
	glow  string
}

func mcrpPresetPalette(preset string) mcrpPalette {
	switch preset {
	case "royal":
		return mcrpPalette{
			stone: "#6e6a64",
			trim:  "#cfc8ba",
			iron:  "#2b2e33",
			gold:  "#d4a843",
			glow:  "#ffbb55",
		}
	case "ossuary":
		return mcrpPalette{
			stone: "#3e3c42",
			trim:  "#bfb59e",
			iron:  "#24262b",
			gold:  "#9c7e44",
			glow:  "#9b4dff",
		}
	case "pharaoh":
		return mcrpPalette{
			stone: "#b89563",
			trim:  "#d6bc8c",
			iron:  "#4a3c2d",
			gold:  "#e2b63b",
			glow:  "#ff9a38",
		}
	case "barrow":
		return mcrpPalette{
			stone: "#576152",
			trim:  "#7d7c73",
			iron:  "#3b3530",
			gold:  "#b5954b",
			glow:  "#5ce6c0",
		}
	default: // catacomb
		return mcrpPalette{
			stone: "#625e57",
			trim:  "#9c9486",
			iron:  "#2e3034",
			gold:  "#c29b45",
			glow:  "#ffaa3b",
		}
	}
}

type mcrpNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	niches      int
	sarcophagus bool
	candles     bool
	segments    int
	seed        int64
	stoneColor  [3]float64
	trimColor   [3]float64
	ironColor   [3]float64
	goldColor   [3]float64
	glowColor   [3]float64
}

func mcrpNormalizeOptions(opts MeshCryptOptions) (mcrpNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcrpDefaultPreset
	}
	switch preset {
	case "catacomb", "royal", "ossuary", "pharaoh", "barrow":
	default:
		return mcrpNormalizedOpts{}, fmt.Errorf("gen mesh crypt: unsupported preset %q (want catacomb, royal, ossuary, pharaoh, or barrow)", opts.Preset)
	}

	if !mcrpIsFinite(opts.Length) || opts.Length < mcrpMinDim || opts.Length > mcrpMaxDim {
		return mcrpNormalizedOpts{}, fmt.Errorf("gen mesh crypt: length must be in [%.1f, %.1f], got %v", mcrpMinDim, mcrpMaxDim, opts.Length)
	}
	if !mcrpIsFinite(opts.Width) || opts.Width < mcrpMinDim || opts.Width > mcrpMaxDim {
		return mcrpNormalizedOpts{}, fmt.Errorf("gen mesh crypt: width must be in [%.1f, %.1f], got %v", mcrpMinDim, mcrpMaxDim, opts.Width)
	}
	if !mcrpIsFinite(opts.Height) || opts.Height < mcrpMinDim || opts.Height > mcrpMaxDim {
		return mcrpNormalizedOpts{}, fmt.Errorf("gen mesh crypt: height must be in [%.1f, %.1f], got %v", mcrpMinDim, mcrpMaxDim, opts.Height)
	}
	if opts.Niches < mcrpMinNiches || opts.Niches > mcrpMaxNiches {
		return mcrpNormalizedOpts{}, fmt.Errorf("gen mesh crypt: niches must be in [%d, %d], got %d", mcrpMinNiches, mcrpMaxNiches, opts.Niches)
	}
	if opts.Segments < mcrpMinSegments || opts.Segments > mcrpMaxSegments {
		return mcrpNormalizedOpts{}, fmt.Errorf("gen mesh crypt: segments must be in [%d, %d], got %d", mcrpMinSegments, mcrpMaxSegments, opts.Segments)
	}

	pal := mcrpPresetPalette(preset)
	pickColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mcrpParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := pickColor(opts.StoneColor, pal.stone, "stone-color")
	if err != nil {
		return mcrpNormalizedOpts{}, err
	}
	trimColor, err := pickColor(opts.TrimColor, pal.trim, "trim-color")
	if err != nil {
		return mcrpNormalizedOpts{}, err
	}
	ironColor, err := pickColor(opts.IronColor, pal.iron, "iron-color")
	if err != nil {
		return mcrpNormalizedOpts{}, err
	}
	goldColor, err := pickColor(opts.GoldColor, pal.gold, "gold-color")
	if err != nil {
		return mcrpNormalizedOpts{}, err
	}
	glowColor, err := pickColor(opts.GlowColor, pal.glow, "glow-color")
	if err != nil {
		return mcrpNormalizedOpts{}, err
	}

	return mcrpNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		niches:      opts.Niches,
		sarcophagus: opts.Sarcophagus,
		candles:     opts.Candles,
		segments:    opts.Segments,
		seed:        opts.Seed,
		stoneColor:  stoneColor,
		trimColor:   trimColor,
		ironColor:   ironColor,
		goldColor:   goldColor,
		glowColor:   glowColor,
	}, nil
}

type mcrpBuilders struct {
	stone *mcrpSubmesh
	trim  *mcrpSubmesh
	iron  *mcrpSubmesh
	gold  *mcrpSubmesh
	glow  *mcrpSubmesh
}

// BuildMeshCrypt constructs a deterministic procedural crypt dungeon room model.
func BuildMeshCrypt(opts MeshCryptOptions) (*scenemodel.Built, MeshCryptReport, error) {
	cfg, err := mcrpNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCryptReport{}, err
	}

	b := &mcrpBuilders{
		stone: &mcrpSubmesh{},
		trim:  &mcrpSubmesh{},
		iron:  &mcrpSubmesh{},
		gold:  &mcrpSubmesh{},
		glow:  &mcrpSubmesh{},
	}
	rng := mcrpNewRNG(cfg.seed)

	switch cfg.preset {
	case "catacomb":
		mcrpBuildCatacomb(cfg, rng, b)
	case "royal":
		mcrpBuildRoyal(cfg, rng, b)
	case "ossuary":
		mcrpBuildOssuary(cfg, rng, b)
	case "pharaoh":
		mcrpBuildPharaoh(cfg, rng, b)
	case "barrow":
		mcrpBuildBarrow(cfg, rng, b)
	}

	stoneRough := float32(0.86)
	trimRough := float32(0.58)
	trimMetal := float32(0.04)
	ironRough := float32(0.42)
	ironMetal := float32(0.84)
	goldRough := float32(0.26)
	goldMetal := float32(0.92)
	glowStrength := float32(1.8)

	switch cfg.preset {
	case "royal":
		stoneRough = 0.72
		trimRough = 0.34
		goldRough = 0.22
	case "ossuary":
		stoneRough = 0.88
		trimRough = 0.72
		ironRough = 0.48
		glowStrength = 2.2
	case "pharaoh":
		stoneRough = 0.84
		trimRough = 0.62
		goldRough = 0.22
		goldMetal = 0.94
	case "barrow":
		stoneRough = 0.92
		trimRough = 0.82
		ironRough = 0.62
		ironMetal = 0.68
		glowStrength = 1.6
	}

	slots := []struct {
		mesh *mcrpSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.stone,
			mat: scenemodel.Material{
				Name: "crypt_stone",
				BaseColor: math3d.Vec4{
					X: float32(cfg.stoneColor[0]),
					Y: float32(cfg.stoneColor[1]),
					Z: float32(cfg.stoneColor[2]),
					W: 1.0,
				},
				Roughness: stoneRough,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.trim,
			mat: scenemodel.Material{
				Name: "crypt_trim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: trimRough,
				Metallic:  trimMetal,
			},
		},
		{
			mesh: b.iron,
			mat: scenemodel.Material{
				Name: "crypt_iron",
				BaseColor: math3d.Vec4{
					X: float32(cfg.ironColor[0]),
					Y: float32(cfg.ironColor[1]),
					Z: float32(cfg.ironColor[2]),
					W: 1.0,
				},
				Roughness: ironRough,
				Metallic:  ironMetal,
			},
		},
		{
			mesh: b.gold,
			mat: scenemodel.Material{
				Name: "crypt_gold",
				BaseColor: math3d.Vec4{
					X: float32(cfg.goldColor[0]),
					Y: float32(cfg.goldColor[1]),
					Z: float32(cfg.goldColor[2]),
					W: 1.0,
				},
				Roughness: goldRough,
				Metallic:  goldMetal,
			},
		},
		{
			mesh: b.glow,
			mat: scenemodel.Material{
				Name: "crypt_glow",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glowColor[0]),
					Y: float32(cfg.glowColor[1]),
					Z: float32(cfg.glowColor[2]),
					W: 1.0,
				},
				Roughness: 0.25,
				Metallic:  0.0,
				Emissive: math3d.Vec3{
					X: float32(cfg.glowColor[0]) * glowStrength,
					Y: float32(cfg.glowColor[1]) * glowStrength,
					Z: float32(cfg.glowColor[2]) * glowStrength,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, s := range slots {
		if len(s.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("crypt")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCryptReport{}, fmt.Errorf("gen mesh crypt: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crypt": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "crypt",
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

	rep := MeshCryptReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		Niches:      cfg.niches,
		Sarcophagus: cfg.sarcophagus,
		Candles:     cfg.candles,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mcrpCleanVec3(bMin),
		BoundsMax:   mcrpCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCryptGLB generates a procedural burial crypt dungeon room and writes it atomically to outPath.
func WriteMeshCryptGLB(outPath string, opts MeshCryptOptions) (MeshCryptReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCryptReport{}, errors.New("gen mesh crypt: output path is required")
	}

	built, rep, err := BuildMeshCrypt(opts)
	if err != nil {
		return MeshCryptReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCryptReport{}, fmt.Errorf("gen mesh crypt: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCryptReport{}, fmt.Errorf("gen mesh crypt: mkdir: %w", err)
	}
	if err := mcrpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCryptReport{}, fmt.Errorf("gen mesh crypt: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset 1: Catacomb — Rib-vaulted stone burial chamber
// ---------------------------------------------------------------------------

func mcrpBuildCatacomb(cfg mcrpNormalizedOpts, rng *mcrpRNG, b *mcrpBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	floorH := 0.14
	wallT := math.Min(0.45, W*0.09)
	springY := math.Max(floorH+1.2, H*0.58)
	vaultRise := math.Max(0.4, H-springY)
	halfW := W * 0.5
	halfL := L * 0.5

	// Flagstone floor base + seeded flagstone tiles.
	mcrpAddBox(b.stone, 0, floorH*0.5, 0, W, floorH, L)
	cols := mcrpMaxInt(3, int(math.Round(W/1.2)))
	rows := mcrpMaxInt(4, int(math.Round(L/1.2)))
	tileW := (W - 2*wallT) / float64(cols)
	tileL := (L - 2*wallT) / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			tx := -halfW + wallT + (float64(c)+0.5)*tileW
			tz := -halfL + wallT + (float64(r)+0.5)*tileL
			lift := 0.012 + rng.Float64()*0.014
			mcrpAddBox(b.stone, tx, floorH+lift*0.5-mcrpBed, tz, tileW*0.94, lift+2*mcrpBed, tileL*0.94)
		}
	}

	// Side walls with recessed arched wall loculi shelves.
	bays := cfg.niches
	if bays < 1 {
		// Solid side walls when niches == 0.
		for _, sx := range []float64{-1, 1} {
			mcrpAddBox(b.stone, sx*(halfW-wallT*0.5), floorH+(springY-floorH)*0.5, 0, wallT, springY-floorH, L)
		}
	} else {
		innerL := L - 2*wallT
		bayL := innerL / float64(bays)
		pierW := math.Min(0.42, bayL*0.24)
		recessD := wallT * 0.58
		backT := wallT - recessD

		for _, sx := range []float64{-1, 1} {
			// Outer backing wall behind niches.
			mcrpAddBox(b.stone, sx*(halfW-backT*0.5), floorH+(springY-floorH)*0.5, 0, backT, springY-floorH, L)

			// Pilasters separating bays.
			for i := 0; i <= bays; i++ {
				pz := -halfL + wallT + float64(i)*bayL
				mcrpAddBox(b.stone, sx*(halfW-wallT*0.5), floorH+(springY-floorH)*0.5, pz, wallT, springY-floorH, pierW)
				// Molded pilaster base and capital.
				mcrpAddBox(b.trim, sx*(halfW-wallT*0.56-mcrpBed*0.5), floorH+0.12-mcrpBed*0.5, pz, wallT*1.12-mcrpBed, 0.24+mcrpBed, pierW*1.22)
				mcrpAddBox(b.trim, sx*(halfW-wallT*0.56), springY-0.10-mcrpBed*0.5, pz, wallT*1.14, 0.20-mcrpBed, pierW*1.25)
			}

			// Recessed loculi shelves + arch header in each bay.
			nicheSpan := bayL - pierW
			archH := math.Min(nicheSpan*0.42, (springY-floorH)*0.30)
			nicheTop := springY - 0.16
			archBase := nicheTop - archH
			for i := 0; i < bays; i++ {
				cz := -halfL + wallT + (float64(i)+0.5)*bayL
				// Upper spandrel lintel above arch.
				mcrpAddBox(b.stone, sx*(halfW-wallT+recessD*0.5), nicheTop+0.08, cz, recessD, 0.16, nicheSpan)
				// Semicircular arch ring framing the loculus along Z.
				mcrpAddArchZ(b.trim, sx*(halfW-wallT+recessD*0.35), archBase, cz, nicheSpan*0.48, archH, recessD*0.75, 0.12, cfg.segments, false)

				// 3-tier horizontal stone burial shelves inside the loculus.
				shelfLevels := 3
				for s := 0; s < shelfLevels; s++ {
					sy := floorH + 0.45 + float64(s)*((archBase-floorH-0.55)/float64(shelfLevels))
					mcrpAddBox(b.trim, sx*(halfW-backT-recessD*0.5), sy, cz, recessD*0.92, 0.08, nicheSpan*0.92)
					// Small stone reliquary / ossuary box on shelf.
					if rng.Float64() < 0.72 {
						ox := sx * (halfW - backT - recessD*0.46)
						oz := cz + (rng.Float64()-0.5)*nicheSpan*0.35
						mcrpAddBox(b.stone, ox, sy+0.13, oz, recessD*0.48, 0.18, math.Min(0.42, nicheSpan*0.32))
					}
				}
			}
		}
	}

	// Barrel vault shell + transverse and diagonal vault ribs reaching Y = H.
	vaultSpan := W - wallT*0.4
	ribCount := mcrpMaxInt(3, bays+1)
	mcrpAddVaultX(b.stone, 0, springY, 0, vaultSpan*0.5, vaultRise, L, 0.18, cfg.segments, false)
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		rz := -halfL + wallT*0.6 + t*(L-wallT*1.2)
		mcrpAddArchX(b.trim, 0, springY, rz, (W-2*wallT)*0.5, vaultRise-0.06, 0.22, 0.18, cfg.segments, false)
		// Central ceiling keystone boss.
		mcrpAddBox(b.trim, 0, H-0.14, rz, 0.30, 0.22, 0.30)
	}

	// Back apse wall (-Z) with blind arch and gilded wall cross medallion.
	mcrpAddBox(b.stone, 0, floorH+(springY-floorH)*0.5, -halfL+wallT*0.5, W, springY-floorH, wallT)
	mcrpAddWallGableArchX(b.stone, 0, springY, -halfL+wallT*0.5, vaultSpan*0.5, vaultRise, wallT, cfg.segments, false)
	mcrpAddArchX(b.trim, 0, floorH+1.2, -halfL+wallT+0.08, math.Min(W*0.26, 1.3), math.Min(springY-floorH-1.35, 1.1), 0.16, 0.14, cfg.segments, false)
	mcrpAddBox(b.gold, 0, floorH+1.65, -halfL+wallT+0.10, 0.10, 0.72, 0.06)
	mcrpAddBox(b.gold, 0, floorH+1.82, -halfL+wallT+0.10, 0.44, 0.10, 0.06)

	// Front entrance wall (+Z) with arched portal and wrought-iron gate.
	doorW := math.Min(W*0.42, 2.2)
	doorH := math.Min(springY-floorH-0.35, 2.5)
	sideWallW := (W - doorW) * 0.5
	for _, sx := range []float64{-1, 1} {
		mcrpAddBox(b.stone, sx*(doorW*0.5+sideWallW*0.5), floorH+(springY-floorH)*0.5, halfL-wallT*0.5, sideWallW, springY-floorH, wallT)
	}
	if springY-(floorH+doorH) > 0.05 {
		hdrH := springY - (floorH + doorH)
		mcrpAddBox(b.stone, 0, floorH+doorH+hdrH*0.5, halfL-wallT*0.5, doorW, hdrH, wallT)
	}
	mcrpAddWallGableArchX(b.stone, 0, springY, halfL-wallT*0.5, vaultSpan*0.5, vaultRise, wallT, cfg.segments, false)
	mcrpAddArchX(b.trim, 0, floorH+doorH*0.65, halfL-wallT*0.5, doorW*0.52, doorH*0.35, wallT*1.08, 0.16, cfg.segments, false)
	mcrpAddIronGate(b.iron, 0, floorH, halfL-wallT*0.5, doorW*0.92, doorH*0.94, cfg.segments)

	// Central carved stone sarcophagus on stepped plinth.
	if cfg.sarcophagus {
		mcrpAddSarcophagus(b, 0, floorH, -L*0.04, math.Min(1.15, W*0.24), math.Min(2.35, L*0.30), 1.05, false)
	}

	// Wax candle clusters and wrought-iron sconces.
	if cfg.candles {
		// Floor candle clusters flanking the sarcophagus.
		cDistX := math.Min(W*0.24, 1.35)
		cDistZ := math.Min(L*0.20, 1.55)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mcrpAddCandleCluster(b, sx*cDistX, floorH, sz*cDistZ-L*0.04, 3, 1.0, rng)
			}
		}
		// Wall sconces on pilasters.
		sconceCount := mcrpMaxInt(2, bays)
		for i := 0; i < sconceCount; i++ {
			tz := -halfL + wallT + (float64(i)+0.5)*((L-2*wallT)/float64(sconceCount))
			for _, sx := range []float64{-1, 1} {
				mcrpAddWallSconce(b, sx*(halfW-wallT-0.06), floorH+1.85, tz, -sx, rng)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 2: Royal — Ornate cathedral undercroft with marble-inlaid floor & knight tomb
// ---------------------------------------------------------------------------

func mcrpBuildRoyal(cfg mcrpNormalizedOpts, rng *mcrpRNG, b *mcrpBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	floorH := 0.16
	wallT := math.Min(0.48, W*0.085)
	springY := math.Max(floorH+1.5, H*0.60)
	vaultRise := math.Max(0.45, H-springY)
	halfW := W * 0.5
	halfL := L * 0.5

	// Base floor + marble-inlaid runner and diamond mosaic inlays.
	mcrpAddBox(b.stone, 0, floorH*0.5, 0, W, floorH, L)
	runnerW := W * 0.36
	mcrpAddBox(b.trim, 0, floorH+0.015, 0, runnerW, 0.03, L-2*wallT)
	mcrpAddBox(b.gold, -runnerW*0.5+0.04, floorH+0.022, 0, 0.06, 0.025, L-2*wallT-2*mcrpBed)
	mcrpAddBox(b.gold, runnerW*0.5-0.04, floorH+0.022, 0, 0.06, 0.025, L-2*wallT-2*mcrpBed)

	inlayCount := mcrpMaxInt(3, int(math.Round(L/2.0)))
	for i := 0; i < inlayCount; i++ {
		iz := -halfL + wallT + (float64(i)+0.5)*((L-2*wallT)/float64(inlayCount))
		mcrpAddOctagonPrism(b.stone, 0, floorH+0.02, iz, runnerW*0.24, 0.025, 4)
		mcrpAddOctagonPrism(b.gold, 0, floorH+0.026, iz, runnerW*0.11, 0.025, 4)
	}

	// Perimeter walls with Gothic pointed-arch niches.
	bays := cfg.niches
	if bays < 1 {
		for _, sx := range []float64{-1, 1} {
			mcrpAddBox(b.stone, sx*(halfW-wallT*0.5), floorH+(springY-floorH)*0.5, 0, wallT, springY-floorH, L)
		}
	} else {
		innerL := L - 2*wallT
		bayL := innerL / float64(bays)
		pierW := math.Min(0.44, bayL*0.25)
		recessD := wallT * 0.52
		backT := wallT - recessD
		nicheSpan := bayL - pierW

		for _, sx := range []float64{-1, 1} {
			mcrpAddBox(b.stone, sx*(halfW-backT*0.5), floorH+(springY-floorH)*0.5, 0, backT, springY-floorH, L)
			for i := 0; i <= bays; i++ {
				pz := -halfL + wallT + float64(i)*bayL
				mcrpAddBox(b.stone, sx*(halfW-wallT*0.5), floorH+(springY-floorH)*0.5, pz, wallT, springY-floorH, pierW)
				mcrpAddBox(b.trim, sx*(halfW-wallT*0.55), floorH+0.16-mcrpBed*0.5, pz, wallT*1.12, 0.32+mcrpBed, pierW*1.2)
				mcrpAddBox(b.gold, sx*(halfW-wallT*0.58), springY-0.12, pz, wallT*1.15, 0.14, pierW*1.25)
			}
			for i := 0; i < bays; i++ {
				cz := -halfL + wallT + (float64(i)+0.5)*bayL
				archBase := springY - math.Min(nicheSpan*0.52, (springY-floorH)*0.34)
				mcrpAddArchZ(b.trim, sx*(halfW-wallT+recessD*0.35), archBase, cz, nicheSpan*0.48, springY-archBase-0.08, recessD*0.7, 0.12, cfg.segments, true)
				// Marble dado ledge and gilded heraldic crest plaque.
				mcrpAddBox(b.trim, sx*(halfW-backT-recessD*0.45), floorH+0.55, cz, recessD*0.85, 0.12, nicheSpan*0.92)
				mcrpAddBox(b.gold, sx*(halfW-backT-0.08), floorH+1.45, cz, 0.08, 0.55, math.Min(0.42, nicheSpan*0.35))
			}
		}
	}

	// Tall vaulted octagonal nave pillars flanking the central aisle.
	pillarCount := mcrpMaxInt(2, bays)
	pillarX := math.Min(halfW-wallT-0.55, W*0.30)
	if pillarX > 0.9 {
		for i := 0; i < pillarCount; i++ {
			t := (float64(i) + 0.5) / float64(pillarCount)
			pz := -halfL + wallT + 0.4 + t*(L-2*wallT-0.8)
			for _, sx := range []float64{-1, 1} {
				px := sx * pillarX
				// Plinth + octagonal shaft + gilded collar + carved capital.
				mcrpAddBox(b.trim, px, floorH+0.18-mcrpBed*0.5, pz, 0.52, 0.36+mcrpBed, 0.52)
				mcrpAddOctagonPrism(b.stone, px, floorH+0.36, pz, 0.21, springY-floorH-0.66, 8)
				mcrpAddOctagonPrism(b.gold, px, springY-0.34, pz, 0.24, 0.08, 8)
				mcrpAddBox(b.trim, px, springY-0.14, pz, 0.56, 0.28, 0.56)
			}
		}
	}

	// Pointed Gothic vault ceiling reaching Y = H.
	vaultSpan := W - wallT*0.4
	mcrpAddVaultX(b.stone, 0, springY, 0, vaultSpan*0.5, vaultRise, L, 0.18, cfg.segments, true)
	ribCount := mcrpMaxInt(3, pillarCount+1)
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		rz := -halfL + wallT*0.6 + t*(L-wallT*1.2)
		mcrpAddArchX(b.trim, 0, springY, rz, (W-2*wallT)*0.5, vaultRise-0.06, 0.24, 0.18, cfg.segments, true)
		mcrpAddBox(b.gold, 0, H-0.16, rz, 0.28, 0.20, 0.28)
	}

	// Back sanctuary wall (-Z) with tall pointed rose/lancet niche.
	mcrpAddBox(b.stone, 0, floorH+(springY-floorH)*0.5, -halfL+wallT*0.5, W, springY-floorH, wallT)
	mcrpAddWallGableArchX(b.stone, 0, springY, -halfL+wallT*0.5, vaultSpan*0.5, vaultRise, wallT, cfg.segments, true)
	mcrpAddArchX(b.gold, 0, floorH+1.25, -halfL+wallT+0.09, math.Min(W*0.24, 1.2), math.Min(springY-floorH-1.45, 1.3), 0.14, 0.12, cfg.segments, true)

	// Front portal (+Z) with ceremonial wrought-iron & gilded gate.
	doorW := math.Min(W*0.42, 2.3)
	doorH := math.Min(springY-floorH-0.3, 2.7)
	sideWallW := (W - doorW) * 0.5
	for _, sx := range []float64{-1, 1} {
		mcrpAddBox(b.stone, sx*(doorW*0.5+sideWallW*0.5), floorH+(springY-floorH)*0.5, halfL-wallT*0.5, sideWallW, springY-floorH, wallT)
	}
	if springY-(floorH+doorH) > 0.05 {
		hdrH := springY - (floorH + doorH)
		mcrpAddBox(b.stone, 0, floorH+doorH+hdrH*0.5, halfL-wallT*0.5, doorW, hdrH, wallT)
	}
	mcrpAddWallGableArchX(b.stone, 0, springY, halfL-wallT*0.5, vaultSpan*0.5, vaultRise, wallT, cfg.segments, true)
	mcrpAddIronGate(b.iron, 0, floorH, halfL-wallT*0.5, doorW*0.92, doorH*0.94, cfg.segments)

	// Flanking heraldic banner stands near back corners.
	bannerX := math.Min(halfW-wallT-0.45, W*0.33)
	bannerZ := -halfL + wallT + 0.85
	for _, sx := range []float64{-1, 1} {
		mcrpAddBannerStand(b, sx*bannerX, floorH, bannerZ, math.Min(2.4, springY-floorH-0.35), rng)
	}

	// Gilded knight tomb chest on 3-tier marble dais.
	if cfg.sarcophagus {
		mcrpAddSarcophagus(b, 0, floorH, -L*0.05, math.Min(1.25, W*0.25), math.Min(2.45, L*0.31), 1.18, true)
	}

	// Tall wrought-iron standing candelabras flanking the royal tomb.
	if cfg.candles {
		cX := math.Min(W*0.25, 1.45)
		cZ := math.Min(L*0.21, 1.65)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mcrpAddStandingCandelabra(b, sx*cX, floorH, sz*cZ-L*0.05, 1.35+rng.Float64()*0.10, rng)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 3: Ossuary — Gothic bone-alcove crypt with hanging chains & soul-flame braziers
// ---------------------------------------------------------------------------

func mcrpBuildOssuary(cfg mcrpNormalizedOpts, rng *mcrpRNG, b *mcrpBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	floorH := 0.14
	wallT := math.Min(0.46, W*0.09)
	springY := math.Max(floorH+1.3, H*0.56)
	vaultRise := math.Max(0.45, H-springY)
	halfW := W * 0.5
	halfL := L * 0.5

	// Dark flagstone floor with octagonal ritual ring inlay.
	mcrpAddBox(b.stone, 0, floorH*0.5, 0, W, floorH, L)
	ringR := math.Min(W*0.30, L*0.24)
	mcrpAddPolygonRing(b.trim, 0, floorH+0.015, -L*0.04, ringR, ringR-0.14, 0.03, 8)
	if cfg.candles {
		mcrpAddPolygonRing(b.glow, 0, floorH+0.025, -L*0.04, ringR-0.18, ringR-0.25, 0.02, 8)
	}

	// Gothic bone-alcove side walls.
	bays := cfg.niches
	if bays < 1 {
		for _, sx := range []float64{-1, 1} {
			mcrpAddBox(b.stone, sx*(halfW-wallT*0.5), floorH+(springY-floorH)*0.5, 0, wallT, springY-floorH, L)
		}
	} else {
		innerL := L - 2*wallT
		bayL := innerL / float64(bays)
		pierW := math.Min(0.40, bayL*0.24)
		recessD := wallT * 0.60
		backT := wallT - recessD
		nicheSpan := bayL - pierW

		for _, sx := range []float64{-1, 1} {
			mcrpAddBox(b.stone, sx*(halfW-backT*0.5), floorH+(springY-floorH)*0.5, 0, backT, springY-floorH, L)
			for i := 0; i <= bays; i++ {
				pz := -halfL + wallT + float64(i)*bayL
				mcrpAddBox(b.stone, sx*(halfW-wallT*0.5), floorH+(springY-floorH)*0.5, pz, wallT, springY-floorH, pierW)
				mcrpAddBox(b.iron, sx*(halfW-wallT-0.03), floorH+1.25, pz, 0.08, 0.14, pierW*1.08)
			}

			for i := 0; i < bays; i++ {
				cz := -halfL + wallT + (float64(i)+0.5)*bayL
				archBase := springY - math.Min(nicheSpan*0.50, (springY-floorH)*0.32)
				mcrpAddArchZ(b.stone, sx*(halfW-wallT+recessD*0.38), archBase, cz, nicheSpan*0.48, springY-archBase-0.06, recessD*0.76, 0.14, cfg.segments, true)

				// Stacked bone & skull-alcove lattice tiers inside the dark arch.
				tiers := 4
				for t := 0; t < tiers; t++ {
					ty := floorH + 0.28 + float64(t)*((archBase-floorH-0.36)/float64(tiers))
					mcrpAddBox(b.trim, sx*(halfW-backT-recessD*0.46), ty, cz, recessD*0.80, 0.09, nicheSpan*0.88)
					// Stylized skull orbs along each bone shelf.
					skulls := mcrpMaxInt(2, int(math.Floor(nicheSpan/0.34)))
					for k := 0; k < skulls; k++ {
						sz := cz - nicheSpan*0.36 + (float64(k)+0.5)*(nicheSpan*0.72/float64(skulls))
						jx := (rng.Float64() - 0.5) * 0.03
						mcrpAddOctaSphere(b.trim, sx*(halfW-backT-recessD*0.45)+jx, ty+0.12, sz, 0.085)
					}
				}
			}
		}
	}

	// Dark Gothic pointed vault + hanging iron censer chains.
	vaultSpan := W - wallT*0.4
	mcrpAddVaultX(b.stone, 0, springY, 0, vaultSpan*0.5, vaultRise, L, 0.18, cfg.segments, true)
	ribCount := mcrpMaxInt(3, bays+1)
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		rz := -halfL + wallT*0.6 + t*(L-wallT*1.2)
		mcrpAddArchX(b.stone, 0, springY, rz, (W-2*wallT)*0.5, vaultRise-0.06, 0.24, 0.18, cfg.segments, true)
		// Hanging iron censer chain from every interior rib.
		if i > 0 && i < ribCount-1 {
			chainLen := math.Min(1.55, (H-floorH)*0.34)
			swayX := (rng.Float64() - 0.5) * 0.08
			mcrpAddHangingCenser(b, swayX, H-0.18, rz, chainLen, cfg.candles, cfg.segments)
		}
	}

	// Back wall (-Z) and front iron-portcullis entrance (+Z).
	mcrpAddBox(b.stone, 0, floorH+(springY-floorH)*0.5, -halfL+wallT*0.5, W, springY-floorH, wallT)
	mcrpAddWallGableArchX(b.stone, 0, springY, -halfL+wallT*0.5, vaultSpan*0.5, vaultRise, wallT, cfg.segments, true)
	mcrpAddArchX(b.iron, 0, floorH+1.1, -halfL+wallT+0.08, math.Min(W*0.24, 1.15), math.Min(springY-floorH-1.25, 1.2), 0.12, 0.10, cfg.segments, true)

	doorW := math.Min(W*0.40, 2.1)
	doorH := math.Min(springY-floorH-0.30, 2.5)
	sideWallW := (W - doorW) * 0.5
	for _, sx := range []float64{-1, 1} {
		mcrpAddBox(b.stone, sx*(doorW*0.5+sideWallW*0.5), floorH+(springY-floorH)*0.5, halfL-wallT*0.5, sideWallW, springY-floorH, wallT)
	}
	if springY-(floorH+doorH) > 0.05 {
		hdrH := springY - (floorH + doorH)
		mcrpAddBox(b.stone, 0, floorH+doorH+hdrH*0.5, halfL-wallT*0.5, doorW, hdrH, wallT)
	}
	mcrpAddWallGableArchX(b.stone, 0, springY, halfL-wallT*0.5, vaultSpan*0.5, vaultRise, wallT, cfg.segments, true)
	mcrpAddIronGate(b.iron, 0, floorH, halfL-wallT*0.5, doorW*0.92, doorH*0.94, cfg.segments)

	// Stepped necromantic altar centerpiece.
	if cfg.sarcophagus {
		mcrpAddNecroAltar(b, 0, floorH, -L*0.08, math.Min(1.6, W*0.30), math.Min(1.3, L*0.18), cfg.candles, cfg.segments)
	}

	// Glowing violet/green soul-flame tripod braziers.
	if cfg.candles {
		bX := math.Min(W*0.28, 1.65)
		bZ := math.Min(L*0.24, 1.95)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mcrpAddBrazier(b, sx*bX, floorH, sz*bZ-L*0.04, 1.05+rng.Float64()*0.08, cfg.segments)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 4: Pharaoh — Subterranean Egyptian sandstone burial chamber
// ---------------------------------------------------------------------------

func mcrpBuildPharaoh(cfg mcrpNormalizedOpts, rng *mcrpRNG, b *mcrpBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	floorH := 0.16
	wallT := math.Min(0.50, W*0.09)
	ceilT := 0.24
	clearTop := H - ceilT
	halfW := W * 0.5
	halfL := L * 0.5

	// Sandstone slab floor + carved central causeway runner.
	mcrpAddBox(b.stone, 0, floorH*0.5, 0, W, floorH, L)
	mcrpAddBox(b.trim, 0, floorH+0.015, 0, W*0.32, 0.03, L-2*wallT)

	// Flat coffered temple roof slab reaching Y = H + cross architrave beams.
	mcrpAddBox(b.stone, 0, H-ceilT*0.5, 0, W, ceilT, L)
	beamCount := mcrpMaxInt(3, cfg.niches+1)
	for i := 0; i < beamCount; i++ {
		t := float64(i) / float64(beamCount-1)
		bz := -halfL + wallT*0.7 + t*(L-wallT*1.4)
		mcrpAddBox(b.trim, 0, clearTop-0.14+mcrpBed*0.5, bz, W-2*wallT*0.8, 0.28+mcrpBed, 0.34)
	}

	// Side walls with hieroglyphic horizontal bands & recessed canopic/offering alcoves.
	bays := cfg.niches
	if bays < 1 {
		for _, sx := range []float64{-1, 1} {
			mcrpAddBox(b.stone, sx*(halfW-wallT*0.5), floorH+(clearTop-floorH)*0.5, 0, wallT, clearTop-floorH, L)
		}
	} else {
		innerL := L - 2*wallT
		bayL := innerL / float64(bays)
		pierW := math.Min(0.48, bayL*0.28)
		recessD := wallT * 0.50
		backT := wallT - recessD
		nicheSpan := bayL - pierW

		for _, sx := range []float64{-1, 1} {
			mcrpAddBox(b.stone, sx*(halfW-backT*0.5), floorH+(clearTop-floorH)*0.5, 0, backT, clearTop-floorH, L)
			for i := 0; i <= bays; i++ {
				pz := -halfL + wallT + float64(i)*bayL
				mcrpAddBox(b.stone, sx*(halfW-wallT*0.5), floorH+(clearTop-floorH)*0.5, pz, wallT, clearTop-floorH, pierW)
			}
			// Upper frieze & lower dado + hieroglyphic bands.
			mcrpAddBox(b.stone, sx*(halfW-wallT+recessD*0.5), clearTop-0.36, 0, recessD, 0.72, innerL)
			mcrpAddBox(b.trim, sx*(halfW-wallT-0.03), clearTop-0.58, 0, 0.08, 0.22, innerL+4*mcrpBed)
			mcrpAddBox(b.gold, sx*(halfW-wallT-0.05-mcrpBed*0.5), clearTop-0.58, 0, 0.04+mcrpBed, 0.07, innerL+2*mcrpBed)
			mcrpAddBox(b.trim, sx*(halfW-wallT-0.03), floorH+0.36, 0, 0.08, 0.18, innerL+4*mcrpBed)

			for i := 0; i < bays; i++ {
				cz := -halfL + wallT + (float64(i)+0.5)*bayL
				// Offering shelf + gilded cartouche medallion in alcove.
				mcrpAddBox(b.trim, sx*(halfW-backT-recessD*0.48), floorH+0.78, cz, recessD*0.90, 0.12, nicheSpan*0.94)
				mcrpAddBox(b.gold, sx*(halfW-backT-0.06), floorH+1.62, cz, 0.06, 0.48, math.Min(0.28, nicheSpan*0.26))
				// Small offering urn inside alcove.
				mcrpAddOfferingUrn(b.trim, b.gold, sx*(halfW-backT-recessD*0.45), floorH+0.84, cz+(rng.Float64()-0.5)*0.12, 0.34, cfg.segments)
			}
		}
	}

	// Painted lotus columns flanking the burial nave.
	colCount := mcrpMaxInt(2, bays)
	colX := math.Min(halfW-wallT-0.65, W*0.29)
	if colX > 0.95 {
		for i := 0; i < colCount; i++ {
			t := (float64(i) + 0.5) / float64(colCount)
			cz := -halfL + wallT + 0.55 + t*(L-2*wallT-1.1)
			for _, sx := range []float64{-1, 1} {
				mcrpAddLotusColumn(b, sx*colX, floorH, cz, clearTop-floorH, cfg.segments)
			}
		}
	}

	// Back wall (-Z) with gilded winged sun-disk relief & hieroglyphic frieze.
	mcrpAddBox(b.stone, 0, floorH+(clearTop-floorH)*0.5, -halfL+wallT*0.5, W, clearTop-floorH, wallT)
	mcrpAddBox(b.trim, 0, clearTop-0.58, -halfL+wallT+0.04, W-2*wallT, 0.24, 0.08)
	mcrpAddBox(b.gold, 0, clearTop-0.58, -halfL+wallT+0.07, math.Min(1.8, W*0.36), 0.12, 0.05)
	mcrpAddOctaSphere(b.gold, 0, clearTop-0.58, -halfL+wallT+0.10, 0.16)

	// Front pylon doorway (+Z) with winged lintel.
	doorW := math.Min(W*0.38, 2.1)
	doorH := math.Min(clearTop-floorH-0.65, 2.5)
	sideWallW := (W - doorW) * 0.5
	for _, sx := range []float64{-1, 1} {
		mcrpAddBox(b.stone, sx*(doorW*0.5+sideWallW*0.5), floorH+(clearTop-floorH)*0.5, halfL-wallT*0.5, sideWallW, clearTop-floorH, wallT)
	}
	if clearTop-(floorH+doorH) > 0.05 {
		hdrH := clearTop - (floorH + doorH)
		mcrpAddBox(b.stone, 0, floorH+doorH+hdrH*0.5, halfL-wallT*0.5, doorW, hdrH, wallT)
	}
	mcrpAddBox(b.trim, 0, floorH+doorH+0.16, halfL-wallT*0.5, doorW+0.55, 0.28, wallT*1.16)
	mcrpAddBox(b.gold, 0, floorH+doorH+0.16, halfL+0.04, doorW*0.62, 0.11, 0.06)

	// Gilded nested pharaoh sarcophagus + four canopic offering urns.
	if cfg.sarcophagus {
		mcrpAddPharaohSarcophagus(b, 0, floorH, -L*0.06, math.Min(1.25, W*0.25), math.Min(2.45, L*0.31), cfg.segments)
	}

	// Bronze/iron lotus offering braziers with warm sacred flames.
	if cfg.candles {
		bX := math.Min(W*0.24, 1.35)
		bZ := math.Min(L*0.21, 1.65)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mcrpAddBrazier(b, sx*bX, floorH, sz*bZ-L*0.06, 0.92+rng.Float64()*0.07, cfg.segments)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 5: Barrow — Ruined mossy hillside burial mound with megalithic lintel
// ---------------------------------------------------------------------------

func mcrpBuildBarrow(cfg mcrpNormalizedOpts, rng *mcrpRNG, b *mcrpBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	floorH := 0.14
	wallT := math.Min(0.55, W*0.10)
	springY := math.Max(floorH+1.25, H*0.52)
	moundRise := math.Max(0.45, H-springY)
	halfW := W * 0.5
	halfL := L * 0.5

	// Rough earth-and-flagstone floor grounded at Y=0.
	mcrpAddBox(b.stone, 0, floorH*0.5, 0, W, floorH, L)
	for i := 0; i < 10; i++ {
		fx := (rng.Float64() - 0.5) * (W - 2*wallT - 0.6)
		fz := (rng.Float64() - 0.5) * (L - 2*wallT - 0.8)
		mcrpAddBox(b.trim, fx, floorH+0.015-mcrpBed, fz, 0.65+rng.Float64()*0.45, 0.03+2*mcrpBed, 0.55+rng.Float64()*0.40)
	}

	// Turf-covered burial mound vault shell reaching Y = H.
	mcrpAddVaultX(b.stone, 0, springY, 0, halfW, moundRise, L, 0.30, cfg.segments, false)

	// Megalithic orthostat side slabs and rough burial niches.
	bays := cfg.niches
	if bays < 1 {
		for _, sx := range []float64{-1, 1} {
			mcrpAddBox(b.stone, sx*(halfW-wallT*0.5), floorH+(springY-floorH)*0.5, 0, wallT, springY-floorH, L)
		}
	} else {
		innerL := L - 2*wallT
		bayL := innerL / float64(bays)
		orthW := math.Min(0.46, bayL*0.30)
		recessD := wallT * 0.55
		backT := wallT - recessD
		nicheSpan := bayL - orthW

		for _, sx := range []float64{-1, 1} {
			mcrpAddBox(b.stone, sx*(halfW-backT*0.5), floorH+(springY-floorH)*0.5, 0, backT, springY-floorH, L)
			for i := 0; i <= bays; i++ {
				pz := -halfL + wallT + float64(i)*bayL
				jitterX := (rng.Float64() - 0.5) * 0.05
				mcrpAddBox(b.stone, sx*(halfW-wallT*0.5)+jitterX, floorH+(springY-floorH)*0.5, pz, wallT*1.06, springY-floorH+0.06, orthW)
			}
			for i := 0; i < bays; i++ {
				cz := -halfL + wallT + (float64(i)+0.5)*bayL
				// Rough megalithic lintel slab and stone burial bench inside niche.
				mcrpAddBox(b.trim, sx*(halfW-wallT+recessD*0.45), springY-0.16, cz, recessD*1.02, 0.24, nicheSpan*1.08)
				mcrpAddBox(b.trim, sx*(halfW-backT-recessD*0.48), floorH+0.58, cz, recessD*0.88, 0.14, nicheSpan*0.88)
				// Scattered mossy boulders near floor.
				if rng.Float64() < 0.75 {
					mcrpAddOctaSphere(b.stone, sx*(halfW-wallT-0.18), floorH+0.14, cz+(rng.Float64()-0.5)*0.3, 0.16+rng.Float64()*0.07)
				}
			}
		}
	}

	// Back rough stone wall (-Z) with standing runestone slab.
	mcrpAddBox(b.stone, 0, floorH+(springY-floorH)*0.5, -halfL+wallT*0.5, W, springY-floorH, wallT)
	mcrpAddWallGableArchX(b.stone, 0, springY, -halfL+wallT*0.5, halfW, moundRise, wallT, cfg.segments, false)
	mcrpAddBox(b.trim, 0, floorH+1.1, -halfL+wallT+0.14, 0.75, 1.9, 0.22)
	if cfg.candles {
		mcrpAddBox(b.glow, 0, floorH+1.35, -halfL+wallT+0.26, 0.12, 0.65, 0.04)
	}

	// Megalithic trilithon lintel doorway at +Z.
	doorW := math.Min(W*0.36, 1.9)
	doorH := math.Min(springY-floorH-0.25, 2.2)
	sideWallW := (W - doorW) * 0.5
	for _, sx := range []float64{-1, 1} {
		mcrpAddBox(b.stone, sx*(doorW*0.5+sideWallW*0.5), floorH+(springY-floorH)*0.5, halfL-wallT*0.5, sideWallW, springY-floorH, wallT)
		// Heavy protruding orthostat door jamb.
		mcrpAddBox(b.trim, sx*(doorW*0.5+0.24-mcrpBed*0.5), floorH+doorH*0.5-mcrpBed*0.5, halfL-wallT*0.25, 0.48+mcrpBed, doorH+mcrpBed, wallT*1.15)
	}
	if springY-(floorH+doorH) > 0.05 {
		hdrH := springY - (floorH + doorH)
		mcrpAddBox(b.stone, 0, floorH+doorH+hdrH*0.5, halfL-wallT*0.5, doorW, hdrH, wallT)
	}
	mcrpAddWallGableArchX(b.stone, 0, springY, halfL-wallT*0.5, halfW, moundRise, wallT, cfg.segments, false)
	// Massive megalithic capstone lintel across the doorway.
	mcrpAddBox(b.trim, 0, floorH+doorH+0.24-mcrpBed*0.5, halfL-wallT*0.22, doorW+1.25, 0.48+mcrpBed, wallT*1.25)

	// Ancient dolmen stone bier with weathered iron sword/shield & gold torc.
	if cfg.sarcophagus {
		bw := math.Min(1.15, W*0.24)
		bl := math.Min(2.20, L*0.28)
		cz := -L * 0.05
		// Support boulders.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mcrpAddBox(b.stone, sx*bw*0.36, floorH+0.30, cz+sz*bl*0.34, 0.34, 0.60, 0.34)
			}
		}
		// Heavy rough-hewn bier capstone.
		mcrpAddBox(b.trim, 0, floorH+0.72, cz, bw, 0.24, bl)
		// Weathered iron broadsword resting on bier.
		mcrpAddBox(b.iron, 0, floorH+0.87, cz+0.05, 0.09, 0.04, bl*0.62)
		mcrpAddBox(b.iron, 0, floorH+0.88, cz-bl*0.18, 0.38, 0.05, 0.07)
		mcrpAddBox(b.gold, 0, floorH+0.89, cz-bl*0.30, 0.11, 0.07, 0.11)
		// Circular shield & tarnished gold crown offering.
		mcrpAddOctagonPrism(b.iron, bw*0.18, floorH+0.85, cz+bl*0.18, 0.24, 0.04, 10)
		mcrpAddPolygonRing(b.gold, -bw*0.18, floorH+0.86, cz-bl*0.22, 0.14, 0.10, 0.05, 10)
	}

	// Eerie mist-lit interior glow wisps & mossy iron fire-bowls.
	if cfg.candles {
		wX := math.Min(W*0.25, 1.35)
		wZ := math.Min(L*0.22, 1.65)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mcrpAddBrazier(b, sx*wX, floorH, sz*wZ-L*0.05, 0.72+rng.Float64()*0.10, cfg.segments)
			}
		}
		// Floating spectral mist orbs near floor corners.
		for i := 0; i < 4; i++ {
			ox := (rng.Float64() - 0.5) * (W - 2*wallT - 0.8)
			oz := (rng.Float64() - 0.5) * (L - 2*wallT - 1.0)
			oy := floorH + 0.35 + rng.Float64()*0.65
			mcrpAddOctaSphere(b.glow, ox, oy, oz, 0.09+rng.Float64()*0.04)
		}
	}
}

// ---------------------------------------------------------------------------
// Architectural & Prop Sub-Builders
// ---------------------------------------------------------------------------

func mcrpAddSarcophagus(b *mcrpBuilders, cx, baseY, cz, w, l, h float64, royal bool) {
	// Stepped plinth.
	step1H := 0.16
	step2H := 0.14
	mcrpAddBox(b.trim, cx, baseY+step1H*0.5, cz, w+0.70, step1H, l+0.70)
	mcrpAddBox(b.trim, cx, baseY+step1H+step2H*0.5, cz, w+0.36, step2H, l+0.36)
	plinthTop := baseY + step1H + step2H
	if royal {
		step3H := 0.12
		mcrpAddBox(b.stone, cx, plinthTop+step3H*0.5, cz, w+0.18, step3H, l+0.18)
		plinthTop += step3H
	}

	// Tomb chest body.
	bodyH := math.Max(0.45, h*0.56)
	mcrpAddBox(b.trim, cx, plinthTop+bodyH*0.5, cz, w, bodyH+2*mcrpBed, l)
	// Base and cornice moldings.
	mcrpAddBox(b.stone, cx, plinthTop+0.05, cz, w+0.08, 0.10, l+0.08)
	mcrpAddBox(b.stone, cx, plinthTop+bodyH-0.05, cz, w+0.10, 0.10, l+0.10)

	// Side relief pilasters / panels.
	for _, sx := range []float64{-1, 1} {
		for k := -1; k <= 1; k++ {
			pz := cz + float64(k)*l*0.30
			if royal {
				mcrpAddBox(b.gold, cx+sx*(w*0.5+0.02), plinthTop+bodyH*0.5, pz, 0.04, bodyH*0.62, 0.08)
			} else {
				mcrpAddBox(b.stone, cx+sx*(w*0.5+0.02), plinthTop+bodyH*0.5, pz, 0.04, bodyH*0.60, 0.10)
			}
		}
	}

	// Pitched/beveled stone lid.
	lidY := plinthTop + bodyH
	lidH := math.Max(0.16, h*0.18)
	mcrpAddBox(b.trim, cx, lidY+lidH*0.35, cz, w+0.08, lidH*0.7, l+0.08)
	mcrpAddBox(b.trim, cx, lidY+lidH*0.85, cz, w*0.72, lidH*0.45, l*0.92)

	// Corner acroteria bosses.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mcrpAddBox(b.gold, cx+sx*(w*0.46), lidY+lidH*0.85, cz+sz*(l*0.44), 0.12, 0.14, 0.12)
		}
	}

	if royal {
		// Stylized recumbent knight effigy & gilded sword/shield on lid.
		topY := lidY + lidH*1.08
		mcrpAddBox(b.gold, cx, topY+0.08, cz-l*0.26, 0.24, 0.16, 0.28)   // Helm
		mcrpAddBox(b.trim, cx, topY+0.09, cz-l*0.02, 0.42, 0.18, l*0.34) // Breastplate/torso
		mcrpAddBox(b.trim, cx, topY+0.06, cz+l*0.26, 0.30, 0.12, l*0.28) // Greaves
		mcrpAddBox(b.gold, cx, topY+0.19, cz+l*0.04, 0.07, 0.05, l*0.56) // Longsword blade
		mcrpAddBox(b.gold, cx, topY+0.19, cz-l*0.14, 0.34, 0.05, 0.06)   // Crossguard
	} else {
		// Carved gilded cross crest on lid.
		topY := lidY + lidH*1.08
		mcrpAddBox(b.gold, cx, topY+0.03, cz, 0.10, 0.06, l*0.56)
		mcrpAddBox(b.gold, cx, topY+0.03, cz-l*0.12, w*0.42, 0.06, 0.10)
	}
}

func mcrpAddPharaohSarcophagus(b *mcrpBuilders, cx, baseY, cz, w, l float64, segs int) {
	// Two-step sandstone dais.
	mcrpAddBox(b.trim, cx, baseY+0.10, cz, w+0.90, 0.20, l+0.90)
	mcrpAddBox(b.stone, cx, baseY+0.28-mcrpBed*0.5, cz, w+0.44, 0.16+mcrpBed, l+0.44)
	daisTop := baseY + 0.36

	// Outer carved sandstone sarcophagus with cavetto cornice.
	outerH := 0.72
	mcrpAddBox(b.trim, cx, daisTop+outerH*0.5+mcrpBed*0.5, cz, w, outerH+mcrpBed, l)
	mcrpAddBox(b.stone, cx, daisTop+outerH-0.06, cz, w+0.14, 0.12, l+0.14)

	// Gilded nested inner coffin rising slightly from the open/stepped outer tomb.
	innerY := daisTop + outerH
	mcrpAddBox(b.gold, cx, innerY+0.14, cz, w*0.66, 0.28, l*0.80)
	mcrpAddBox(b.gold, cx, innerY+0.30, cz-l*0.24, w*0.44, 0.18, l*0.22) // Nemes headdress
	mcrpAddBox(b.trim, cx, innerY+0.29, cz+l*0.06, w*0.50, 0.06, l*0.46) // Ceremonial band

	// Four flanking canopic offering urns at the corners of the dais.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mcrpAddOfferingUrn(b.trim, b.gold, cx+sx*(w*0.5+0.28), baseY+0.20, cz+sz*(l*0.5+0.28), 0.48, segs)
		}
	}
}

func mcrpAddNecroAltar(b *mcrpBuilders, cx, baseY, cz, w, d float64, withGlow bool, segs int) {
	// 2-step octagonal/rectangular obsidian plinth.
	mcrpAddBox(b.stone, cx, baseY+0.10, cz, w+0.80, 0.20, d+0.80)
	mcrpAddBox(b.stone, cx, baseY+0.28, cz, w+0.40, 0.16, d+0.40)
	top := baseY + 0.36

	// Altar base & slab.
	mcrpAddBox(b.stone, cx, top+0.42, cz, w*0.78, 0.84, d*0.72)
	mcrpAddBox(b.trim, cx, top+0.90, cz, w, 0.14, d)

	// Iron claw brackets at corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mcrpAddBox(b.iron, cx+sx*(w*0.48), top+0.92, cz+sz*(d*0.44), 0.10, 0.22, 0.10)
		}
	}

	// Ritual chalice & glowing soul crystal core.
	altarTop := top + 0.97
	mcrpAddCylinder(b.gold, cx, altarTop, cz, 0.14, 0.06, 0.16, segs)
	mcrpAddCylinder(b.gold, cx, altarTop+0.16, cz, 0.06, 0.16, 0.14, segs)
	if withGlow {
		mcrpAddOctaSphere(b.glow, cx, altarTop+0.42, cz, 0.14)
	}
}

func mcrpAddIronGate(m *mcrpSubmesh, cx, baseY, cz, w, h float64, segs int) {
	// Outer frame posts and rails.
	postT := 0.07
	mcrpAddBox(m, cx-w*0.5+postT*0.5, baseY+h*0.5, cz, postT, h, postT)
	mcrpAddBox(m, cx+w*0.5-postT*0.5, baseY+h*0.5, cz, postT, h, postT)
	mcrpAddBox(m, cx, baseY+0.12, cz, w, 0.07, postT)
	mcrpAddBox(m, cx, baseY+h*0.52, cz, w, 0.07, postT)
	mcrpAddBox(m, cx, baseY+h-0.06, cz, w, 0.08, postT)

	// Vertical iron bars with pointed spearhead tips.
	barCount := mcrpMaxInt(5, int(math.Round(w/0.20)))
	barR := 0.022
	barSegs := mcrpMaxInt(6, segs/3)
	for i := 1; i < barCount; i++ {
		bx := cx - w*0.5 + (float64(i)/float64(barCount))*w
		mcrpAddCylinder(m, bx, baseY+0.12, cz, barR, barR, h-0.18, barSegs)
		mcrpAddCylinder(m, bx, baseY+h-0.06, cz, barR*1.6, 0.002, 0.12, barSegs)
	}
}

func mcrpAddBannerStand(b *mcrpBuilders, cx, baseY, cz, h float64, rng *mcrpRNG) {
	mcrpAddOctagonPrism(b.iron, cx, baseY, cz, 0.22, 0.08, 8)
	mcrpAddCylinder(b.iron, cx, baseY+0.08, cz, 0.03, 0.025, h-0.08, 8)
	mcrpAddBox(b.iron, cx, baseY+h-0.12, cz, 0.68, 0.04, 0.04)
	mcrpAddOctaSphere(b.gold, cx, baseY+h+0.06, cz, 0.07)
	// Draped fabric banner panel with gilded trim band.
	bannerH := h * 0.62
	sway := (rng.Float64() - 0.5) * 0.02
	mcrpAddBox(b.trim, cx, baseY+h-0.14-bannerH*0.5, cz+0.03+sway, 0.56, bannerH, 0.03)
	mcrpAddBox(b.gold, cx, baseY+h-0.14-bannerH+0.06, cz+0.04+sway, 0.58, 0.08, 0.04)
}

func mcrpAddLotusColumn(b *mcrpBuilders, cx, baseY, cz, h float64, segs int) {
	baseH := 0.22
	capH := math.Min(0.55, h*0.16)
	shaftH := math.Max(0.5, h-baseH-capH)
	mcrpAddCylinder(b.stone, cx, baseY-mcrpBed, cz, 0.36, 0.32, baseH+mcrpBed, segs)
	mcrpAddCylinder(b.trim, cx, baseY+baseH, cz, 0.25, 0.21, shaftH, segs)
	mcrpAddCylinder(b.gold, cx, baseY+baseH+shaftH-0.10, cz, 0.23, 0.23, 0.10+mcrpBed, segs)
	// Flared lotus capital + abacus block.
	mcrpAddCylinder(b.trim, cx, baseY+baseH+shaftH, cz, 0.21, 0.38, capH*0.72, segs)
	mcrpAddBox(b.stone, cx, baseY+h-capH*0.14, cz, 0.68, capH*0.28, 0.68)
}

func mcrpAddOfferingUrn(body, accent *mcrpSubmesh, cx, baseY, cz, h float64, segs int) {
	uSegs := mcrpMaxInt(8, segs/2)
	mcrpAddCylinder(body, cx, baseY, cz, h*0.22, h*0.30, h*0.42, uSegs)
	mcrpAddCylinder(body, cx, baseY+h*0.42, cz, h*0.30, h*0.16, h*0.30, uSegs)
	mcrpAddCylinder(accent, cx, baseY+h*0.72, cz, h*0.18, h*0.22, h*0.14, uSegs)
	mcrpAddOctaSphere(accent, cx, baseY+h*0.92, cz, h*0.14)
}

func mcrpAddCandleCluster(b *mcrpBuilders, cx, baseY, cz float64, count int, scale float64, rng *mcrpRNG) {
	// Iron saucer plate.
	mcrpAddCylinder(b.iron, cx, baseY, cz, 0.16*scale, 0.18*scale, 0.03*scale, 10)
	for i := 0; i < count; i++ {
		ang := float64(i)*(2*math.Pi/float64(count)) + rng.Float64()*0.5
		dist := (0.04 + rng.Float64()*0.05) * scale
		px := cx + math.Cos(ang)*dist
		pz := cz + math.Sin(ang)*dist
		ch := (0.14 + rng.Float64()*0.16) * scale
		cr := (0.022 + rng.Float64()*0.008) * scale
		mcrpAddCylinder(b.trim, px, baseY+0.03*scale, pz, cr, cr*0.92, ch, 8)
		mcrpAddOctaSphere(b.glow, px, baseY+0.03*scale+ch+0.035*scale, pz, 0.028*scale)
	}
}

func mcrpAddWallSconce(b *mcrpBuilders, wx, wy, wz, dirX float64, rng *mcrpRNG) {
	// Wall plate + bracket arm + candle cup + flame.
	mcrpAddBox(b.iron, wx, wy, wz, 0.05, 0.24, 0.12)
	armEndX := wx + dirX*0.22
	mcrpAddBox(b.iron, wx+dirX*0.11, wy-0.02, wz, 0.22, 0.04, 0.04)
	mcrpAddCylinder(b.iron, armEndX, wy, wz, 0.06, 0.075, 0.04, 8)
	ch := 0.16 + rng.Float64()*0.06
	mcrpAddCylinder(b.trim, armEndX, wy+0.04, wz, 0.024, 0.020, ch, 8)
	mcrpAddOctaSphere(b.glow, armEndX, wy+0.04+ch+0.035, wz, 0.032)
}

func mcrpAddStandingCandelabra(b *mcrpBuilders, cx, baseY, cz, h float64, rng *mcrpRNG) {
	mcrpAddOctagonPrism(b.iron, cx, baseY, cz, 0.22, 0.08, 8)
	mcrpAddCylinder(b.iron, cx, baseY+0.08, cz, 0.035, 0.022, h-0.08, 8)
	mcrpAddBox(b.iron, cx, baseY+h-0.04, cz, 0.42, 0.03, 0.03)
	for _, ox := range []float64{-0.18, 0, 0.18} {
		mcrpAddCylinder(b.iron, cx+ox, baseY+h-0.02, cz, 0.04, 0.05, 0.04, 8)
		ch := 0.14 + rng.Float64()*0.06
		mcrpAddCylinder(b.trim, cx+ox, baseY+h+0.02, cz, 0.020, 0.018, ch, 8)
		mcrpAddOctaSphere(b.glow, cx+ox, baseY+h+0.02+ch+0.03, cz, 0.026)
	}
}

func mcrpAddBrazier(b *mcrpBuilders, cx, baseY, cz, h float64, segs int) {
	bSegs := mcrpMaxInt(8, segs/2)
	// Tripod legs.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2 * math.Pi / 3.0)
		lx := cx + math.Cos(ang)*0.22
		lz := cz + math.Sin(ang)*0.22
		mcrpAddBox(b.iron, lx, baseY+h*0.36, lz, 0.05, h*0.72, 0.05)
	}
	// Brazier bowl & rim.
	bowlY := baseY + h*0.68
	mcrpAddCylinder(b.iron, cx, bowlY, cz, 0.16, 0.30, h*0.26, bSegs)
	// Glowing flame spire inside bowl.
	flameY := bowlY + h*0.24
	mcrpAddCylinder(b.glow, cx, flameY, cz, 0.18, 0.01, h*0.34, bSegs)
	mcrpAddOctaSphere(b.glow, cx, flameY+h*0.10, cz, 0.14)
}

func mcrpAddHangingCenser(b *mcrpBuilders, cx, topY, cz, chainLen float64, lit bool, segs int) {
	links := mcrpMaxInt(4, int(math.Round(chainLen/0.14)))
	step := chainLen / float64(links)
	for i := 0; i < links; i++ {
		ly := topY - (float64(i)+0.5)*step
		if i%2 == 0 {
			mcrpAddBox(b.iron, cx, ly, cz, 0.045, step*0.95, 0.022)
		} else {
			mcrpAddBox(b.iron, cx, ly, cz, 0.022, step*0.95, 0.045)
		}
	}
	bowlTop := topY - chainLen
	cSegs := mcrpMaxInt(8, segs/2)
	mcrpAddCylinder(b.iron, cx, bowlTop-0.22, cz, 0.08, 0.22, 0.22, cSegs)
	if lit {
		mcrpAddOctaSphere(b.glow, cx, bowlTop+0.02, cz, 0.11)
	}
}

// ---------------------------------------------------------------------------
// Vault, Arch & Primitive Mesh Helpers
// ---------------------------------------------------------------------------

func mcrpArchPoint(t, halfSpan, rise float64, pointed bool) (float64, float64) {
	if pointed {
		// Gothic pointed arch: two intersecting arcs meeting at a crisp apex.
		if t <= 0.5 {
			u := t * 2.0
			x := -halfSpan * (1.0 - math.Sin(u*math.Pi*0.5))
			y := rise * math.Sin(u*math.Pi*0.5)
			return x, y
		}
		u := (1.0 - t) * 2.0
		x := halfSpan * (1.0 - math.Sin(u*math.Pi*0.5))
		y := rise * math.Sin(u*math.Pi*0.5)
		return x, y
	}
	ang := math.Pi * (1.0 - t)
	return halfSpan * math.Cos(ang), rise * math.Sin(ang)
}

// mcrpAddVaultX extrudes an arched vault shell along Z with span along X.
func mcrpAddVaultX(m *mcrpSubmesh, cx, springY, cz, halfSpan, rise, length, thickness float64, segs int, pointed bool) {
	if segs < 4 {
		segs = 4
	}
	z0 := cz - length*0.5
	z1 := cz + length*0.5
	innerHalf := math.Max(0.1, halfSpan-thickness)
	innerRise := math.Max(0.1, rise-thickness)

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)

		ox0, oy0 := mcrpArchPoint(t0, halfSpan, rise, pointed)
		ox1, oy1 := mcrpArchPoint(t1, halfSpan, rise, pointed)
		ix0, iy0 := mcrpArchPoint(t0, innerHalf, innerRise, pointed)
		ix1, iy1 := mcrpArchPoint(t1, innerHalf, innerRise, pointed)

		// Outer shell quad (facing outward/upward).
		mcrpAddQuad(m,
			cx+ox0, springY+oy0, z0,
			cx+ox0, springY+oy0, z1,
			cx+ox1, springY+oy1, z1,
			cx+ox1, springY+oy1, z0,
		)
		// Inner soffit quad (facing inward/downward into the chamber).
		mcrpAddQuad(m,
			cx+ix0, springY+iy0, z0,
			cx+ix1, springY+iy1, z0,
			cx+ix1, springY+iy1, z1,
			cx+ix0, springY+iy0, z1,
		)
		// Front and back end caps of the arch ring.
		mcrpAddQuad(m,
			cx+ox0, springY+oy0, z1,
			cx+ix0, springY+iy0, z1,
			cx+ix1, springY+iy1, z1,
			cx+ox1, springY+oy1, z1,
		)
		mcrpAddQuad(m,
			cx+ox0, springY+oy0, z0,
			cx+ox1, springY+oy1, z0,
			cx+ix1, springY+iy1, z0,
			cx+ix0, springY+iy0, z0,
		)
	}
}

// mcrpAddArchX adds a transverse arch rib spanning X with depth along Z.
func mcrpAddArchX(m *mcrpSubmesh, cx, springY, cz, halfSpan, rise, depth, thickness float64, segs int, pointed bool) {
	mcrpAddVaultX(m, cx, springY, cz, halfSpan, rise, depth, thickness, segs, pointed)
}

// mcrpAddArchZ adds an arch ring spanning Z with depth along X (for side wall niches).
func mcrpAddArchZ(m *mcrpSubmesh, cx, springY, cz, halfSpan, rise, depthX, thickness float64, segs int, pointed bool) {
	if segs < 4 {
		segs = 4
	}
	x0 := cx - depthX*0.5
	x1 := cx + depthX*0.5
	innerHalf := math.Max(0.05, halfSpan-thickness)
	innerRise := math.Max(0.05, rise-thickness)

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)

		oz0, oy0 := mcrpArchPoint(t0, halfSpan, rise, pointed)
		oz1, oy1 := mcrpArchPoint(t1, halfSpan, rise, pointed)
		iz0, iy0 := mcrpArchPoint(t0, innerHalf, innerRise, pointed)
		iz1, iy1 := mcrpArchPoint(t1, innerHalf, innerRise, pointed)

		mcrpAddQuad(m,
			x0, springY+oy0, cz+oz0,
			x0, springY+oy1, cz+oz1,
			x1, springY+oy1, cz+oz1,
			x1, springY+oy0, cz+oz0,
		)
		mcrpAddQuad(m,
			x0, springY+iy0, cz+iz0,
			x1, springY+iy0, cz+iz0,
			x1, springY+iy1, cz+iz1,
			x0, springY+iy1, cz+iz1,
		)
		mcrpAddQuad(m,
			x1, springY+oy0, cz+oz0,
			x1, springY+oy1, cz+oz1,
			x1, springY+iy1, cz+iz1,
			x1, springY+iy0, cz+iz0,
		)
		mcrpAddQuad(m,
			x0, springY+oy0, cz+oz0,
			x0, springY+iy0, cz+iz0,
			x0, springY+iy1, cz+iz1,
			x0, springY+oy1, cz+oz1,
		)
	}
}

// mcrpAddWallGableArchX fills the arched tympanum wall under a barrel/pointed vault.
func mcrpAddWallGableArchX(m *mcrpSubmesh, cx, springY, cz, halfSpan, rise, depthZ float64, segs int, pointed bool) {
	if segs < 4 {
		segs = 4
	}
	z0 := cz - depthZ*0.5
	z1 := cz + depthZ*0.5
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		x0, y0 := mcrpArchPoint(t0, halfSpan, rise, pointed)
		x1, y1 := mcrpArchPoint(t1, halfSpan, rise, pointed)
		// Front (+Z) triangle fan from center baseline.
		m.AddFlatTri(cx, springY, z1, cx+x1, springY+y1, z1, cx+x0, springY+y0, z1, 0.5, 0, t1, y1/rise, t0, y0/rise)
		// Back (-Z) triangle fan.
		m.AddFlatTri(cx, springY, z0, cx+x0, springY+y0, z0, cx+x1, springY+y1, z0, 0.5, 0, t0, y0/rise, t1, y1/rise)
	}
}

func mcrpAddBox(m *mcrpSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	mcrpAddQuad(m, x1, y0, z1, x1, y0, z0, x1, y1, z0, x1, y1, z1)
	// -X
	mcrpAddQuad(m, x0, y0, z0, x0, y0, z1, x0, y1, z1, x0, y1, z0)
	// +Y
	mcrpAddQuad(m, x0, y1, z1, x1, y1, z1, x1, y1, z0, x0, y1, z0)
	// -Y
	mcrpAddQuad(m, x0, y0, z0, x1, y0, z0, x1, y0, z1, x0, y0, z1)
	// +Z
	mcrpAddQuad(m, x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1)
	// -Z
	mcrpAddQuad(m, x1, y0, z0, x0, y0, z0, x0, y1, z0, x1, y1, z0)
}

func mcrpAddCylinder(m *mcrpSubmesh, cx, baseY, cz, rBot, rTop, h float64, segs int) {
	if segs < 3 || h <= 0 {
		return
	}
	y0, y1 := baseY, baseY+h
	for i := 0; i < segs; i++ {
		a0 := float64(i) * (2 * math.Pi / float64(segs))
		a1 := float64(i+1) * (2 * math.Pi / float64(segs))
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		bx0, bz0 := cx+rBot*c0, cz+rBot*s0
		bx1, bz1 := cx+rBot*c1, cz+rBot*s1
		tx0, tz0 := cx+rTop*c0, cz+rTop*s0
		tx1, tz1 := cx+rTop*c1, cz+rTop*s1

		mcrpAddQuad(m, bx0, y0, bz0, bx1, y0, bz1, tx1, y1, tz1, tx0, y1, tz0)
		if rTop > 1e-4 {
			m.AddFlatTri(cx, y1, cz, tx1, y1, tz1, tx0, y1, tz0, 0.5, 0.5, 0.5+0.5*c1, 0.5+0.5*s1, 0.5+0.5*c0, 0.5+0.5*s0)
		}
		if rBot > 1e-4 {
			m.AddFlatTri(cx, y0, cz, bx0, y0, bz0, bx1, y0, bz1, 0.5, 0.5, 0.5+0.5*c0, 0.5+0.5*s0, 0.5+0.5*c1, 0.5+0.5*s1)
		}
	}
}

func mcrpAddOctagonPrism(m *mcrpSubmesh, cx, baseY, cz, r, h float64, sides int) {
	mcrpAddCylinder(m, cx, baseY, cz, r, r, h, sides)
}

func mcrpAddPolygonRing(m *mcrpSubmesh, cx, baseY, cz, rOut, rIn, h float64, sides int) {
	if sides < 3 || rOut <= rIn {
		return
	}
	y0, y1 := baseY, baseY+h
	for i := 0; i < sides; i++ {
		a0 := float64(i) * (2 * math.Pi / float64(sides))
		a1 := float64(i+1) * (2 * math.Pi / float64(sides))
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ox0, oz0 := cx+rOut*c0, cz+rOut*s0
		ox1, oz1 := cx+rOut*c1, cz+rOut*s1
		ix0, iz0 := cx+rIn*c0, cz+rIn*s0
		ix1, iz1 := cx+rIn*c1, cz+rIn*s1

		// Top face.
		mcrpAddQuad(m, ix0, y1, iz0, ox0, y1, oz0, ox1, y1, oz1, ix1, y1, iz1)
		// Outer rim.
		mcrpAddQuad(m, ox0, y0, oz0, ox1, y0, oz1, ox1, y1, oz1, ox0, y1, oz0)
		// Inner rim.
		mcrpAddQuad(m, ix1, y0, iz1, ix0, y0, iz0, ix0, y1, iz0, ix1, y1, iz1)
	}
}

func mcrpAddOctaSphere(m *mcrpSubmesh, cx, cy, cz, r float64) {
	top := [3]float64{cx, cy + r, cz}
	bot := [3]float64{cx, cy - r, cz}
	ring := [4][3]float64{
		{cx + r, cy, cz},
		{cx, cy, cz + r},
		{cx - r, cy, cz},
		{cx, cy, cz - r},
	}
	for i := 0; i < 4; i++ {
		a := ring[i]
		b := ring[(i+1)%4]
		m.AddFlatTri(top[0], top[1], top[2], b[0], b[1], b[2], a[0], a[1], a[2], 0.5, 1, 1, 0.5, 0, 0.5)
		m.AddFlatTri(bot[0], bot[1], bot[2], a[0], a[1], a[2], b[0], b[1], b[2], 0.5, 0, 0, 0.5, 1, 0.5)
	}
}

func mcrpAddQuad(m *mcrpSubmesh, ax, ay, az, bx, by, bz, cx, cy, cz, dx, dy, dz float64) {
	uLen := math.Sqrt((bx-ax)*(bx-ax) + (by-ay)*(by-ay) + (bz-az)*(bz-az))
	vLen := math.Sqrt((dx-ax)*(dx-ax) + (dy-ay)*(dy-ay) + (dz-az)*(dz-az))
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}
	nx, ny, nz := mcrpTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, 0, 0)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, uLen, 0)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, uLen, vLen)
	id := m.AddVertex(dx, dy, dz, nx, ny, nz, 0, vLen)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// ---------------------------------------------------------------------------
// Low-level Submesh, Math, RNG, Color & Atomic File Helpers
// ---------------------------------------------------------------------------

type mcrpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrpSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrpSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcrpSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mcrpTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

func mcrpTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mcrpNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mcrpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrpMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type mcrpRNG struct {
	state uint64
}

func mcrpNewRNG(seed int64) *mcrpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrpRNG{state: s}
}

func (r *mcrpRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrpRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcrpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrpCleanZero(v[0]), mcrpCleanZero(v[1]), mcrpCleanZero(v[2])}
}

func mcrpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrpParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcrpSRGBToLinear(float64(r) / 255.0),
		mcrpSRGBToLinear(float64(g) / 255.0),
		mcrpSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcrpSRGBToLinear(c float64) float64 {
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

func mcrpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcrypt-*.tmp")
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
