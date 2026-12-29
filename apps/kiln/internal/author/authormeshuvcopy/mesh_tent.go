package authormeshuvcopy

import (
	"encoding/json"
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
	mtntDefaultStyle       = "aframe"
	mtntDefaultWidth       = 2.6
	mtntDefaultDepth       = 3.2
	mtntDefaultHeight      = 2.1
	mtntDefaultSag         = 0.12
	mtntDefaultSegments    = 12
	mtntDefaultSeed        = int64(1)
	mtntDefaultFabricColor = "#d8ccb8"
	mtntDefaultWoodColor   = "#6e4b30"
	mtntDefaultStripeColor = "#8c2f27"
	mtntDefaultRopeColor   = "#9c8563"
	mtntDefaultMetalColor  = "#44484d"

	mtntMaxSag      = 0.4
	mtntMinSegments = 2
	mtntMaxSegments = 64
	mtntEps         = 1e-9
)

// MeshTentOptions configures BuildMeshTentBuilt and BuildMeshTentFile for
// procedural camp tents, tournament pavilions, yurts, market stalls, and tarps.
type MeshTentOptions struct {
	// Style selects the shelter archetype: aframe, pavilion, yurt, stall, or tarp.
	Style string
	// Width is the overall footprint width along X in metres (> 0).
	Width float64
	// Depth is the overall footprint depth along Z in metres (> 0).
	Depth float64
	// Height is the peak height along +Y in metres (> 0).
	Height float64
	// Sag controls catenary cloth sag between poles and ridges ([0, 0.4]).
	Sag float64
	// Segments controls cloth panel tessellation density ([2, 64]).
	Segments int
	// OpenFront leaves an entry opening or folded-back front flaps when true.
	OpenFront bool
	// Ropes generates angled guy-ropes and ground stakes when true.
	Ropes bool
	// Seed drives deterministic organic cloth ripple and weathered variation.
	Seed int64
	// FabricColor is the optional sRGB #RRGGBB hex color for the primary canvas cloth.
	FabricColor string
	// WoodColor is the optional sRGB #RRGGBB hex color for wooden poles and frames.
	WoodColor string
	// StripeColor is the optional sRGB #RRGGBB hex color for accent stripes and trim.
	StripeColor string
}

// DefaultMeshTentOptions returns default procedural tent generator options.
func DefaultMeshTentOptions() MeshTentOptions {
	return MeshTentOptions{
		Style:       mtntDefaultStyle,
		Width:       mtntDefaultWidth,
		Depth:       mtntDefaultDepth,
		Height:      mtntDefaultHeight,
		Sag:         mtntDefaultSag,
		Segments:    mtntDefaultSegments,
		OpenFront:   true,
		Ropes:       true,
		Seed:        mtntDefaultSeed,
		FabricColor: mtntDefaultFabricColor,
		WoodColor:   mtntDefaultWoodColor,
		StripeColor: mtntDefaultStripeColor,
	}
}

// MeshTentStyles returns the supported procedural tent style names.
func MeshTentStyles() []string {
	return []string{"aframe", "pavilion", "yurt", "stall", "tarp"}
}

// MeshTentBounds holds the world-space axis-aligned bounding box of a generated tent.
type MeshTentBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// MeshTentReport summarizes a procedural tent generation run.
type MeshTentReport struct {
	Output    string         `json:"output,omitempty"`
	Format    string         `json:"format,omitempty"`
	Style     string         `json:"style"`
	Width     float64        `json:"width"`
	Depth     float64        `json:"depth"`
	Height    float64        `json:"height"`
	Sag       float64        `json:"sag"`
	Segments  int            `json:"segments"`
	OpenFront bool           `json:"openFront"`
	Ropes     bool           `json:"ropes"`
	Seed      int64          `json:"seed"`
	Vertices  int            `json:"vertices"`
	Triangles int            `json:"triangles"`
	Materials []string       `json:"materials"`
	Bounds    MeshTentBounds `json:"bounds"`
	Bytes     int            `json:"bytes,omitempty"`
}

type mtntMatKind int

const (
	mtntMatFabric mtntMatKind = iota
	mtntMatStripe
	mtntMatWood
	mtntMatRope
	mtntMatMetal
	mtntMatCount
)

type mtntColors struct {
	fabric [3]float32
	stripe [3]float32
	wood   [3]float32
	rope   [3]float32
	metal  [3]float32
}

type mtntPartBuf struct {
	name      string
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtntBuilder struct {
	parts  [mtntMatCount]*mtntPartBuf
	rng    mtntRNG
	phases [6]float64
}

type mtntRNG struct {
	state uint64
}

func mtntNewRNG(seed int64) mtntRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return mtntRNG{state: s}
}

func (r *mtntRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtntRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mtntRNG) Signed(amp float64) float64 {
	return (r.Float64()*2.0 - 1.0) * amp
}

func mtntNewBuilder(seed int64) *mtntBuilder {
	rng := mtntNewRNG(seed)
	b := &mtntBuilder{rng: rng}
	names := [mtntMatCount]string{
		"tent_fabric",
		"tent_stripe",
		"tent_wood",
		"tent_rope",
		"tent_metal",
	}
	for i := mtntMatKind(0); i < mtntMatCount; i++ {
		b.parts[i] = &mtntPartBuf{name: names[i]}
	}
	for i := range b.phases {
		b.phases[i] = b.rng.Float64() * 2.0 * math.Pi
	}
	return b
}

// ripple computes a deterministic, smooth cloth flutter displacement that
// vanishes at pinned borders (u=0, u=1, v=0, v=1) when masked by sin(pi*u)*sin(pi*v).
func (b *mtntBuilder) ripple(u, v, amp float64) float64 {
	mask := math.Sin(math.Pi*u) * math.Sin(math.Pi*v)
	w1 := math.Sin(2.0*math.Pi*u*2.0+b.phases[0]) * math.Cos(2.0*math.Pi*v*1.5+b.phases[1])
	w2 := 0.5 * math.Sin(2.0*math.Pi*u*3.5+2.0*math.Pi*v*2.0+b.phases[2])
	return amp * mask * (w1 + w2)
}

