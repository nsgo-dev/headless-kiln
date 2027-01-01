package scenelod

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultLODPixelError is the default screen-space geometric error tolerance in pixels
	// used to derive Unreal/Unity screen-height transition thresholds.
	DefaultLODPixelError = 1.5
	// DefaultLODReferenceHeight is the reference viewport height in pixels for screen-size calibration.
	DefaultLODReferenceHeight = 1080.0
)

// LODGenPreset names a calibrated target-ratio profile for game-engine LOD chains.
const (
	LODPresetHero    = "hero"
	LODPresetProp    = "prop"
	LODPresetFoliage = "foliage"
	LODPresetMobile  = "mobile"
)

// LODGenPresetRatios returns the calibrated triangle-retention ratios for preset.
func LODGenPresetRatios(preset string) ([]float64, error) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case LODPresetHero:
		return []float64{1.0, 0.5, 0.25, 0.1}, nil
	case LODPresetProp, "":
		return []float64{1.0, 0.45, 0.18, 0.08}, nil
	case LODPresetFoliage:
		return []float64{1.0, 0.5, 0.2}, nil
	case LODPresetMobile:
		return []float64{1.0, 0.4, 0.15}, nil
	default:
		return nil, fmt.Errorf("unknown LOD preset %q (want hero, prop, foliage or mobile)", preset)
	}
}

// ResolveLODGenRatios validates explicit ratios or resolves a named preset.
func ResolveLODGenRatios(preset string, ratios []float64) (string, []float64, error) {
	if len(ratios) > 0 {
		out := make([]float64, len(ratios))
		for i, r := range ratios {
			if math.IsNaN(r) || math.IsInf(r, 0) || r <= 0 || r > 1 {
				return "", nil, fmt.Errorf("LOD ratio %g must be in (0, 1]", r)
			}
			if i > 0 && r >= ratios[i-1] {
				return "", nil, fmt.Errorf("LOD ratios must strictly decrease, got %g after %g", r, ratios[i-1])
			}
			out[i] = r
		}
		return "", out, nil
	}
	name := strings.ToLower(strings.TrimSpace(preset))
	if name == "" {
		name = LODPresetProp
	}
	r, err := LODGenPresetRatios(name)
	if err != nil {
		return "", nil, err
	}
	return name, r, nil
}

// LODGenOptions configures BuildLODChain.
type LODGenOptions struct {
	// Preset selects a calibrated ratio schedule (hero, prop, foliage, mobile) when Ratios is empty.
	Preset string
	// Ratios overrides Preset with explicit strictly decreasing triangle ratios in (0, 1].
	Ratios []float64
	// MaxError is an optional QEM simplification error ceiling (0 disables).
	MaxError float32
	// CacheSize is the FIFO post-transform vertex cache size for ACMR/ATVR reporting (default 16).
	CacheSize int
	// PixelErrorTolerance is the screen-space geometric error budget in pixels (default 1.5).
	PixelErrorTolerance float64
	// ReferenceHeight is the reference viewport height in pixels (default 1080).
	ReferenceHeight float64
	// MinTriangles, when positive, is the fewest triangles a decimated level keeps: a level's ratio rises to MinTriangles over the model's triangles.
	MinTriangles int
	// Simplify, when set, decimates each unskinned part in place of render3d.SimplifyMesh, such as a simplifier that locks open borders.
	Simplify func(m render3d.Mesh, opts render3d.SimplifyOptions) (render3d.Mesh, error)
	// KeepHidden keeps the separate shells nothing outside the model sees, which the decimated levels leave out.
	KeepHidden bool
}

