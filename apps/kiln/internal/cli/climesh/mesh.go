package climesh

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebodyshapes"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type MeshResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	// Sidecars are the files an .obj output references, written beside it: its material library and base colour maps.
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	scenemesh.MeshProcessReport
	LODManifest string                   `json:"lodManifest,omitempty"`
	LODs        []clicore.LodLevelResult `json:"lods,omitempty"`
	// LODNodes are the nodes of a .glb LOD chain that hold coarser levels, as MSFT_lod alternates.
	LODNodes []scenelod.GLBLODChain                `json:"lodNodes,omitempty"`
	Bounds   *scenecore4.Box                       `json:"bounds,omitempty"`
	Topology map[string]scenetopology.TopologyInfo `json:"topology,omitempty"`
	// ImportSidecar is the NSGo Game import sidecar written beside a .glb LOD chain.
	ImportSidecar string                   `json:"importSidecar,omitempty"`
	Collision     *clicore.CollisionReport `json:"collision,omitempty"`
	Textures      *TextureReport           `json:"textures,omitempty"`
	// Shapes are the morph targets -add-shape and -add-shapes added.
	Shapes []scenecore3.AddedShape `json:"shapes,omitempty"`
	// Face is where -add-shapes found the face it generated its shapes on.
	Face *sceneface.FaceLandmarks `json:"face,omitempty"`
	// BodyShapes is the -add-shapes body sliders' humanoid bones and the bone offsets their length sliders need.
	BodyShapes *scenebodyshapes.BodyShapesReport `json:"bodyShapes,omitempty"`
	// FaceParts is where -face-parts placed the concept's face and what it replaced.
	FaceParts *sceneface.FacePartsReport `json:"faceParts,omitempty"`
	// HairParts is what -hair-parts built in place of the model's hair.
	HairParts *sceneproject.HairPartsReport `json:"hairParts,omitempty"`
	// Deviation is how far -decimate or -target-tris moved the surface.
	Deviation *scenemesh.Deviation `json:"deviation,omitempty"`
	// Report is the -report-out sheet.
	Report string `json:"report,omitempty"`
	// Toon is what -toon split the model into and did to it.
	Toon *scenefbx.ToonReport `json:"toon,omitempty"`
}

// shapeFlag is the repeatable -add-shape name=file flag, in the order given.
type ShapeFlag []shapeSource

type shapeSource struct {
	Name, Path string `json:"-" yaml:"-" xml:"-"`
}

func (f *ShapeFlag) String() string {
	if f == nil {
		return ""
	}
	parts := make([]string, len(*f))
	for i, s := range *f {
		parts[i] = s.Name + "=" + s.Path
	}
	return strings.Join(parts, " ")
}

func (f *ShapeFlag) Set(v string) error {
	name, path, ok := strings.Cut(v, "=")
	name, path = strings.TrimSpace(name), strings.TrimSpace(path)
	if !ok || name == "" || path == "" {
		return fmt.Errorf("want name=file, got %q", v)
	}
	if !shapeNameRE.MatchString(name) {
		return fmt.Errorf("a shape's name is made of letters, digits, _, . and -, got %q", name)
	}
	for _, s := range *f {
		if s.Name == name {
			return fmt.Errorf("shape %q is given twice", name)
		}
	}
	*f = append(*f, shapeSource{name, path})
	return nil
}

var shapeNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// meshSceneObjectKinds are the scenemodel.ExportReport.Skipped kinds that name scene objects rather than data of a mesh. kiln mesh writes the visible meshes only, in every output format, so leaving these out is not reported.
var MeshSceneObjectKinds = map[string]bool{
	"camera":           true,
	"light":            true,
	"terrain":          true,
	"decal":            true,
	"fog_volume":       true,
	"particles3d":      true,
	"reflection_probe": true,
	"light_probe_grid": true,
}