func mtntValidateOptions(o *MeshTentOptions) (mtntColors, error) {
	o.Style = strings.ToLower(strings.TrimSpace(o.Style))
	if o.Style == "" {
		o.Style = mtntDefaultStyle
	}
	switch o.Style {
	case "aframe", "pavilion", "yurt", "stall", "tarp":
	default:
		return mtntColors{}, fmt.Errorf("gen mesh tent: unsupported style %q (want one of: %s)",
			o.Style, strings.Join(MeshTentStyles(), ", "))
	}
	if !mtntIsFinite(o.Width) || o.Width <= 0 {
		return mtntColors{}, fmt.Errorf("gen mesh tent: width must be finite and > 0, got %v", o.Width)
	}
	if !mtntIsFinite(o.Depth) || o.Depth <= 0 {
		return mtntColors{}, fmt.Errorf("gen mesh tent: depth must be finite and > 0, got %v", o.Depth)
	}
	if !mtntIsFinite(o.Height) || o.Height <= 0 {
		return mtntColors{}, fmt.Errorf("gen mesh tent: height must be finite and > 0, got %v", o.Height)
	}
	if !mtntIsFinite(o.Sag) || o.Sag < 0 || o.Sag > mtntMaxSag {
		return mtntColors{}, fmt.Errorf("gen mesh tent: sag must be finite and in [0, %.1f], got %v", mtntMaxSag, o.Sag)
	}
	if o.Segments < mtntMinSegments || o.Segments > mtntMaxSegments {
		return mtntColors{}, fmt.Errorf("gen mesh tent: segments must be in [%d, %d], got %d",
			mtntMinSegments, mtntMaxSegments, o.Segments)
	}

	o.FabricColor = strings.TrimSpace(o.FabricColor)
	if o.FabricColor == "" {
		o.FabricColor = mtntDefaultFabricColor
	}
	o.WoodColor = strings.TrimSpace(o.WoodColor)
	if o.WoodColor == "" {
		o.WoodColor = mtntDefaultWoodColor
	}
	o.StripeColor = strings.TrimSpace(o.StripeColor)
	if o.StripeColor == "" {
		o.StripeColor = mtntDefaultStripeColor
	}

	fabricRGB, err := mtntParseHexColor(o.FabricColor)
	if err != nil {
		return mtntColors{}, diag.Usagef("-fabric-color: %v", err)
	}
	woodRGB, err := mtntParseHexColor(o.WoodColor)
	if err != nil {
		return mtntColors{}, diag.Usagef("-wood-color: %v", err)
	}
	stripeRGB, err := mtntParseHexColor(o.StripeColor)
	if err != nil {
		return mtntColors{}, diag.Usagef("-stripe-color: %v", err)
	}
	ropeRGB, _ := mtntParseHexColor(mtntDefaultRopeColor)
	metalRGB, _ := mtntParseHexColor(mtntDefaultMetalColor)

	return mtntColors{
		fabric: fabricRGB,
		stripe: stripeRGB,
		wood:   woodRGB,
		rope:   ropeRGB,
		metal:  metalRGB,
	}, nil
}

// BuildMeshTentBuilt generates a procedural tent scene model in memory and returns
// its built representation along with summary statistics.
func BuildMeshTentBuilt(opts MeshTentOptions) (*scenemodel.Built, MeshTentReport, error) {
	colors, err := mtntValidateOptions(&opts)
	if err != nil {
		return nil, MeshTentReport{}, err
	}

	b := mtntNewBuilder(opts.Seed)
	switch opts.Style {
	case "aframe":
		mtntBuildAFrame(b, opts)
	case "pavilion":
		mtntBuildPavilion(b, opts)
	case "yurt":
		mtntBuildYurt(b, opts)
	case "stall":
		mtntBuildStall(b, opts)
	case "tarp":
		mtntBuildTarp(b, opts)
	}

	built, mats, totalVerts, totalTris, bounds, err := mtntAssembleBuilt(b, opts.Style, colors)
	if err != nil {
		return nil, MeshTentReport{}, err
	}

	rep := MeshTentReport{
		Style:     opts.Style,
		Width:     mtntCleanZero(opts.Width),
		Depth:     mtntCleanZero(opts.Depth),
		Height:    mtntCleanZero(opts.Height),
		Sag:       mtntCleanZero(opts.Sag),
		Segments:  opts.Segments,
		OpenFront: opts.OpenFront,
		Ropes:     opts.Ropes,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: mats,
		Bounds:    bounds,
	}
	return built, rep, nil
}

// BuildMeshTentFile generates a procedural tent mesh and writes it atomically to
// outPath as either a binary glTF (.glb) or JSON scene (.json) file.
func BuildMeshTentFile(outPath string, opts MeshTentOptions) (MeshTentReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshTentReport{}, errors.New("gen mesh tent: output path is required")
	}
	ext := strings.ToLower(filepath.Ext(outPath))
	if ext != ".glb" && ext != ".json" {
		return MeshTentReport{}, fmt.Errorf("gen mesh tent: output path must end in .glb or .json, got %q", outPath)
	}

	built, rep, err := BuildMeshTentBuilt(opts)
	if err != nil {
		return MeshTentReport{}, err
	}

	var data []byte
	if ext == ".glb" {
		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return MeshTentReport{}, fmt.Errorf("gen mesh tent: export GLB: %w", err)
		}
		data = glbBytes
		rep.Format = "glb"
	} else {
		jsonBytes, err := mtntMarshalSceneJSON(built, rep)
		if err != nil {
			return MeshTentReport{}, fmt.Errorf("gen mesh tent: encode JSON scene: %w", err)
		}
		data = jsonBytes
		rep.Format = "json"
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTentReport{}, fmt.Errorf("gen mesh tent: create output directory: %w", err)
	}
	if err := mtntWriteFileAtomic(outPath, data); err != nil {
		return MeshTentReport{}, fmt.Errorf("gen mesh tent: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(data)
	return rep, nil
}

// --- Style 1: A-Frame Camp Tent ---

func mtntBuildAFrame(b *mtntBuilder, o MeshTentOptions) {
	w, d, h := o.Width, o.Depth, o.Height
	halfW, halfD := w*0.5, d*0.5
	segs := o.Segments
	sagAmt := o.Sag * math.Min(w, h) * 0.45
	ripAmt := math.Min(w, h) * 0.012

	fabric := b.parts[mtntMatFabric]
	stripe := b.parts[mtntMatStripe]
	wood := b.parts[mtntMatWood]

	// Slope inward normal for catenary sag direction.
	slopeLen := math.Hypot(halfW, h)
	nx := h / slopeLen
	ny := halfW / slopeLen

	// Left slope (-X side): u along Z (-halfD..+halfD), v from ridge (0) to eave (1).
	mtntAddGrid(fabric, segs, segs, func(u, v float64) [3]float64 {
		z := -halfD + u*d
		x := -v * halfW
		y := (1.0 - v) * h
		sag := sagAmt * math.Sin(math.Pi*u) * math.Sin(math.Pi*v)
		rip := b.ripple(u, v, ripAmt)
		// Push slightly inward (towards +X, -Y).
		x += nx * (sag + rip)
		y -= ny * (sag + rip)
		if y < 0 {
			y = 0
		}
		return [3]float64{x, y, z}
	}, true)

	// Right slope (+X side): u along Z (-halfD..+halfD), v from ridge (0) to eave (1).
	mtntAddGrid(fabric, segs, segs, func(u, v float64) [3]float64 {
		z := -halfD + u*d
		x := v * halfW
		y := (1.0 - v) * h
		sag := sagAmt * math.Sin(math.Pi*u) * math.Sin(math.Pi*v)
		rip := b.ripple(1.0-u, v, ripAmt)
		// Push slightly inward (towards -X, -Y).
		x -= nx * (sag + rip)
		y -= ny * (sag + rip)
		if y < 0 {
			y = 0
		}
		return [3]float64{x, y, z}
	}, false)

	// Decorative ridge cap trim strip along the top crest.
	trimW := math.Min(w*0.04, 0.08)
	mtntAddGrid(stripe, segs, 2, func(u, v float64) [3]float64 {
		z := -halfD + u*d
		side := v*2.0 - 1.0 // -1..+1
		x := side * trimW
		y := h + 0.012 - math.Abs(side)*trimW*(h/halfW)*0.6
		return [3]float64{x, y, z}
	}, false)

	// Back triangular gable wall (Z = -halfD).
	gableSegs := mtntMaxInt(4, segs/2)
	mtntAddGrid(fabric, gableSegs, gableSegs, func(u, v float64) [3]float64 {
		// v=0 apex, v=1 ground; u=0 left edge, u=1 right edge.
		x := (u*2.0 - 1.0) * halfW * v
		y := (1.0 - v) * h
		z := -halfD + sagAmt*0.35*math.Sin(math.Pi*u)*math.Sin(math.Pi*v) + b.ripple(u, v, ripAmt*0.6)
		return [3]float64{x, y, z}
	}, false)

	// Front gable wall (Z = +halfD).
	if o.OpenFront {
		// Folded-back left and right entrance flaps leaving a triangular doorway.
		flapSegs := mtntMaxInt(4, segs/2)
		for _, sign := range []float64{-1, 1} {
			mtntAddGrid(fabric, flapSegs, flapSegs, func(u, v float64) [3]float64 {
				// v=0 apex, v=1 ground; u=0 outer roof edge, u=1 folded flap tip.
				edgeX := sign * halfW * v
				edgeY := (1.0 - v) * h
				// Fold outward and back along the roof slope.
				flapOut := u * halfW * 0.38 * math.Sin(math.Pi*0.5*v)
				x := edgeX + sign*flapOut*0.35
				y := edgeY + flapOut*0.18
				z := halfD + 0.04 + flapOut*0.25 - u*0.12*v
				if y < 0 {
					y = 0
				}
				return [3]float64{x, y, z}
			}, sign > 0)
		}
		// Accent trim strips along the folded flap borders.
		for _, sign := range []float64{-1, 1} {
			p0 := [3]float64{0, h, halfD + 0.01}
			p1 := [3]float64{sign * (halfW + 0.06), 0.05, halfD + 0.05}
			mtntAddCylinder(stripe, p0, p1, 0.016, 0.016, 6, true, true)
		}
	} else {
		mtntAddGrid(fabric, gableSegs, gableSegs, func(u, v float64) [3]float64 {
			x := (u*2.0 - 1.0) * halfW * v
			y := (1.0 - v) * h
			z := halfD - sagAmt*0.35*math.Sin(math.Pi*u)*math.Sin(math.Pi*v) - b.ripple(u, v, ripAmt*0.6)
			return [3]float64{x, y, z}
		}, true)
	}

	// Wooden ridge pole and front/back vertical support poles.
	poleR := math.Max(0.022, math.Min(w, h)*0.014)
	overhang := math.Min(0.14, d*0.06)
	mtntAddCylinder(wood,
		[3]float64{0, h - poleR*1.2, -halfD - overhang},
		[3]float64{0, h - poleR*1.2, halfD + overhang},
		poleR, poleR, 8, true, true)
	mtntAddCylinder(wood,
		[3]float64{0, 0, -halfD - overhang*0.5},
		[3]float64{0, h + poleR*2.0, -halfD - overhang*0.5},
		poleR*1.15, poleR*0.95, 8, true, true)
	mtntAddCylinder(wood,
		[3]float64{0, 0, halfD + overhang*0.5},
		[3]float64{0, h + poleR*2.0, halfD + overhang*0.5},
		poleR*1.15, poleR*0.95, 8, true, true)

	// Guy-ropes and ground stakes.
	if o.Ropes {
		ropeReach := math.Max(0.45, math.Min(w, d)*0.24)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				anchor := [3]float64{sx * halfW * 0.72, h * 0.28, sz * halfD * 0.92}
				stake := [3]float64{sx * (halfW + ropeReach), 0, sz * (halfD + ropeReach*0.4)}
				mtntAddGuyRopeAndStake(b, anchor, stake)
			}
		}
		// Front & back ridge guy-lines.
		mtntAddGuyRopeAndStake(b,
			[3]float64{0, h + poleR, -halfD - overhang*0.5},
			[3]float64{0, 0, -halfD - ropeReach*1.35})
		mtntAddGuyRopeAndStake(b,
			[3]float64{0, h + poleR, halfD + overhang*0.5},
			[3]float64{0, 0, halfD + ropeReach*1.35})
	}
}

