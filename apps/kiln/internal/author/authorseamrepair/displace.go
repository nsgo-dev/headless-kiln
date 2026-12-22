package authorseamrepair

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultDisplaceStrength is the default displacement amplitude in metres.
	DefaultDisplaceStrength = 0.1
	// DefaultDisplaceMidlevel is the default neutral height value in [0, 1] that produces zero displacement.
	DefaultDisplaceMidlevel = 0.5
	// DefaultDisplaceScale is the default spatial frequency for procedural 3D noise.
	DefaultDisplaceScale = 2.0
	// DefaultDisplaceOctaves is the default octave count for procedural 3D noise.
	DefaultDisplaceOctaves = 4
	// DefaultDisplaceUVScale is the default UV tiling multiplier for heightmap texture sampling.
	DefaultDisplaceUVScale = 1.0
	// DefaultDisplaceSeed is the default deterministic seed for procedural 3D noise.
	DefaultDisplaceSeed int64 = 1
	// DefaultDisplaceHardAngleDeg is the default crease angle in degrees used when recomputing normals.
	DefaultDisplaceHardAngleDeg = 60.0
	// DefaultDisplacePinMargin is the default height fraction above the base over which PinBottom ramps displacement in.
	DefaultDisplacePinMargin = 0.15
	// MinDisplacePinMargin and MaxDisplacePinMargin bound PinMargin.
	MinDisplacePinMargin = 0.01
	MaxDisplacePinMargin = 0.5

	dispMaxOctaves        = 16
	dispPosGroupTolerance = 1e-5
)

// DisplaceNoise selects the procedural 3D noise function for displacement.
type DisplaceNoise string

const (
	DisplaceNoiseFBM      DisplaceNoise = "fbm"
	DisplaceNoiseRidged   DisplaceNoise = "ridged"
	DisplaceNoiseVoronoi  DisplaceNoise = "voronoi"
	DisplaceNoiseWave     DisplaceNoise = "wave"
	DisplaceNoiseCellular DisplaceNoise = "cellular"
	// DisplaceNoiseTurbulence sums the absolute value of signed octaves, giving billowy creases at the zero crossings.
	DisplaceNoiseTurbulence DisplaceNoise = "turbulence"
)

// ParseDisplaceNoise validates a procedural noise mode name.
func ParseDisplaceNoise(s string) (DisplaceNoise, error) {
	switch DisplaceNoise(strings.ToLower(strings.TrimSpace(s))) {
	case "", DisplaceNoiseFBM:
		return DisplaceNoiseFBM, nil
	case DisplaceNoiseRidged:
		return DisplaceNoiseRidged, nil
	case DisplaceNoiseVoronoi:
		return DisplaceNoiseVoronoi, nil
	case DisplaceNoiseWave:
		return DisplaceNoiseWave, nil
	case DisplaceNoiseCellular:
		return DisplaceNoiseCellular, nil
	case DisplaceNoiseTurbulence:
		return DisplaceNoiseTurbulence, nil
	default:
		return "", fmt.Errorf("unknown displace noise %q (want fbm, ridged, voronoi, wave, cellular or turbulence)", s)
	}
}

// DisplaceChannel selects which heightmap channel a texture displacement samples.
type DisplaceChannel string

const (
	DisplaceChannelLuma DisplaceChannel = "luma"
	DisplaceChannelR    DisplaceChannel = "r"
	DisplaceChannelG    DisplaceChannel = "g"
	DisplaceChannelB    DisplaceChannel = "b"
	DisplaceChannelA    DisplaceChannel = "a"
)

// ParseDisplaceChannel validates a heightmap channel name; empty is luma (Rec.709 luminance).
func ParseDisplaceChannel(s string) (DisplaceChannel, error) {
	switch c := DisplaceChannel(strings.ToLower(strings.TrimSpace(s))); c {
	case "":
		return DisplaceChannelLuma, nil
	case DisplaceChannelLuma, DisplaceChannelR, DisplaceChannelG, DisplaceChannelB, DisplaceChannelA:
		return c, nil
	default:
		return "", fmt.Errorf("unknown displace channel %q (want luma, r, g, b or a)", s)
	}
}

// DisplaceDirection selects the vector along which each vertex is displaced.
type DisplaceDirection string

const (
	DisplaceDirNormal DisplaceDirection = "normal"
	DisplaceDirX      DisplaceDirection = "x"
	DisplaceDirY      DisplaceDirection = "y"
	DisplaceDirZ      DisplaceDirection = "z"
	DisplaceDirRadial DisplaceDirection = "radial"
)

