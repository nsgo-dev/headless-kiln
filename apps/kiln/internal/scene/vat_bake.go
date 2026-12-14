package scene

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

const (
	// DefaultVATFPS is the default sampling frame rate for Vertex Animation Texture baking.
	DefaultVATFPS = 30
	// DefaultVATMaxWidth is the default maximum texture width before vertices wrap onto multiple rows per frame.
	DefaultVATMaxWidth = 4096
	// DefaultVATBitDepth is the default PNG bit depth for VAT textures (16-bit NRGBA64).
	DefaultVATBitDepth = 16

	vatPosTextureName  = "pos.png"
	vatNormTextureName = "norm.png"
	vatMeshFileName    = "mesh.glb"
)

// VATBakeOptions configures BakeVAT.
type VATBakeOptions struct {
	// Clip names the embedded glTF animation clip to bake; empty selects the first embedded clip.
	Clip string
	// FPS is the sampling frame rate in frames per second (default DefaultVATFPS = 30).
	FPS int
	// Frames overrides the sampled frame count; 0 derives it from the clip duration and FPS.
	Frames int
	// MaxWidth caps the VAT texture width before wrapping vertices across multiple rows per frame (default DefaultVATMaxWidth = 4096).
	MaxWidth int
	// Delta encodes per-vertex position offsets (posed - rest) instead of absolute posed positions.
	Delta bool
	// BitDepth is the PNG channel bit depth: 16 (default, NRGBA64) or 8 (NRGBA).
	BitDepth int
	// ObjectID optionally restricts baking to a single object and its descendants.
	ObjectID string
}

// VATMetadata is the shader-ready metadata describing a baked Vertex Animation Texture bundle.
type VATMetadata struct {
	Clip         string     `json:"clip"`
	VertexCount  int        `json:"vertexCount"`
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
	PosTexture   string     `json:"posTexture"`
	NormTexture  string     `json:"normTexture"`
	MeshFile     string     `json:"meshFile"`
}

// VATBakeResult holds the baked VAT textures, static rest-pose GLB, and shader metadata.
type VATBakeResult struct {
	Metadata      VATMetadata
	PositionImage image.Image
	NormalImage   image.Image
	StaticMeshGLB []byte
}

type vatPartTarget struct {
	drawable  *scenemodel.Drawable
	partIndex int
	baseVert  int
	vertCount int
}

type vatNodeRest struct {
	node  *scene3d.Node
	local math3d.Transform
}

type vatMorphRest struct {
	drawable *scenemodel.Drawable
	weights  []float32
}

