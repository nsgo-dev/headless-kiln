package authormeshchest

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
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
	mchnDefaultStyle      = "hanging"
	mchnDefaultLength     = 2.0
	mchnDefaultLinkSize   = 0.14
	mchnDefaultThickness  = 0.018
	mchnDefaultSag        = 0.45
	mchnDefaultChainColor = "#4a4e54"
	mchnDefaultMountColor = "#2c2f35"
	mchnDefaultSeed       = int64(1)

	mchnMaxThicknessRatio = 0.22
	mchnLinkLoopSegs      = 24
	mchnLinkTubeSegs      = 8
	mchnRingMajorSegs     = 24
	mchnRingMinorSegs     = 8
	mchnCylSegs           = 12
)

// MeshChainOptions configures BuildMeshChain and WriteMeshChainGLB.
type MeshChainOptions struct {
	Style      string
	Length     float64
	LinkSize   float64
	Thickness  float64
	Sag        float64
	Mounts     bool
	ChainColor string
	MountColor string
	Seed       int64
}

// DefaultMeshChainOptions returns the default procedural chain generator options.
func DefaultMeshChainOptions() MeshChainOptions {
	return MeshChainOptions{
		Style:      mchnDefaultStyle,
		Length:     mchnDefaultLength,
		LinkSize:   mchnDefaultLinkSize,
		Thickness:  mchnDefaultThickness,
		Sag:        mchnDefaultSag,
		Mounts:     true,
		ChainColor: mchnDefaultChainColor,
		MountColor: mchnDefaultMountColor,
		Seed:       mchnDefaultSeed,
	}
}