// --- Style 2: Medieval / Fantasy Tournament Pavilion ---

func mtntBuildPavilion(b *mtntBuilder, o MeshTentOptions) {
	rx, rz, h := o.Width*0.5, o.Depth*0.5, o.Height
	eaveH := h * 0.48
	sides := mtntMaxInt(8, (o.Segments/2)*2) // even count for alternating stripes
	radSegs := mtntMaxInt(4, o.Segments/2)
	sagAmt := o.Sag * math.Min(rx, h-eaveH) * 0.55
	ripAmt := math.Min(rx, h) * 0.01

	fabric := b.parts[mtntMatFabric]
	stripe := b.parts[mtntMatStripe]
	wood := b.parts[mtntMatWood]
	metal := b.parts[mtntMatMetal]

	// Conical-pyramidal striped roof gores.
	for i := 0; i < sides; i++ {
		a0 := (float64(i)/float64(sides))*2.0*math.Pi + math.Pi/float64(sides)
		a1 := (float64(i+1)/float64(sides))*2.0*math.Pi + math.Pi/float64(sides)
		target := fabric
		if i%2 == 1 {
			target = stripe
		}
		mtntAddGrid(target, radSegs, mtntMaxInt(2, radSegs/2), func(u, v float64) [3]float64 {
			// u=0 peak, u=1 eave; v=0..1 across gore angle.
			ang := a0 + v*(a1-a0)
			x := rx * u * math.Sin(ang)
			z := rz * u * math.Cos(ang)
			y := h - u*(h-eaveH)
			// Catenary sag along slope and across gore.
			sag := sagAmt * math.Sin(math.Pi*u) * (0.55 + 0.45*math.Sin(math.Pi*v))
			rip := b.ripple(u, v, ripAmt)
			y -= sag + rip
			return [3]float64{x, y, z}
		}, false)

		// Flared scalloped valance hanging around the eave.
		valH := h * 0.13
		mtntAddGrid(target, 3, mtntMaxInt(4, radSegs/2), func(u, v float64) [3]float64 {
			// u=0 top at eave, u=1 bottom scalloped edge.
			ang := a0 + v*(a1-a0)
			flare := 1.0 + 0.045*u
			scallop := 0.55 + 0.45*math.Sin(math.Pi*v)
			x := rx * flare * math.Sin(ang)
			z := rz * flare * math.Cos(ang)
			y := eaveH - u*valH*scallop
			return [3]float64{x, y, z}
		}, false)

		// Perimeter curtain walls (skip front gore around angle 0 when OpenFront is true).
		midAng := 0.5 * (a0 + a1)
		isFront := math.Cos(midAng) > 0.85
		if o.OpenFront && isFront {
			// Tied-back entrance drapes on both sides of the opening.
			for _, side := range []float64{0, 1} {
				angEdge := a0
				if side == 1 {
					angEdge = a1
				}
				angMid := midAng
				mtntAddGrid(fabric, 4, 3, func(u, v float64) [3]float64 {
					// u=0 top eave, u=1 ground; pull inward toward post at mid height.
					pull := 0.72 * math.Sin(math.Pi*u)
					ang := angEdge + (1.0-pull)*v*0.35*(angMid-angEdge)
					radScale := 0.98 + 0.05*pull
					x := rx * radScale * math.Sin(ang)
					z := rz * radScale * math.Cos(ang)
					y := (1.0 - u) * eaveH
					return [3]float64{x, y, z}
				}, side == 0)
			}
		} else {
			mtntAddGrid(fabric, mtntMaxInt(3, radSegs/2), 3, func(u, v float64) [3]float64 {
				ang := a0 + v*(a1-a0)
				inward := 1.0 - 0.02*math.Sin(math.Pi*u)
				x := rx * inward * math.Sin(ang)
				z := rz * inward * math.Cos(ang)
				y := (1.0 - u) * eaveH
				return [3]float64{x, y, z}
			}, false)
		}
	}

	// Central wooden mast pole and metallic finial.
	mastR := math.Max(0.035, math.Min(rx, rz)*0.035)
	finialTop := h + math.Max(0.18, h*0.12)
	mtntAddCylinder(wood, [3]float64{0, 0, 0}, [3]float64{0, h + 0.08, 0}, mastR*1.1, mastR*0.85, 10, true, true)
	mtntAddCylinder(metal, [3]float64{0, h + 0.06, 0}, [3]float64{0, finialTop, 0}, mastR*0.9, mastR*0.15, 8, true, true)

	// Perimeter corner posts and optional guy-ropes.
	postR := mastR * 0.55
	ropeReach := math.Max(0.5, math.Min(rx, rz)*0.45)
	for i := 0; i < sides; i++ {
		ang := (float64(i)/float64(sides))*2.0*math.Pi + math.Pi/float64(sides)
		px := rx * 0.96 * math.Sin(ang)
		pz := rz * 0.96 * math.Cos(ang)
		mtntAddCylinder(wood, [3]float64{px, 0, pz}, [3]float64{px, eaveH, pz}, postR, postR*0.9, 6, true, true)

		if o.Ropes && i%2 == 0 {
			anchor := [3]float64{rx * math.Sin(ang), eaveH, rz * math.Cos(ang)}
			stake := [3]float64{(rx + ropeReach) * math.Sin(ang), 0, (rz + ropeReach) * math.Cos(ang)}
			mtntAddGuyRopeAndStake(b, anchor, stake)
		}
	}
}