// meshSkipFix is the fix for each remaining Skipped kind that has one; kinds without a remedy in kiln, such as a custom shader or a lightmap, get none.
var MeshSkipFix = map[string]string{
	"ktx2_texture":     "convert the texture to PNG or JPEG, which the .glb output embeds",
	"lod":              "the output keeps LOD 0 only; write a LOD chain with -lods",
	"animation_events": "animate a node or morph weight in the clip; glTF keeps events only on an animation with channels",
}

// LoadMeshInput loads the scene or model file kiln mesh works on, a model through a wrapper scene beside it. The coarser levels of a LOD chain are in the Part.LODs of their finest one; the meshes below a level, such as the face decals of a coarser body, which NSGo Game loads as drawables of that level alone, are left out, as a mesh tool works on the finest level. LoadLODInput keeps them.
func LoadMeshInput(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	return FinestLevels(loadMeshInput(path, scenecore2.LoadOptions{}))
}

// FinestLevels returns sc without the drawables that are drawn at a coarser level of a LOD chain only (Drawable.LODLevel).
func FinestLevels(sc *sceneclothedit1.Scene, ds []diag.Diagnostic, err error) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	if sc != nil && sc.Built != nil {
		sc.Built.Drawables = slices.DeleteFunc(sc.Built.Drawables, func(d *scenemodel.Drawable) bool { return d.LODLevel() > 0 })
	}
	return sc, ds, err
}

// LoadMeshInputVariants is LoadMeshInput keeping the model's KHR_materials_variants on its built parts, for a command that writes the result as a .glb.
func LoadMeshInputVariants(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	return FinestLevels(loadMeshInput(path, scenecore2.LoadOptions{MaterialVariants: true}))
}

// LoadMeshInputPacked is LoadMeshInput leaving the model's pictures as they lie in its file, for a command that only passes them on.
func LoadMeshInputPacked(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	return FinestLevels(loadMeshInput(path, scenecore2.LoadOptions{PackedImages: true}))
}

func loadMeshInput(path string, o scenecore2.LoadOptions) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	if !clicore.IsMeshModel(path) {
		return sceneclothedit1.Load(path, o)
	}
	absModel, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	if _, err := os.Stat(absModel); err != nil {
		return nil, nil, err
	}
	mDir := filepath.Dir(absModel)
	mStem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel)))
	fsys, name, err := ModelDirFS(absModel)
	if err != nil {
		return nil, nil, err
	}
	o.FS = fsys
	wrapper := filepath.Join(mDir, "_kiln_mesh_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, name), o)
	sc.MatteWithoutMaterial()
	return sc, scenecore4.WrappedModelDiagnostics(wrapper, path, ds), err
}

func ParseAxisValue(flagName, s string) (string, float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return "", 0, clicore.Usagef("%s expects axis:value (e.g. y:45), got %q", flagName, s)
	}
	ax := strings.ToLower(strings.TrimSpace(parts[0]))
	if ax != "x" && ax != "y" && ax != "z" {
		return "", 0, clicore.Usagef("%s axis must be x, y or z, got %q", flagName, parts[0])
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return "", 0, clicore.Usagef("%s value must be finite, got %q", flagName, parts[1])
	}
	return ax, v, nil
}