// MeshChainReport summarizes a BuildMeshChain or WriteMeshChainGLB run.
type MeshChainReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	LinkSize  float64    `json:"linkSize"`
	Thickness float64    `json:"thickness"`
	Sag       float64    `json:"sag"`
	Mounts    bool       `json:"mounts"`
	Seed      int64      `json:"seed"`
	LinkCount int        `json:"linkCount"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchnNormalizedOpts struct {
	style      string
	length     float64
	linkSize   float64
	thickness  float64
	sag        float64
	mounts     bool
	chainColor [3]float64
	mountColor [3]float64
	seed       int64
}

type mchnVec3 struct {
	x, y, z float64
}

type mchnFrame struct {
	origin mchnVec3
	x      mchnVec3 // along chain direction
	y      mchnVec3 // across link width
	z      mchnVec3 // loop plane normal
}

type mchnMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mchnNormalizeOptions(opts MeshChainOptions) (mchnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mchnDefaultStyle
	}
	switch style {
	case "hanging", "catenary", "anchor", "shackle", "coiled":
	default:
		return mchnNormalizedOpts{}, fmt.Errorf("gen mesh chain: unsupported style %q (want hanging, catenary, anchor, shackle, or coiled)", opts.Style)
	}

	if math.IsNaN(opts.Length) || math.IsInf(opts.Length, 0) || opts.Length <= 0 {
		return mchnNormalizedOpts{}, fmt.Errorf("gen mesh chain: length must be finite and > 0, got %v", opts.Length)
	}
	if math.IsNaN(opts.LinkSize) || math.IsInf(opts.LinkSize, 0) || opts.LinkSize <= 0 {
		return mchnNormalizedOpts{}, fmt.Errorf("gen mesh chain: link-size must be finite and > 0, got %v", opts.LinkSize)
	}
	if math.IsNaN(opts.Thickness) || math.IsInf(opts.Thickness, 0) || opts.Thickness <= 0 {
		return mchnNormalizedOpts{}, fmt.Errorf("gen mesh chain: thickness must be finite and > 0, got %v", opts.Thickness)
	}
	if opts.Thickness >= opts.LinkSize*mchnMaxThicknessRatio {
		return mchnNormalizedOpts{}, fmt.Errorf("gen mesh chain: thickness (%g) must be < %.2f * link-size (%g) so links can interlock",
			opts.Thickness, mchnMaxThicknessRatio, opts.LinkSize)
	}
	if math.IsNaN(opts.Sag) || math.IsInf(opts.Sag, 0) || opts.Sag < 0 {
		return mchnNormalizedOpts{}, fmt.Errorf("gen mesh chain: sag must be finite and >= 0, got %v", opts.Sag)
	}

	chainColStr := strings.TrimSpace(opts.ChainColor)
	if chainColStr == "" {
		chainColStr = mchnDefaultChainColor
	}
	chainCol, err := mchnParseHexColor(chainColStr)
	if err != nil {
		return mchnNormalizedOpts{}, diag.Usagef("-chain-color: %v", err)
	}

	mountColStr := strings.TrimSpace(opts.MountColor)
	if mountColStr == "" {
		mountColStr = mchnDefaultMountColor
	}
	mountCol, err := mchnParseHexColor(mountColStr)
	if err != nil {
		return mchnNormalizedOpts{}, diag.Usagef("-mount-color: %v", err)
	}

	return mchnNormalizedOpts{
		style:      style,
		length:     opts.Length,
		linkSize:   opts.LinkSize,
		thickness:  opts.Thickness,
		sag:        opts.Sag,
		mounts:     opts.Mounts,
		chainColor: chainCol,
		mountColor: mountCol,
		seed:       opts.Seed,
	}, nil
}

// BuildMeshChain procedurally builds a multi-material interlocking chain scene.
func BuildMeshChain(opts MeshChainOptions) (*scenemodel.Built, MeshChainReport, error) {
	cfg, err := mchnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshChainReport{}, err
	}

	rng := rand.New(rand.NewSource(cfg.seed))
	var chainBuf, mountBuf mchnMeshBuf
	var linkCount int

	switch cfg.style {
	case "hanging":
		linkCount = mchnBuildHanging(&chainBuf, &mountBuf, cfg, rng)
	case "catenary":
		linkCount = mchnBuildCatenary(&chainBuf, &mountBuf, cfg, rng)
	case "anchor":
		linkCount = mchnBuildAnchor(&chainBuf, &mountBuf, cfg, rng)
	case "shackle":
		linkCount = mchnBuildShackle(&chainBuf, &mountBuf, cfg, rng)
	case "coiled":
		linkCount = mchnBuildCoiled(&chainBuf, &mountBuf, cfg, rng)
	}

	// Ground hanging, anchor, shackle, and coiled chains cleanly at Y = 0.
	if cfg.style == "hanging" || cfg.style == "anchor" || cfg.style == "shackle" || cfg.style == "coiled" {
		mchnGroundBuffers(&chainBuf, &mountBuf)
	}

	chainMat := scenemodel.Material{
		Name: "chain_iron",
		BaseColor: math3d.Vec4{
			X: float32(cfg.chainColor[0]),
			Y: float32(cfg.chainColor[1]),
			Z: float32(cfg.chainColor[2]),
			W: 1.0,
		},
		Metallic:  0.88,
		Roughness: 0.42,
	}
	mountMat := scenemodel.Material{
		Name: "chain_mount",
		BaseColor: math3d.Vec4{
			X: float32(cfg.mountColor[0]),
			Y: float32(cfg.mountColor[1]),
			Z: float32(cfg.mountColor[2]),
			W: 1.0,
		},
		Metallic:  0.82,
		Roughness: 0.50,
	}

	parts := []scenemodel.Part{
		{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: chainBuf.positions,
				Normals:   chainBuf.normals,
				UVs:       chainBuf.uvs,
				Indices:   chainBuf.indices,
			}),
			MeshID:     0,
			MaterialID: 0,
			Material:   chainMat,
		},
	}
	if len(mountBuf.positions) > 0 {
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: mountBuf.positions,
				Normals:   mountBuf.normals,
				UVs:       mountBuf.uvs,
				Indices:   mountBuf.indices,
			}),
			MeshID:     1,
			MaterialID: 1,
			Material:   mountMat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("chain")
	if err := root.AddChild(node); err != nil {
		return nil, MeshChainReport{}, fmt.Errorf("gen mesh chain: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"chain": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "chain",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	bMin, bMax := mchnComputeBounds(chainBuf.positions, mountBuf.positions)
	totalVerts := len(chainBuf.positions) + len(mountBuf.positions)
	totalTris := (len(chainBuf.indices) + len(mountBuf.indices)) / 3

	rep := MeshChainReport{
		Style:     cfg.style,
		Length:    cfg.length,
		LinkSize:  cfg.linkSize,
		Thickness: cfg.thickness,
		Sag:       cfg.sag,
		Mounts:    cfg.mounts,
		Seed:      cfg.seed,
		LinkCount: linkCount,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mchnCleanVec3(bMin),
		BoundsMax: mchnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshChainGLB generates an interlocking chain mesh and writes it atomically to outPath.
func WriteMeshChainGLB(outPath string, opts MeshChainOptions) (MeshChainReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshChainReport{}, errors.New("gen mesh chain: output path is required")
	}

	built, rep, err := BuildMeshChain(opts)
	if err != nil {
		return MeshChainReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshChainReport{}, fmt.Errorf("gen mesh chain: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshChainReport{}, fmt.Errorf("gen mesh chain: mkdir: %w", err)
	}
	if err := mchnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshChainReport{}, fmt.Errorf("gen mesh chain: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mchnBuildHanging builds a vertical hanging chain with optional ceiling ring mount.
func mchnBuildHanging(chainBuf, mountBuf *mchnMeshBuf, cfg mchnNormalizedOpts, rng *rand.Rand) int {
	linkLen := cfg.linkSize
	r := cfg.thickness
	linkWidth := linkLen * 0.56
	step := linkLen - 4.1*r
	count := max(2, int(math.Round(cfg.length/step)))

	swayDir := rng.Float64() * 2.0 * math.Pi
	swayAmp := math.Min(cfg.length*0.012, linkLen*0.35)
	swayX := math.Cos(swayDir) * swayAmp
	swayZ := math.Sin(swayDir) * swayAmp

	topY := float64(count)*step + linkLen*0.5
	for i := 0; i < count; i++ {
		t := float64(i) / float64(max(1, count-1))
		y := topY - (float64(i)+0.5)*step
		sway := math.Sin(math.Pi * t)
		center := mchnVec3{x: swayX * sway, y: y, z: swayZ * sway}

		// Slight tangent tilt following the gentle sway curve.
		ds := math.Pi * math.Cos(math.Pi*t) / math.Max(cfg.length, 1e-4)
		axisX := mchnNorm(mchnVec3{x: swayX * ds, y: -1, z: swayZ * ds})
		roll := float64(i%2)*math.Pi*0.5 + (rng.Float64()*2.0-1.0)*0.12
		frame := mchnBuildLinkFrame(center, axisX, mchnVec3{x: 1, y: 0, z: 0}, roll)
		mchnAppendStadiumLink(chainBuf, frame, linkLen, linkWidth, r, mchnLinkLoopSegs, mchnLinkTubeSegs)
	}

	if cfg.mounts {
		mountY := topY + r*1.2
		ringR := linkWidth * 0.55
		// Hanging ceiling ring engaging the top link.
		ringFrame := mchnFrame{
			origin: mchnVec3{x: 0, y: mountY, z: 0},
			x:      mchnVec3{x: 1, y: 0, z: 0},
			y:      mchnVec3{x: 0, y: 1, z: 0},
			z:      mchnVec3{x: 0, y: 0, z: 1},
		}
		mchnAppendTorus(mountBuf, ringFrame, ringR, r*1.05, mchnRingMajorSegs, mchnRingMinorSegs)

		// Ceiling mount boss and circular plate above the ring.
		plateY := mountY + ringR + r*0.8
		plateThick := math.Max(r*1.1, 0.015)
		plateR := math.Max(linkWidth*1.15, 0.06)
		mchnAppendCylinder(mountBuf, mchnVec3{x: 0, y: plateY - r*1.5, z: 0}, mchnVec3{x: 0, y: plateY, z: 0}, r*1.35, mchnCylSegs, true)
		mchnAppendCylinder(mountBuf, mchnVec3{x: 0, y: plateY, z: 0}, mchnVec3{x: 0, y: plateY + plateThick, z: 0}, plateR, 16, true)

		// Four forged mounting bolts around the ceiling plate.
		boltR := math.Max(r*0.55, 0.006)
		boltH := plateThick * 0.55
		boltRing := plateR * 0.72
		for b := 0; b < 4; b++ {
			ang := float64(b)*math.Pi*0.5 + math.Pi*0.25
			bx := math.Cos(ang) * boltRing
			bz := math.Sin(ang) * boltRing
			mchnAppendCylinder(mountBuf,
				mchnVec3{x: bx, y: plateY - boltH, z: bz},
				mchnVec3{x: bx, y: plateY + 0.002, z: bz},
				boltR, 6, true)
		}
	}

	return count
}

// mchnBuildCatenary builds a draped horizontal catenary chain between two anchors.
func mchnBuildCatenary(chainBuf, mountBuf *mchnMeshBuf, cfg mchnNormalizedOpts, rng *rand.Rand) int {
	span := cfg.length
	sag := cfg.sag
	linkLen := cfg.linkSize
	r := cfg.thickness
	linkWidth := linkLen * 0.56
	step := linkLen - 4.1*r

	// Solve catenary parameter a such that a*(cosh(span/(2*a)) - 1) = sag.
	hasSag := sag > 1e-6
	var catA, arcTotal float64
	if hasSag {
		u := mchnSolveCatenaryU(2.0 * sag / span)
		catA = span / (2.0 * u)
		arcTotal = 2.0 * catA * math.Sinh(u)
	} else {
		arcTotal = span
	}

	count := max(2, int(math.Round(arcTotal/step)))
	clearance := linkWidth*0.5 + r
	anchorY := sag + clearance
	coshHalf := 1.0
	if hasSag {
		coshHalf = math.Cosh(span / (2.0 * catA))
	}

	for i := 0; i < count; i++ {
		sArc := -0.5*arcTotal + (float64(i)+0.5)*(arcTotal/float64(count))
		var px, py float64
		var tx, ty float64
		if hasSag {
			px = catA * math.Asinh(sArc/catA)
			py = anchorY + catA*(math.Cosh(px/catA)-coshHalf)
			tx = 1.0 / math.Cosh(px/catA)
			ty = math.Tanh(px / catA)
		} else {
			px = sArc
			py = anchorY
			tx = 1.0
			ty = 0.0
		}

		center := mchnVec3{x: px, y: py, z: 0}
		axisX := mchnNorm(mchnVec3{x: tx, y: ty, z: 0})
		roll := float64(i%2)*math.Pi*0.5 + (rng.Float64()*2.0-1.0)*0.10
		frame := mchnBuildLinkFrame(center, axisX, mchnVec3{x: 0, y: 0, z: 1}, roll)
		mchnAppendStadiumLink(chainBuf, frame, linkLen, linkWidth, r, mchnLinkLoopSegs, mchnLinkTubeSegs)
	}

	if cfg.mounts {
		ringR := linkWidth * 0.52
		plateW := math.Max(linkWidth*1.9, 0.11)
		plateThick := math.Max(r*1.1, 0.016)
		boltR := math.Max(r*0.5, 0.006)

		for _, side := range []float64{-1.0, 1.0} {
			ax := side * (span*0.5 + ringR*0.35)
			// Anchor eye-ring engaging the terminal chain link.
			ringFrame := mchnFrame{
				origin: mchnVec3{x: ax, y: anchorY, z: 0},
				x:      mchnVec3{x: 1, y: 0, z: 0},
				y:      mchnVec3{x: 0, y: 1, z: 0},
				z:      mchnVec3{x: 0, y: 0, z: 1},
			}
			mchnAppendTorus(mountBuf, ringFrame, ringR, r*1.05, mchnRingMajorSegs, mchnRingMinorSegs)

			// Mounting plate behind the eye-ring.
			plateX := ax + side*(ringR+plateThick*0.5)
			plateFrame := mchnFrame{
				origin: mchnVec3{x: plateX, y: anchorY, z: 0},
				x:      mchnVec3{x: 1, y: 0, z: 0},
				y:      mchnVec3{x: 0, y: 1, z: 0},
				z:      mchnVec3{x: 0, y: 0, z: 1},
			}
			mchnAppendBox(mountBuf, plateFrame, plateThick, plateW, plateW)
			mchnAppendCylinder(mountBuf,
				mchnVec3{x: ax + side*ringR*0.7, y: anchorY, z: 0},
				mchnVec3{x: plateX, y: anchorY, z: 0},
				r*1.25, mchnCylSegs, true)

			// Corner bolts on the inner face of the anchor plate.
			innerFaceX := plateX - side*plateThick*0.5
			for _, dy := range []float64{-0.33, 0.33} {
				for _, dz := range []float64{-0.33, 0.33} {
					mchnAppendCylinder(mountBuf,
						mchnVec3{x: innerFaceX, y: anchorY + dy*plateW, z: dz * plateW},
						mchnVec3{x: innerFaceX - side*plateThick*0.5, y: anchorY + dy*plateW, z: dz * plateW},
						boltR, 6, true)
				}
			}
		}
	}

	return count
}

// mchnBuildAnchor builds a heavy nautical stud-link ship anchor chain.
func mchnBuildAnchor(chainBuf, mountBuf *mchnMeshBuf, cfg mchnNormalizedOpts, rng *rand.Rand) int {
	linkLen := cfg.linkSize * 1.15
	r := math.Min(cfg.thickness*1.18, linkLen*0.19)
	linkWidth := linkLen * 0.64
	step := linkLen - 4.1*r
	count := max(2, int(math.Round(cfg.length/step)))

	topY := float64(count)*step + linkLen*0.5
	studHalfLen := linkWidth*0.5 - r*0.85
	studR := r * 0.88

	for i := 0; i < count; i++ {
		y := topY - (float64(i)+0.5)*step
		center := mchnVec3{x: 0, y: y, z: 0}
		roll := float64(i%2)*math.Pi*0.5 + (rng.Float64()*2.0-1.0)*0.06
		frame := mchnBuildLinkFrame(center, mchnVec3{x: 0, y: -1, z: 0}, mchnVec3{x: 1, y: 0, z: 0}, roll)
		mchnAppendStadiumLink(chainBuf, frame, linkLen, linkWidth, r, mchnLinkLoopSegs, mchnLinkTubeSegs)

		// Central transverse reinforcing stud bar spanning the inner width of the link.
		p0 := mchnAdd(center, mchnScale(frame.y, -studHalfLen))
		p1 := mchnAdd(center, mchnScale(frame.y, studHalfLen))
		mchnAppendCylinder(mountBuf, p0, p1, studR, mchnCylSegs, true)
		// Central forged collar band on the stud.
		c0 := mchnAdd(center, mchnScale(frame.y, -studHalfLen*0.28))
		c1 := mchnAdd(center, mchnScale(frame.y, studHalfLen*0.28))
		mchnAppendCylinder(mountBuf, c0, c1, studR*1.22, mchnCylSegs, true)
	}

	if cfg.mounts {
		// Top heavy bow-shackle with transverse clevis pin.
		shackleR := linkWidth * 0.72
		topRingY := topY + r*1.3
		topFrame := mchnFrame{
			origin: mchnVec3{x: 0, y: topRingY, z: 0},
			x:      mchnVec3{x: 1, y: 0, z: 0},
			y:      mchnVec3{x: 0, y: 1, z: 0},
			z:      mchnVec3{x: 0, y: 0, z: 1},
		}
		mchnAppendTorus(mountBuf, topFrame, shackleR, r*1.15, mchnRingMajorSegs, mchnRingMinorSegs)
		pinY := topRingY - shackleR*0.65
		pinHalf := shackleR + r*1.6
		mchnAppendCylinder(mountBuf,
			mchnVec3{x: -pinHalf, y: pinY, z: 0},
			mchnVec3{x: pinHalf, y: pinY, z: 0},
			r*1.05, mchnCylSegs, true)

		// Bottom heavy terminal anchor ring.
		botY := topY - float64(count)*step - linkLen*0.25
		botFrame := mchnFrame{
			origin: mchnVec3{x: 0, y: botY, z: 0},
			x:      mchnVec3{x: 0, y: 0, z: 1},
			y:      mchnVec3{x: 0, y: 1, z: 0},
			z:      mchnVec3{x: -1, y: 0, z: 0},
		}
		mchnAppendTorus(mountBuf, botFrame, shackleR*0.85, r*1.15, mchnRingMajorSegs, mchnRingMinorSegs)
	}

	return count
}

// mchnBuildShackle builds a dungeon wall-mounted ring plate, hanging chain, and manacle cuff.
func mchnBuildShackle(chainBuf, mountBuf *mchnMeshBuf, cfg mchnNormalizedOpts, rng *rand.Rand) int {
	linkLen := cfg.linkSize
	r := cfg.thickness
	linkWidth := linkLen * 0.56
	step := linkLen - 4.1*r

	cuffR := math.Max(0.048, linkLen*0.42)
	cuffTube := math.Max(r*1.2, 0.013)
	chainSpan := math.Max(step*2.0, cfg.length-cuffR*2.0)
	count := max(2, int(math.Round(chainSpan/step)))

	ringProtrudeZ := math.Max(linkWidth*0.65, 0.055)
	topY := float64(count)*step + cuffR*2.2

	for i := 0; i < count; i++ {
		y := topY - (float64(i)+0.5)*step
		center := mchnVec3{x: 0, y: y, z: ringProtrudeZ}
		roll := float64(i%2)*math.Pi*0.5 + (rng.Float64()*2.0-1.0)*0.12
		frame := mchnBuildLinkFrame(center, mchnVec3{x: 0, y: -1, z: 0}, mchnVec3{x: 1, y: 0, z: 0}, roll)
		mchnAppendStadiumLink(chainBuf, frame, linkLen, linkWidth, r, mchnLinkLoopSegs, mchnLinkTubeSegs)
	}

	// Wall mounting plate and wall ring at the top.
	if cfg.mounts {
		wallRingR := linkWidth * 0.58
		plateW := math.Max(linkWidth*2.3, 0.14)
		plateThick := math.Max(r*1.2, 0.018)
		wallY := topY + wallRingR*0.55

		// Forged wall plate flush with Z = 0, facing +Z.
		plateFrame := mchnFrame{
			origin: mchnVec3{x: 0, y: wallY, z: plateThick * 0.5},
			x:      mchnVec3{x: 1, y: 0, z: 0},
			y:      mchnVec3{x: 0, y: 1, z: 0},
			z:      mchnVec3{x: 0, y: 0, z: 1},
		}
		mchnAppendBox(mountBuf, plateFrame, plateW, plateW, plateThick)

		// Four forged corner rivets on the +Z face.
		boltR := math.Max(r*0.55, 0.007)
		for _, dx := range []float64{-0.34, 0.34} {
			for _, dy := range []float64{-0.34, 0.34} {
				mchnAppendCylinder(mountBuf,
					mchnVec3{x: dx * plateW, y: wallY + dy*plateW, z: plateThick},
					mchnVec3{x: dx * plateW, y: wallY + dy*plateW, z: plateThick + boltR*1.1},
					boltR, 6, true)
			}
		}

		// Heavy eye-bolt staple and wall ring engaging the top link.
		mchnAppendCylinder(mountBuf,
			mchnVec3{x: 0, y: wallY, z: plateThick * 0.5},
			mchnVec3{x: 0, y: wallY, z: ringProtrudeZ},
			r*1.3, mchnCylSegs, true)

		ringFrame := mchnFrame{
			origin: mchnVec3{x: 0, y: topY + r*0.9, z: ringProtrudeZ},
			x:      mchnVec3{x: 1, y: 0, z: 0},
			y:      mchnVec3{x: 0, y: 1, z: 0},
			z:      mchnVec3{x: 0, y: 0, z: 1},
		}
		mchnAppendTorus(mountBuf, ringFrame, wallRingR, r*1.08, mchnRingMajorSegs, mchnRingMinorSegs)
	}

	// Bottom heavy circular wrist/ankle manacle cuff.
	cuffCenterY := topY - float64(count)*step - cuffR - r*0.5
	cuffCenter := mchnVec3{x: 0, y: cuffCenterY, z: ringProtrudeZ}
	cuffFrame := mchnFrame{
		origin: cuffCenter,
		x:      mchnVec3{x: 1, y: 0, z: 0},
		y:      mchnVec3{x: 0, y: 1, z: 0},
		z:      mchnVec3{x: 0, y: 0, z: 1},
	}
	// Main circular manacle band.
	mchnAppendTorus(mountBuf, cuffFrame, cuffR, cuffTube, 28, 10)

	// Top attachment lug connecting the cuff to the bottom chain link.
	lugTopY := cuffCenterY + cuffR + cuffTube*0.9
	mchnAppendCylinder(mountBuf,
		mchnVec3{x: 0, y: cuffCenterY + cuffR*0.85, z: ringProtrudeZ},
		mchnVec3{x: 0, y: lugTopY + r*1.1, z: ringProtrudeZ},
		cuffTube*0.9, mchnCylSegs, true)

	// Left hinge knuckle (-X).
	mchnAppendCylinder(mountBuf,
		mchnVec3{x: -(cuffR + cuffTube*0.65), y: cuffCenterY, z: ringProtrudeZ - cuffTube*1.35},
		mchnVec3{x: -(cuffR + cuffTube*0.65), y: cuffCenterY, z: ringProtrudeZ + cuffTube*1.35},
		cuffTube*0.95, mchnCylSegs, true)

	// Right locking hasp lug & lock pin (+X).
	haspFrame := mchnFrame{
		origin: mchnVec3{x: cuffR + cuffTube*1.2, y: cuffCenterY, z: ringProtrudeZ},
		x:      mchnVec3{x: 1, y: 0, z: 0},
		y:      mchnVec3{x: 0, y: 1, z: 0},
		z:      mchnVec3{x: 0, y: 0, z: 1},
	}
	mchnAppendBox(mountBuf, haspFrame, cuffTube*1.9, cuffTube*1.5, cuffTube*2.1)
	mchnAppendCylinder(mountBuf,
		mchnVec3{x: cuffR + cuffTube*1.55, y: cuffCenterY - cuffTube*1.35, z: ringProtrudeZ},
		mchnVec3{x: cuffR + cuffTube*1.55, y: cuffCenterY + cuffTube*1.35, z: ringProtrudeZ},
		cuffTube*0.5, 8, true)

	return count
}

// mchnBuildCoiled builds a spiral-coiled pile of interlocked chain links resting on Y = 0.
func mchnBuildCoiled(chainBuf, mountBuf *mchnMeshBuf, cfg mchnNormalizedOpts, rng *rand.Rand) int {
	linkLen := cfg.linkSize
	r := cfg.thickness
	linkWidth := linkLen * 0.56
	step := linkLen - 4.1*r
	count := max(3, int(math.Round(cfg.length/step)))

	// Archimedean spiral: radius(theta) = r0 + b * theta.
	r0 := math.Max(linkLen*1.15, 0.14)
	turnSpacing := linkWidth * 1.45
	b := turnSpacing / (2.0 * math.Pi)

	theta := 0.0
	var lastPos, lastTan mchnVec3
	for i := 0; i < count; i++ {
		rad := r0 + b*theta
		px := rad * math.Cos(theta)
		pz := rad * math.Sin(theta)

		// Exact spiral derivative dP/dtheta.
		dx := b*math.Cos(theta) - rad*math.Sin(theta)
		dz := b*math.Sin(theta) + rad*math.Cos(theta)
		tan := mchnNorm(mchnVec3{x: dx, y: 0, z: dz})

		// Alternate flat/tilted roll so links interlock naturally while resting on the floor.
		var roll float64
		if i%2 == 0 {
			roll = 0.16 + (rng.Float64()*2.0-1.0)*0.08
		} else {
			roll = math.Pi*0.44 + (rng.Float64()*2.0-1.0)*0.08
		}

		// Slight vertical settle offset so tilted links rest naturally on the deck.
		py := r
		if i%2 == 1 {
			py = linkWidth * 0.38
		}
		center := mchnVec3{x: px, y: py, z: pz}
		frame := mchnBuildLinkFrame(center, tan, mchnVec3{x: 0, y: 1, z: 0}, roll)
		mchnAppendStadiumLink(chainBuf, frame, linkLen, linkWidth, r, mchnLinkLoopSegs, mchnLinkTubeSegs)

		lastPos = center
		lastTan = tan

		// Advance theta by arc length step: ds = sqrt(rad^2 + b^2) * dtheta.
		dsDtheta := math.Sqrt(rad*rad + b*b)
		theta += step / dsDtheta
	}

	if cfg.mounts {
		// Terminal dock/anchor ring resting flat at the outer free end of the coil.
		ringR := linkWidth * 0.62
		ringCenter := mchnAdd(lastPos, mchnScale(lastTan, linkLen*0.5+ringR*0.45))
		ringCenter.y = r * 1.1
		ringFrame := mchnFrame{
			origin: ringCenter,
			x:      mchnVec3{x: 1, y: 0, z: 0},
			y:      mchnVec3{x: 0, y: 0, z: -1},
			z:      mchnVec3{x: 0, y: 1, z: 0},
		}
		mchnAppendTorus(mountBuf, ringFrame, ringR, r*1.08, mchnRingMajorSegs, mchnRingMinorSegs)
	}

	return count
}

// mchnSolveCatenaryU solves (cosh(u) - 1) / u = target for u > 0 via bisection.
func mchnSolveCatenaryU(target float64) float64 {
	if target <= 0 {
		return 1e-6
	}
	lo := 0.0
	hi := 1.0
	for (math.Cosh(hi)-1.0)/hi < target {
		hi *= 2.0
		if hi > 40.0 {
			break
		}
	}
	for iter := 0; iter < 64; iter++ {
		mid := 0.5 * (lo + hi)
		if mid == 0 {
			return 1e-6
		}
		val := (math.Cosh(mid) - 1.0) / mid
		if val < target {
			lo = mid
		} else {
			hi = mid
		}
	}
	return 0.5 * (lo + hi)
}

// mchnBuildLinkFrame constructs an orthonormal frame with X along axisX and Y/Z rotated by roll.
func mchnBuildLinkFrame(origin, axisX, refUp mchnVec3, roll float64) mchnFrame {
	x := mchnNorm(axisX)
	if math.Abs(mchnDot(x, refUp)) > 0.95 {
		refUp = mchnVec3{x: 0, y: 0, z: 1}
		if math.Abs(mchnDot(x, refUp)) > 0.95 {
			refUp = mchnVec3{x: 0, y: 1, z: 0}
		}
	}
	y0 := mchnNorm(mchnCross(refUp, x))
	z0 := mchnCross(x, y0)
	cosR, sinR := math.Cos(roll), math.Sin(roll)
	y := mchnAdd(mchnScale(y0, cosR), mchnScale(z0, sinR))
	z := mchnAdd(mchnScale(y0, -sinR), mchnScale(z0, cosR))
	return mchnFrame{origin: origin, x: x, y: y, z: z}
}

// mchnAppendStadiumLink sweeps a closed circular tube around a stadium centerline in frame.
func mchnAppendStadiumLink(buf *mchnMeshBuf, frame mchnFrame, linkLen, linkWidth, tubeR float64, loopSegs, tubeSegs int) {
	bendR := math.Max(linkWidth*0.5-tubeR, tubeR*0.55)
	straight := math.Max(0, linkLen-2.0*(bendR+tubeR))
	halfS := straight * 0.5
	arcLen := math.Pi * bendR
	perim := 2.0*straight + 2.0*arcLen

	baseVert := uint32(len(buf.positions))
	cols := tubeSegs + 1

	for i := 0; i <= loopSegs; i++ {
		u := float64(i) / float64(loopSegs)
		s := u * perim
		if i == loopSegs {
			s = 0
		}

		var lx, ly, nx, ny float64
		switch {
		case s < straight:
			// Bottom straight segment: (-halfS, -bendR) -> (+halfS, -bendR), CCW.
			lx = -halfS + s
			ly = -bendR
			nx, ny = 0, -1
		case s < straight+arcLen:
			// Right semicircle: angle -pi/2 -> +pi/2.
			ang := -math.Pi*0.5 + (s-straight)/bendR
			ca, sa := math.Cos(ang), math.Sin(ang)
			lx = halfS + bendR*ca
			ly = bendR * sa
			nx, ny = ca, sa
		case s < 2.0*straight+arcLen:
			// Top straight segment: (+halfS, +bendR) -> (-halfS, +bendR).
			lx = halfS - (s - straight - arcLen)
			ly = bendR
			nx, ny = 0, 1
		default:
			// Left semicircle: angle +pi/2 -> +3*pi/2.
			ang := math.Pi*0.5 + (s-2.0*straight-arcLen)/bendR
			ca, sa := math.Cos(ang), math.Sin(ang)
			lx = -halfS + bendR*ca
			ly = bendR * sa
			nx, ny = ca, sa
		}

		center := mchnAdd(frame.origin, mchnAdd(mchnScale(frame.x, lx), mchnScale(frame.y, ly)))
		inPlaneN := mchnAdd(mchnScale(frame.x, nx), mchnScale(frame.y, ny))
		binorm := frame.z

		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			if j == tubeSegs {
				phi = 0
			}
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mchnNorm(mchnAdd(mchnScale(inPlaneN, cp), mchnScale(binorm, sp)))
			p := mchnAdd(center, mchnScale(n, tubeR))

			buf.positions = append(buf.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
			buf.normals = append(buf.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
			buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	for i := 0; i < loopSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			i00 := baseVert + uint32(i*cols+j)
			i10 := baseVert + uint32((i+1)*cols+j)
			i01 := baseVert + uint32(i*cols+j+1)
			i11 := baseVert + uint32((i+1)*cols+j+1)
			buf.indices = append(buf.indices, i00, i10, i11, i00, i11, i01)
		}
	}
}

// mchnAppendTorus sweeps a closed torus in frame's XY plane (loop normal along Z).
func mchnAppendTorus(buf *mchnMeshBuf, frame mchnFrame, majorR, minorR float64, majorSegs, minorSegs int) {
	baseVert := uint32(len(buf.positions))
	cols := minorSegs + 1

	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		if i == majorSegs {
			theta = 0
		}
		ct, st := math.Cos(theta), math.Sin(theta)
		inPlaneN := mchnAdd(mchnScale(frame.x, ct), mchnScale(frame.y, st))
		center := mchnAdd(frame.origin, mchnScale(inPlaneN, majorR))

		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			if j == minorSegs {
				phi = 0
			}
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mchnNorm(mchnAdd(mchnScale(inPlaneN, cp), mchnScale(frame.z, sp)))
			p := mchnAdd(center, mchnScale(n, minorR))

			buf.positions = append(buf.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
			buf.normals = append(buf.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
			buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i00 := baseVert + uint32(i*cols+j)
			i10 := baseVert + uint32((i+1)*cols+j)
			i01 := baseVert + uint32(i*cols+j+1)
			i11 := baseVert + uint32((i+1)*cols+j+1)
			buf.indices = append(buf.indices, i00, i10, i11, i00, i11, i01)
		}
	}
}

// mchnAppendCylinder appends a cylinder from p0 to p1 with outward unit normals.
func mchnAppendCylinder(buf *mchnMeshBuf, p0, p1 mchnVec3, radius float64, segs int, capped bool) {
	axis := mchnSub(p1, p0)
	length := mchnLen(axis)
	if length < 1e-8 || radius <= 0 {
		return
	}
	dir := mchnScale(axis, 1.0/length)
	ref := mchnVec3{x: 0, y: 1, z: 0}
	if math.Abs(mchnDot(dir, ref)) > 0.95 {
		ref = mchnVec3{x: 1, y: 0, z: 0}
	}
	uAxis := mchnNorm(mchnCross(ref, dir))
	vAxis := mchnCross(dir, uAxis)

	// Side wall.
	base := uint32(len(buf.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		if i == segs {
			ang = 0
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mchnAdd(mchnScale(uAxis, ca), mchnScale(vAxis, sa))
		rOff := mchnScale(n, radius)
		q0 := mchnAdd(p0, rOff)
		q1 := mchnAdd(p1, rOff)

		buf.positions = append(buf.positions,
			math3d.Vec3{X: float32(q0.x), Y: float32(q0.y), Z: float32(q0.z)},
			math3d.Vec3{X: float32(q1.x), Y: float32(q1.y), Z: float32(q1.z)},
		)
		buf.normals = append(buf.normals,
			math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)},
			math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)},
		)
		buf.uvs = append(buf.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: 1},
		)
	}
	for i := 0; i < segs; i++ {
		i00 := base + uint32(i*2)
		i01 := i00 + 1
		i10 := base + uint32((i+1)*2)
		i11 := i10 + 1
		// (i10 - i00) is along +ang (tangent = dir x n); (i01 - i00) is along +dir.
		// (dir x n) x dir = +n (outward).
		buf.indices = append(buf.indices, i00, i10, i11, i00, i11, i01)
	}

	if !capped {
		return
	}

	// Bottom cap (normal = -dir).
	negDir := mchnScale(dir, -1)
	botCenter := uint32(len(buf.positions))
	buf.positions = append(buf.positions, math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)})
	buf.normals = append(buf.normals, math3d.Vec3{X: float32(negDir.x), Y: float32(negDir.y), Z: float32(negDir.z)})
	buf.uvs = append(buf.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pt := mchnAdd(p0, mchnScale(mchnAdd(mchnScale(uAxis, ca), mchnScale(vAxis, sa)), radius))
		buf.positions = append(buf.positions, math3d.Vec3{X: float32(pt.x), Y: float32(pt.y), Z: float32(pt.z)})
		buf.normals = append(buf.normals, math3d.Vec3{X: float32(negDir.x), Y: float32(negDir.y), Z: float32(negDir.z)})
		buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		buf.indices = append(buf.indices, botCenter, botCenter+uint32(i+2), botCenter+uint32(i+1))
	}

	// Top cap (normal = +dir).
	topCenter := uint32(len(buf.positions))
	buf.positions = append(buf.positions, math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)})
	buf.normals = append(buf.normals, math3d.Vec3{X: float32(dir.x), Y: float32(dir.y), Z: float32(dir.z)})
	buf.uvs = append(buf.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pt := mchnAdd(p1, mchnScale(mchnAdd(mchnScale(uAxis, ca), mchnScale(vAxis, sa)), radius))
		buf.positions = append(buf.positions, math3d.Vec3{X: float32(pt.x), Y: float32(pt.y), Z: float32(pt.z)})
		buf.normals = append(buf.normals, math3d.Vec3{X: float32(dir.x), Y: float32(dir.y), Z: float32(dir.z)})
		buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		buf.indices = append(buf.indices, topCenter, topCenter+uint32(i+1), topCenter+uint32(i+2))
	}
}

// mchnAppendBox appends an oriented solid box centered at frame.origin with dimensions sx, sy, sz.
func mchnAppendBox(buf *mchnMeshBuf, frame mchnFrame, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) mchnVec3 {
		return mchnAdd(frame.origin, mchnAdd(mchnScale(frame.x, lx), mchnAdd(mchnScale(frame.y, ly), mchnScale(frame.z, lz))))
	}
	quad := func(a, b, c, d, n mchnVec3) {
		base := uint32(len(buf.positions))
		nv := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
		for idx, p := range [4]mchnVec3{a, b, c, d} {
			buf.positions = append(buf.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
			buf.normals = append(buf.normals, nv)
			uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
			buf.uvs = append(buf.uvs, uvs[idx])
		}
		buf.indices = append(buf.indices, base, base+1, base+2, base, base+2, base+3)
	}

	// +Z, -Z, +X, -X, +Y, -Y with outward CCW winding.
	quad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), frame.z)
	quad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mchnScale(frame.z, -1))
	quad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), frame.x)
	quad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mchnScale(frame.x, -1))
	quad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), frame.y)
	quad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mchnScale(frame.y, -1))
}

func mchnGroundBuffers(a, b *mchnMeshBuf) {
	minY := math.Inf(1)
	for _, p := range a.positions {
		if float64(p.Y) < minY {
			minY = float64(p.Y)
		}
	}
	for _, p := range b.positions {
		if float64(p.Y) < minY {
			minY = float64(p.Y)
		}
	}
	if math.IsInf(minY, 1) || minY == 0 {
		return
	}
	shift := float32(-minY)
	for i := range a.positions {
		a.positions[i].Y += shift
	}
	for i := range b.positions {
		b.positions[i].Y += shift
	}
}

func mchnComputeBounds(a, b []math3d.Vec3) ([3]float64, [3]float64) {
	if len(a) == 0 && len(b) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, slice := range [][]math3d.Vec3{a, b} {
		for _, p := range slice {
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
	}
	return bMin, bMax
}

func mchnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mchnParseHexColor(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{
		mchnSRGBToLinear(r),
		mchnSRGBToLinear(g),
		mchnSRGBToLinear(b),
	}, nil
}

func mchnSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mchnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshchain-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

func mchnAdd(a, b mchnVec3) mchnVec3 {
	return mchnVec3{x: a.x + b.x, y: a.y + b.y, z: a.z + b.z}
}

func mchnSub(a, b mchnVec3) mchnVec3 {
	return mchnVec3{x: a.x - b.x, y: a.y - b.y, z: a.z - b.z}
}

func mchnScale(a mchnVec3, s float64) mchnVec3 {
	return mchnVec3{x: a.x * s, y: a.y * s, z: a.z * s}
}

func mchnDot(a, b mchnVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mchnCross(a, b mchnVec3) mchnVec3 {
	return mchnVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mchnLen(a mchnVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mchnNorm(a mchnVec3) mchnVec3 {
	l := mchnLen(a)
	if l < 1e-12 {
		return mchnVec3{x: 0, y: 1, z: 0}
	}
	return mchnVec3{x: a.x / l, y: a.y / l, z: a.z / l}
}