// ParseDisplaceDirection validates a displacement direction name.
func ParseDisplaceDirection(s string) (DisplaceDirection, error) {
	switch DisplaceDirection(strings.ToLower(strings.TrimSpace(s))) {
	case "", DisplaceDirNormal:
		return DisplaceDirNormal, nil
	case DisplaceDirX:
		return DisplaceDirX, nil
	case DisplaceDirY:
		return DisplaceDirY, nil
	case DisplaceDirZ:
		return DisplaceDirZ, nil
	case DisplaceDirRadial:
		return DisplaceDirRadial, nil
	default:
		return "", fmt.Errorf("unknown displace direction %q (want normal, x, y, z or radial)", s)
	}
}

// DisplaceOptions configures DisplaceMesh and DisplaceBuilt.
type DisplaceOptions struct {
	Noise            DisplaceNoise
	Texture          image.Image
	TexturePath      string
	Strength         float64
	StrengthSet      bool
	Midlevel         float64
	MidlevelSet      bool
	Scale            float64
	ScaleSet         bool
	Octaves          int
	UVScale          float64
	UVScaleSet       bool
	Direction        DisplaceDirection
	PinBoundaries    bool
	RecalcNormals    bool
	RecalcNormalsSet bool
	HardAngleDeg     float64
	HardAngleSet     bool
	Seed             int64
	SeedSet          bool
	// Channel is the heightmap channel a texture displacement samples (default luma).
	Channel DisplaceChannel
	// ClampUV clamps the scaled UVs to [0, 1] instead of tiling the heightmap.
	ClampUV bool
	// PinBottom keeps the base on the ground: displacement ramps in with a smoothstep over the lowest PinMargin of the height and no vertex moves below the lowest Y.
	PinBottom bool
	// PinMargin is the height fraction in [MinDisplacePinMargin, MaxDisplacePinMargin] of the PinBottom ramp (0 means DefaultDisplacePinMargin).
	PinMargin float64
	// Span restricts the displacement to the vertices within a normalized span of the bounding box along one axis; the zero value moves every vertex.
	Span authorcore.AxisSpan
}

func (o *DisplaceOptions) Normalize() error {
	noiseMode, err := ParseDisplaceNoise(string(o.Noise))
	if err != nil {
		return fmt.Errorf("displace: %w", err)
	}
	o.Noise = noiseMode

	dir, err := ParseDisplaceDirection(string(o.Direction))
	if err != nil {
		return fmt.Errorf("displace: %w", err)
	}
	o.Direction = dir

	channel, err := ParseDisplaceChannel(string(o.Channel))
	if err != nil {
		return fmt.Errorf("displace: %w", err)
	}
	o.Channel = channel

	if o.PinMargin == 0 {
		o.PinMargin = DefaultDisplacePinMargin
	}
	if math.IsNaN(o.PinMargin) || o.PinMargin < MinDisplacePinMargin || o.PinMargin > MaxDisplacePinMargin {
		return fmt.Errorf("displace: pin-margin must be in [%g, %g], got %v", MinDisplacePinMargin, MaxDisplacePinMargin, o.PinMargin)
	}

	if !o.StrengthSet && o.Strength == 0 {
		o.Strength = DefaultDisplaceStrength
	}
	if math.IsNaN(o.Strength) || math.IsInf(o.Strength, 0) {
		return fmt.Errorf("displace: strength must be finite, got %v", o.Strength)
	}

	if !o.MidlevelSet && o.Midlevel == 0 {
		o.Midlevel = DefaultDisplaceMidlevel
	}
	if math.IsNaN(o.Midlevel) || math.IsInf(o.Midlevel, 0) || o.Midlevel < 0 || o.Midlevel > 1 {
		return fmt.Errorf("displace: midlevel must be in [0, 1], got %v", o.Midlevel)
	}

	if !o.ScaleSet && o.Scale == 0 {
		o.Scale = DefaultDisplaceScale
	}
	if math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) || o.Scale <= 0 {
		return fmt.Errorf("displace: scale must be > 0, got %v", o.Scale)
	}

	if o.Octaves == 0 {
		o.Octaves = DefaultDisplaceOctaves
	}
	if o.Octaves < 1 || o.Octaves > dispMaxOctaves {
		return fmt.Errorf("displace: octaves must be between 1 and %d, got %d", dispMaxOctaves, o.Octaves)
	}

	if !o.UVScaleSet && o.UVScale == 0 {
		o.UVScale = DefaultDisplaceUVScale
	}
	if math.IsNaN(o.UVScale) || math.IsInf(o.UVScale, 0) || o.UVScale <= 0 {
		return fmt.Errorf("displace: uv-scale must be > 0, got %v", o.UVScale)
	}

	if !o.RecalcNormalsSet {
		o.RecalcNormals = true
	}

	if !o.HardAngleSet && o.HardAngleDeg == 0 {
		o.HardAngleDeg = DefaultDisplaceHardAngleDeg
	}
	if math.IsNaN(o.HardAngleDeg) || math.IsInf(o.HardAngleDeg, 0) || o.HardAngleDeg < 0 || o.HardAngleDeg > 180 {
		return fmt.Errorf("displace: hard-angle must be in [0, 180], got %v", o.HardAngleDeg)
	}

	if !o.SeedSet && o.Seed == 0 {
		o.Seed = DefaultDisplaceSeed
	}

	return nil
}

