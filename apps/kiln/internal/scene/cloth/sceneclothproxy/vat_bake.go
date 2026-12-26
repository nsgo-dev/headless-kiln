package sceneclothproxy

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultVATFPS is the default sampling frame rate for Vertex Animation Texture baking.
	DefaultVATFPS = 30
	// DefaultVATMaxWidth is the default maximum texture width before vertices wrap onto multiple rows per frame.
	DefaultVATMaxWidth = 4096
	// DefaultVATBitDepth is the default PNG bit depth for VAT textures (16-bit NRGBA64).
	DefaultVATBitDepth = 16

	// VATModeSoft bakes one texel per vertex per frame (skinned, morph or any deforming mesh).
	VATModeSoft = "soft"
	// VATModeRigid bakes one texel per rigid piece per frame: a pivot position and a rotation quaternion.
	VATModeRigid = "rigid"
	// VATModeBones bakes three texels per bone per frame, the rows of its skinning matrix, for a mesh that keeps its joints and weights.
	VATModeBones = "bones"

	// VATFormatPNG8, VATFormatPNG16, VATFormatEXRHalf and VATFormatEXRFloat name the texture encodings BakeVAT writes.
	VATFormatPNG8     = "png8"
	VATFormatPNG16    = "png16"
	VATFormatEXRHalf  = "exr-half"
	VATFormatEXRFloat = "exr-float"

	vatMeshFileName = "mesh.glb"

	// vatLoopTolerance is the largest distance, relative to the bake's bounds diagonal (at least 1), between a clip's first and end poses for the clip to count as a loop.
	vatLoopTolerance = 1e-4
	// vatRigidScaleTolerance is how far a piece's scale may drift from its rest scale before rigid mode refuses it.
	vatRigidScaleTolerance = 1e-3
)

// VATBakeOptions configures BakeVAT.
type VATBakeOptions struct {
	// Mode is VATModeSoft (default), VATModeRigid or VATModeBones.
	Mode string
	// Clip names the embedded glTF animation clip to bake; empty with Clips empty bakes every embedded clip, as Clips listing them all would, or the only one.
	Clip string
	// Clips names several embedded clips to stack by rows into one texture, in order; it excludes Clip.
	Clips []string
	// FPS is the sampling frame rate in frames per second (default DefaultVATFPS = 30).
	FPS int
	// Frames overrides the sampled frame count of every clip; 0 derives it from each clip's duration and FPS.
	Frames int
	// MaxWidth caps the VAT texture width before wrapping vertices (or pieces) across multiple rows per frame (default DefaultVATMaxWidth = 4096).
	MaxWidth int
	// Delta encodes per-vertex position offsets (posed - rest) instead of absolute posed positions (soft mode only).
	Delta bool
	// BitDepth is the PNG channel bit depth: 16 (default, NRGBA64) or 8 (NRGBA). Format, when set, decides it instead. Bones mode takes no bit depth.
	BitDepth int
	// Format is one of the VATFormat names; empty means png16, or png8 when BitDepth is 8, and exr-float in bones mode, which writes EXR only.
	Format string
	// ObjectID optionally restricts baking to a single object and its descendants.
	ObjectID string
	// MergedMesh also writes MergedMeshGLB.
	MergedMesh bool
}

// VATClip is one clip's slice of a VAT texture: frame f of the clip lives at rows StartRow + f*RowsPerFrame onward.
type VATClip struct {
	Name       string  `json:"name"`
	StartRow   int     `json:"startRow"`
	FrameCount int     `json:"frameCount"`
	FPS        float64 `json:"fps"`
	Duration   float64 `json:"duration"`
	// Loop reports that the clip's end pose matches its first frame, so playback can wrap from the last frame to the first.
	Loop bool `json:"loop"`
}

// VATDecode spells out, for the bundle it ships with, how a shader addresses a texel and turns texels back into vertex positions and normals.
type VATDecode struct {
	Mesh     string `json:"mesh"`
	Frame    string `json:"frame"`
	Texel    string `json:"texel"`
	Position string `json:"position"`
	Normal   string `json:"normal"`
	Rotation string `json:"rotation,omitempty"`
	Vertex   string `json:"vertex,omitempty"`
	Bone     string `json:"bone,omitempty"`
}

