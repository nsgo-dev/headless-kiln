package anim

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// PoseBakeOptions configures BakePoseGLB, which evaluates a rigged or animated
// glTF binary (.glb) at a target instant, applies Linear Blend Skinning, morph
// targets, and node hierarchy transforms, and emits a clean static .glb mesh.
type PoseBakeOptions struct {
	// Clip selects the animation clip by name; empty selects the first animation
	// if present (or bakes the rest/bind pose when the document has no animations).
	Clip string
	// Time is the sample time in seconds, clamped to [0, clipDuration].
	Time float64
	// Frame selects a 0-based frame index evaluated at Frame/FPS when >= 0,
	// overriding Time. Set to -1 (default) to disable.
	Frame int
	// FPS is the frame rate used with Frame (default 30).
	FPS float64
	// Ratio selects normalized clip progress in [0, 1] (Ratio * clipDuration)
	// when >= 0, overriding Time and Frame. Set to -1 (default) to disable.
	Ratio float64
	// Ground snaps the baked static mesh minY to y = 0.
	Ground bool
	// CenterXZ translates the baked static mesh horizontally so its XZ bounding
	// box center lies at (0, 0).
	CenterXZ bool
	// RecalcNormals recomputes smooth area-weighted vertex normals from the baked
	// triangle positions instead of transforming the original normals.
	RecalcNormals bool
	// RecalcTangents recomputes vertex tangents for triangle primitives that have
	// normals and UV0 coordinates (default true).
	RecalcTangents bool
}

// DefaultPoseBakeOptions returns the default options for BakePoseGLB.
func DefaultPoseBakeOptions() PoseBakeOptions {
	return PoseBakeOptions{
		Time:           0,
		Frame:          -1,
		FPS:            30,
		Ratio:          -1,
		Ground:         false,
		CenterXZ:       false,
		RecalcTangents: true,
	}
}

// PoseBakeBounds holds the world-space axis-aligned bounding box of a baked pose.
type PoseBakeBounds struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// PoseBakeReport summarizes a static pose bake operation.
type PoseBakeReport struct {
	Clip              string         `json:"clip"`
	ClipDuration      float64        `json:"clipDuration"`
	SampleTime        float64        `json:"sampleTime"`
	VerticesBaked     int            `json:"verticesBaked"`
	TrianglesBaked    int            `json:"trianglesBaked"`
	Primitives        int            `json:"primitives"`
	SkinnedPrimitives int            `json:"skinnedPrimitives"`
	RigidPrimitives   int            `json:"rigidPrimitives"`
	MorphedPrimitives int            `json:"morphedPrimitives"`
	Bounds            PoseBakeBounds `json:"bounds"`
}

const (
	pbakeGLBMagic       = 0x46546C67 // "glTF"
	pbakeGLBChunkJSON   = 0x4E4F534A // "JSON"
	pbakeGLBChunkBIN    = 0x004E4942 // "BIN\0"
	pbakeCompUShort     = 5123
	pbakeCompUInt       = 5125
	pbakeCompFloat      = 5126
	pbakeTargetArray    = 34962
	pbakeTargetElements = 34963
)

type pbakeBakedPrim struct {
	mode       gltf.PrimitiveMode
	material   int
	positions  []math3d.Vec3
	normals    []math3d.Vec3
	tangents   []math3d.Vec4
	texCoords0 []math3d.Vec2
	texCoords1 []math3d.Vec2
	colors0    []math3d.Vec4
	indices    []uint32
}

type pbakeBakedMesh struct {
	name       string
	primitives []pbakeBakedPrim
}