// DisplaceBounds records an axis-aligned bounding box in world metres.
type DisplaceBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// DisplaceReport summarizes the outcome of a displace modifier pass.
type DisplaceReport struct {
	Source        string         `json:"source"`
	Direction     string         `json:"direction"`
	Strength      float64        `json:"strength"`
	Midlevel      float64        `json:"midlevel"`
	VerticesTotal int            `json:"verticesTotal"`
	VerticesMoved int            `json:"verticesMoved"`
	MinOffset     float64        `json:"minOffset"`
	MaxOffset     float64        `json:"maxOffset"`
	MeanAbsOffset float64        `json:"meanAbsOffset"`
	Bounds        DisplaceBounds `json:"bounds"`
}

type dispHeightmap struct {
	w, h int
	luma []float64
}

type dispPartWork struct {
	part     *scenemodel.Part
	sm       authormeshchair.SeamMesh
	worldMat math3d.Mat4
	invWorld math3d.Mat4
	hasWorld bool
	origPos  [][3]float64
	// lod, when set, is the level of detail this work deforms instead of part; it follows the primary meshes' bounds and stays out of the report.
	lod *scenemodel.PartLOD
}

type dispStats struct {
	total     int
	moved     int
	minOffset float64
	maxOffset float64
	sumAbs    float64
	bMin      [3]float64
	bMax      [3]float64
	hasB      bool
}