// VATMetadata is the shader-ready metadata describing a baked Vertex Animation Texture bundle.
type VATMetadata struct {
	Mode         string     `json:"mode"`
	Format       string     `json:"format"`
	Clip         string     `json:"clip"`
	VertexCount  int        `json:"vertexCount"`
	PieceCount   int        `json:"pieceCount,omitempty"`
	BoneCount    int        `json:"boneCount,omitempty"`
	FrameCount   int        `json:"frameCount"`
	FPS          int        `json:"fps"`
	Duration     float64    `json:"duration"`
	TexWidth     int        `json:"texWidth"`
	TexHeight    int        `json:"texHeight"`
	RowsPerFrame int        `json:"rowsPerFrame"`
	DeltaMode    bool       `json:"deltaMode"`
	BitDepth     int        `json:"bitDepth"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
	PosTexture   string     `json:"posTexture,omitempty"`
	NormTexture  string     `json:"normTexture,omitempty"`
	RotTexture   string     `json:"rotTexture,omitempty"`
	BoneTexture  string     `json:"boneTexture,omitempty"`
	MeshFile     string     `json:"meshFile"`
	// Bones names each bone of a bones bundle in texture order, the order JOINTS_0 indexes.
	Bones []string `json:"bones,omitempty"`
	// BoneRange holds the ranges a png16 bones texture is remapped into.
	BoneRange *VATBoneRange `json:"boneRange,omitempty"`
	Clips     []VATClip     `json:"clips"`
	Decode    VATDecode     `json:"decode"`
}

// VATBoneRange is how a png16 bones texture remaps its matrices into 0..1: each texel's rgb is 0.5 + 0.5 * the row's first three entries / Scale, and its alpha the row's translation remapped from TranslationMin..TranslationMax of that row (x for row 0, y for row 1, z for row 2).
type VATBoneRange struct {
	Scale          float64    `json:"scale"`
	TranslationMin [3]float64 `json:"translationMin"`
	TranslationMax [3]float64 `json:"translationMax"`
}

// VATBakeResult holds the baked VAT textures, static rest-pose GLB, and shader metadata.
// PNG formats fill the Image fields and EXR formats the EXR fields; rigid mode leaves the normal texture empty and fills the rotation texture, and bones mode fills only BoneImage or BoneEXR.
// MergedMeshGLB, written with VATBakeOptions.MergedMesh, is the mesh as one primitive, for a renderer whose shaders read no TEXCOORD_1 or skin: in soft mode the rest pose in texel order, so vertex i reads column i % texWidth of row i / texWidth; in rigid mode the rest pose with each vertex's piece in the VATPieceAttribute attribute; in bones mode the bind-space mesh with its joints and weights in the VATJointsAttribute and VATWeightsAttribute attributes. RestBoundsMin and RestBoundsMax bound it, and PoseBoundsMin and PoseBoundsMax bound every vertex in every baked frame, in world space.
type VATBakeResult struct {
	Metadata      VATMetadata
	PositionImage image.Image
	NormalImage   image.Image
	RotationImage image.Image
	BoneImage     image.Image
	PositionEXR   *mediaexr.LinearImage
	NormalEXR     *mediaexr.LinearImage
	RotationEXR   *mediaexr.LinearImage
	BoneEXR       *mediaexr.LinearImage
	StaticMeshGLB []byte
	MergedMeshGLB []byte
	RestBoundsMin [3]float64
	RestBoundsMax [3]float64
	PoseBoundsMin [3]float64
	PoseBoundsMax [3]float64
}

type vatPartTarget struct {
	drawable  *scenemodel.Drawable
	partIndex int
	baseVert  int
	vertCount int
	piece     int
}

type vatNodeRest struct {
	node  *scene3d.Node
	local math3d.Transform
}

type vatMorphRest struct {
	drawable *scenemodel.Drawable
	weights  []float32
}

type vatClipSel struct {
	model    *scenemodel.Model
	anim     *gltf.Animation
	name     string
	duration float64
	times    []float64
}

// vatPiece is one rigid piece: a drawable whose parts all move with its node.
type vatPiece struct {
	drawable *scenemodel.Drawable
	name     string
	restInv  math3d.Mat4
	pivot    [3]float64
}

// BakeVAT samples a rigged/skinned, morph-animated or rigidly animated built scene across frames of one or more embedded
// glTF animation clips and bakes a game-engine Vertex Animation Texture bundle. Soft mode writes a position (or delta)
// texture and a normal texture with one texel per vertex; rigid mode writes a piece position texture and a rotation
// texture with one texel per piece; bones mode writes one texture holding each bone's skinning matrix in three texels.
// All write a static rest-pose GLB with UV0 (TEXCOORD_0) preserved intact and the attributes VATDecode.Mesh describes,
// and shader metadata.
func BakeVAT(b *scenemodel.Built, opts VATBakeOptions) (*VATBakeResult, error) {
	if b == nil {
		return nil, errors.New("vat bake: nil built scene")
	}

	mode := opts.Mode
	if mode == "" {
		mode = VATModeSoft
	}
	if mode != VATModeSoft && mode != VATModeRigid && mode != VATModeBones {
		return nil, fmt.Errorf("vat bake: mode must be %s, %s or %s, got %q", VATModeSoft, VATModeRigid, VATModeBones, opts.Mode)
	}
	if mode != VATModeSoft && opts.Delta {
		return nil, errors.New("vat bake: delta encoding applies to soft mode only")
	}
	fps := opts.FPS
	if fps == 0 {
		fps = DefaultVATFPS
	}
	if fps < 1 || fps > 240 {
		return nil, fmt.Errorf("vat bake: fps must be between 1 and 240, got %d", fps)
	}
	if opts.Frames < 0 {
		return nil, fmt.Errorf("vat bake: frames must be >= 0, got %d", opts.Frames)
	}
	maxWidth := opts.MaxWidth
	if maxWidth == 0 {
		maxWidth = DefaultVATMaxWidth
	}
	if maxWidth < 1 || maxWidth > 16384 {
		return nil, fmt.Errorf("vat bake: max-width must be between 1 and 16384, got %d", maxWidth)
	}
	resolve := resolveVATFormat
	if mode == VATModeBones {
		resolve = resolveVATBonesFormat
	}
	format, bitDepth, err := resolve(opts.Format, opts.BitDepth)
	if err != nil {
		return nil, err
	}

	var root *scene3d.Node
	if opts.ObjectID != "" {
		root = b.Objects[opts.ObjectID]
		if root == nil {
			return nil, fmt.Errorf("vat bake: unknown object id %q", opts.ObjectID)
		}
	}
	// The model it writes has no second UV set of its own: that holds what the shader looks up.
	if err := sceneuvsets.FreeSecond(b, nil); err != nil {
		return nil, fmt.Errorf("vat bake: %w", err)
	}

	clipNames := []string{opts.Clip}
	if len(opts.Clips) > 0 {
		if opts.Clip != "" {
			return nil, errors.New("vat bake: clip and clips are mutually exclusive")
		}
		clipNames = opts.Clips
	} else if all := vatClipNames(b); opts.Clip == "" && len(all) > 1 {
		// Without a clip named, a scene of several clips bakes them all, as clips listing every one would.
		clipNames = all
	}
	clips := make([]vatClipSel, 0, len(clipNames))
	seenClip := map[string]bool{}
	for _, name := range clipNames {
		if len(opts.Clips) > 0 && name == "" {
			return nil, errors.New("vat bake: empty clip name in clips")
		}
		model, anim, resolved, err := findVATClip(b, name)
		if err != nil {
			return nil, err
		}
		if seenClip[resolved] {
			return nil, fmt.Errorf("vat bake: clip %q listed twice", resolved)
		}
		seenClip[resolved] = true
		duration := vatClipDuration(anim)
		clips = append(clips, vatClipSel{
			model:    model,
			anim:     anim,
			name:     resolved,
			duration: duration,
			times:    vatSampleTimes(duration, fps, opts.Frames),
		})
	}

	// Collect all visible target mesh parts in deterministic draw order; in rigid mode each drawable is one piece.
	var targets []vatPartTarget
	var pieces []vatPiece
	pieceOf := map[*scenemodel.Drawable]int{}
	vertexCount := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		for pi := range d.Parts {
			n := len(d.Parts[pi].Mesh.Positions)
			if n == 0 {
				continue
			}
			piece := -1
			if mode == VATModeRigid {
				idx, ok := pieceOf[d]
				if !ok {
					if err := checkVATRigidDrawable(d); err != nil {
						return nil, err
					}
					idx = len(pieces)
					pieceOf[d] = idx
					pieces = append(pieces, vatPiece{drawable: d, name: vatDrawableName(d, idx)})
				}
				piece = idx
			}
			if mode == VATModeBones && len(d.MorphWeights()) > 0 {
				return nil, fmt.Errorf("vat bake: bones mode: %q has morph targets; bake it with soft mode", vatDrawableName(d, 0))
			}
			targets = append(targets, vatPartTarget{
				drawable:  d,
				partIndex: pi,
				baseVert:  vertexCount,
				vertCount: n,
				piece:     piece,
			})
			vertexCount += n
		}
	}
	if vertexCount == 0 {
		return nil, errors.New("vat bake: no visible mesh vertices to bake")
	}

	// Compute texture dimensions with optional row wrapping for wide meshes (or many pieces or bones).
	columns := vertexCount
	if mode == VATModeRigid {
		columns = len(pieces)
	}
	texWidth := columns
	rowsPerFrame := 1
	if columns > maxWidth {
		texWidth = maxWidth
		rowsPerFrame = (columns + maxWidth - 1) / maxWidth
	}
	// The scene is still in its rest pose here, which the bone table reads.
	var bones *vatBoneTable
	if mode == VATModeBones {
		if bones, err = newVATBoneTable(targets, vertexCount); err != nil {
			return nil, err
		}
		if texWidth, rowsPerFrame, err = vatBonesLayout(len(bones.bones), maxWidth); err != nil {
			return nil, err
		}
	}
	frameCount := 0
	for _, c := range clips {
		frameCount += len(c.times)
	}
	texHeight := frameCount * rowsPerFrame

	// Snapshot rest transforms and morph weights so we can pose cleanly and restore afterward.
	var nodeRests []vatNodeRest
	seenNode := map[*scene3d.Node]bool{}
	for _, c := range clips {
		for _, n := range c.model.Nodes {
			if n == nil || seenNode[n] {
				continue
			}
			seenNode[n] = true
			nodeRests = append(nodeRests, vatNodeRest{node: n, local: n.Local})
		}
	}
	morphRests := make([]vatMorphRest, 0, len(b.Drawables))
	drawablesByNode := make(map[*scene3d.Node][]*scenemodel.Drawable, len(b.Drawables))
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil {
			drawablesByNode[d.Node] = append(drawablesByNode[d.Node], d)
		}
		if w := d.MorphWeights(); len(w) > 0 {
			morphRests = append(morphRests, vatMorphRest{
				drawable: d,
				weights:  slices.Clone(w),
			})
		}
	}

	restoreRest := func() {
		for _, nr := range nodeRests {
			nr.node.SetLocal(nr.local)
		}
		for _, mr := range morphRests {
			_ = mr.drawable.SetMorphWeights(mr.weights)
		}
	}
	defer restoreRest()
	poseAt := func(c vatClipSel, t float64) {
		restoreRest()
		applyVATClipAt(c.model, c.anim, drawablesByNode, float32(t))
	}

	// Sample rest-pose world positions and normals for delta mode, rigid pivots and static rest-pose GLB export.
	restPositions := make([][3]float64, vertexCount)
	restNormals := make([][3]float64, vertexCount)
	for _, tgt := range targets {
		pos, nrm := sampleVATPartPose(tgt.drawable, tgt.partIndex)
		copy(restPositions[tgt.baseVert:], pos)
		copy(restNormals[tgt.baseVert:], nrm)
	}

	var res *VATBakeResult
	var vatClips []VATClip
	switch mode {
	case VATModeRigid:
		res, vatClips, err = bakeVATRigid(clips, pieces, targets, restPositions, poseAt, fps, opts.Frames > 0, texWidth, texHeight, rowsPerFrame, format, bitDepth)
	case VATModeBones:
		res, vatClips = bakeVATBones(clips, bones, targets, vertexCount, poseAt, fps, opts.Frames > 0, texWidth, texHeight, rowsPerFrame, format)
	default:
		res, vatClips = bakeVATSoft(clips, targets, vertexCount, restPositions, poseAt, fps, opts.Frames > 0, texWidth, texHeight, rowsPerFrame, opts.Delta, format, bitDepth)
	}
	if err != nil {
		return nil, err
	}

	// Restore rest pose before building static mesh output.
	restoreRest()

	// Build static rest-pose GLB with skinning and animations stripped and VAT lookup attributes; bones mode keeps its bind-space mesh and skin attributes instead.
	var uv2, uv3 func(vi int, tgt vatPartTarget) math3d.Vec2
	var skin *vatStaticSkin
	meshPositions, meshNormals := restPositions, restNormals
	switch mode {
	case VATModeRigid:
		uv2 = func(_ int, tgt vatPartTarget) math3d.Vec2 {
			return math3d.Vec2{X: float32(tgt.piece), Y: float32(pieces[tgt.piece].pivot[0])}
		}
		uv3 = func(_ int, tgt vatPartTarget) math3d.Vec2 {
			return math3d.Vec2{X: float32(pieces[tgt.piece].pivot[1]), Y: float32(pieces[tgt.piece].pivot[2])}
		}
	case VATModeBones:
		skin = bones.staticSkin()
		meshPositions, meshNormals = bones.bindPos, bones.bindNrm
	default:
		uv2 = func(vi int, _ vatPartTarget) math3d.Vec2 {
			return math3d.Vec2{
				X: float32((float64(vi%texWidth) + 0.5) / float64(texWidth)),
				Y: float32((float64(vi/texWidth) + 0.5) / float64(texHeight)),
			}
		}
	}
	staticGLB, err := buildVATStaticGLB(targets, meshPositions, meshNormals, uv2, uv3, skin)
	if err != nil {
		return nil, fmt.Errorf("vat bake: export static mesh: %w", err)
	}

	names := make([]string, len(clips))
	duration := 0.0
	for i, c := range clips {
		names[i] = c.name
		duration += c.duration
	}
	m := &res.Metadata
	m.Mode = mode
	m.Format = format
	m.Clip = strings.Join(names, ",")
	m.VertexCount = vertexCount
	m.FrameCount = frameCount
	m.FPS = fps
	m.Duration = duration
	m.TexWidth = texWidth
	m.TexHeight = texHeight
	m.RowsPerFrame = rowsPerFrame
	m.DeltaMode = opts.Delta
	m.BitDepth = bitDepth
	m.MeshFile = vatMeshFileName
	m.Clips = vatClips
	ext := ".png"
	if strings.HasPrefix(format, "exr") {
		ext = ".exr"
	}
	switch mode {
	case VATModeRigid:
		m.PosTexture = "pos" + ext
		m.PieceCount = len(pieces)
		m.RotTexture = "rot" + ext
	case VATModeBones:
		m.BoneTexture = "bones" + ext
	default:
		m.PosTexture = "pos" + ext
		m.NormTexture = "norm" + ext
	}
	m.Decode = vatDecodeDoc(mode, format, opts.Delta)
	res.StaticMeshGLB = staticGLB
	if opts.MergedMesh {
		var custom map[string]render3d.VertexAttribute
		switch mode {
		case VATModeRigid:
			custom = vatRigidMergedAttributes(targets, pieces)
		case VATModeBones:
			custom = bones.mergedAttributes()
		}
		if res.MergedMeshGLB, res.RestBoundsMin, res.RestBoundsMax, err = buildVATMergedGLB(targets, meshPositions, meshNormals, custom); err != nil {
			return nil, fmt.Errorf("vat bake: export merged mesh: %w", err)
		}
	}
	return res, nil
}

// resolveVATFormat turns the Format and BitDepth options into one format name and its channel bit depth.
func resolveVATFormat(format string, bitDepth int) (string, int, error) {
	if bitDepth != 0 && bitDepth != 8 && bitDepth != 16 {
		return "", 0, fmt.Errorf("vat bake: bit-depth must be 8 or 16, got %d", bitDepth)
	}
	if format == "" {
		if bitDepth == 8 {
			return VATFormatPNG8, 8, nil
		}
		return VATFormatPNG16, 16, nil
	}
	depth := map[string]int{VATFormatPNG8: 8, VATFormatPNG16: 16, VATFormatEXRHalf: 16, VATFormatEXRFloat: 32}[format]
	if depth == 0 {
		return "", 0, fmt.Errorf("vat bake: format must be %s, %s, %s or %s, got %q", VATFormatPNG8, VATFormatPNG16, VATFormatEXRHalf, VATFormatEXRFloat, format)
	}
	if bitDepth != 0 && strings.HasPrefix(format, "png") && bitDepth != depth {
		return "", 0, fmt.Errorf("vat bake: bit-depth %d contradicts format %s", bitDepth, format)
	}
	return format, depth, nil
}

func checkVATRigidDrawable(d *scenemodel.Drawable) error {
	if d.Skin != nil {
		return fmt.Errorf("vat bake: rigid mode: %q is skinned; bake it with soft mode", vatDrawableName(d, 0))
	}
	for pi := range d.Parts {
		if d.Parts[pi].Skin != nil {
			return fmt.Errorf("vat bake: rigid mode: %q is skinned; bake it with soft mode", vatDrawableName(d, 0))
		}
	}
	if len(d.MorphWeights()) > 0 {
		return fmt.Errorf("vat bake: rigid mode: %q has morph targets; bake it with soft mode", vatDrawableName(d, 0))
	}
	return nil
}

func vatDrawableName(d *scenemodel.Drawable, idx int) string {
	if d.Node != nil && d.Node.Name != "" {
		return d.Node.Name
	}
	if d.Object != "" {
		return d.Object
	}
	return fmt.Sprintf("piece%d", idx)
}

// vatLoopEps is the loop tolerance for a bake whose values span boundsMin..boundsMax.
func vatLoopEps(boundsMin, boundsMax [3]float64) float64 {
	dx, dy, dz := boundsMax[0]-boundsMin[0], boundsMax[1]-boundsMin[1], boundsMax[2]-boundsMin[2]
	return vatLoopTolerance * max(1, math.Sqrt(dx*dx+dy*dy+dz*dz))
}

func VatDist(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func vatGrowBounds(bmin, bmax *[3]float64, v [3]float64) {
	for c := range 3 {
		if v[c] < bmin[c] {
			bmin[c] = v[c]
		}
		if v[c] > bmax[c] {
			bmax[c] = v[c]
		}
	}
}

func bakeVATSoft(
	clips []vatClipSel,
	targets []vatPartTarget,
	vertexCount int,
	restPositions [][3]float64,
	poseAt func(vatClipSel, float64),
	fps int,
	explicit bool,
	texWidth, texHeight, rowsPerFrame int,
	delta bool,
	format string,
	bitDepth int,
) (*VATBakeResult, []VATClip) {
	samplePose := func() ([][3]float64, [][3]float64) {
		fp := make([][3]float64, vertexCount)
		fn := make([][3]float64, vertexCount)
		for _, tgt := range targets {
			pos, nrm := sampleVATPartPose(tgt.drawable, tgt.partIndex)
			copy(fp[tgt.baseVert:], pos)
			copy(fn[tgt.baseVert:], nrm)
		}
		return fp, fn
	}

	// Sample posed vertex positions and normals across all frames of every clip, clip after clip.
	var framePositions, frameNormals [][][3]float64
	endPoses := make([][][3]float64, len(clips))
	vatClips := make([]VATClip, len(clips))
	for ci, c := range clips {
		vatClips[ci] = VATClip{Name: c.name, StartRow: len(framePositions) * rowsPerFrame, FrameCount: len(c.times), FPS: vatClipFPS(c, fps, explicit), Duration: c.duration}
		for _, tSec := range c.times {
			poseAt(c, tSec)
			fp, fn := samplePose()
			framePositions = append(framePositions, fp)
			frameNormals = append(frameNormals, fn)
		}
		poseAt(c, c.duration)
		endPoses[ci], _ = samplePose()
	}

	// Compute global bounds across all frames (or position deltas in delta mode).
	boundsMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, fp := range framePositions {
		for vi, v := range fp {
			if delta {
				r := restPositions[vi]
				v = [3]float64{v[0] - r[0], v[1] - r[1], v[2] - r[2]}
			}
			vatGrowBounds(&boundsMin, &boundsMax, v)
		}
	}

	eps := vatLoopEps(boundsMin, boundsMax)
	for ci := range clips {
		first := framePositions[vatClips[ci].StartRow/rowsPerFrame]
		loop := true
		for vi := range vertexCount {
			if VatDist(first[vi], endPoses[ci][vi]) > eps {
				loop = false
				break
			}
		}
		vatClips[ci].Loop = loop
	}

	// The bounds are the posed positions' own, unless they bound deltas.
	poseMin, poseMax := boundsMin, boundsMax
	if delta {
		poseMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		poseMax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, fp := range framePositions {
			for _, v := range fp {
				vatGrowBounds(&poseMin, &poseMax, v)
			}
		}
	}

	res := &VATBakeResult{Metadata: VATMetadata{BoundsMin: boundsMin, BoundsMax: boundsMax}, PoseBoundsMin: poseMin, PoseBoundsMax: poseMax}
	if strings.HasPrefix(format, "png") {
		res.PositionImage, res.NormalImage = bakeVATImages(framePositions, frameNormals, restPositions, boundsMin, boundsMax, texWidth, texHeight, rowsPerFrame, delta, bitDepth)
		return res, vatClips
	}
	pos := newVATGrid(texWidth, texHeight, [4]float64{0, 0, 0, 1})
	nrm := newVATGrid(texWidth, texHeight, [4]float64{0, 1, 0, 1})
	for fi, fp := range framePositions {
		for vi, p := range fp {
			if delta {
				r := restPositions[vi]
				p = [3]float64{p[0] - r[0], p[1] - r[1], p[2] - r[2]}
			}
			n := frameNormals[fi][vi]
			x, y := vi%texWidth, fi*rowsPerFrame+vi/texWidth
			pos.Set(x, y, [4]float64{p[0], p[1], p[2], 1})
			nrm.Set(x, y, [4]float64{n[0], n[1], n[2], 1})
		}
	}
	res.PositionEXR = pos.Linear()
	res.NormalEXR = nrm.Linear()
	return res, vatClips
}

// vatClipFPS is the frame rate a clip's frames play at: the bake's fps, or with an explicit frame count, the rate that spreads those frames from the clip's start to its end.
func vatClipFPS(c vatClipSel, fps int, explicit bool) float64 {
	if explicit && len(c.times) > 1 && c.duration > 0 {
		return float64(len(c.times)-1) / c.duration
	}
	return float64(fps)
}

func bakeVATRigid(
	clips []vatClipSel,
	pieces []vatPiece,
	targets []vatPartTarget,
	restPositions [][3]float64,
	poseAt func(vatClipSel, float64),
	fps int,
	explicit bool,
	texWidth, texHeight, rowsPerFrame int,
	format string,
	bitDepth int,
) (*VATBakeResult, []VATClip, error) {
	// Pivot: the centre of the piece's rest-pose world bounding box.
	firstPart := make([]int, len(pieces))
	for i := range firstPart {
		firstPart[i] = -1
	}
	pmin := make([][3]float64, len(pieces))
	pmax := make([][3]float64, len(pieces))
	for i := range pieces {
		pmin[i] = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		pmax[i] = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	}
	for _, tgt := range targets {
		if firstPart[tgt.piece] < 0 {
			firstPart[tgt.piece] = tgt.partIndex
		}
		for v := range tgt.vertCount {
			vatGrowBounds(&pmin[tgt.piece], &pmax[tgt.piece], restPositions[tgt.baseVert+v])
		}
	}
	for i := range pieces {
		for c := range 3 {
			pieces[i].pivot[c] = 0.5 * (pmin[i][c] + pmax[i][c])
		}
		_, world := pieces[i].drawable.PosedMesh(firstPart[i])
		inv, ok := world.Inverse()
		if !ok {
			return nil, nil, fmt.Errorf("vat bake: rigid mode: %q has a singular rest transform", pieces[i].name)
		}
		pieces[i].restInv = inv
	}

	type pieceFrame struct {
		pos [3]float64
		rot math3d.Quat
	}
	samplePieces := func(clip string, frame int, prev []pieceFrame) ([]pieceFrame, error) {
		out := make([]pieceFrame, len(pieces))
		for i, p := range pieces {
			_, world := p.drawable.PosedMesh(firstPart[i])
			rel := world.Mul(p.restInv)
			_, rot, scale, ok := rel.Decompose()
			if !ok || math.Abs(float64(scale.X)-1) > vatRigidScaleTolerance || math.Abs(float64(scale.Y)-1) > vatRigidScaleTolerance || math.Abs(float64(scale.Z)-1) > vatRigidScaleTolerance {
				return nil, fmt.Errorf("vat bake: rigid mode: %q scales or shears in clip %q at frame %d; bake it with soft mode", p.name, clip, frame)
			}
			rot = rot.Norm()
			// Keep each piece's quaternion on one hemisphere from frame to frame so neighbouring frames interpolate the short way.
			if prev != nil && rot.Dot(prev[i].rot) < 0 || prev == nil && rot.W < 0 {
				rot = math3d.Quat{X: -rot.X, Y: -rot.Y, Z: -rot.Z, W: -rot.W}
			}
			pv := rel.TransformPoint(math3d.Vec3{X: float32(p.pivot[0]), Y: float32(p.pivot[1]), Z: float32(p.pivot[2])})
			out[i] = pieceFrame{pos: [3]float64{float64(pv.X), float64(pv.Y), float64(pv.Z)}, rot: rot}
		}
		return out, nil
	}

	var frames [][]pieceFrame
	ends := make([][]pieceFrame, len(clips))
	vatClips := make([]VATClip, len(clips))
	for ci, c := range clips {
		vatClips[ci] = VATClip{Name: c.name, StartRow: len(frames) * rowsPerFrame, FrameCount: len(c.times), FPS: vatClipFPS(c, fps, explicit), Duration: c.duration}
		var prev []pieceFrame
		for fi, tSec := range c.times {
			poseAt(c, tSec)
			pf, err := samplePieces(c.name, fi, prev)
			if err != nil {
				return nil, nil, err
			}
			frames = append(frames, pf)
			prev = pf
		}
		poseAt(c, c.duration)
		end, err := samplePieces(c.name, len(c.times), nil)
		if err != nil {
			return nil, nil, err
		}
		ends[ci] = end
	}

	boundsMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, pf := range frames {
		for _, f := range pf {
			vatGrowBounds(&boundsMin, &boundsMax, f.pos)
		}
	}

	// A clip loops when every vertex of every piece ends where it started.
	eps := vatLoopEps(boundsMin, boundsMax)
	for ci := range clips {
		first := frames[vatClips[ci].StartRow/rowsPerFrame]
		loop := true
		for _, tgt := range targets {
			a, b := first[tgt.piece], ends[ci][tgt.piece]
			for v := range tgt.vertCount {
				r := restPositions[tgt.baseVert+v]
				if VatDist(vatRigidApply(a.rot, a.pos, pieces[tgt.piece].pivot, r), vatRigidApply(b.rot, b.pos, pieces[tgt.piece].pivot, r)) > eps {
					loop = false
					break
				}
			}
			if !loop {
				break
			}
		}
		vatClips[ci].Loop = loop
	}

	pos := newVATGrid(texWidth, texHeight, [4]float64{0, 0, 0, 1})
	rot := newVATGrid(texWidth, texHeight, [4]float64{0, 0, 0, 1})
	for fi, pf := range frames {
		for pi, f := range pf {
			x, y := pi%texWidth, fi*rowsPerFrame+pi/texWidth
			pos.Set(x, y, [4]float64{f.pos[0], f.pos[1], f.pos[2], 1})
			rot.Set(x, y, [4]float64{float64(f.rot.X), float64(f.rot.Y), float64(f.rot.Z), float64(f.rot.W)})
		}
	}

	// Every vertex of every piece, moved as each frame moves its piece.
	poseMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	poseMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, pf := range frames {
		for _, tgt := range targets {
			f := pf[tgt.piece]
			for v := range tgt.vertCount {
				vatGrowBounds(&poseMin, &poseMax, vatRigidApply(f.rot, f.pos, pieces[tgt.piece].pivot, restPositions[tgt.baseVert+v]))
			}
		}
	}

	res := &VATBakeResult{Metadata: VATMetadata{BoundsMin: boundsMin, BoundsMax: boundsMax}, PoseBoundsMin: poseMin, PoseBoundsMax: poseMax}
	if strings.HasPrefix(format, "png") {
		res.PositionImage = pos.png(bitDepth, func(v [4]float64) [4]float64 {
			n := vatNormalizeBounds([3]float64{v[0], v[1], v[2]}, boundsMin, boundsMax)
			return [4]float64{n[0], n[1], n[2], 1}
		})
		res.RotationImage = rot.png(bitDepth, func(v [4]float64) [4]float64 {
			return [4]float64{vatClamp01(0.5*v[0] + 0.5), vatClamp01(0.5*v[1] + 0.5), vatClamp01(0.5*v[2] + 0.5), vatClamp01(0.5*v[3] + 0.5)}
		})
		return res, vatClips, nil
	}
	res.PositionEXR = pos.Linear()
	res.RotationEXR = rot.Linear()
	return res, vatClips, nil
}

// vatRigidApply moves a rest-pose world point r of a piece with pivot pivot to where rotation q and pivot position pos put it.
func vatRigidApply(q math3d.Quat, pos, pivot, r [3]float64) [3]float64 {
	d := q.RotateVec3(math3d.Vec3{X: float32(r[0] - pivot[0]), Y: float32(r[1] - pivot[1]), Z: float32(r[2] - pivot[2])})
	return [3]float64{pos[0] + float64(d.X), pos[1] + float64(d.Y), pos[2] + float64(d.Z)}
}

// findVATClip returns the clip clipName names, by name or 0-based index in model ID order, or the only one when it is empty, and the clip's name.
func findVATClip(b *scenemodel.Built, clipName string) (*scenemodel.Model, *gltf.Animation, string, error) {
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	type found struct {
		m    *scenemodel.Model
		a    *gltf.Animation
		name string
	}
	var all []found
	var available []string
	for _, id := range ids {
		m := b.Models[id]
		if m == nil || m.Doc == nil {
			continue
		}
		for ai := range m.Doc.Animations {
			a := &m.Doc.Animations[ai]
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("animation%d", ai)
			}
			if clipName != "" && name == clipName {
				return m, a, name, nil
			}
			all = append(all, found{m, a, name})
			available = append(available, name)
		}
	}
	if len(available) == 0 {
		return nil, nil, "", errors.New("vat bake: scene has no embedded glTF animation clips")
	}
	if clipName == "" {
		if len(all) == 1 {
			return all[0].m, all[0].a, all[0].name, nil
		}
		return nil, nil, "", diag.Usagef("vat bake: the scene has %d embedded glTF animation clips (%s); name the one to use with -clip", len(all), strings.Join(available, ", "))
	}
	if i := animclipsel.Find(available, clipName); i >= 0 {
		return all[i].m, all[i].a, all[i].name, nil
	}
	return nil, nil, "", diag.Usagef("vat bake: embedded glTF animation clip %q not found (available: %s)", clipName, strings.Join(available, ", "))
}

// clipError is an error of findVATClip under prefix instead of its own, still a usage error if it was one.
func clipError(prefix string, err error) error {
	msg := prefix + strings.TrimPrefix(err.Error(), "vat bake: ")
	var usage *diag.UsageError
	if errors.As(err, &usage) {
		return diag.Usagef("%s", msg)
	}
	return errors.New(msg)
}

// vatClipNames lists the embedded clips findVATClip resolves, in its order.
func vatClipNames(b *scenemodel.Built) []string {
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var names []string
	for _, id := range ids {
		m := b.Models[id]
		if m == nil || m.Doc == nil {
			continue
		}
		for ai, a := range m.Doc.Animations {
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("animation%d", ai)
			}
			names = append(names, name)
		}
	}
	return names
}

func vatClipDuration(a *gltf.Animation) float64 {
	var end float32
	if a.Duration > 0 && !math.IsNaN(float64(a.Duration)) && !math.IsInf(float64(a.Duration), 0) {
		end = a.Duration
	}
	for ci := range a.Channels {
		for _, t := range a.Channels[ci].Times {
			if !math.IsNaN(float64(t)) && !math.IsInf(float64(t), 0) && t > end {
				end = t
			}
		}
	}
	return float64(end)
}

func vatSampleTimes(duration float64, fps, explicitFrames int) []float64 {
	if explicitFrames > 0 {
		times := make([]float64, explicitFrames)
		if explicitFrames == 1 || duration <= 0 {
			return times
		}
		for fi := range explicitFrames {
			times[fi] = float64(fi) * duration / float64(explicitFrames-1)
		}
		return times
	}
	if duration <= 0 {
		return []float64{0}
	}
	n := max(1, int(math.Round(duration*float64(fps))))
	times := make([]float64, n)
	for fi := range n {
		t := float64(fi) / float64(fps)
		if t > duration {
			t = duration
		}
		times[fi] = t
	}
	return times
}

func applyVATClipAt(m *scenemodel.Model, a *gltf.Animation, drawablesByNode map[*scene3d.Node][]*scenemodel.Drawable, t float32) {
	for ci := range a.Channels {
		ch := &a.Channels[ci]
		if ch.TargetNode < 0 || ch.TargetNode >= len(m.Nodes) || m.Nodes[ch.TargetNode] == nil || len(ch.Times) == 0 {
			continue
		}
		node := m.Nodes[ch.TargetNode]
		s := ch.Sample(t)
		switch ch.Path {
		case gltf.PathTranslation:
			node.SetPosition(s.Translation)
		case gltf.PathRotation:
			node.SetRotation(s.Rotation.Norm())
		case gltf.PathScale:
			node.SetScale(s.Scale)
		case gltf.PathWeights:
			for _, d := range drawablesByNode[node] {
				cur := d.MorphWeights()
				if len(cur) == 0 {
					continue
				}
				w := make([]float32, len(cur))
				copy(w, s.Weights)
				_ = d.SetMorphWeights(w)
			}
		}
	}
}

func sampleVATPartPose(d *scenemodel.Drawable, pi int) (positions [][3]float64, normals [][3]float64) {
	posed, world := d.PosedMesh(pi)
	n := len(posed.Positions)
	positions = make([][3]float64, n)
	for v, p := range posed.Positions {
		wp := world.TransformPoint(p)
		positions[v] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
	}

	normals = make([][3]float64, n)
	if len(posed.Normals) == n {
		nm := vatNormalMatrix(world)
		for v, nrm := range posed.Normals {
			normals[v] = vatTransformNormal(nm, [3]float64{float64(nrm.X), float64(nrm.Y), float64(nrm.Z)})
		}
		return positions, normals
	}

	// Fallback: compute smooth area-weighted vertex normals from posed world triangles.
	return positions, vatComputeVertexNormals(positions, posed.Indices)
}

// vatNormalMatrix returns the inverse-transpose of the upper-left 3x3 of m in row-major order.
// Falls back to the upper-left 3x3 if the matrix is singular.
func vatNormalMatrix(m math3d.Mat4) [9]float64 {
	// math3d.Mat4 is column-major: element (row r, col c) is m[c*4+r].
	a00, a01, a02 := float64(m[0]), float64(m[4]), float64(m[8])
	a10, a11, a12 := float64(m[1]), float64(m[5]), float64(m[9])
	a20, a21, a22 := float64(m[2]), float64(m[6]), float64(m[10])

	c00 := a11*a22 - a12*a21
	c01 := -(a10*a22 - a12*a20)
	c02 := a10*a21 - a11*a20

	c10 := -(a01*a22 - a02*a21)
	c11 := a00*a22 - a02*a20
	c12 := -(a00*a21 - a01*a20)

	c20 := a01*a12 - a02*a11
	c21 := -(a00*a12 - a02*a10)
	c22 := a00*a11 - a01*a10

	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) <= 1e-18 {
		return [9]float64{a00, a01, a02, a10, a11, a12, a20, a21, a22}
	}
	invDet := 1.0 / det
	return [9]float64{
		c00 * invDet, c01 * invDet, c02 * invDet,
		c10 * invDet, c11 * invDet, c12 * invDet,
		c20 * invDet, c21 * invDet, c22 * invDet,
	}
}

func vatTransformNormal(nm [9]float64, n [3]float64) [3]float64 {
	x := nm[0]*n[0] + nm[1]*n[1] + nm[2]*n[2]
	y := nm[3]*n[0] + nm[4]*n[1] + nm[5]*n[2]
	z := nm[6]*n[0] + nm[7]*n[1] + nm[8]*n[2]
	return vatNormalize3([3]float64{x, y, z})
}

func vatNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func vatComputeVertexNormals(positions [][3]float64, indices []uint32) [][3]float64 {
	n := len(positions)
	acc := make([][3]float64, n)
	triCount := n / 3
	indexed := len(indices) >= 3
	if indexed {
		triCount = len(indices) / 3
	}
	for t := range triCount {
		var i0, i1, i2 int
		if indexed {
			i0, i1, i2 = int(indices[3*t]), int(indices[3*t+1]), int(indices[3*t+2])
		} else {
			i0, i1, i2 = 3*t, 3*t+1, 3*t+2
		}
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		p0, p1, p2 := positions[i0], positions[i1], positions[i2]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		cx := e1[1]*e2[2] - e1[2]*e2[1]
		cy := e1[2]*e2[0] - e1[0]*e2[2]
		cz := e1[0]*e2[1] - e1[1]*e2[0]
		for _, idx := range [3]int{i0, i1, i2} {
			acc[idx][0] += cx
			acc[idx][1] += cy
			acc[idx][2] += cz
		}
	}
	out := make([][3]float64, n)
	for i := range n {
		out[i] = vatNormalize3(acc[i])
	}
	return out
}

func vatClamp01(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func vatNormalizeBounds(v, boundsMin, boundsMax [3]float64) [3]float64 {
	var out [3]float64
	for c := range 3 {
		span := boundsMax[c] - boundsMin[c]
		if span <= 1e-12 {
			out[c] = 0
		} else {
			out[c] = vatClamp01((v[c] - boundsMin[c]) / span)
		}
	}
	return out
}

func bakeVATImages(
	framePositions [][][3]float64,
	frameNormals [][][3]float64,
	restPositions [][3]float64,
	boundsMin, boundsMax [3]float64,
	texWidth, texHeight, rowsPerFrame int,
	deltaMode bool,
	bitDepth int,
) (image.Image, image.Image) {
	rect := image.Rect(0, 0, texWidth, texHeight)
	if bitDepth == 8 {
		posImg := image.NewNRGBA(rect)
		normImg := image.NewNRGBA(rect)
		// Fill opaque default pixels for any unused wrapped texels.
		for y := range texHeight {
			for x := range texWidth {
				posImg.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
				normImg.SetNRGBA(x, y, color.NRGBA{R: 128, G: 255, B: 128, A: 255})
			}
		}
		for fi, fp := range framePositions {
			fn := frameNormals[fi]
			rowBase := fi * rowsPerFrame
			for vi, p := range fp {
				if deltaMode {
					r := restPositions[vi]
					p = [3]float64{p[0] - r[0], p[1] - r[1], p[2] - r[2]}
				}
				pn := vatNormalizeBounds(p, boundsMin, boundsMax)
				nn := fn[vi]
				x := vi % texWidth
				y := rowBase + vi/texWidth
				posImg.SetNRGBA(x, y, color.NRGBA{
					R: uint8(math.Round(pn[0] * 255.0)),
					G: uint8(math.Round(pn[1] * 255.0)),
					B: uint8(math.Round(pn[2] * 255.0)),
					A: 255,
				})
				normImg.SetNRGBA(x, y, color.NRGBA{
					R: uint8(math.Round(vatClamp01(0.5*nn[0]+0.5) * 255.0)),
					G: uint8(math.Round(vatClamp01(0.5*nn[1]+0.5) * 255.0)),
					B: uint8(math.Round(vatClamp01(0.5*nn[2]+0.5) * 255.0)),
					A: 255,
				})
			}
		}
		return posImg, normImg
	}

	posImg := image.NewNRGBA64(rect)
	normImg := image.NewNRGBA64(rect)
	for y := range texHeight {
		for x := range texWidth {
			posImg.SetNRGBA64(x, y, color.NRGBA64{R: 0, G: 0, B: 0, A: 65535})
			normImg.SetNRGBA64(x, y, color.NRGBA64{R: 32768, G: 65535, B: 32768, A: 65535})
		}
	}
	for fi, fp := range framePositions {
		fn := frameNormals[fi]
		rowBase := fi * rowsPerFrame
		for vi, p := range fp {
			if deltaMode {
				r := restPositions[vi]
				p = [3]float64{p[0] - r[0], p[1] - r[1], p[2] - r[2]}
			}
			pn := vatNormalizeBounds(p, boundsMin, boundsMax)
			nn := fn[vi]
			x := vi % texWidth
			y := rowBase + vi/texWidth
			posImg.SetNRGBA64(x, y, color.NRGBA64{
				R: uint16(math.Round(pn[0] * 65535.0)),
				G: uint16(math.Round(pn[1] * 65535.0)),
				B: uint16(math.Round(pn[2] * 65535.0)),
				A: 65535,
			})
			normImg.SetNRGBA64(x, y, color.NRGBA64{
				R: uint16(math.Round(vatClamp01(0.5*nn[0]+0.5) * 65535.0)),
				G: uint16(math.Round(vatClamp01(0.5*nn[1]+0.5) * 65535.0)),
				B: uint16(math.Round(vatClamp01(0.5*nn[2]+0.5) * 65535.0)),
				A: 65535,
			})
		}
	}
	return posImg, normImg
}

func buildVATStaticGLB(
	targets []vatPartTarget,
	restPositions [][3]float64,
	restNormals [][3]float64,
	uv2, uv3 func(vi int, tgt vatPartTarget) math3d.Vec2,
	skin *vatStaticSkin,
) ([]byte, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}
	var glbSkin *scenemodel.Skin
	if skin != nil {
		glbSkin = &scenemodel.Skin{Name: "vat_bones", Joints: make([]*scene3d.Node, len(skin.names)), InverseBind: make([]math3d.Mat4, len(skin.names))}
		for i, name := range skin.names {
			j := scene3d.NewNode(name)
			if err := root.AddChild(j); err != nil {
				return nil, err
			}
			glbSkin.Joints[i] = j
			glbSkin.InverseBind[i] = math3d.Mat4Identity()
		}
	}

	// Group target parts by their source drawable while preserving deterministic order.
	drawableIdx := make(map[*scenemodel.Drawable]int)
	var groupedDrawables []*scenemodel.Drawable
	var groupedParts [][]vatPartTarget
	for _, tgt := range targets {
		idx, ok := drawableIdx[tgt.drawable]
		if !ok {
			idx = len(groupedDrawables)
			drawableIdx[tgt.drawable] = idx
			groupedDrawables = append(groupedDrawables, tgt.drawable)
			groupedParts = append(groupedParts, nil)
		}
		groupedParts[idx] = append(groupedParts[idx], tgt)
	}

	usedNames := map[string]int{}
	var meshID uint32 = 1
	var matID uint32 = 1
	for di, srcD := range groupedDrawables {
		baseName := srcD.Node.Name
		if baseName == "" {
			baseName = srcD.Object
		}
		if baseName == "" {
			baseName = fmt.Sprintf("vat_mesh_%d", di)
		}
		nodeName := baseName
		if c := usedNames[baseName]; c > 0 {
			nodeName = fmt.Sprintf("%s_%d", baseName, c)
		}
		usedNames[baseName]++

		node := scene3d.NewNode(nodeName)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		built.Objects[nodeName] = node

		parts := make([]scenemodel.Part, 0, len(groupedParts[di]))
		for _, tgt := range groupedParts[di] {
			origPart := &srcD.Parts[tgt.partIndex]
			origMesh := &origPart.Mesh
			n := tgt.vertCount

			positions := make([]math3d.Vec3, n)
			normals := make([]math3d.Vec3, n)
			var uv2s, uv3s []math3d.Vec2
			if uv2 != nil {
				uv2s = make([]math3d.Vec2, n)
			}
			if uv3 != nil {
				uv3s = make([]math3d.Vec2, n)
			}
			for v := range n {
				vi := tgt.baseVert + v
				p := restPositions[vi]
				nm := restNormals[vi]
				positions[v] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
				normals[v] = math3d.Vec3{X: float32(nm[0]), Y: float32(nm[1]), Z: float32(nm[2])}
				if uv2 != nil {
					uv2s[v] = uv2(vi, tgt)
				}
				if uv3 != nil {
					uv3s[v] = uv3(vi, tgt)
				}
			}

			// Preserve UV0 (TEXCOORD_0) verbatim when present; otherwise populate zero UV0 so glTF 2.0 writes TEXCOORD_1.
			var uvs []math3d.Vec2
			if len(origMesh.UVs) == n {
				uvs = slices.Clone(origMesh.UVs)
			} else if uv2 != nil {
				uvs = make([]math3d.Vec2, n)
			}

			mesh := render3d.Mesh{
				Positions: positions,
				Normals:   normals,
				UVs:       uvs,
				UV2s:      uv2s,
				Indices:   slices.Clone(origMesh.Indices),
			}
			if uv3s != nil {
				// TEXCOORD_2, which ExportGLB writes after TEXCOORD_0 and TEXCOORD_1.
				mesh.ExtraUVs = [][]math3d.Vec2{uv3s}
			}
			if len(origMesh.Tangents) == n {
				mesh.Tangents = slices.Clone(origMesh.Tangents)
			}
			if len(origMesh.Colors) == n {
				mesh.Colors = slices.Clone(origMesh.Colors)
			}
			if len(origMesh.LinearColors) == n {
				mesh.LinearColors = slices.Clone(origMesh.LinearColors)
			}

			part := scenemodel.Part{
				Mesh:       mesh,
				MeshID:     meshID,
				MaterialID: matID,
				Material:   origPart.Material,
			}
			if len(origPart.VertexColors) == n {
				part.VertexColors = slices.Clone(origPart.VertexColors)
			}
			if skin != nil {
				part.Skin = &scenemodel.PartSkin{
					Joints:  slices.Clone(skin.joints[tgt.baseVert : tgt.baseVert+n]),
					Weights: slices.Clone(skin.weights[tgt.baseVert : tgt.baseVert+n]),
				}
			}
			meshID++
			matID++
			parts = append(parts, part)
		}

		built.Drawables = append(built.Drawables, &scenemodel.Drawable{
			Node:   node,
			Object: nodeName,
			Skin:   glbSkin,
			Parts:  parts,
		})
	}
	built.Meshes = int(meshID - 1)
	built.Materials = int(matID - 1)

	return sceneexportglb.EncodeGLBFull(built, nil)
}