// --- Style 3: Nomadic Yurt / Ger ---

func mtntBuildYurt(b *mtntBuilder, o MeshTentOptions) {
	rx, rz, h := o.Width*0.5, o.Depth*0.5, o.Height
	wallH := h * 0.52
	crownR := math.Min(rx, rz) * 0.18
	circSegs := mtntMaxInt(12, o.Segments*2)
	radSegs := mtntMaxInt(4, o.Segments/2)
	sagAmt := o.Sag * math.Min(rx, h-wallH) * 0.4
	ripAmt := math.Min(rx, h) * 0.008

	fabric := b.parts[mtntMatFabric]
	stripe := b.parts[mtntMatStripe]
	wood := b.parts[mtntMatWood]

	// Door angular half-width centered at angle 0 (+Z).
	doorHalfAng := math.Atan2(math.Min(rx*0.36, 0.52), rz)
	doorH := wallH * 0.88

	// Cylindrical felt wall (with doorway opening at +Z).
	wallStart := doorHalfAng
	wallEnd := 2.0*math.Pi - doorHalfAng
	mtntAddGrid(fabric, mtntMaxInt(4, radSegs), circSegs, func(u, v float64) [3]float64 {
		// u=0 top of wall, u=1 ground; v along circumference outside doorway.
		ang := wallStart + v*(wallEnd-wallStart)
		rScale := 1.0 + b.ripple(u, v, ripAmt/math.Max(rx, 0.5))
		x := rx * rScale * math.Sin(ang)
		z := rz * rScale * math.Cos(ang)
		y := (1.0 - u) * wallH
		return [3]float64{x, y, z}
	}, false)

	// Decorative woven belly band around mid-wall.
	bandBot := wallH * 0.62
	bandTop := wallH * 0.78
	mtntAddGrid(stripe, 2, circSegs, func(u, v float64) [3]float64 {
		ang := wallStart + v*(wallEnd-wallStart)
		x := rx * 1.012 * math.Sin(ang)
		z := rz * 1.012 * math.Cos(ang)
		y := bandTop - u*(bandTop-bandBot)
		return [3]float64{x, y, z}
	}, false)

	// Conical ribbed roof from crown ring down to wall top.
	mtntAddGrid(fabric, radSegs, circSegs, func(u, v float64) [3]float64 {
		// u=0 crown ring, u=1 wall eave; v=0..1 full 2*pi.
		ang := v * 2.0 * math.Pi
		curRx := crownR + u*(rx*1.03-crownR)
		curRz := crownR + u*(rz*1.03-crownR)
		x := curRx * math.Sin(ang)
		z := curRz * math.Cos(ang)
		y := h - u*(h-wallH)
		// Subtle rib scalloping + catenary sag.
		rib := 0.5 + 0.5*math.Sin(v*float64(circSegs)*math.Pi)
		sag := sagAmt * math.Sin(math.Pi*u) * (0.6 + 0.4*rib)
		rip := b.ripple(u, v, ripAmt)
		y -= sag + rip
		return [3]float64{x, y, z}
	}, false)

	// Smoke-hole crown ring (toono) and crossed wooden spokes.
	ringTube := math.Max(0.025, crownR*0.14)
	mtntAddTorusRing(wood, [3]float64{0, h, 0}, crownR, ringTube, mtntMaxInt(12, o.Segments), 6)
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.25
		p0 := [3]float64{-crownR * math.Sin(ang), h, -crownR * math.Cos(ang)}
		p1 := [3]float64{crownR * math.Sin(ang), h, crownR * math.Cos(ang)}
		mtntAddCylinder(wood, p0, p1, ringTube*0.55, ringTube*0.55, 6, true, true)
	}

	// Radial wooden roof rafters (uni) and lattice wall struts (khana).
	rafterCount := mtntMaxInt(10, o.Segments)
	rafterR := math.Max(0.016, math.Min(rx, rz)*0.015)
	for i := 0; i < rafterCount; i++ {
		ang := (float64(i) / float64(rafterCount)) * 2.0 * math.Pi
		topP := [3]float64{crownR * math.Sin(ang), h - ringTube*0.5, crownR * math.Cos(ang)}
		eaveP := [3]float64{rx * 0.98 * math.Sin(ang), wallH - 0.02, rz * 0.98 * math.Cos(ang)}
		mtntAddCylinder(wood, topP, eaveP, rafterR, rafterR, 6, true, true)

		// Interior crisscross lattice wall poles (skip doorway zone).
		if math.Abs(mtntWrapAngle(ang)) > doorHalfAng*1.15 {
			angNext := ang + (2.0*math.Pi)/float64(rafterCount)
			p0 := [3]float64{rx * 0.96 * math.Sin(ang), 0.02, rz * 0.96 * math.Cos(ang)}
			p1 := [3]float64{rx * 0.96 * math.Sin(angNext), wallH - 0.02, rz * 0.96 * math.Cos(angNext)}
			mtntAddCylinder(wood, p0, p1, rafterR*0.75, rafterR*0.75, 5, true, true)
		}
	}

	// Wooden doorframe at +Z.
	doorW := 2.0 * rx * math.Sin(doorHalfAng)
	frameT := math.Max(0.06, doorW*0.09)
	frameD := math.Max(0.09, rz*0.08)
	doorZ := rz * math.Cos(doorHalfAng)
	// Left & right jambs.
	mtntAddBox(wood, [3]float64{-doorW*0.5 - frameT*0.4, doorH * 0.5, doorZ}, [3]float64{frameT, doorH, frameD})
	mtntAddBox(wood, [3]float64{doorW*0.5 + frameT*0.4, doorH * 0.5, doorZ}, [3]float64{frameT, doorH, frameD})
	// Top lintel & bottom threshold.
	mtntAddBox(wood, [3]float64{0, doorH + frameT*0.45, doorZ}, [3]float64{doorW + frameT*1.8, frameT, frameD * 1.1})
	mtntAddBox(wood, [3]float64{0, frameT * 0.35, doorZ}, [3]float64{doorW + frameT*1.6, frameT * 0.7, frameD})

	if !o.OpenFront {
		// Closed wooden door leaf inside the frame.
		mtntAddBox(wood, [3]float64{0, doorH * 0.5, doorZ - frameD*0.15}, [3]float64{doorW * 0.96, doorH * 0.94, frameD * 0.35})
	}

	// Optional exterior anchor guy-ropes.
	if o.Ropes {
		ropeReach := math.Max(0.45, math.Min(rx, rz)*0.35)
		for i := 0; i < 6; i++ {
			ang := (float64(i)/6.0)*2.0*math.Pi + math.Pi/6.0
			anchor := [3]float64{rx * 1.02 * math.Sin(ang), wallH, rz * 1.02 * math.Cos(ang)}
			stake := [3]float64{(rx + ropeReach) * math.Sin(ang), 0, (rz + ropeReach) * math.Cos(ang)}
			mtntAddGuyRopeAndStake(b, anchor, stake)
		}
	}
}