func dispNewStats() dispStats {
	return dispStats{
		minOffset: math.Inf(1),
		maxOffset: math.Inf(-1),
		bMin:      [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		bMax:      [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
}

func (s *dispStats) AddVertex(pos [3]float64, offset float64) {
	s.total++
	if math.Abs(offset) > 1e-12 {
		s.moved++
	}
	if offset < s.minOffset {
		s.minOffset = offset
	}
	if offset > s.maxOffset {
		s.maxOffset = offset
	}
	s.sumAbs += math.Abs(offset)
	s.hasB = true
	for a := range 3 {
		if pos[a] < s.bMin[a] {
			s.bMin[a] = pos[a]
		}
		if pos[a] > s.bMax[a] {
			s.bMax[a] = pos[a]
		}
	}
}

func (s *dispStats) report(source string, opts DisplaceOptions) DisplaceReport {
	rep := DisplaceReport{
		Source:        source,
		Direction:     string(opts.Direction),
		Strength:      opts.Strength,
		Midlevel:      opts.Midlevel,
		VerticesTotal: s.total,
		VerticesMoved: s.moved,
	}
	if s.total > 0 {
		rep.MinOffset = s.minOffset
		rep.MaxOffset = s.maxOffset
		rep.MeanAbsOffset = s.sumAbs / float64(s.total)
	}
	if s.hasB {
		rep.Bounds = DisplaceBounds{
			Min: s.bMin,
			Max: s.bMax,
			Size: [3]float64{
				s.bMax[0] - s.bMin[0],
				s.bMax[1] - s.bMin[1],
				s.bMax[2] - s.bMin[2],
			},
		}
	}
	return rep
}

// DisplaceMesh applies procedural 3D noise or heightmap texture displacement to a single mesh.
func DisplaceMesh(m render3d.Mesh, opts DisplaceOptions) (render3d.Mesh, DisplaceReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, DisplaceReport{}, err
	}
	hm, source, err := dispResolveHeightmap(opts)
	if err != nil {
		return render3d.Mesh{}, DisplaceReport{}, err
	}
	if len(m.Positions) == 0 {
		st := dispNewStats()
		return m, st.report(source, opts), nil
	}
	part := scenemodel.Part{Mesh: m}
	ident := math3d.Mat4Identity()
	work := []dispPartWork{{
		part:     &part,
		sm:       NewSeamMesh(m, nil, nil),
		worldMat: ident,
		invWorld: ident,
		hasWorld: false,
	}}
	rep, err := dispRunWork(work, hm, source, opts)
	if err != nil {
		return render3d.Mesh{}, DisplaceReport{}, err
	}
	return part.Mesh, rep, nil
}

// DisplaceBuilt applies procedural 3D noise or heightmap texture displacement to every visible drawable part of b in place.
func DisplaceBuilt(b *scenemodel.Built, opts DisplaceOptions) (DisplaceReport, error) {
	if b == nil {
		return DisplaceReport{}, errors.New("displace: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return DisplaceReport{}, err
	}
	hm, source, err := dispResolveHeightmap(opts)
	if err != nil {
		return DisplaceReport{}, err
	}

	ident := math3d.Mat4Identity()
	var work []dispPartWork
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		hasWorld := wm != ident
		invWM := ident
		if hasWorld {
			if inv, ok := wm.Inverse(); ok {
				invWM = inv
			} else {
				wm = ident
				hasWorld = false
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			work = append(work, dispPartWork{
				part:     p,
				sm:       NewSeamMesh(p.Mesh, p.VertexColors, p.Skin),
				worldMat: wm,
				invWorld: invWM,
				hasWorld: hasWorld,
			})
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				work = append(work, dispPartWork{
					part:     p,
					lod:      lod,
					sm:       NewSeamMesh(lod.Mesh, lod.VertexColors, nil),
					worldMat: wm,
					invWorld: invWM,
					hasWorld: hasWorld,
				})
			}
		}
	}
	if len(work) == 0 {
		return DisplaceReport{}, errors.New("displace: mesh has no visible vertices")
	}
	return dispRunWork(work, hm, source, opts)
}

func dispResolveHeightmap(opts DisplaceOptions) (*dispHeightmap, string, error) {
	if opts.Texture != nil {
		hm, err := dispBuildHeightmap(opts.Texture, opts.Channel)
		if err != nil {
			return nil, "", err
		}
		return hm, "texture", nil
	}
	if strings.TrimSpace(opts.TexturePath) != "" {
		img, err := dispLoadPNG(opts.TexturePath)
		if err != nil {
			return nil, "", err
		}
		hm, err := dispBuildHeightmap(img, opts.Channel)
		if err != nil {
			return nil, "", err
		}
		return hm, "texture", nil
	}
	return nil, string(opts.Noise), nil
}

func dispLoadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("displace: open texture %s: %w", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("displace: decode PNG %s: %w", path, err)
	}
	return img, nil
}

func dispBuildHeightmap(img image.Image, channel DisplaceChannel) (*dispHeightmap, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, errors.New("displace: texture image has empty bounds")
	}
	luma := make([]float64, w*h)
	for y := range h {
		for x := range w {
			c := color.NRGBA64Model.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA64)
			switch channel {
			case DisplaceChannelR:
				luma[y*w+x] = float64(c.R) / 65535.0
			case DisplaceChannelG:
				luma[y*w+x] = float64(c.G) / 65535.0
			case DisplaceChannelB:
				luma[y*w+x] = float64(c.B) / 65535.0
			case DisplaceChannelA:
				luma[y*w+x] = float64(c.A) / 65535.0
			default:
				luma[y*w+x] = (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 65535.0
			}
		}
	}
	return &dispHeightmap{w: w, h: h, luma: luma}, nil
}

// dispSampleHeightmap bilinearly samples hm at uv scaled by uvScale, tiling the map or, with clamp, clamping the scaled UVs to [0, 1] and the texels to the map's edge.
func dispSampleHeightmap(hm *dispHeightmap, uv math3d.Vec2, uvScale float64, clamp bool) float64 {
	u := float64(uv.X) * uvScale
	v := float64(uv.Y) * uvScale
	if clamp {
		u = dispClamp01(u)
		v = dispClamp01(v)
	} else {
		u -= math.Floor(u)
		v -= math.Floor(v)
	}

	fx := u*float64(hm.w) - 0.5
	fy := v*float64(hm.h) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	var x1, y1 int
	if clamp {
		x1 = min(max(x0+1, 0), hm.w-1)
		y1 = min(max(y0+1, 0), hm.h-1)
		x0 = min(max(x0, 0), hm.w-1)
		y0 = min(max(y0, 0), hm.h-1)
	} else {
		x0 = dispModInt(x0, hm.w)
		x1 = dispModInt(x0+1, hm.w)
		y0 = dispModInt(y0, hm.h)
		y1 = dispModInt(y0+1, hm.h)
	}

	c00 := hm.luma[y0*hm.w+x0]
	c10 := hm.luma[y0*hm.w+x1]
	c01 := hm.luma[y1*hm.w+x0]
	c11 := hm.luma[y1*hm.w+x1]

	c0 := c00 + tx*(c10-c00)
	c1 := c01 + tx*(c11-c01)
	return dispClamp01(c0 + ty*(c1-c0))
}