func ParseMeshModifierFlags(
	fs *flag.FlagSet,
	weldDist float64,
	latticePath string,
	castStr string,
	waveStr string,
	waveAxisStr string,
	shearStr string,
	stretchStr string,
	displaceStr string,
	shrinkwrapTarget string,
	shrinkwrapOffset float64,
	solidifyThickness float64,
	solidifyOffset float64,
	arrayCount int,
	arrayOffsetStr string,
	arrayRadialStr string,
	edgeSplitDeg float64,
	weightedNormal bool,
	weightedNormalMode string,
) (scenemesh.MeshModifiersOptions, error) {
	var opts scenemesh.MeshModifiersOptions
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

	if set["weld"] || weldDist != 0 {
		if math.IsNaN(weldDist) || math.IsInf(weldDist, 0) || weldDist <= 0 {
			return opts, clicore.Usagef("-weld distance must be positive and finite, got %v", weldDist)
		}
		opts.WeldDistance = weldDist
	}

	if latticePath = strings.TrimSpace(latticePath); latticePath != "" {
		opts.LatticePath = latticePath
	}

	if strings.TrimSpace(castStr) != "" {
		shape, factor, radius, err := parseCastFlag(castStr)
		if err != nil {
			return opts, err
		}
		opts.CastShape = shape
		opts.CastFactor = factor
		opts.CastRadius = radius
	}

	waveAxis := scenemesh.WaveAxis(strings.ToLower(strings.TrimSpace(waveAxisStr)))
	switch waveAxis {
	case scenemesh.WaveAxisRadial, scenemesh.WaveAxisX, scenemesh.WaveAxisY, scenemesh.WaveAxisZ:
	default:
		return opts, clicore.Usagef("-wave-axis must be radial, x, y or z, got %q", waveAxisStr)
	}
	if set["wave-axis"] && strings.TrimSpace(waveStr) == "" {
		return opts, clicore.Usagef("-wave-axis needs -wave")
	}
	if strings.TrimSpace(waveStr) != "" {
		height, width, speed, speedSet, offset, err := parseWaveFlag(waveStr)
		if err != nil {
			return opts, err
		}
		opts.WaveHeight = height
		opts.WaveWidth = width
		opts.WaveSpeed = speed
		opts.WaveSpeedSet = speedSet
		opts.WaveOffset = offset
		opts.WaveAxis = waveAxis
	}

	if strings.TrimSpace(shearStr) != "" {
		ax, dir, amount, err := parseShearFlag(shearStr)
		if err != nil {
			return opts, err
		}
		opts.ShearAxis = ax
		opts.ShearDir = dir
		opts.ShearAmount = amount
	}

	if strings.TrimSpace(stretchStr) != "" {
		ax, factor, err := parseStretchFlag(stretchStr)
		if err != nil {
			return opts, err
		}
		opts.StretchAxis = ax
		opts.StretchFactor = factor
	}

	if strings.TrimSpace(displaceStr) != "" {
		kind, strength, scale, err := parseDisplaceFlag(displaceStr)
		if err != nil {
			return opts, err
		}
		opts.DisplaceType = kind
		opts.DisplaceStrength = strength
		opts.DisplaceScale = scale
	}

	shrinkwrapTarget = strings.TrimSpace(shrinkwrapTarget)
	if math.IsNaN(shrinkwrapOffset) || math.IsInf(shrinkwrapOffset, 0) {
		return opts, clicore.Usagef("-shrinkwrap-offset must be finite, got %v", shrinkwrapOffset)
	}
	if set["shrinkwrap-offset"] && shrinkwrapTarget == "" {
		return opts, clicore.Usagef("-shrinkwrap-offset needs -shrinkwrap")
	}
	if shrinkwrapTarget != "" {
		opts.ShrinkwrapTarget = shrinkwrapTarget
		opts.ShrinkwrapOffset = shrinkwrapOffset
	}

	if set["solidify"] || solidifyThickness != 0 {
		if math.IsNaN(solidifyThickness) || math.IsInf(solidifyThickness, 0) || solidifyThickness <= 0 {
			return opts, clicore.Usagef("-solidify thickness must be positive and finite, got %v", solidifyThickness)
		}
		opts.SolidifyThickness = solidifyThickness
	}
	if math.IsNaN(solidifyOffset) || math.IsInf(solidifyOffset, 0) || solidifyOffset < -1 || solidifyOffset > 1 {
		return opts, clicore.Usagef("-solidify-offset must be in [-1, 1], got %v", solidifyOffset)
	}
	if set["solidify-offset"] && opts.SolidifyThickness <= 0 {
		return opts, clicore.Usagef("-solidify-offset needs -solidify")
	}
	opts.SolidifyOffset = solidifyOffset

	if set["array"] || arrayCount != 0 {
		if arrayCount < 2 {
			return opts, clicore.Usagef("-array count must be at least 2, got %d", arrayCount)
		}
		opts.ArrayCount = arrayCount
	}
	arrayOffsetStr = strings.TrimSpace(arrayOffsetStr)
	arrayRadialStr = strings.TrimSpace(arrayRadialStr)
	if arrayOffsetStr != "" && arrayRadialStr != "" {
		return opts, clicore.Usagef("-array-offset and -array-radial cannot be used together")
	}
	if (arrayOffsetStr != "" || arrayRadialStr != "") && opts.ArrayCount < 2 {
		return opts, clicore.Usagef("-array-offset and -array-radial need -array")
	}
	if arrayOffsetStr != "" {
		v, err := parseArrayOffsetFlag("-array-offset", arrayOffsetStr)
		if err != nil {
			return opts, err
		}
		opts.ArrayOffset = v
		opts.ArrayOffsetSet = true
	}
	if arrayRadialStr != "" {
		ax, deg, err := ParseAxisValue("-array-radial", arrayRadialStr)
		if err != nil {
			return opts, err
		}
		opts.ArrayRadialAxis = ax
		opts.ArrayRadialDeg = deg
	}

	if set["edge-split"] || edgeSplitDeg != -1 {
		if math.IsNaN(edgeSplitDeg) || math.IsInf(edgeSplitDeg, 0) || edgeSplitDeg < 0 || edgeSplitDeg > 180 {
			return opts, clicore.Usagef("-edge-split angle must be in [0, 180], got %v", edgeSplitDeg)
		}
		opts.EdgeSplit = true
		opts.EdgeSplitAngle = edgeSplitDeg
	}

	mode := scenemesh.WeightedNormalMode(strings.ToLower(strings.TrimSpace(weightedNormalMode)))
	switch mode {
	case scenemesh.WeightedNormalArea, scenemesh.WeightedNormalAngle, scenemesh.WeightedNormalAreaAngle:
	default:
		return opts, clicore.Usagef("-weighted-normal-mode must be area, angle or area-angle, got %q", weightedNormalMode)
	}
	if weightedNormal || set["weighted-normal-mode"] {
		opts.WeightedNormal = true
		opts.WeightedNormalMode = mode
	}

	return opts, nil
}