// --- Style 4: Medieval / RPG Market Stall ---

func mtntBuildStall(b *mtntBuilder, o MeshTentOptions) {
	w, d, h := o.Width, o.Depth, o.Height
	halfW, halfD := w*0.5, d*0.5
	frontH := h
	backH := h * 0.78
	segs := o.Segments
	sagAmt := o.Sag * math.Min(w, d) * 0.28
	ripAmt := math.Min(w, d) * 0.008

	fabric := b.parts[mtntMatFabric]
	stripe := b.parts[mtntMatStripe]
	wood := b.parts[mtntMatWood]

	// 4 sturdy corner timber posts.
	postW := math.Max(0.065, math.Min(w, d)*0.042)
	postOffsets := [4][3]float64{
		{-halfW + postW*0.5, frontH, halfD - postW*0.5},
		{halfW - postW*0.5, frontH, halfD - postW*0.5},
		{-halfW + postW*0.5, backH, -halfD + postW*0.5},
		{halfW - postW*0.5, backH, -halfD + postW*0.5},
	}
	for _, p := range postOffsets {
		mtntAddBox(wood, [3]float64{p[0], p[1] * 0.5, p[2]}, [3]float64{postW, p[1], postW})
	}

	// Roof frame rails (front beam, back beam, left & right sloped rafters).
	beamH := postW * 0.85
	mtntAddBox(wood, [3]float64{0, frontH - beamH*0.5, halfD - postW*0.5}, [3]float64{w, beamH, postW * 0.9})
	mtntAddBox(wood, [3]float64{0, backH - beamH*0.5, -halfD + postW*0.5}, [3]float64{w, beamH, postW * 0.9})
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW - postW*0.5)
		mtntAddCylinder(wood,
			[3]float64{px, backH - beamH*0.4, -halfD - 0.08},
			[3]float64{px, frontH - beamH*0.4, halfD + 0.12},
			postW*0.42, postW*0.42, 6, true, true)
	}

	// Wooden counter table across the front/middle + lower shelf + front apron.
	counterH := math.Min(0.92, h*0.42)
	counterD := d * 0.44
	counterZ := halfD - counterD*0.5 - postW*0.35
	topThick := math.Max(0.04, h*0.024)
	mtntAddBox(wood, [3]float64{0, counterH, counterZ}, [3]float64{w - postW*0.2, topThick, counterD})
	// Front apron panel under counter.
	apronH := counterH - topThick*0.5
	mtntAddBox(wood, [3]float64{0, apronH * 0.5, counterZ + counterD*0.42}, [3]float64{w - postW*1.6, apronH * 0.88, topThick * 0.8})
	// Lower display shelf.
	mtntAddBox(wood, [3]float64{0, counterH * 0.35, counterZ}, [3]float64{w - postW*1.6, topThick * 0.75, counterD * 0.82})
	// Side counter supports.
	for _, sx := range []float64{-1, 1} {
		mtntAddBox(wood, [3]float64{sx * (halfW - postW*0.9), counterH * 0.5, counterZ - counterD*0.42}, [3]float64{postW * 0.75, counterH, postW * 0.75})
	}

	// Sloped striped cloth awning canopy with overhang and catenary sag.
	overX := math.Min(0.16, w*0.06)
	overZ := math.Min(0.22, d*0.09)
	awnW := w + 2.0*overX
	stripeCount := mtntMaxInt(4, (segs/2)*2)
	stripDepthSegs := mtntMaxInt(4, segs)
	stripWidthSegs := 2

	for i := 0; i < stripeCount; i++ {
		u0 := float64(i) / float64(stripeCount)
		u1 := float64(i+1) / float64(stripeCount)
		target := fabric
		if i%2 == 1 {
			target = stripe
		}
		mtntAddGrid(target, stripDepthSegs, stripWidthSegs, func(u, v float64) [3]float64 {
			// u=0 back (-halfD-overZ), u=1 front (+halfD+overZ); v across stripe width.
			gu := u0 + v*(u1-u0)
			x := -awnW*0.5 + gu*awnW
			z := (-halfD - overZ) + u*(d+2.0*overZ)
			baseY := backH + u*(frontH-backH) + 0.02
			// Sag peaks in center between side rafters and front/back beams.
			sag := sagAmt * math.Sin(math.Pi*gu) * math.Sin(math.Pi*u)
			rip := b.ripple(gu, u, ripAmt)
			return [3]float64{x, baseY - sag - rip, z}
		}, true)

		// Front scalloped valance fringe hanging from the front eave.
		valH := h * 0.12
		mtntAddGrid(target, 3, 3, func(u, v float64) [3]float64 {
			gu := u0 + v*(u1-u0)
			x := -awnW*0.5 + gu*awnW
			z := halfD + overZ + u*0.02
			scallop := 0.55 + 0.45*math.Sin(math.Pi*v)
			y := frontH + 0.01 - u*valH*scallop
			return [3]float64{x, y, z}
		}, false)
	}

	// Optional back shade curtain when OpenFront is false.
	if !o.OpenFront {
		mtntAddGrid(fabric, mtntMaxInt(4, segs/2), mtntMaxInt(4, segs/2), func(u, v float64) [3]float64 {
			x := -halfW + postW + v*(w-2.0*postW)
			y := (1.0 - u) * (backH - beamH)
			z := -halfD + postW*0.5 + b.ripple(u, v, ripAmt)
			return [3]float64{x, y, z}
		}, false)
	}

	// Optional front corner tie-down guy-ropes.
	if o.Ropes {
		ropeReach := math.Max(0.4, math.Min(w, d)*0.22)
		for _, sx := range []float64{-1, 1} {
			anchor := [3]float64{sx * (halfW + overX*0.7), frontH, halfD + overZ*0.7}
			stake := [3]float64{sx * (halfW + ropeReach), 0, halfD + ropeReach*0.8}
			mtntAddGuyRopeAndStake(b, anchor, stake)
		}
	}
}