// LODGenLevelReport holds geometry, GPU cache, surface deviation and screen-size transition metrics for one LOD level.
type LODGenLevelReport struct {
	Level int `json:"level"`
	// Ratio is the triangle ratio asked for, TargetTriangles the triangles it comes to on the source model, raised to the MinTriangles floor, and RatioReached the ratio the level has: decimation leaves every separate piece a few triangles and keeps the sharp turns of open borders, so a level can stop above its target.
	Ratio           float64 `json:"ratio"`
	TargetTriangles int     `json:"targetTriangles,omitempty"`
	RatioReached    float64 `json:"ratioReached,omitempty"`
	Triangles       int     `json:"triangles"`
	Vertices        int     `json:"vertices"`
	ACMR            float64 `json:"acmr"`
	ATVR            float64 `json:"atvr"`
	MaxError        float64 `json:"maxError"`
	MeanError       float64 `json:"meanError"`
	// ShadingError is how many degrees the normals the level is lit by are off LOD0's on average, for a level of under a third of LOD0's triangles without a normal map baked from it.
	ShadingError float64 `json:"shadingError,omitempty"`
	ScreenSize   float64 `json:"screenSize"`
	// DeviationScreenSize is the screen size the surface deviation gave the level (AssignLODScreenSizes), kept when a rendered pixel measurement set ScreenSize instead; PixelScreenSize is the largest measured screen size at which the level pops fewer pixels than the budget against the level before it, PixelErrors the pixels that changed at each measured size, and PixelLimited says the level popped the budget or more even at the smallest measured size.
	DeviationScreenSize float64          `json:"deviationScreenSize,omitempty"`
	PixelScreenSize     float64          `json:"pixelScreenSize,omitempty"`
	PixelErrors         []LODPixelSample `json:"pixelErrors,omitempty"`
	PixelLimited        bool             `json:"pixelLimited,omitempty"`
	// ThinParts are the parts that lose most of their thickness at the level, the worst first, once MeasureLODThinning has run.
	ThinParts []LODThinPart `json:"thinParts,omitempty"`
	// Shells counts the separate shells the level leaves out, when any are.
	Shells *ShellReport `json:"shells,omitempty"`
	// Billboard names the card layout (cross, tri or quad) of a far level drawn as a billboard card in place of geometry (LODGenChain.AppendCard).
	Billboard string `json:"billboard,omitempty"`
	// Joints counts the joints the level's skins bind and DroppedJoints names those it drops, once ApplyBoneLOD has run.
	Joints        int      `json:"joints,omitempty"`
	DroppedJoints []string `json:"droppedJoints,omitempty"`
	// AOMean is the level's mean baked vertex AO, once BakeLODVertexAO has run.
	AOMean *float64 `json:"aoMean,omitempty"`
	// Materials, Textures and TextureBytes are what MeasureLODMaterials found the level drawing with; AtlasSize is the width of the one atlas set a material LOD baked the level's materials into (BakeLODMaterials).
	Materials    int          `json:"materials"`
	Textures     []LODTexture `json:"textures,omitempty"`
	TextureBytes int64        `json:"textureBytes"`
	AtlasSize    int          `json:"atlasSize,omitempty"`
	File         string       `json:"file,omitempty"`
}

// ShellReport counts the separate shells a decimation left out.
type ShellReport struct {
	// Hidden shells are those nothing outside the model sees, with HiddenTriangles triangles, and Dropped those smaller than the error the level is drawn with.
	Hidden          int `json:"hidden,omitempty"`
	HiddenTriangles int `json:"hiddenTriangles,omitempty"`
	Dropped         int `json:"dropped,omitempty"`
	// Seen are the triangles of the source at rest that are not hidden, set when some are.
	Seen [][3][3]float64 `json:"-"`
}

// LODThinPart is a part that loses most of its thickness at a LOD level: its object, its material's name, and the share of its surface where less than half of the thickness is left.
type LODThinPart struct {
	Object string  `json:"object"`
	Part   string  `json:"part"`
	Share  float64 `json:"share"`
}

// LODPixelSample is the rendered difference between a LOD level and the level before it at one screen size: the most pixels that changed in any view.
type LODPixelSample struct {
	ScreenSize float64 `json:"screenSize"`
	Pixels     int     `json:"pixels"`
}

// LODGenLevel pairs one LOD level's report with its captured drawable parts and, for drawables whose skin the level binds fewer joints of (ApplyBoneLOD), the skin it draws them with.
type LODGenLevel struct {
	Report LODGenLevelReport
	Parts  LODParts
	Skins  map[*scenemodel.Drawable]*scenemodel.Skin
}

// LODGenChain holds the complete calibrated LOD chain produced by BuildLODChain.
type LODGenChain struct {
	Preset               string        `json:"preset,omitempty"`
	BoundingSphereRadius float64       `json:"boundingSphereRadius"`
	BoundingDiagonal     float64       `json:"boundingDiagonal"`
	Levels               []LODGenLevel `json:"-"`
	// Card, when set, is a far level after Levels drawn as a billboard card; its report is the last of Reports.
	Card    *LODGenCard         `json:"-"`
	Reports []LODGenLevelReport `json:"levels"`
}

// LODGenCard is the far level of a LOD chain drawn as a billboard card, such as BuildBillboardMesh builds: the drawable of the card's own scene, in world space, with its own textured alpha-cutout material.
type LODGenCard struct {
	Report   LODGenLevelReport
	Drawable *scenemodel.Drawable
}