func dispRunWork(work []dispPartWork, hm *dispHeightmap, source string, opts DisplaceOptions) (DisplaceReport, error) {
	// Compute the world-space AABB of the primary meshes for the radial direction, the planar UV fallback and -pin-bottom; levels of detail follow it.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for wi := range work {
		w := &work[wi]
		n := len(w.sm.Positions)
		w.origPos = make([][3]float64, n)
		for i, p := range w.sm.Positions {
			wp := p
			if w.hasWorld {
				wp = w.worldMat.TransformPoint(p)
			}
			v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			w.origPos[i] = v
			if w.lod != nil {
				continue
			}
			for k := range 3 {
				if v[k] < bMin[k] {
					bMin[k] = v[k]
				}
				if v[k] > bMax[k] {
					bMax[k] = v[k]
				}
			}
		}
	}

	center := [3]float64{
		0.5 * (bMin[0] + bMax[0]),
		0.5 * (bMin[1] + bMax[1]),
		0.5 * (bMin[2] + bMax[2]),
	}

	stats := dispNewStats()
	for wi := range work {
		dispApplyPart(&work[wi], center, bMin, bMax, hm, opts, &stats)
	}
	return stats.report(source, opts), nil
}

// dispPlanarUV maps a world position to UVs across the XZ extent of the bounds, for a texture displacement of a mesh without TEXCOORD_0.
func dispPlanarUV(p, bMin, bMax [3]float64) math3d.Vec2 {
	u, v := 0.5, 0.5
	if span := bMax[0] - bMin[0]; span > 1e-12 {
		u = (p[0] - bMin[0]) / span
	}
	if span := bMax[2] - bMin[2]; span > 1e-12 {
		v = (p[2] - bMin[2]) / span
	}
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func dispApplyPart(w *dispPartWork, center, bMin, bMax [3]float64, hm *dispHeightmap, opts DisplaceOptions, stats *dispStats) {
	n := len(w.origPos)
	if n == 0 {
		return
	}

	// Group spatially coincident vertices so UV seams and hard-edge splits stay watertight.
	groupID, groupPos, groupMembers := dispGroupCoincident(w.origPos, dispPosGroupTolerance)
	numGroups := len(groupPos)

	// Identify open boundary vertex groups using welded group topology.
	var isBoundary []bool
	if opts.PinBoundaries {
		isBoundary = dispFindBoundaryGroups(numGroups, groupID, w.sm.Tris)
	}

	// Compute welded smooth normals per group (needed for -direction normal, and fallback for radial).
	var groupNormals [][3]float64
	if opts.Direction == DisplaceDirNormal || opts.Direction == DisplaceDirRadial {
		groupNormals = dispComputeGroupNormals(w.origPos, groupID, numGroups, w.sm.Tris, w.sm.Normals, w.worldMat, w.hasWorld)
	}

	hasUVs := len(w.sm.Uvs) == n
	baseY := bMin[1]
	height := bMax[1] - bMin[1]

	// Evaluate one deterministic scalar offset and direction vector per coincident vertex group.
	groupOffset := make([]float64, numGroups)
	groupDelta := make([][3]float64, numGroups)

	for g := range numGroups {
		if opts.PinBoundaries && isBoundary[g] {
			continue
		}
		if !opts.Span.Contains(groupPos[g], bMin, bMax) {
			continue
		}

		mask := 1.0
		if opts.PinBottom && height > 1e-12 {
			h := (groupPos[g][1] - baseY) / height
			if h <= 0 {
				mask = 0
			} else if h < opts.PinMargin {
				t := h / opts.PinMargin
				mask = t * t * (3.0 - 2.0*t)
			}
			if mask == 0 {
				continue
			}
		}

		var sample float64
		if hm != nil {
			members := groupMembers[g]
			sum := 0.0
			for _, vi := range members {
				uv := dispPlanarUV(w.origPos[vi], bMin, bMax)
				if hasUVs {
					uv = w.sm.Uvs[vi]
				}
				sum += dispSampleHeightmap(hm, uv, opts.UVScale, opts.ClampUV)
			}
			sample = sum / float64(len(members))
		} else {
			p := groupPos[g]
			sample = dispEvalNoise(opts.Noise, p[0]*opts.Scale, p[1]*opts.Scale, p[2]*opts.Scale, opts.Octaves, opts.Seed)
		}

		off := (sample - opts.Midlevel) * opts.Strength
		if opts.PinBottom {
			off *= mask
		}
		groupOffset[g] = off

		var dir [3]float64
		switch opts.Direction {
		case DisplaceDirX:
			dir = [3]float64{1, 0, 0}
		case DisplaceDirY:
			dir = [3]float64{0, 1, 0}
		case DisplaceDirZ:
			dir = [3]float64{0, 0, 1}
		case DisplaceDirRadial:
			v := dispSub3(groupPos[g], center)
			dir = dispNorm3(v, groupNormals[g])
		default: // DisplaceDirNormal
			dir = groupNormals[g]
		}
		d := [3]float64{dir[0] * off, dir[1] * off, dir[2] * off}
		if opts.PinBottom && groupPos[g][1]+d[1] < baseY {
			d[1] = baseY - groupPos[g][1]
		}
		groupDelta[g] = d
	}

	isLOD := w.lod != nil
	for i := range n {
		g := groupID[i]
		off := groupOffset[g]
		op := w.origPos[i]
		if opts.PinBoundaries && isBoundary[g] {
			if !isLOD {
				stats.AddVertex(op, 0)
			}
			continue
		}
		d := groupDelta[g]
		np := [3]float64{op[0] + d[0], op[1] + d[1], op[2] + d[2]}
		if !isLOD {
			stats.AddVertex(np, off)
		}

		lp := math3d.Vec3{X: float32(np[0]), Y: float32(np[1]), Z: float32(np[2])}
		if w.hasWorld {
			lp = w.invWorld.TransformPoint(lp)
		}
		w.sm.Positions[i] = lp
	}

	if opts.RecalcNormals && len(w.sm.Tris) > 0 {
		ComputeWeightedNormals(&w.sm, opts.HardAngleDeg, authormeshchair.SeamWeightArea, authormeshchair.DefaultSeamWeightPower)
		dispRefreshTangents(&w.sm)
	}

	if isLOD {
		w.lod.Mesh, w.lod.VertexColors, _ = w.sm.ToMesh()
		return
	}
	w.part.Mesh, w.part.VertexColors, w.part.Skin = w.sm.ToMesh()
}

func dispRefreshTangents(sm *authormeshchair.SeamMesh) {
	if len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) {
		tmp, _, _ := sm.ToMesh()
		if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
			sm.Tangents = tmp.Tangents
			return
		}
	}
	if len(sm.Tangents) > 0 {
		sm.Tangents = nil
	}
}