func parseCastFlag(s string) (scenemesh.CastShape, float64, float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return "", 0, 0, clicore.Usagef("-cast expects shape:factor[:radius] (e.g. sphere:0.8), got %q", s)
	}
	shape := scenemesh.CastShape(strings.ToLower(strings.TrimSpace(parts[0])))
	switch shape {
	case scenemesh.CastSphere, scenemesh.CastCylinder, scenemesh.CastCuboid:
	default:
		return "", 0, 0, clicore.Usagef("-cast shape must be sphere, cylinder or cuboid, got %q", parts[0])
	}
	factor, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || math.IsNaN(factor) || math.IsInf(factor, 0) || factor < -1 || factor > 2 {
		return "", 0, 0, clicore.Usagef("-cast factor must be in [-1, 2], got %q", parts[1])
	}
	var radius float64
	if len(parts) == 3 {
		radius, err = strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
		if err != nil || math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return "", 0, 0, clicore.Usagef("-cast radius must be positive and finite, got %q", parts[2])
		}
	}
	return shape, factor, radius, nil
}

func parseWaveFlag(s string) (height, width, speed float64, speedSet bool, offset float64, err error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 4 {
		return 0, 0, 0, false, 0, clicore.Usagef("-wave expects height:width[:speed[:offset]] (e.g. 0.15:1.0), got %q", s)
	}
	height, err = strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil || math.IsNaN(height) || math.IsInf(height, 0) {
		return 0, 0, 0, false, 0, clicore.Usagef("-wave height must be finite, got %q", parts[0])
	}
	width, err = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return 0, 0, 0, false, 0, clicore.Usagef("-wave width must be positive and finite, got %q", parts[1])
	}
	speed = 1
	if len(parts) >= 3 {
		speed, err = strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
		if err != nil || math.IsNaN(speed) || math.IsInf(speed, 0) {
			return 0, 0, 0, false, 0, clicore.Usagef("-wave speed must be finite, got %q", parts[2])
		}
		speedSet = true
	}
	if len(parts) == 4 {
		offset, err = strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
		if err != nil || math.IsNaN(offset) || math.IsInf(offset, 0) {
			return 0, 0, 0, false, 0, clicore.Usagef("-wave offset must be finite, got %q", parts[3])
		}
	}
	return height, width, speed, speedSet, offset, nil
}