// BakePoseGLB evaluates a rigged or animated binary glTF (.glb) at a target
// timestamp, frame, or normalized clip ratio, applies morph target deltas,
// Linear Blend Skinning, and node hierarchy transforms, and emits a clean
// static .glb with all skins and animations stripped.
func BakePoseGLB(glb []byte, opts PoseBakeOptions) ([]byte, PoseBakeReport, error) {
	if math.IsNaN(opts.Time) || math.IsInf(opts.Time, 0) {
		return nil, PoseBakeReport{}, fmt.Errorf("pose bake: time must be finite, got %v", opts.Time)
	}
	if opts.Ratio >= 0 {
		if math.IsNaN(opts.Ratio) || math.IsInf(opts.Ratio, 0) || opts.Ratio > 1 {
			return nil, PoseBakeReport{}, fmt.Errorf("pose bake: ratio must be in [0, 1], got %v", opts.Ratio)
		}
	}
	fps := opts.FPS
	if fps == 0 {
		fps = 30
	}
	if opts.Frame >= 0 && (math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0) {
		return nil, PoseBakeReport{}, fmt.Errorf("pose bake: fps must be > 0, got %v", opts.FPS)
	}

	rawJSON, rawBIN, err := pbakeUnpackGLB(glb)
	if err != nil {
		return nil, PoseBakeReport{}, err
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, PoseBakeReport{}, fmt.Errorf("pose bake: load glb: %w", err)
	}

	// Select animation clip.
	animIdx := -1
	clipName := strings.TrimSpace(opts.Clip)
	if clipName != "" {
		animIdx = findAnimationIndex(doc, clipName)
		if animIdx < 0 {
			avail := availableClipNames(doc)
			if len(avail) == 0 {
				return nil, PoseBakeReport{}, fmt.Errorf("pose bake: clip %q not found (model has no animations)", clipName)
			}
			return nil, PoseBakeReport{}, fmt.Errorf("pose bake: clip %q not found (available: %s)", clipName, strings.Join(avail, ", "))
		}
	} else if len(doc.Animations) > 0 {
		animIdx = 0
	}

	var clipDuration float64
	var resolvedClip string
	if animIdx >= 0 {
		resolvedClip = doc.Animations[animIdx].Name
		clipDuration = float64(doc.Animations[animIdx].Duration)
		if clipDuration < 0 || math.IsNaN(clipDuration) || math.IsInf(clipDuration, 0) {
			clipDuration = 0
		}
	}

	// Resolve sample time in seconds and clamp to [0, clipDuration].
	sampleTime := opts.Time
	if opts.Ratio >= 0 {
		sampleTime = opts.Ratio * clipDuration
	} else if opts.Frame >= 0 {
		sampleTime = float64(opts.Frame) / fps
	}
	if sampleTime < 0 {
		sampleTime = 0
	}
	if sampleTime > clipDuration {
		sampleTime = clipDuration
	}

	if animIdx >= 0 {
		doc.Animations[animIdx].Apply(doc, float32(sampleTime))
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		return nil, PoseBakeReport{}, fmt.Errorf("pose bake: compute world matrices: %w", err)
	}

	drawNodes := doc.DrawableNodes()
	if len(drawNodes) == 0 {
		for i := range doc.Nodes {
			if doc.Nodes[i].Mesh >= 0 && doc.Nodes[i].Mesh < len(doc.Meshes) {
				drawNodes = append(drawNodes, i)
			}
		}
	}
	if len(drawNodes) == 0 {
		return nil, PoseBakeReport{}, errors.New("pose bake: input GLB contains no mesh nodes")
	}

	var (
		bakedMeshes       []pbakeBakedMesh
		skinnedPrims      int
		rigidPrims        int
		morphedPrims      int
		totalVerts        int
		totalTris         int
		hasBounds         bool
		minB, maxB        [3]float64
		recalcTangentsOpt = opts.RecalcTangents
	)

	for _, nodeIdx := range drawNodes {
		node := &doc.Nodes[nodeIdx]
		if node.Mesh < 0 || node.Mesh >= len(doc.Meshes) {
			continue
		}
		mesh := &doc.Meshes[node.Mesh]

		// Determine active morph weights: node weights override mesh default weights.
		morphWeights := node.Weights
		if len(morphWeights) == 0 {
			morphWeights = mesh.Weights
		}

		// Precompute skin joint matrices if this node references a skin.
		var jointMats []math3d.Mat4
		hasSkin := node.Skin >= 0 && node.Skin < len(doc.Skins)
		if hasSkin {
			skin := &doc.Skins[node.Skin]
			jointMats = make([]math3d.Mat4, len(skin.Joints))
			for j, jNode := range skin.Joints {
				world := math3d.Mat4Identity()
				if jNode >= 0 && jNode < len(doc.Nodes) {
					world = doc.Nodes[jNode].WorldMatrix
				}
				ibm := math3d.Mat4Identity()
				if j < len(skin.InverseBindMatrices) {
					ibm = skin.InverseBindMatrices[j]
				}
				jointMats[j] = world.Mul(ibm)
			}
		}

		meshName := node.Name
		if meshName == "" {
			meshName = mesh.Name
		}
		bm := pbakeBakedMesh{
			name:       meshName,
			primitives: make([]pbakeBakedPrim, 0, len(mesh.Primitives)),
		}

		for pi := range mesh.Primitives {
			prim := &mesh.Primitives[pi]
			nVerts := len(prim.Positions)
			if nVerts == 0 {
				continue
			}

			// Copy bind/local attributes before morph and skinning deformation.
			pos := append([]math3d.Vec3(nil), prim.Positions...)
			var norm []math3d.Vec3
			if len(prim.Normals) == nVerts {
				norm = append([]math3d.Vec3(nil), prim.Normals...)
			}
			var tang []math3d.Vec4
			if len(prim.Tangents) == nVerts {
				tang = append([]math3d.Vec4(nil), prim.Tangents...)
			}

			// Apply morph target deltas in local/bind space.
			primMorphed := false
			for ti, target := range prim.Targets {
				if ti >= len(morphWeights) {
					break
				}
				w := morphWeights[ti]
				if w == 0 {
					continue
				}
				primMorphed = true
				for v := 0; v < nVerts && v < len(target.Positions); v++ {
					pos[v].X += w * target.Positions[v].X
					pos[v].Y += w * target.Positions[v].Y
					pos[v].Z += w * target.Positions[v].Z
				}
				if len(norm) == nVerts {
					for v := 0; v < nVerts && v < len(target.Normals); v++ {
						norm[v].X += w * target.Normals[v].X
						norm[v].Y += w * target.Normals[v].Y
						norm[v].Z += w * target.Normals[v].Z
					}
				}
				if len(tang) == nVerts {
					for v := 0; v < nVerts && v < len(target.Tangents); v++ {
						tang[v].X += w * target.Tangents[v].X
						tang[v].Y += w * target.Tangents[v].Y
						tang[v].Z += w * target.Tangents[v].Z
					}
				}
			}
			if primMorphed {
				morphedPrims++
			}

			// Apply LBS skinning or rigid node world transform.
			isSkinnedPrim := hasSkin &&
				len(prim.Joints) > 0 && len(prim.Weights) > 0 &&
				len(prim.Joints[0]) == nVerts && len(prim.Weights[0]) == nVerts

			outPos := make([]math3d.Vec3, nVerts)
			var outNorm []math3d.Vec3
			if len(norm) == nVerts {
				outNorm = make([]math3d.Vec3, nVerts)
			}
			var outTang []math3d.Vec4
			if len(tang) == nVerts {
				outTang = make([]math3d.Vec4, nVerts)
			}

			if isSkinnedPrim {
				skinnedPrims++
				for v := 0; v < nVerts; v++ {
					skinM := pbakeBlendSkinMatrix(prim.Joints, prim.Weights, v, jointMats)
					outPos[v] = pbakeTransformPoint(skinM, pos[v])
					if outNorm != nil {
						nm := pbakeNormalMat3(skinM)
						outNorm[v] = pbakeNormalizeVec3(pbakeMulMat3Vec3(nm, norm[v]))
					}
					if outTang != nil && !recalcTangentsOpt {
						m3 := skinM.Mat3()
						tv := pbakeNormalizeVec3(pbakeMulMat3Vec3(m3, math3d.Vec3{X: tang[v].X, Y: tang[v].Y, Z: tang[v].Z}))
						outTang[v] = math3d.Vec4{X: tv.X, Y: tv.Y, Z: tv.Z, W: tang[v].W}
					}
				}
			} else {
				rigidPrims++
				worldM := node.WorldMatrix
				nm := pbakeNormalMat3(worldM)
				m3 := worldM.Mat3()
				for v := 0; v < nVerts; v++ {
					outPos[v] = pbakeTransformPoint(worldM, pos[v])
					if outNorm != nil {
						outNorm[v] = pbakeNormalizeVec3(pbakeMulMat3Vec3(nm, norm[v]))
					}
					if outTang != nil && !recalcTangentsOpt {
						tv := pbakeNormalizeVec3(pbakeMulMat3Vec3(m3, math3d.Vec3{X: tang[v].X, Y: tang[v].Y, Z: tang[v].Z}))
						outTang[v] = math3d.Vec4{X: tv.X, Y: tv.Y, Z: tv.Z, W: tang[v].W}
					}
				}
			}

			// Recompute smooth area-weighted normals from baked triangle positions when requested.
			if opts.RecalcNormals && prim.Mode == gltf.ModeTriangles {
				outNorm = pbakComputeSmoothNormals(outPos, prim.Indices)
			}

			// Recompute tangents when requested and the primitive has triangles, normals, and UV0.
			if recalcTangentsOpt && prim.Mode == gltf.ModeTriangles && len(outNorm) == nVerts && len(prim.TexCoords0) == nVerts {
				outTang = pbakeComputeTangents(outPos, outNorm, prim.TexCoords0, prim.Indices)
			}

			// Update overall bounds and counts.
			for _, p := range outPos {
				px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
				if !hasBounds {
					minB = [3]float64{px, py, pz}
					maxB = [3]float64{px, py, pz}
					hasBounds = true
				} else {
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
			}

			totalVerts += nVerts
			totalTris += pbakeCountTriangles(prim.Mode, nVerts, len(prim.Indices))

			bp := pbakeBakedPrim{
				mode:       prim.Mode,
				material:   prim.Material,
				positions:  outPos,
				normals:    outNorm,
				tangents:   outTang,
				texCoords0: prim.TexCoords0,
				texCoords1: prim.TexCoords1,
				colors0:    prim.Colors0,
				indices:    prim.Indices,
			}
			bm.primitives = append(bm.primitives, bp)
		}

		if len(bm.primitives) > 0 {
			bakedMeshes = append(bakedMeshes, bm)
		}
	}

	if len(bakedMeshes) == 0 || !hasBounds {
		return nil, PoseBakeReport{}, errors.New("pose bake: no geometry vertices found to bake")
	}

	// Optional post-bake grounding and XZ centering.
	var offsetX, offsetY, offsetZ float64
	if opts.Ground {
		offsetY = -minB[1]
	}
	if opts.CenterXZ {
		offsetX = -(minB[0] + maxB[0]) * 0.5
		offsetZ = -(minB[2] + maxB[2]) * 0.5
	}
	if offsetX != 0 || offsetY != 0 || offsetZ != 0 {
		ox, oy, oz := float32(offsetX), float32(offsetY), float32(offsetZ)
		hasBounds = false
		for mi := range bakedMeshes {
			for pi := range bakedMeshes[mi].primitives {
				ps := bakedMeshes[mi].primitives[pi].positions
				for vi := range ps {
					ps[vi].X += ox
					ps[vi].Y += oy
					ps[vi].Z += oz
					px, py, pz := float64(ps[vi].X), float64(ps[vi].Y), float64(ps[vi].Z)
					if !hasBounds {
						minB = [3]float64{px, py, pz}
						maxB = [3]float64{px, py, pz}
						hasBounds = true
					} else {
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
				}
			}
		}
	}

	outGLB, err := pbakeEncodeStaticGLB(rawJSON, rawBIN, bakedMeshes)
	if err != nil {
		return nil, PoseBakeReport{}, err
	}

	rep := PoseBakeReport{
		Clip:              resolvedClip,
		ClipDuration:      clipDuration,
		SampleTime:        sampleTime,
		VerticesBaked:     totalVerts,
		TrianglesBaked:    totalTris,
		Primitives:        skinnedPrims + rigidPrims,
		SkinnedPrimitives: skinnedPrims,
		RigidPrimitives:   rigidPrims,
		MorphedPrimitives: morphedPrims,
		Bounds: PoseBakeBounds{
			Min: minB,
			Max: maxB,
		},
	}
	return outGLB, rep, nil
}

func pbakeUnpackGLB(glb []byte) ([]byte, []byte, error) {
	if len(glb) < 20 ||
		binary.LittleEndian.Uint32(glb[0:4]) != pbakeGLBMagic ||
		binary.LittleEndian.Uint32(glb[16:20]) != pbakeGLBChunkJSON {
		return nil, nil, errors.New("pose bake: input is not a valid binary glTF (.glb)")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, nil, errors.New("pose bake: truncated JSON chunk")
	}
	jsonChunk := glb[20 : 20+jLen]
	var binChunk []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != pbakeGLBChunkBIN {
			return nil, nil, errors.New("pose bake: malformed BIN chunk")
		}
		binChunk = rest[8 : 8+bLen]
	}
	return jsonChunk, binChunk, nil
}

func pbakeBlendSkinMatrix(jointSets [][][4]uint16, weightSets [][]math3d.Vec4, v int, jointMats []math3d.Mat4) math3d.Mat4 {
	var acc [16]float64
	var totalW float64
	nSets := len(jointSets)
	if len(weightSets) < nSets {
		nSets = len(weightSets)
	}
	for s := 0; s < nSets; s++ {
		if v >= len(jointSets[s]) || v >= len(weightSets[s]) {
			continue
		}
		js := jointSets[s][v]
		ws := [4]float64{
			float64(weightSets[s][v].X),
			float64(weightSets[s][v].Y),
			float64(weightSets[s][v].Z),
			float64(weightSets[s][v].W),
		}
		for k := 0; k < 4; k++ {
			w := ws[k]
			if w == 0 {
				continue
			}
			jIdx := int(js[k])
			if jIdx < 0 || jIdx >= len(jointMats) {
				continue
			}
			m := jointMats[jIdx]
			for c := 0; c < 16; c++ {
				acc[c] += w * float64(m[c])
			}
			totalW += w
		}
	}
	if totalW <= 1e-12 {
		return math3d.Mat4Identity()
	}
	invW := 1.0
	if math.Abs(totalW-1.0) > 1e-6 {
		invW = 1.0 / totalW
	}
	var out math3d.Mat4
	for c := 0; c < 16; c++ {
		out[c] = float32(acc[c] * invW)
	}
	return out
}

func pbakeTransformPoint(m math3d.Mat4, p math3d.Vec3) math3d.Vec3 {
	x := float64(m[0])*float64(p.X) + float64(m[4])*float64(p.Y) + float64(m[8])*float64(p.Z) + float64(m[12])
	y := float64(m[1])*float64(p.X) + float64(m[5])*float64(p.Y) + float64(m[9])*float64(p.Z) + float64(m[13])
	z := float64(m[2])*float64(p.X) + float64(m[6])*float64(p.Y) + float64(m[10])*float64(p.Z) + float64(m[14])
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func pbakeNormalMat3(m math3d.Mat4) math3d.Mat3 {
	if nm, ok := math3d.NormalMatrix(m); ok {
		return nm
	}
	return m.Mat3()
}

func pbakeMulMat3Vec3(m math3d.Mat3, v math3d.Vec3) math3d.Vec3 {
	x := float64(m[0])*float64(v.X) + float64(m[3])*float64(v.Y) + float64(m[6])*float64(v.Z)
	y := float64(m[1])*float64(v.X) + float64(m[4])*float64(v.Y) + float64(m[7])*float64(v.Z)
	z := float64(m[2])*float64(v.X) + float64(m[5])*float64(v.Y) + float64(m[8])*float64(v.Z)
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func pbakeNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := 1.0 / l
	return math3d.Vec3{
		X: float32(float64(v.X) * inv),
		Y: float32(float64(v.Y) * inv),
		Z: float32(float64(v.Z) * inv),
	}
}

func pbakComputeSmoothNormals(pos []math3d.Vec3, indices []uint32) []math3d.Vec3 {
	n := len(pos)
	acc := make([][3]float64, n)

	indexed := len(indices) > 0
	triCount := n / 3
	if indexed {
		triCount = len(indices) / 3
	}

	for t := 0; t < triCount; t++ {
		var i0, i1, i2 int
		if indexed {
			i0 = int(indices[t*3])
			i1 = int(indices[t*3+1])
			i2 = int(indices[t*3+2])
		} else {
			i0, i1, i2 = t*3, t*3+1, t*3+2
		}
		if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		p0, p1, p2 := pos[i0], pos[i1], pos[i2]
		e1x := float64(p1.X) - float64(p0.X)
		e1y := float64(p1.Y) - float64(p0.Y)
		e1z := float64(p1.Z) - float64(p0.Z)
		e2x := float64(p2.X) - float64(p0.X)
		e2y := float64(p2.Y) - float64(p0.Y)
		e2z := float64(p2.Z) - float64(p0.Z)

		// Unnormalized cross product has magnitude 2 * triangle area, giving area-weighted normals.
		cx := e1y*e2z - e1z*e2y
		cy := e1z*e2x - e1x*e2z
		cz := e1x*e2y - e1y*e2x

		for _, idx := range [3]int{i0, i1, i2} {
			acc[idx][0] += cx
			acc[idx][1] += cy
			acc[idx][2] += cz
		}
	}

	out := make([]math3d.Vec3, n)
	for i := 0; i < n; i++ {
		l := math.Sqrt(acc[i][0]*acc[i][0] + acc[i][1]*acc[i][1] + acc[i][2]*acc[i][2])
		if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
			out[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
			continue
		}
		inv := 1.0 / l
		out[i] = math3d.Vec3{
			X: float32(acc[i][0] * inv),
			Y: float32(acc[i][1] * inv),
			Z: float32(acc[i][2] * inv),
		}
	}
	return out
}

func pbakeComputeTangents(pos, norm []math3d.Vec3, uv []math3d.Vec2, indices []uint32) []math3d.Vec4 {
	n := len(pos)
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	triCount := len(pos) / 3
	indexed := len(indices) > 0
	if indexed {
		triCount = len(indices) / 3
	}

	for t := 0; t < triCount; t++ {
		var i0, i1, i2 int
		if indexed {
			i0 = int(indices[t*3])
			i1 = int(indices[t*3+1])
			i2 = int(indices[t*3+2])
		} else {
			i0, i1, i2 = t*3, t*3+1, t*3+2
		}
		if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		p0, p1, p2 := pos[i0], pos[i1], pos[i2]
		w0, w1, w2 := uv[i0], uv[i1], uv[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(w1.X - w0.X)
		t1 := float64(w1.Y - w0.Y)
		s2 := float64(w2.X - w0.X)
		t2 := float64(w2.Y - w0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sx, sy, sz := (t2*x1-t1*x2)*r, (t2*y1-t1*y2)*r, (t2*z1-t1*z2)*r
		tx, ty, tz := (s1*x2-s2*x1)*r, (s1*y2-s2*y1)*r, (s1*z2-s2*z1)*r

		for _, idx := range [3]int{i0, i1, i2} {
			tan1[idx][0] += sx
			tan1[idx][1] += sy
			tan1[idx][2] += sz
			tan2[idx][0] += tx
			tan2[idx][1] += ty
			tan2[idx][2] += tz
		}
	}

	out := make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nx, ny, nz := float64(norm[i].X), float64(norm[i].Y), float64(norm[i].Z)
		tx, ty, tz := tan1[i][0], tan1[i][1], tan1[i][2]

		// Gram-Schmidt orthogonalize T against N.
		dotNT := nx*tx + ny*ty + nz*tz
		ox, oy, oz := tx-nx*dotNT, ty-ny*dotNT, tz-nz*dotNT
		ol := math.Sqrt(ox*ox + oy*oy + oz*oz)
		if ol <= 1e-12 {
			// Fallback orthogonal tangent for degenerate UVs.
			if math.Abs(nx) < 0.9 {
				ox, oy, oz = 1-nx*nx, -nx*ny, -nx*nz
			} else {
				ox, oy, oz = -ny*nx, 1-ny*ny, -ny*nz
			}
			ol = math.Sqrt(ox*ox + oy*oy + oz*oz)
			if ol <= 1e-12 {
				out[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
				continue
			}
		}
		ox /= ol
		oy /= ol
		oz /= ol

		// Handedness: sign(dot(cross(N, T), B)).
		cx := ny*tz - nz*ty
		cy := nz*tx - nx*tz
		cz := nx*ty - ny*tx
		hand := float32(1)
		if cx*tan2[i][0]+cy*tan2[i][1]+cz*tan2[i][2] < 0 {
			hand = -1
		}
		out[i] = math3d.Vec4{X: float32(ox), Y: float32(oy), Z: float32(oz), W: hand}
	}
	return out
}

func pbakeCountTriangles(mode gltf.PrimitiveMode, nVerts, nIndices int) int {
	count := nVerts
	if nIndices > 0 {
		count = nIndices
	}
	switch mode {
	case gltf.ModeTriangles:
		return count / 3
	case gltf.ModeTriangleStrip, gltf.ModeTriangleFan:
		if count >= 3 {
			return count - 2
		}
		return 0
	default:
		return 0
	}
}

// --- Static GLB encoder (preserving materials, textures, samplers, images) ---

type pbakeSrcDoc struct {
	BufferViews        []pbakeSrcBufferView `json:"bufferViews"`
	Images             []json.RawMessage    `json:"images"`
	Samplers           json.RawMessage      `json:"samplers"`
	Textures           json.RawMessage      `json:"textures"`
	Materials          json.RawMessage      `json:"materials"`
	ExtensionsUsed     []string             `json:"extensionsUsed"`
	ExtensionsRequired []string             `json:"extensionsRequired"`
}

type pbakeSrcBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
}

type pbakeGLTFDoc struct {
	Asset              pbakeGLTFAsset      `json:"asset"`
	ExtensionsUsed     []string            `json:"extensionsUsed,omitempty"`
	ExtensionsRequired []string            `json:"extensionsRequired,omitempty"`
	Scene              int                 `json:"scene"`
	Scenes             []pbakeGLTFScene    `json:"scenes"`
	Nodes              []pbakeGLTFNode     `json:"nodes"`
	Meshes             []pbakeGLTFMesh     `json:"meshes"`
	Materials          json.RawMessage     `json:"materials,omitempty"`
	Textures           json.RawMessage     `json:"textures,omitempty"`
	Samplers           json.RawMessage     `json:"samplers,omitempty"`
	Images             []json.RawMessage   `json:"images,omitempty"`
	Accessors          []pbakeGLTFAccessor `json:"accessors"`
	BufferViews        []pbakeGLTFBufView  `json:"bufferViews"`
	Buffers            []pbakeGLTFBuffer   `json:"buffers"`
}

type pbakeGLTFAsset struct {
	Version   string `json:"version"`
	Generator string `json:"generator"`
}

type pbakeGLTFScene struct {
	Nodes []int `json:"nodes"`
}

type pbakeGLTFNode struct {
	Name string `json:"name,omitempty"`
	Mesh int    `json:"mesh"`
}

type pbakeGLTFMesh struct {
	Name       string          `json:"name,omitempty"`
	Primitives []pbakeGLTFPrim `json:"primitives"`
}

type pbakeGLTFPrim struct {
	Attributes map[string]int `json:"attributes"`
	Indices    *int           `json:"indices,omitempty"`
	Material   *int           `json:"material,omitempty"`
	Mode       *int           `json:"mode,omitempty"`
}

type pbakeGLTFAccessor struct {
	BufferView    int       `json:"bufferView"`
	ComponentType int       `json:"componentType"`
	Count         int       `json:"count"`
	Type          string    `json:"type"`
	Min           []float32 `json:"min,omitempty"`
	Max           []float32 `json:"max,omitempty"`
}

type pbakeGLTFBufView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	Target     int `json:"target,omitempty"`
}

type pbakeGLTFBuffer struct {
	ByteLength int `json:"byteLength"`
}

type pbakeBinBuilder struct {
	buf   []byte
	views []pbakeGLTFBufView
	accs  []pbakeGLTFAccessor
}

func (b *pbakeBinBuilder) appendBytes(data []byte, target int) int {
	for len(b.buf)%4 != 0 {
		b.buf = append(b.buf, 0)
	}
	offset := len(b.buf)
	b.buf = append(b.buf, data...)
	bvIdx := len(b.views)
	b.views = append(b.views, pbakeGLTFBufView{
		Buffer:     0,
		ByteOffset: offset,
		ByteLength: len(data),
		Target:     target,
	})
	return bvIdx
}

func (b *pbakeBinBuilder) addVec3(vs []math3d.Vec3, withMinMax bool) int {
	raw := make([]byte, len(vs)*12)
	var minV, maxV [3]float32
	for i, v := range vs {
		binary.LittleEndian.PutUint32(raw[i*12:], math.Float32bits(v.X))
		binary.LittleEndian.PutUint32(raw[i*12+4:], math.Float32bits(v.Y))
		binary.LittleEndian.PutUint32(raw[i*12+8:], math.Float32bits(v.Z))
		if withMinMax {
			if i == 0 {
				minV = [3]float32{v.X, v.Y, v.Z}
				maxV = [3]float32{v.X, v.Y, v.Z}
			} else {
				if v.X < minV[0] {
					minV[0] = v.X
				}
				if v.Y < minV[1] {
					minV[1] = v.Y
				}
				if v.Z < minV[2] {
					minV[2] = v.Z
				}
				if v.X > maxV[0] {
					maxV[0] = v.X
				}
				if v.Y > maxV[1] {
					maxV[1] = v.Y
				}
				if v.Z > maxV[2] {
					maxV[2] = v.Z
				}
			}
		}
	}
	bv := b.appendBytes(raw, pbakeTargetArray)
	acc := pbakeGLTFAccessor{
		BufferView:    bv,
		ComponentType: pbakeCompFloat,
		Count:         len(vs),
		Type:          "VEC3",
	}
	if withMinMax && len(vs) > 0 {
		acc.Min = []float32{minV[0], minV[1], minV[2]}
		acc.Max = []float32{maxV[0], maxV[1], maxV[2]}
	}
	idx := len(b.accs)
	b.accs = append(b.accs, acc)
	return idx
}

func (b *pbakeBinBuilder) addVec2(vs []math3d.Vec2) int {
	raw := make([]byte, len(vs)*8)
	for i, v := range vs {
		binary.LittleEndian.PutUint32(raw[i*8:], math.Float32bits(v.X))
		binary.LittleEndian.PutUint32(raw[i*8+4:], math.Float32bits(v.Y))
	}
	bv := b.appendBytes(raw, pbakeTargetArray)
	idx := len(b.accs)
	b.accs = append(b.accs, pbakeGLTFAccessor{
		BufferView:    bv,
		ComponentType: pbakeCompFloat,
		Count:         len(vs),
		Type:          "VEC2",
	})
	return idx
}

func (b *pbakeBinBuilder) addVec4(vs []math3d.Vec4) int {
	raw := make([]byte, len(vs)*16)
	for i, v := range vs {
		binary.LittleEndian.PutUint32(raw[i*16:], math.Float32bits(v.X))
		binary.LittleEndian.PutUint32(raw[i*16+4:], math.Float32bits(v.Y))
		binary.LittleEndian.PutUint32(raw[i*16+8:], math.Float32bits(v.Z))
		binary.LittleEndian.PutUint32(raw[i*16+12:], math.Float32bits(v.W))
	}
	bv := b.appendBytes(raw, pbakeTargetArray)
	idx := len(b.accs)
	b.accs = append(b.accs, pbakeGLTFAccessor{
		BufferView:    bv,
		ComponentType: pbakeCompFloat,
		Count:         len(vs),
		Type:          "VEC4",
	})
	return idx
}

func (b *pbakeBinBuilder) addIndices(indices []uint32) int {
	var maxIdx uint32
	for _, idx := range indices {
		if idx > maxIdx {
			maxIdx = idx
		}
	}
	var (
		raw      []byte
		compType int
	)
	if maxIdx <= 65535 {
		compType = pbakeCompUShort
		raw = make([]byte, len(indices)*2)
		for i, idx := range indices {
			binary.LittleEndian.PutUint16(raw[i*2:], uint16(idx))
		}
	} else {
		compType = pbakeCompUInt
		raw = make([]byte, len(indices)*4)
		for i, idx := range indices {
			binary.LittleEndian.PutUint32(raw[i*4:], idx)
		}
	}
	bv := b.appendBytes(raw, pbakeTargetElements)
	idx := len(b.accs)
	b.accs = append(b.accs, pbakeGLTFAccessor{
		BufferView:    bv,
		ComponentType: compType,
		Count:         len(indices),
		Type:          "SCALAR",
	})
	return idx
}

func pbakeEncodeStaticGLB(rawSrcJSON, rawSrcBIN []byte, meshes []pbakeBakedMesh) ([]byte, error) {
	var src pbakeSrcDoc
	if err := json.Unmarshal(rawSrcJSON, &src); err != nil {
		return nil, fmt.Errorf("pose bake: decode source JSON: %w", err)
	}

	bb := &pbakeBinBuilder{}

	// Copy any embedded image bufferViews into the new BIN buffer and remap their indices.
	var outImages []json.RawMessage
	if len(src.Images) > 0 {
		outImages = make([]json.RawMessage, len(src.Images))
		for i, imgRaw := range src.Images {
			var imgObj map[string]json.RawMessage
			if err := json.Unmarshal(imgRaw, &imgObj); err != nil {
				outImages[i] = imgRaw
				continue
			}
			if bvRaw, ok := imgObj["bufferView"]; ok {
				var oldBV int
				if err := json.Unmarshal(bvRaw, &oldBV); err == nil && oldBV >= 0 && oldBV < len(src.BufferViews) {
					bv := src.BufferViews[oldBV]
					end := bv.ByteOffset + bv.ByteLength
					if bv.ByteOffset >= 0 && bv.ByteLength >= 0 && end <= len(rawSrcBIN) {
						newBV := bb.appendBytes(rawSrcBIN[bv.ByteOffset:end], 0)
						newBVRaw, _ := json.Marshal(newBV)
						imgObj["bufferView"] = newBVRaw
						remapped, err := json.Marshal(imgObj)
						if err == nil {
							outImages[i] = remapped
							continue
						}
					}
				}
			}
			outImages[i] = imgRaw
		}
	}

	outNodes := make([]pbakeGLTFNode, 0, len(meshes))
	outMeshes := make([]pbakeGLTFMesh, 0, len(meshes))
	sceneNodes := make([]int, 0, len(meshes))

	for mi, bm := range meshes {
		gMesh := pbakeGLTFMesh{
			Name:       bm.name,
			Primitives: make([]pbakeGLTFPrim, 0, len(bm.primitives)),
		}
		for _, bp := range bm.primitives {
			attrs := make(map[string]int, 6)
			attrs["POSITION"] = bb.addVec3(bp.positions, true)
			if len(bp.normals) == len(bp.positions) {
				attrs["NORMAL"] = bb.addVec3(bp.normals, false)
			}
			if len(bp.tangents) == len(bp.positions) {
				attrs["TANGENT"] = bb.addVec4(bp.tangents)
			}
			if len(bp.texCoords0) == len(bp.positions) {
				attrs["TEXCOORD_0"] = bb.addVec2(bp.texCoords0)
			}
			if len(bp.texCoords1) == len(bp.positions) {
				attrs["TEXCOORD_1"] = bb.addVec2(bp.texCoords1)
			}
			if len(bp.colors0) == len(bp.positions) {
				attrs["COLOR_0"] = bb.addVec4(bp.colors0)
			}

			gp := pbakeGLTFPrim{
				Attributes: attrs,
			}
			if len(bp.indices) > 0 {
				idxAcc := bb.addIndices(bp.indices)
				gp.Indices = &idxAcc
			}
			if bp.material >= 0 {
				mat := bp.material
				gp.Material = &mat
			}
			if bp.mode != gltf.ModeTriangles {
				m := int(bp.mode)
				gp.Mode = &m
			}
			gMesh.Primitives = append(gMesh.Primitives, gp)
		}
		outMeshes = append(outMeshes, gMesh)
		outNodes = append(outNodes, pbakeGLTFNode{
			Name: bm.name,
			Mesh: mi,
		})
		sceneNodes = append(sceneNodes, mi)
	}

	outDoc := pbakeGLTFDoc{
		Asset: pbakeGLTFAsset{
			Version:   "2.0",
			Generator: "kiln pose",
		},
		ExtensionsUsed:     src.ExtensionsUsed,
		ExtensionsRequired: src.ExtensionsRequired,
		Scene:              0,
		Scenes:             []pbakeGLTFScene{{Nodes: sceneNodes}},
		Nodes:              outNodes,
		Meshes:             outMeshes,
		Materials:          src.Materials,
		Textures:           src.Textures,
		Samplers:           src.Samplers,
		Images:             outImages,
		Accessors:          bb.accs,
		BufferViews:        bb.views,
		Buffers:            []pbakeGLTFBuffer{{ByteLength: len(bb.buf)}},
	}

	jsonBytes, err := json.Marshal(outDoc)
	if err != nil {
		return nil, fmt.Errorf("pose bake: marshal glTF JSON: %w", err)
	}
	return packGLBBytes(jsonBytes, bb.buf), nil
}