// --- Style 5: Survival Lean-To / Ridge Tarp Shelter ---

func mtntBuildTarp(b *mtntBuilder, o MeshTentOptions) {
	w, d, h := o.Width, o.Depth, o.Height
	halfW, halfD := w*0.5, d*0.5
	segs := o.Segments
	sagAmt := o.Sag * math.Min(w, d) * 0.45
	ripAmt := math.Min(w, d) * 0.014

	fabric := b.parts[mtntMatFabric]
	stripe := b.parts[mtntMatStripe]
	wood := b.parts[mtntMatWood]
	metal := b.parts[mtntMatMetal]

	backH := h * 0.34
	if !o.OpenFront {
		// Low-pitched survival lean-to anchored near the ground at the rear.
		backH = h * 0.08
	}

	// Catenary-sagged tarp sheet with subtle center ridge crown.
	tarpEval := func(u, v float64) [3]float64 {
		// u=0..1 across width X, v=0 back (-halfD) to v=1 front (+halfD).
		x := -halfW + u*w
		z := -halfD + v*d
		// Base sloped plane from backH to h, plus slight central ridge lift.
		ridgeLift := 0.08 * h * (1.0 - math.Abs(u*2.0-1.0)) * math.Sin(math.Pi*v)
		baseY := backH + v*(h-backH) + ridgeLift
		// Catenary sag along both axes, pinned at the 4 corners.
		sagU := math.Sin(math.Pi * u)
		sagV := math.Sin(math.Pi * v)
		sag := sagAmt * (0.65*sagU*sagV + 0.18*sagU + 0.17*sagV)
		rip := b.ripple(u, v, ripAmt)
		y := baseY - sag - rip
		if y < 0.02 {
			y = 0.02
		}
		return [3]float64{x, y, z}
	}

	mtntAddGrid(fabric, segs, segs, func(u, v float64) [3]float64 {
		return tarpEval(v, u)
	}, true)

	// Reinforced perimeter hem trim in stripe color.
	hemR := math.Max(0.014, math.Min(w, d)*0.008)
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		mtntAddCylinder(stripe, tarpEval(t0, 0), tarpEval(t1, 0), hemR, hemR, 5, false, false)
		mtntAddCylinder(stripe, tarpEval(t0, 1), tarpEval(t1, 1), hemR, hemR, 5, false, false)
		mtntAddCylinder(stripe, tarpEval(0, t0), tarpEval(0, t1), hemR, hemR, 5, false, false)
		mtntAddCylinder(stripe, tarpEval(1, t0), tarpEval(1, t1), hemR, hemR, 5, false, false)
	}

	// Metallic corner grommet rings.
	corners := [4][3]float64{
		tarpEval(0, 1),
		tarpEval(1, 1),
		tarpEval(0, 0),
		tarpEval(1, 0),
	}
	gromR := math.Max(0.022, hemR*1.8)
	for _, c := range corners {
		mtntAddTorusRing(metal, c, gromR, gromR*0.32, 8, 5)
	}

	// Support poles: 2 tall front poles, plus 2 shorter rear poles when OpenFront is true.
	poleR := math.Max(0.02, math.Min(w, h)*0.014)
	mtntAddCylinder(wood, [3]float64{-halfW, 0, halfD}, [3]float64{-halfW, corners[0][1] + 0.05, halfD}, poleR*1.1, poleR*0.9, 8, true, true)
	mtntAddCylinder(wood, [3]float64{halfW, 0, halfD}, [3]float64{halfW, corners[1][1] + 0.05, halfD}, poleR*1.1, poleR*0.9, 8, true, true)
	if o.OpenFront {
		mtntAddCylinder(wood, [3]float64{-halfW, 0, -halfD}, [3]float64{-halfW, corners[2][1] + 0.04, -halfD}, poleR, poleR*0.85, 8, true, true)
		mtntAddCylinder(wood, [3]float64{halfW, 0, -halfD}, [3]float64{halfW, corners[3][1] + 0.04, -halfD}, poleR, poleR*0.85, 8, true, true)
	}

	// Angled tension guy-lines and ground stakes.
	if o.Ropes {
		ropeReach := math.Max(0.55, math.Min(w, d)*0.32)
		mtntAddGuyRopeAndStake(b, corners[0], [3]float64{-halfW - ropeReach*0.7, 0, halfD + ropeReach})
		mtntAddGuyRopeAndStake(b, corners[1], [3]float64{halfW + ropeReach*0.7, 0, halfD + ropeReach})
		mtntAddGuyRopeAndStake(b, corners[2], [3]float64{-halfW - ropeReach*0.7, 0, -halfD - ropeReach*0.75})
		mtntAddGuyRopeAndStake(b, corners[3], [3]float64{halfW + ropeReach*0.7, 0, -halfD - ropeReach*0.75})
		// Mid-side tie-outs.
		mtntAddGuyRopeAndStake(b, tarpEval(0, 0.5), [3]float64{-halfW - ropeReach*0.85, 0, 0})
		mtntAddGuyRopeAndStake(b, tarpEval(1, 0.5), [3]float64{halfW + ropeReach*0.85, 0, 0})
	}
}

// --- Shared Hardware & Geometry Primitives ---

func mtntAddGuyRopeAndStake(b *mtntBuilder, anchor, groundPt [3]float64) {
	rope := b.parts[mtntMatRope]
	metal := b.parts[mtntMatMetal]

	// Slight deterministic stake tilt & height variation.
	jitterX := b.rng.Signed(0.025)
	jitterZ := b.rng.Signed(0.025)
	gx := groundPt[0] + jitterX
	gz := groundPt[2] + jitterZ

	stakeH := 0.16
	// Angle stake slightly away from anchor for tension realism.
	dx := gx - anchor[0]
	dz := gz - anchor[2]
	dl := math.Hypot(dx, dz)
	if dl < mtntEps {
		dx, dz, dl = 1, 0, 1
	}
	dirX, dirZ := dx/dl, dz/dl

	stakeBot := [3]float64{gx, 0, gz}
	stakeTop := [3]float64{gx + dirX*0.045, stakeH, gz + dirZ*0.045}
	ropeEnd := [3]float64{gx + dirX*0.025, stakeH * 0.65, gz + dirZ*0.025}

	mtntAddCylinder(rope, anchor, ropeEnd, 0.008, 0.008, 5, true, true)
	mtntAddCylinder(metal, stakeBot, stakeTop, 0.012, 0.015, 6, true, true)
}