func parseShearFlag(s string) (string, string, float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 3 {
		return "", "", 0, clicore.Usagef("-shear expects axis:dir:amount (e.g. y:x:0.3), got %q", s)
	}
	ax := strings.ToLower(strings.TrimSpace(parts[0]))
	dir := strings.ToLower(strings.TrimSpace(parts[1]))
	if (ax != "x" && ax != "y" && ax != "z") || (dir != "x" && dir != "y" && dir != "z") {
		return "", "", 0, clicore.Usagef("-shear axis and dir must be x, y or z, got %q", s)
	}
	if ax == dir {
		return "", "", 0, clicore.Usagef("-shear axis and dir must differ, got %q", s)
	}
	amount, err := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return "", "", 0, clicore.Usagef("-shear amount must be finite, got %q", parts[2])
	}
	return ax, dir, amount, nil
}

func parseStretchFlag(s string) (string, float64, error) {
	ax, factor, err := ParseAxisValue("-stretch", s)
	if err != nil {
		return "", 0, err
	}
	if factor <= -1 {
		return "", 0, clicore.Usagef("-stretch factor must be greater than -1, got %v", factor)
	}
	return ax, factor, nil
}

func parseDisplaceFlag(s string) (scenemesh.DisplaceKind, float64, float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return "", 0, 0, clicore.Usagef("-displace expects type:strength[:scale] (e.g. fbm:0.05:2), got %q", s)
	}
	kind := scenemesh.DisplaceKind(strings.ToLower(strings.TrimSpace(parts[0])))
	switch kind {
	case scenemesh.DisplaceFBM, scenemesh.DisplaceVoronoi, scenemesh.DisplaceWave:
	default:
		return "", 0, 0, clicore.Usagef("-displace type must be fbm, voronoi or wave, got %q", parts[0])
	}
	strength, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || math.IsNaN(strength) || math.IsInf(strength, 0) {
		return "", 0, 0, clicore.Usagef("-displace strength must be finite, got %q", parts[1])
	}
	scale := 1.0
	if len(parts) == 3 {
		scale, err = strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
		if err != nil || math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return "", 0, 0, clicore.Usagef("-displace scale must be positive and finite, got %q", parts[2])
		}
	}
	return kind, strength, scale, nil
}

func parseArrayOffsetFlag(flagName, s string) (math3d.Vec3, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return math3d.Vec3{}, clicore.Usagef("%s expects x,y,z (e.g. 1,0,0), got %q", flagName, s)
	}
	var vals [3]float32
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return math3d.Vec3{}, clicore.Usagef("%s expects finite numbers, got %q", flagName, s)
		}
		vals[i] = float32(v)
	}
	return math3d.Vec3{X: vals[0], Y: vals[1], Z: vals[2]}, nil
}

// defaultUVSize is the texture size -unwrap-uv pads its charts for unless -uv-size says otherwise.
const DefaultUVSize = scenemesh.DefaultUVSize

const UvSizeUsage = "with -unwrap-uv, scale the UV charts to fill the UV square and keep 8 texels between them for a texture of `texels` per side, a power of two from 64 to 4096, whatever the size of the model"

// checkUVSize refuses a -uv-size that is not a power of two from 64 to 4096, or that is given without -unwrap-uv, which it would not change.
func CheckUVSize(fs *flag.FlagSet, n int, unwrapUV bool) error {
	if n < 64 || n > 4096 || n&(n-1) != 0 {
		return clicore.Usagef("-uv-size must be a power of two from 64 to 4096, got %d", n)
	}
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "uv-size" })
	if set && !unwrapUV {
		return clicore.Usagef("-uv-size needs -unwrap-uv")
	}
	return nil
}