// BakeVAT samples a rigged/skinned and/or morph-animated built scene across frames of an embedded
// glTF animation clip and bakes a game-engine Vertex Animation Texture bundle: a position (or delta)
// texture, a normal texture, a static rest-pose GLB with VAT lookup coordinates in UV2 (TEXCOORD_1)
// and UV0 (TEXCOORD_0) preserved intact, and shader metadata.
func BakeVAT(b *scenemodel.Built, opts VATBakeOptions) (*VATBakeResult, error) {
	if b == nil {
		return nil, errors.New("vat bake: nil built scene")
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
	bitDepth := opts.BitDepth
	if bitDepth == 0 {
		bitDepth = DefaultVATBitDepth
	}
	if bitDepth != 8 && bitDepth != 16 {
		return nil, fmt.Errorf("vat bake: bit-depth must be 8 or 16, got %d", bitDepth)
	}

	var root *scene3d.Node
	if opts.ObjectID != "" {
		root = b.Objects[opts.ObjectID]
		if root == nil {
			return nil, fmt.Errorf("vat bake: unknown object id %q", opts.ObjectID)
		}
	}

	model, anim, clipName, err := findVATClip(b, opts.Clip)
	if err != nil {
		return nil, err
	}

	duration := vatClipDuration(anim)
	times := vatSampleTimes(duration, fps, opts.Frames)
	frameCount := len(times)

	// Collect all visible target mesh parts in deterministic draw order.
	var targets []vatPartTarget
	vertexCount := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !isDescendantOrSelf(d.Node, root) {
			continue
		}
		for pi := range d.Parts {
			n := len(d.Parts[pi].Mesh.Positions)
			if n == 0 {
				continue
			}
			targets = append(targets, vatPartTarget{
				drawable:  d,
				partIndex: pi,
				baseVert:  vertexCount,
				vertCount: n,
			})
			vertexCount += n
		}
	}
	if vertexCount == 0 {
		return nil, errors.New("vat bake: no visible mesh vertices to bake")
	}

	// Compute texture dimensions with optional row wrapping for wide meshes.
	texWidth := vertexCount
	rowsPerFrame := 1
	if vertexCount > maxWidth {
		texWidth = maxWidth
		rowsPerFrame = (vertexCount + maxWidth - 1) / maxWidth
	}
	texHeight := frameCount * rowsPerFrame

	// Snapshot rest transforms and morph weights so we can pose cleanly and restore afterward.
	nodeRests := make([]vatNodeRest, 0, len(model.Nodes))
	for _, n := range model.Nodes {
		if n == nil {
			continue
		}
		nodeRests = append(nodeRests, vatNodeRest{
			node:  n,
			local: n.Local,
		})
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

	// Sample rest-pose world positions and normals for delta mode and static rest-pose GLB export.
	restPositions := make([][3]float64, vertexCount)
	restNormals := make([][3]float64, vertexCount)
	for _, tgt := range targets {
		pos, nrm := sampleVATPartPose(tgt.drawable, tgt.partIndex)
		copy(restPositions[tgt.baseVert:], pos)
		copy(restNormals[tgt.baseVert:], nrm)
	}

	// Sample posed vertex positions and normals across all frames.
	framePositions := make([][][3]float64, frameCount)
	frameNormals := make([][][3]float64, frameCount)
	for fi, tSec := range times {
		restoreRest()
		applyVATClipAt(model, anim, drawablesByNode, float32(tSec))
		fp := make([][3]float64, vertexCount)
		fn := make([][3]float64, vertexCount)
		for _, tgt := range targets {
			pos, nrm := sampleVATPartPose(tgt.drawable, tgt.partIndex)
			copy(fp[tgt.baseVert:], pos)
			copy(fn[tgt.baseVert:], nrm)
		}
		framePositions[fi] = fp
		frameNormals[fi] = fn
	}

	// Restore rest pose before building static mesh output.
	restoreRest()

	// Compute global bounds across all frames (or position deltas in delta mode).
	boundsMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for fi := range frameCount {
		fp := framePositions[fi]
		for vi := range vertexCount {
			v := fp[vi]
			if opts.Delta {
				r := restPositions[vi]
				v = [3]float64{v[0] - r[0], v[1] - r[1], v[2] - r[2]}
			}
			for c := range 3 {
				if v[c] < boundsMin[c] {
					boundsMin[c] = v[c]
				}
				if v[c] > boundsMax[c] {
					boundsMax[c] = v[c]
				}
			}
		}
	}

	// Bake Position and Normal VAT images.
	posImg, normImg := bakeVATImages(
		framePositions,
		frameNormals,
		restPositions,
		boundsMin,
		boundsMax,
		texWidth,
		texHeight,
		rowsPerFrame,
		opts.Delta,
		bitDepth,
	)

	// Build static rest-pose GLB with skinning and animations stripped and VAT lookup coords in UV2.
	staticGLB, err := buildVATStaticGLB(targets, restPositions, restNormals, texWidth, texHeight)
	if err != nil {
		return nil, fmt.Errorf("vat bake: export static mesh: %w", err)
	}

	meta := VATMetadata{
		Clip:         clipName,
		VertexCount:  vertexCount,
		FrameCount:   frameCount,
		FPS:          fps,
		Duration:     duration,
		TexWidth:     texWidth,
		TexHeight:    texHeight,
		RowsPerFrame: rowsPerFrame,
		DeltaMode:    opts.Delta,
		BitDepth:     bitDepth,
		BoundsMin:    boundsMin,
		BoundsMax:    boundsMax,
		PosTexture:   vatPosTextureName,
		NormTexture:  vatNormTextureName,
		MeshFile:     vatMeshFileName,
	}

	return &VATBakeResult{
		Metadata:      meta,
		PositionImage: posImg,
		NormalImage:   normImg,
		StaticMeshGLB: staticGLB,
	}, nil
}

func findVATClip(b *scenemodel.Built, clipName string) (*scenemodel.Model, *gltf.Animation, string, error) {
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	slices.Sort(ids)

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
			if clipName == "" || name == clipName {
				return m, a, name, nil
			}
			available = append(available, name)
		}
	}
	if len(available) == 0 {
		return nil, nil, "", errors.New("vat bake: scene has no embedded glTF animation clips")
	}
	return nil, nil, "", fmt.Errorf("vat bake: embedded glTF animation clip %q not found (available: %s)", clipName, strings.Join(available, ", "))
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
	texWidth, texHeight int,
) ([]byte, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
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
			uv2s := make([]math3d.Vec2, n)
			for v := range n {
				vi := tgt.baseVert + v
				p := restPositions[vi]
				nm := restNormals[vi]
				positions[v] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
				normals[v] = math3d.Vec3{X: float32(nm[0]), Y: float32(nm[1]), Z: float32(nm[2])}

				col := vi % texWidth
				rowOffset := vi / texWidth
				uv2s[v] = math3d.Vec2{
					X: float32((float64(col) + 0.5) / float64(texWidth)),
					Y: float32((float64(rowOffset) + 0.5) / float64(texHeight)),
				}
			}

			// Preserve UV0 (TEXCOORD_0) verbatim when present; otherwise populate zero UV0 so glTF 2.0 writes TEXCOORD_1.
			var uvs []math3d.Vec2
			if len(origMesh.UVs) == n {
				uvs = slices.Clone(origMesh.UVs)
			} else {
				uvs = make([]math3d.Vec2, n)
			}

			mesh := render3d.Mesh{
				Positions: positions,
				Normals:   normals,
				UVs:       uvs,
				UV2s:      uv2s,
				Indices:   slices.Clone(origMesh.Indices),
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
			meshID++
			matID++
			parts = append(parts, part)
		}

		built.Drawables = append(built.Drawables, &scenemodel.Drawable{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		})
	}
	built.Meshes = int(meshID - 1)
	built.Materials = int(matID - 1)

	return EncodeGLBFull(built, nil)
}