// mtntAddGrid appends a smooth parametric surface grid (rows x cols quads)
// with unit outward vertex normals and [0,1]x[0,1] UVs.
func mtntAddGrid(buf *mtntPartBuf, rows, cols int, eval func(u, v float64) [3]float64, flipWinding bool) {
	if rows < 1 || cols < 1 {
		return
	}
	base := uint32(len(buf.positions))
	stride := cols + 1
	vertCount := (rows + 1) * stride

	pts := make([][3]float64, vertCount)
	uvs := make([][2]float32, vertCount)
	for r := 0; r <= rows; r++ {
		u := float64(r) / float64(rows)
		for c := 0; c <= cols; c++ {
			v := float64(c) / float64(cols)
			idx := r*stride + c
			pts[idx] = eval(u, v)
			uvs[idx] = [2]float32{float32(v), float32(u)}
		}
	}

	norms := make([][3]float64, vertCount)
	addTri := func(a, b, c int) {
		pa, pb, pc := pts[a], pts[b], pts[c]
		e1 := [3]float64{pb[0] - pa[0], pb[1] - pa[1], pb[2] - pa[2]}
		e2 := [3]float64{pc[0] - pa[0], pc[1] - pa[1], pc[2] - pa[2]}
		n := mtntCross(e1, e2)
		norms[a][0] += n[0]
		norms[a][1] += n[1]
		norms[a][2] += n[2]
		norms[b][0] += n[0]
		norms[b][1] += n[1]
		norms[b][2] += n[2]
		norms[c][0] += n[0]
		norms[c][1] += n[1]
		norms[c][2] += n[2]
		buf.indices = append(buf.indices, base+uint32(a), base+uint32(b), base+uint32(c))
	}

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			i00 := r*stride + c
			i10 := (r+1)*stride + c
			i01 := r*stride + (c + 1)
			i11 := (r+1)*stride + (c + 1)
			if flipWinding {
				addTri(i00, i01, i10)
				addTri(i10, i01, i11)
			} else {
				addTri(i00, i10, i01)
				addTri(i10, i11, i01)
			}
		}
	}

	for i := 0; i < vertCount; i++ {
		n := mtntNormalize(norms[i])
		buf.positions = append(buf.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		buf.normals = append(buf.normals, math3d.Vec3{
			X: float32(n[0]),
			Y: float32(n[1]),
			Z: float32(n[2]),
		})
		buf.uvs = append(buf.uvs, math3d.Vec2{X: uvs[i][0], Y: uvs[i][1]})
	}
}