// uvSizeDiagnostic turns the *scene.AtlasTooSmallError of a part whose charts do not fit -uv-size into a mesh-modifier-unsupported error.
func UvSizeDiagnostic(err error, file string) (diag.Diagnostic, bool) {
	ae, ok := errors.AsType[*scenemesh.AtlasTooSmallError](err)
	if !ok {
		return diag.Diagnostic{}, false
	}
	return diag.Diagnostic{
		Severity: diag.Error,
		Code:     diag.CodeMeshModifierUnsupported,
		Stage:    diag.StageMesh,
		File:     file,
		Object:   ae.Object,
		Message:  ae.Error(),
		Fix:      fmt.Sprintf("raise -uv-size to %d or more, or cut the number of charts with -decimate or -target-tris", min(ae.Size*2, 4096)),
	}, true
}

// checkToonFlags refuses the -toon flags outside their range, without -toon, or with an output or a modifier -toon cannot work with: the parts it makes are materials of a .glb, and -repair, -subdivide, -mirror and -unwrap-uv, which run in the same pass, would fill holes at the parts' borders, split or move the UVs its paint follows, or mirror one side's paint onto the other.
func CheckToonFlags(fs *flag.FlagSet, toon bool, format string, face, ring, lines, flat float64, repair bool, subdivide int, mirror string, unwrap bool) error {
	for _, f := range []struct {
		name string
		v    float64
	}{{"-toon-face", face}, {"-toon-ring", ring}, {"-toon-lines", lines}, {"-toon-flat", flat}} {
		if math.IsNaN(f.v) || f.v < 0 || f.v > 1 {
			return clicore.Usagef("%s must be between 0 and 1, got %v", f.name, f.v)
		}
	}
	if !toon {
		var set []string
		fs.Visit(func(f *flag.Flag) {
			if strings.HasPrefix(f.Name, "toon-") {
				set = append(set, "-"+f.Name)
			}
		})
		if len(set) > 0 {
			return clicore.Usagef("%s needs -toon", strings.Join(set, ", "))
		}
		return nil
	}
	if format != "glb" {
		return clicore.Usagef("-toon needs a .glb output, which alone carries the parts' looks")
	}
	switch {
	case repair:
		return clicore.Usagef("-toon cannot run with -repair; repair the model in an earlier kiln mesh pass")
	case subdivide > 0:
		return clicore.Usagef("-toon cannot run with -subdivide; subdivide the model in an earlier kiln mesh pass")
	case mirror != "":
		return clicore.Usagef("-toon cannot run with -mirror; mirror the model in an earlier kiln mesh pass")
	case unwrap:
		return clicore.Usagef("-toon cannot run with -unwrap-uv, which would move the UVs of its painted texture")
	}
	return nil
}

// hairSpringSetup writes the spring setup of data, a model -hair-parts built hair on, fitted over its chains with the hair's colliders, its fringe and side chains stiffer beside the face.
func HairSpringSetup(data []byte, hp *sceneproject.HairPartsReport) ([]byte, error) {
	gd, err := modelfile.Load(data, nil)
	if err != nil {
		return nil, err
	}
	o := animbvh.SpringSetupOptions{FaceLocks: hp.FaceLocks}
	for _, c := range hp.Colliders {
		o.HairColliders = append(o.HairColliders, animbvh.ExplicitCollider{Bone: c.Bone, A: c.A, B: c.B, Radius: c.Radius})
	}
	sb, err := animbvh.SpringSetup(gd, nil, o)
	if err != nil || sb == nil {
		return data, err
	}
	return scenecore4.SetGLBExtension(data, gltf.ExtVRMCSpringBone, sb)
}

// writeHairOverlays writes, beside out, each view's hair drawn over the hair -hair-parts built.
func WriteHairOverlays(out string, hp *sceneproject.HairPartsReport) error {
	stem := strings.TrimSuffix(out, filepath.Ext(out))
	for k, name := range []string{"front", "back"} {
		if hp.Overlays[k] == nil {
			continue
		}
		if err := mediaexr.WritePNG(stem+"-hair-"+name+".png", hp.Overlays[k]); err != nil {
			return err
		}
	}
	return nil
}