func dispGroupCoincident(positions [][3]float64, tol float64) ([]int, [][3]float64, [][]int) {
	n := len(positions)
	groupID := make([]int, n)
	tolSq := tol * tol
	grid := make(map[[3]int64][]int, n)
	var groupPos [][3]float64
	var groupMembers [][]int

	for i, p := range positions {
		c := [3]int64{
			int64(math.Floor(p[0] / tol)),
			int64(math.Floor(p[1] / tol)),
			int64(math.Floor(p[2] / tol)),
		}
		best := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, gid := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if best >= 0 && gid >= best {
							continue
						}
						if dispDistSq3(groupPos[gid], p) <= tolSq {
							best = gid
						}
					}
				}
			}
		}
		if best >= 0 {
			groupID[i] = best
			groupMembers[best] = append(groupMembers[best], i)
			continue
		}
		gid := len(groupPos)
		groupID[i] = gid
		groupPos = append(groupPos, p)
		groupMembers = append(groupMembers, []int{i})
		grid[c] = append(grid[c], gid)
	}
	return groupID, groupPos, groupMembers
}

func dispFindBoundaryGroups(numGroups int, groupID []int, tris [][3]uint32) []bool {
	type edgeKey struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	edgeCount := make(map[edgeKey]int, len(tris)*3/2)
	n := len(groupID)

	for _, t := range tris {
		if int(t[0]) >= n || int(t[1]) >= n || int(t[2]) >= n {
			continue
		}
		g0, g1, g2 := groupID[t[0]], groupID[t[1]], groupID[t[2]]
		if g0 == g1 || g1 == g2 || g2 == g0 {
			continue
		}
		for _, e := range [3][2]int{{g0, g1}, {g1, g2}, {g2, g0}} {
			a, b := e[0], e[1]
			if a > b {
				a, b = b, a
			}
			edgeCount[edgeKey{A: a, B: b}]++
		}
	}

	isBoundary := make([]bool, numGroups)
	for e, count := range edgeCount {
		if count == 1 {
			isBoundary[e.A] = true
			isBoundary[e.B] = true
		}
	}
	return isBoundary
}