// mtntAddCylinder appends a tapered cylinder between p0 and p1 with smooth
// radial normals, UVs, and optional end caps.
func mtntAddCylinder(buf *mtntPartBuf, p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < mtntEps {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	t1 := mtntNormalize(mtntCross(ref, dir))
	t2 := mtntNormalize(mtntCross(dir, t1))

	base := uint32(len(buf.positions))
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			t1[0]*ca + t2[0]*sa,
			t1[1]*ca + t2[1]*sa,
			t1[2]*ca + t2[2]*sa,
		}
		v0 := [3]float64{p0[0] + rad[0]*r0, p0[1] + rad[1]*r0, p0[2] + rad[2]*r0}
		v1 := [3]float64{p1[0] + rad[0]*r1, p1[1] + rad[1]*r1, p1[2] + rad[2]*r1}
		n := mtntNormalize(rad)
		buf.positions = append(buf.positions,
			math3d.Vec3{X: float32(v0[0]), Y: float32(v0[1]), Z: float32(v0[2])},
			math3d.Vec3{X: float32(v1[0]), Y: float32(v1[1]), Z: float32(v1[2])},
		)
		buf.normals = append(buf.normals,
			math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])},
			math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])},
		)
		buf.uvs = append(buf.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: 1},
		)
	}
	for i := 0; i < sides; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		buf.indices = append(buf.indices, a, c, b, b, c, d)
	}

	addCap := func(center [3]float64, radius float64, normal [3]float64, flip bool) {
		if radius <= mtntEps {
			return
		}
		cIdx := uint32(len(buf.positions))
		buf.positions = append(buf.positions, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
		buf.normals = append(buf.normals, math3d.Vec3{X: float32(normal[0]), Y: float32(normal[1]), Z: float32(normal[2])})
		buf.uvs = append(buf.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < sides; i++ {
			ang := (float64(i) / float64(sides)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := [3]float64{t1[0]*ca + t2[0]*sa, t1[1]*ca + t2[1]*sa, t1[2]*ca + t2[2]*sa}
			pt := [3]float64{center[0] + rad[0]*radius, center[1] + rad[1]*radius, center[2] + rad[2]*radius}
			buf.positions = append(buf.positions, math3d.Vec3{X: float32(pt[0]), Y: float32(pt[1]), Z: float32(pt[2])})
			buf.normals = append(buf.normals, math3d.Vec3{X: float32(normal[0]), Y: float32(normal[1]), Z: float32(normal[2])})
			buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < sides; i++ {
			vA := cIdx + 1 + uint32(i)
			vB := cIdx + 1 + uint32((i+1)%sides)
			if flip {
				buf.indices = append(buf.indices, cIdx, vB, vA)
			} else {
				buf.indices = append(buf.indices, cIdx, vA, vB)
			}
		}
	}

	if cap0 {
		addCap(p0, r0, [3]float64{-dir[0], -dir[1], -dir[2]}, true)
	}
	if cap1 {
		addCap(p1, r1, dir, false)
	}
}

// mtntAddBox appends an axis-aligned box centered at center with extents size,
// using crisp outward face normals and [0,1]x[0,1] UVs per face.
func mtntAddBox(buf *mtntPartBuf, center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cx, cy, cz := center[0], center[1], center[2]

	type face struct {
		n [3]float32
		v [4][3]float64
	}
	faces := [6]face{
		// +Z
		{n: [3]float32{0, 0, 1}, v: [4][3]float64{{cx - hx, cy - hy, cz + hz}, {cx + hx, cy - hy, cz + hz}, {cx + hx, cy + hy, cz + hz}, {cx - hx, cy + hy, cz + hz}}},
		// -Z
		{n: [3]float32{0, 0, -1}, v: [4][3]float64{{cx + hx, cy - hy, cz - hz}, {cx - hx, cy - hy, cz - hz}, {cx - hx, cy + hy, cz - hz}, {cx + hx, cy + hy, cz - hz}}},
		// +X
		{n: [3]float32{1, 0, 0}, v: [4][3]float64{{cx + hx, cy - hy, cz + hz}, {cx + hx, cy - hy, cz - hz}, {cx + hx, cy + hy, cz - hz}, {cx + hx, cy + hy, cz + hz}}},
		// -X
		{n: [3]float32{-1, 0, 0}, v: [4][3]float64{{cx - hx, cy - hy, cz - hz}, {cx - hx, cy - hy, cz + hz}, {cx - hx, cy + hy, cz + hz}, {cx - hx, cy + hy, cz - hz}}},
		// +Y
		{n: [3]float32{0, 1, 0}, v: [4][3]float64{{cx - hx, cy + hy, cz + hz}, {cx + hx, cy + hy, cz + hz}, {cx + hx, cy + hy, cz - hz}, {cx - hx, cy + hy, cz - hz}}},
		// -Y
		{n: [3]float32{0, -1, 0}, v: [4][3]float64{{cx - hx, cy - hy, cz - hz}, {cx + hx, cy - hy, cz - hz}, {cx + hx, cy - hy, cz + hz}, {cx - hx, cy - hy, cz + hz}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(buf.positions))
		for i := 0; i < 4; i++ {
			buf.positions = append(buf.positions, math3d.Vec3{X: float32(f.v[i][0]), Y: float32(f.v[i][1]), Z: float32(f.v[i][2])})
			buf.normals = append(buf.normals, math3d.Vec3{X: f.n[0], Y: f.n[1], Z: f.n[2]})
			buf.uvs = append(buf.uvs, uvs[i])
		}
		buf.indices = append(buf.indices, base, base+1, base+2, base, base+2, base+3)
	}
}

// mtntAddTorusRing appends a horizontal torus ring in the XZ plane around center.
func mtntAddTorusRing(buf *mtntPartBuf, center [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	mtntAddGrid(buf, majorSegs, minorSegs, func(u, v float64) [3]float64 {
		theta := u * 2.0 * math.Pi
		phi := v * 2.0 * math.Pi
		r := majorR + minorR*math.Cos(phi)
		x := center[0] + r*math.Sin(theta)
		y := center[1] + minorR*math.Sin(phi)
		z := center[2] + r*math.Cos(theta)
		return [3]float64{x, y, z}
	}, false)
}

// --- Assembly, Export & Helpers ---

func mtntAssembleBuilt(b *mtntBuilder, style string, colors mtntColors) (*scenemodel.Built, []string, int, int, MeshTentBounds, error) {
	matDefs := [mtntMatCount]scenemodel.Material{
		{
			Name:        "tent_fabric",
			BaseColor:   math3d.Vec4{X: colors.fabric[0], Y: colors.fabric[1], Z: colors.fabric[2], W: 1},
			Roughness:   0.88,
			Metallic:    0.0,
			DoubleSided: true,
		},
		{
			Name:        "tent_stripe",
			BaseColor:   math3d.Vec4{X: colors.stripe[0], Y: colors.stripe[1], Z: colors.stripe[2], W: 1},
			Roughness:   0.85,
			Metallic:    0.0,
			DoubleSided: true,
		},
		{
			Name:        "tent_wood",
			BaseColor:   math3d.Vec4{X: colors.wood[0], Y: colors.wood[1], Z: colors.wood[2], W: 1},
			Roughness:   0.78,
			Metallic:    0.0,
			DoubleSided: false,
		},
		{
			Name:        "tent_rope",
			BaseColor:   math3d.Vec4{X: colors.rope[0], Y: colors.rope[1], Z: colors.rope[2], W: 1},
			Roughness:   0.92,
			Metallic:    0.0,
			DoubleSided: false,
		},
		{
			Name:        "tent_metal",
			BaseColor:   math3d.Vec4{X: colors.metal[0], Y: colors.metal[1], Z: colors.metal[2], W: 1},
			Roughness:   0.42,
			Metallic:    0.85,
			DoubleSided: false,
		},
	}

	root := scene3d.NewNode("main")
	objName := "tent_" + style
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, nil, 0, 0, MeshTentBounds{}, fmt.Errorf("gen mesh tent: build scene graph: %w", err)
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
		minB       = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		maxB       = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	)

	nextID := uint32(0)
	for i := mtntMatKind(0); i < mtntMatCount; i++ {
		pb := b.parts[i]
		if len(pb.positions) == 0 || len(pb.indices) == 0 {
			continue
		}
		for _, p := range pb.positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < minB[0] {
				minB[0] = px
			}
			if py < minB[1] {
				minB[1] = py
			}
			if pz < minB[2] {
				minB[2] = pz
			}
			if px > maxB[0] {
				maxB[0] = px
			}
			if py > maxB[1] {
				maxB[1] = py
			}
			if pz > maxB[2] {
				maxB[2] = pz
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: pb.positions,
				Normals:   pb.normals,
				UVs:       pb.uvs,
				Indices:   authorwinding.WithArea(pb.positions, pb.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   matDefs[i],
		})
		matNames = append(matNames, matDefs[i].Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, nil, 0, 0, MeshTentBounds{}, errors.New("gen mesh tent: generated empty mesh")
	}

	bounds := MeshTentBounds{
		Min:  [3]float64{mtntCleanZero(minB[0]), mtntCleanZero(minB[1]), mtntCleanZero(minB[2])},
		Max:  [3]float64{mtntCleanZero(maxB[0]), mtntCleanZero(maxB[1]), mtntCleanZero(maxB[2])},
		Size: [3]float64{mtntCleanZero(maxB[0] - minB[0]), mtntCleanZero(maxB[1] - minB[1]), mtntCleanZero(maxB[2] - minB[2])},
	}

	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{
			objName: node,
		},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: objName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	return built, matNames, totalVerts, totalTris, bounds, nil
}

type mtntSceneJSON struct {
	Generator string             `json:"generator"`
	Style     string             `json:"style"`
	Bounds    MeshTentBounds     `json:"bounds"`
	Materials []mtntMatJSON      `json:"materials"`
	Meshes    []mtntMeshPartJSON `json:"meshes"`
}

type mtntMatJSON struct {
	Name        string     `json:"name"`
	BaseColor   [4]float32 `json:"baseColor"`
	Roughness   float32    `json:"roughness"`
	Metallic    float32    `json:"metallic"`
	DoubleSided bool       `json:"doubleSided"`
}

type mtntMeshPartJSON struct {
	Material  string       `json:"material"`
	Positions [][3]float32 `json:"positions"`
	Normals   [][3]float32 `json:"normals"`
	UVs       [][2]float32 `json:"uvs"`
	Indices   []uint32     `json:"indices"`
}

func mtntMarshalSceneJSON(built *scenemodel.Built, rep MeshTentReport) ([]byte, error) {
	doc := mtntSceneJSON{
		Generator: "kiln gen mesh tent",
		Style:     rep.Style,
		Bounds:    rep.Bounds,
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			doc.Materials = append(doc.Materials, mtntMatJSON{
				Name: p.Material.Name,
				BaseColor: [4]float32{
					p.Material.BaseColor.X,
					p.Material.BaseColor.Y,
					p.Material.BaseColor.Z,
					p.Material.BaseColor.W,
				},
				Roughness:   p.Material.Roughness,
				Metallic:    p.Material.Metallic,
				DoubleSided: p.Material.DoubleSided,
			})
			pos := make([][3]float32, len(p.Mesh.Positions))
			for i, v := range p.Mesh.Positions {
				pos[i] = [3]float32{v.X, v.Y, v.Z}
			}
			nrm := make([][3]float32, len(p.Mesh.Normals))
			for i, v := range p.Mesh.Normals {
				nrm[i] = [3]float32{v.X, v.Y, v.Z}
			}
			uv := make([][2]float32, len(p.Mesh.UVs))
			for i, v := range p.Mesh.UVs {
				uv[i] = [2]float32{v.X, v.Y}
			}
			doc.Meshes = append(doc.Meshes, mtntMeshPartJSON{
				Material:  p.Material.Name,
				Positions: pos,
				Normals:   nrm,
				UVs:       uv,
				Indices:   p.Mesh.Indices,
			})
		}
	}
	return json.MarshalIndent(doc, "", "  ")
}

func mtntCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtntNormalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= mtntEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mtntWrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2.0 * math.Pi
	}
	for a < -math.Pi {
		a += 2.0 * math.Pi
	}
	return a
}

func mtntMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mtntParseHexColor(s string) ([3]float32, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mtntSRGBToLinear(r)),
		float32(mtntSRGBToLinear(g)),
		float32(mtntSRGBToLinear(b)),
	}, nil
}

func mtntSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtntIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtntCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mtntWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtent-*.tmp")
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