// AppendCard makes card, drawn in mode, the far level of c, drawn below screenSize, which must lie below the screen size of c's coarsest level.
func (c *LODGenChain) AppendCard(card *scenemodel.Drawable, mode string, screenSize float64) error {
	if c.Card != nil {
		return fmt.Errorf("lodgen: chain already has a far card")
	}
	if card == nil || len(card.Parts) == 0 {
		return fmt.Errorf("lodgen: far card has no geometry")
	}
	n := len(c.Levels)
	if n == 0 {
		return fmt.Errorf("lodgen: empty LOD chain")
	}
	if last := c.Levels[n-1].Report.ScreenSize; math.IsNaN(screenSize) || screenSize <= 0 || screenSize >= last {
		return fmt.Errorf("far card screen size %g must be above 0 and below LOD%d's %g", screenSize, n-1, last)
	}
	rep := LODGenLevelReport{Level: n, ScreenSize: screenSize, Billboard: mode}
	for _, p := range card.Parts {
		rep.Vertices += len(p.Mesh.Positions)
		if len(p.Mesh.Indices) > 0 {
			rep.Triangles += len(p.Mesh.Indices) / 3
		} else {
			rep.Triangles += len(p.Mesh.Positions) / 3
		}
	}
	if base := c.Levels[0].Report.Triangles; base > 0 {
		rep.Ratio = RoundTo(float64(rep.Triangles)/float64(base), 6)
	}
	c.Card = &LODGenCard{Report: rep, Drawable: card}
	c.Reports = append(c.Reports, rep)
	return nil
}

// swapLODSkins gives each drawable of skins its skin there and returns the function that gives the drawables their own skins back.
func SwapLODSkins(skins map[*scenemodel.Drawable]*scenemodel.Skin) func() {
	saved := make(map[*scenemodel.Drawable]*scenemodel.Skin, len(skins))
	for d, s := range skins {
		saved[d], d.Skin = d.Skin, s
	}
	return func() {
		for d, s := range saved {
			d.Skin = s
		}
	}
}

// boundingSphereMetrics computes the AABB-centered bounding sphere radius and AABB diagonal
// of tris in world space.
func BoundingSphereMetrics(tris [][3][3]float64) (radius, diag float64) {
	if len(tris) == 0 {
		return 0, 0
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		for _, p := range t {
			for a := range 3 {
				lo[a] = math.Min(lo[a], p[a])
				hi[a] = math.Max(hi[a], p[a])
			}
		}
	}
	diag = scenecore4.Vec3Len(scenecore3.Sub3(hi, lo))
	center := [3]float64{
		0.5 * (lo[0] + hi[0]),
		0.5 * (lo[1] + hi[1]),
		0.5 * (lo[2] + hi[2]),
	}
	var maxR2 float64
	for _, t := range tris {
		for _, p := range t {
			d := scenecore3.Sub3(p, center)
			if r2 := scenecore3.Dot3(d, d); r2 > maxR2 {
				maxR2 = r2
			}
		}
	}
	return math.Sqrt(maxR2), diag
}

// assignLODScreenSizes computes Unreal/Unity screen-height transition thresholds in (0, 1]
// from bounding sphere radius and geometric error tolerance, guaranteed strictly monotonically decreasing.
func AssignLODScreenSizes(reports []LODGenLevelReport, radius, pixelTol, refHeight float64) {
	if len(reports) == 0 {
		return
	}
	reports[0].ScreenSize = 1.0
	for i := 1; i < len(reports); i++ {
		// Area-proportional upper bound from triangle ratio so planar meshes with zero
		// geometric error still receive sensible, well-spaced transition thresholds.
		s := math.Sqrt(reports[i].Ratio)
		if s > 0.95 {
			s = 0.95
		}
		if s < 0.01 {
			s = 0.01
		}
		if radius > 0 && reports[i].MaxError > 0 {
			// Projected screen-height fraction at which maxError equals pixelTol pixels:
			//   e_px = (maxError / (2*R)) * screenSize * refHeight <= pixelTol
			//   => screenSize <= (2 * R * pixelTol) / (maxError * refHeight)
			sErr := (2.0 * radius * pixelTol) / (reports[i].MaxError * refHeight)
			if sErr < s {
				s = sErr
			}
		}
		s = RoundTo(s, 4)

		prev := reports[i-1].ScreenSize
		if s >= prev {
			s = RoundTo(prev*0.75, 4)
			if s >= prev {
				s = prev * 0.5
			}
		}
		if s <= 0 {
			s = prev * 0.5
		}
		reports[i].ScreenSize = s
	}
}

func RoundTo(v float64, decimals int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	pow := math.Pow10(decimals)
	return math.Round(v*pow) / pow
}