func dispComputeGroupNormals(
	positions [][3]float64,
	groupID []int,
	numGroups int,
	tris [][3]uint32,
	fallback []math3d.Vec3,
	worldMat math3d.Mat4,
	hasWorld bool,
) [][3]float64 {
	n := len(positions)
	acc := make([][3]float64, numGroups)
	for _, t := range tris {
		if int(t[0]) >= n || int(t[1]) >= n || int(t[2]) >= n {
			continue
		}
		p0, p1, p2 := positions[t[0]], positions[t[1]], positions[t[2]]
		e1 := dispSub3(p1, p0)
		e2 := dispSub3(p2, p0)
		// Area-weighted face normal (magnitude = 2 * area).
		fn := dispCross3(e1, e2)
		for _, vi := range t {
			g := groupID[vi]
			acc[g][0] += fn[0]
			acc[g][1] += fn[1]
			acc[g][2] += fn[2]
		}
	}

	var fallbackAcc [][3]float64
	if len(fallback) == n {
		normalMat := worldMat.Mat3()
		if hasWorld {
			if inv3, ok := normalMat.Inverse(); ok {
				normalMat = inv3.Transpose()
			}
		}
		fallbackAcc = make([][3]float64, numGroups)
		for i, fn := range fallback {
			v := fn
			if hasWorld {
				v = normalMat.MulVec3(fn)
			}
			g := groupID[i]
			fallbackAcc[g][0] += float64(v.X)
			fallbackAcc[g][1] += float64(v.Y)
			fallbackAcc[g][2] += float64(v.Z)
		}
	}

	out := make([][3]float64, numGroups)
	up := [3]float64{0, 1, 0}
	for g := range numGroups {
		fb := up
		if fallbackAcc != nil {
			fb = dispNorm3(fallbackAcc[g], up)
		}
		out[g] = dispNorm3(acc[g], fb)
	}
	return out
}

func dispEvalNoise(mode DisplaceNoise, x, y, z float64, octaves int, seed int64) float64 {
	switch mode {
	case DisplaceNoiseRidged:
		return dispNoiseRidged(x, y, z, octaves, seed)
	case DisplaceNoiseVoronoi:
		return dispNoiseVoronoi(x, y, z, octaves, seed)
	case DisplaceNoiseWave:
		return dispNoiseWave(x, y, z, octaves, seed)
	case DisplaceNoiseCellular:
		return dispNoiseCellular(x, y, z, octaves, seed)
	case DisplaceNoiseTurbulence:
		return dispNoiseTurbulence(x, y, z, octaves, seed)
	default:
		return dispNoiseFBM(x, y, z, octaves, seed)
	}
}

func dispNoiseFBM(x, y, z float64, octaves int, seed int64) float64 {
	amp := 0.5
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for oct := range octaves {
		sum += amp * dispValueNoise3D(x*freq, y*freq, z*freq, seed+int64(oct)*1013)
		norm += amp
		freq *= 2.0
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return dispClamp01(sum / norm)
}

func dispNoiseRidged(x, y, z float64, octaves int, seed int64) float64 {
	amp := 0.5
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for oct := range octaves {
		signed := dispValueNoise3D(x*freq, y*freq, z*freq, seed+int64(oct)*1013)*2.0 - 1.0
		ridge := 1.0 - math.Abs(signed)
		ridge *= ridge
		sum += amp * ridge
		norm += amp
		freq *= 2.0
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return dispClamp01(sum / norm)
}

// dispNoiseTurbulence sums the absolute value of each signed value-noise octave, so the surface creases where the noise crosses zero.
func dispNoiseTurbulence(x, y, z float64, octaves int, seed int64) float64 {
	amp := 0.5
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for oct := range octaves {
		signed := dispValueNoise3D(x*freq, y*freq, z*freq, seed+int64(oct)*1013)*2.0 - 1.0
		sum += amp * math.Abs(signed)
		norm += amp
		freq *= 2.0
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return dispClamp01(sum / norm)
}

func dispNoiseVoronoi(x, y, z float64, octaves int, seed int64) float64 {
	amp := 0.5
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for oct := range octaves {
		d1, _ := dispWorley3D(x*freq, y*freq, z*freq, seed+int64(oct)*1013)
		sum += amp * dispClamp01(d1/1.15)
		norm += amp
		freq *= 2.0
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return dispClamp01(sum / norm)
}

func dispNoiseCellular(x, y, z float64, octaves int, seed int64) float64 {
	amp := 0.5
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for oct := range octaves {
		d1, d2 := dispWorley3D(x*freq, y*freq, z*freq, seed+int64(oct)*1013)
		sum += amp * dispClamp01((d2-d1)/0.85)
		norm += amp
		freq *= 2.0
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return dispClamp01(sum / norm)
}

func dispNoiseWave(x, y, z float64, octaves int, seed int64) float64 {
	distort := (dispNoiseFBM(x, y, z, octaves, seed) - 0.5) * 2.0
	phase := 2.0*math.Pi*(x+0.5*y+0.5*z) + distort*math.Pi
	return dispClamp01(0.5 + 0.5*math.Sin(phase))
}

func dispWorley3D(x, y, z float64, seed int64) (float64, float64) {
	xi := int64(math.Floor(x))
	yi := int64(math.Floor(y))
	zi := int64(math.Floor(z))
	d1 := math.Inf(1)
	d2 := math.Inf(1)

	for dz := int64(-1); dz <= 1; dz++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dx := int64(-1); dx <= 1; dx++ {
				cx, cy, cz := xi+dx, yi+dy, zi+dz
				fx, fy, fz := dispCellFeature3D(cx, cy, cz, seed)
				px := float64(cx) + fx - x
				py := float64(cy) + fy - y
				pz := float64(cz) + fz - z
				distSq := px*px + py*py + pz*pz
				if distSq < d1 {
					d2 = d1
					d1 = distSq
				} else if distSq < d2 {
					d2 = distSq
				}
			}
		}
	}
	return math.Sqrt(d1), math.Sqrt(d2)
}

func dispCellFeature3D(x, y, z, seed int64) (float64, float64, float64) {
	return dispHashUnit(x, y, z, seed),
		dispHashUnit(x, y, z, seed^0x517cc1b727220a95),
		dispHashUnit(x, y, z, seed^0x2545f4914f6cdd1d)
}

func dispValueNoise3D(x, y, z float64, seed int64) float64 {
	xi := int64(math.Floor(x))
	yi := int64(math.Floor(y))
	zi := int64(math.Floor(z))
	xf := x - float64(xi)
	yf := y - float64(yi)
	zf := z - float64(zi)

	u := dispFade(xf)
	v := dispFade(yf)
	w := dispFade(zf)

	c000 := dispHashUnit(xi, yi, zi, seed)
	c100 := dispHashUnit(xi+1, yi, zi, seed)
	c010 := dispHashUnit(xi, yi+1, zi, seed)
	c110 := dispHashUnit(xi+1, yi+1, zi, seed)
	c001 := dispHashUnit(xi, yi, zi+1, seed)
	c101 := dispHashUnit(xi+1, yi, zi+1, seed)
	c011 := dispHashUnit(xi, yi+1, zi+1, seed)
	c111 := dispHashUnit(xi+1, yi+1, zi+1, seed)

	x00 := c000 + u*(c100-c000)
	x10 := c010 + u*(c110-c010)
	x01 := c001 + u*(c101-c001)
	x11 := c011 + u*(c111-c011)

	y0 := x00 + v*(x10-x00)
	y1 := x01 + v*(x11-x01)
	return y0 + w*(y1-y0)
}

func dispFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func dispHashUnit(x, y, z, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^
		uint64(y)*0xbf58476d1ce4e5b9 ^
		uint64(z)*0x94d049bb133111eb ^
		uint64(seed)*0x2545f4914f6cdd1d
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	// Map top 53 bits to [0, 1).
	return float64(h>>11) * (1.0 / (1 << 53))
}

func dispClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func dispModInt(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func dispSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dispCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func dispDistSq3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func dispNorm3(v, fallback [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l > 1e-12 && !math.IsNaN(l) && !math.IsInf(l, 0) {
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}
	}
	return fallback
}
