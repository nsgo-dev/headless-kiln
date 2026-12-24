package sceneclothproxy

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// vatBoneTexels is how many texels one bone's 3x4 skinning matrix takes in a frame: one per matrix row.
const vatBoneTexels = 3

// vatBone is one column group of a bones-mode texture: a joint of a skin, or the node of a drawable part that no skin moves.
type vatBone struct {
	name string
	// skin and joint name a skin joint; skin is nil for a node bone.
	skin  *scenemodel.Skin
	joint int
	// drawable and part name the part whose draw matrix moves a node bone, and restInv undoes that matrix's rest value.
	drawable *scenemodel.Drawable
	part     int
	restInv  math3d.Mat4
}

// vatBoneTable maps every baked vertex to up to four bones and holds the bind-space mesh that the bones' skinning matrices move into world space.
type vatBoneTable struct {
	bones    []vatBone
	skins    []*scenemodel.Skin
	skinBase map[*scenemodel.Skin]int
	joints   [][4]uint16
	weights  []math3d.Vec4
	bindPos  [][3]float64
	bindNrm  [][3]float64
}

// newVATBoneTable lists the bones of targets in the current (rest) pose: every joint of each skin a skinned part uses, in skin order, then one node bone per drawable with a part no skin moves.
// A skinned part keeps its bind-space vertices and NSGo Game's four influences, renormalized; an unskinned part is written at its rest world position, weighted fully to its node bone.
func newVATBoneTable(targets []vatPartTarget, vertexCount int) (*vatBoneTable, error) {
	bt := &vatBoneTable{
		skinBase: map[*scenemodel.Skin]int{},
		joints:   make([][4]uint16, vertexCount),
		weights:  make([]math3d.Vec4, vertexCount),
		bindPos:  make([][3]float64, vertexCount),
		bindNrm:  make([][3]float64, vertexCount),
	}
	for _, tgt := range targets {
		if s := vatPartSkin(tgt); s != nil {
			if _, ok := bt.skinBase[s]; !ok {
				bt.skinBase[s] = len(bt.bones)
				bt.skins = append(bt.skins, s)
				for j, n := range s.Joints {
					name := fmt.Sprintf("joint%d", len(bt.bones))
					if n != nil && n.Name != "" {
						name = n.Name
					}
					bt.bones = append(bt.bones, vatBone{name: name, skin: s, joint: j})
				}
			}
		}
	}
	nodeBone := map[*scenemodel.Drawable]int{}
	for _, tgt := range targets {
		d := tgt.drawable
		p := &d.Parts[tgt.partIndex]
		s := vatPartSkin(tgt)
		if s == nil {
			b, ok := nodeBone[d]
			if !ok {
				_, world := d.PosedMesh(tgt.partIndex)
				inv, ok := world.Inverse()
				if !ok {
					return nil, fmt.Errorf("vat bake: bones mode: %q has a singular rest transform", vatDrawableName(d, len(nodeBone)))
				}
				b = len(bt.bones)
				nodeBone[d] = b
				bt.bones = append(bt.bones, vatBone{name: vatDrawableName(d, len(nodeBone)-1), drawable: d, part: tgt.partIndex, restInv: inv})
			}
			pos, nrm := sampleVATPartPose(d, tgt.partIndex)
			copy(bt.bindPos[tgt.baseVert:], pos)
			copy(bt.bindNrm[tgt.baseVert:], nrm)
			for v := range tgt.vertCount {
				bt.joints[tgt.baseVert+v] = [4]uint16{uint16(b)}
				bt.weights[tgt.baseVert+v] = math3d.Vec4{X: 1}
			}
			continue
		}
		base := bt.skinBase[s]
		m := &p.Mesh
		for v, pos := range m.Positions {
			vi := tgt.baseVert + v
			bt.bindPos[vi] = [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
			w := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
			ws := [4]float32{w.X, w.Y, w.Z, w.W}
			var js [4]uint16
			for k, j := range p.Skin.Joints[v] {
				if ws[k] == 0 {
					continue
				}
				if int(j) >= len(s.Joints) {
					return nil, fmt.Errorf("vat bake: bones mode: %q vertex %d joint %d is past its skin's %d joints", vatDrawableName(d, 0), v, j, len(s.Joints))
				}
				js[k] = uint16(base + int(j))
			}
			bt.joints[vi], bt.weights[vi] = js, w
		}
		if len(m.Normals) == len(m.Positions) {
			for v, n := range m.Normals {
				bt.bindNrm[tgt.baseVert+v] = vatNormalize3([3]float64{float64(n.X), float64(n.Y), float64(n.Z)})
			}
		} else {
			copy(bt.bindNrm[tgt.baseVert:], vatComputeVertexNormals(bt.bindPos[tgt.baseVert:tgt.baseVert+tgt.vertCount], m.Indices))
		}
	}
	if len(bt.bones) > math.MaxUint16+1 {
		return nil, fmt.Errorf("vat bake: bones mode: %d bones exceed the %d that JOINTS_0 can index", len(bt.bones), math.MaxUint16+1)
	}
	return bt, nil
}

// vatPartSkin returns the skin that moves tgt's vertices as PosedMesh skins them, or nil when the part draws rigidly with its node.
func vatPartSkin(tgt vatPartTarget) *scenemodel.Skin {
	d := tgt.drawable
	p := &d.Parts[tgt.partIndex]
	n := len(p.Mesh.Positions)
	if d.Skin == nil || p.Skin == nil || len(p.Skin.Joints) != n || len(p.Skin.Weights) != n {
		return nil
	}
	return d.Skin
}

// matrices returns every bone's world-space skinning matrix in the current pose: joint world times inverse bind for a skin joint, as NSGo Game skins with it, and the node's draw matrix times its inverse rest value for a node bone.
func (bt *vatBoneTable) matrices() []math3d.Mat4 {
	out := make([]math3d.Mat4, len(bt.bones))
	var buf []math3d.Mat4
	for _, s := range bt.skins {
		// A nil node gives world-space matrices for both glTF and WorldSpace skins.
		buf = s.JointMatrices(buf, nil)
		copy(out[bt.skinBase[s]:], buf)
	}
	for i, b := range bt.bones {
		if b.skin == nil {
			_, world := b.drawable.PosedMesh(b.part)
			out[i] = world.Mul(b.restInv)
		}
	}
	return out
}

// vatBonesLayout spreads boneCount bones of vatBoneTexels texels across rows no wider than maxWidth, never splitting a bone across two rows.
func vatBonesLayout(boneCount, maxWidth int) (texWidth, rowsPerFrame int, err error) {
	perRow := maxWidth / vatBoneTexels
	if perRow < 1 {
		return 0, 0, fmt.Errorf("vat bake: bones mode needs max-width >= %d, got %d", vatBoneTexels, maxWidth)
	}
	perRow = min(perRow, boneCount)
	return vatBoneTexels * perRow, (boneCount + perRow - 1) / perRow, nil
}

// resolveVATBonesFormat picks the texture format of a bones bundle: matrices hold signed, unbounded values, so it offers exr-float (the default), exr-half and png16, which remaps them into the bundle's VATBoneRange; 8 bits are too coarse for skinning matrices.
func resolveVATBonesFormat(format string, bitDepth int) (string, int, error) {
	if bitDepth != 0 {
		return "", 0, errors.New("vat bake: bit-depth applies to soft and rigid PNG formats; bones mode writes png16, exr-half or exr-float")
	}
	switch format {
	case "", VATFormatEXRFloat:
		return VATFormatEXRFloat, 32, nil
	case VATFormatEXRHalf:
		return VATFormatEXRHalf, 16, nil
	case VATFormatPNG16:
		return VATFormatPNG16, 16, nil
	}
	return "", 0, fmt.Errorf("vat bake: bones mode writes %s, %s or %s, got %q", VATFormatPNG16, VATFormatEXRHalf, VATFormatEXRFloat, format)
}

func bakeVATBones(
	clips []vatClipSel,
	bt *vatBoneTable,
	targets []vatPartTarget,
	vertexCount int,
	poseAt func(vatClipSel, float64),
	fps int,
	explicit bool,
	texWidth, texHeight, rowsPerFrame int,
	format string,
) (*VATBakeResult, []VATClip) {
	samplePositions := func() [][3]float64 {
		fp := make([][3]float64, vertexCount)
		for _, tgt := range targets {
			pos, _ := sampleVATPartPose(tgt.drawable, tgt.partIndex)
			copy(fp[tgt.baseVert:], pos)
		}
		return fp
	}

	// Each frame keeps its bone matrices for the texture and its posed vertices for the bounds and the loop test.
	var frameMats [][]math3d.Mat4
	var firstPoses, endPoses [][][3]float64
	boundsMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	vatClips := make([]VATClip, len(clips))
	for ci, c := range clips {
		vatClips[ci] = VATClip{Name: c.name, StartRow: len(frameMats) * rowsPerFrame, FrameCount: len(c.times), FPS: vatClipFPS(c, fps, explicit), Duration: c.duration}
		for fi, tSec := range c.times {
			poseAt(c, tSec)
			frameMats = append(frameMats, bt.matrices())
			fp := samplePositions()
			for _, p := range fp {
				vatGrowBounds(&boundsMin, &boundsMax, p)
			}
			if fi == 0 {
				firstPoses = append(firstPoses, fp)
			}
		}
		poseAt(c, c.duration)
		endPoses = append(endPoses, samplePositions())
	}

	eps := vatLoopEps(boundsMin, boundsMax)
	for ci := range clips {
		loop := true
		for vi := range vertexCount {
			if VatDist(firstPoses[ci][vi], endPoses[ci][vi]) > eps {
				loop = false
				break
			}
		}
		vatClips[ci].Loop = loop
	}

	res := &VATBakeResult{
		Metadata:      VATMetadata{BoundsMin: boundsMin, BoundsMax: boundsMax, BoneCount: len(bt.bones), Bones: bt.names()},
		PoseBoundsMin: boundsMin,
		PoseBoundsMax: boundsMax,
	}
	// A png16 texture holds each matrix row remapped into the bundle's range; EXR holds it raw.
	texel := func(_ int, v [4]float64) [4]float64 { return v }
	if format == VATFormatPNG16 {
		r := vatBoneRangeOf(frameMats)
		res.Metadata.BoneRange = &r
		texel = r.encode
	}
	perRow := texWidth / vatBoneTexels
	grid := newVATGrid(texWidth, texHeight, [4]float64{})
	for fi, mats := range frameMats {
		for b, m := range mats {
			x, y := vatBoneTexels*(b%perRow), fi*rowsPerFrame+b/perRow
			// math3d.Mat4 is column-major: element (row r, col c) is m[c*4+r].
			for r := range vatBoneTexels {
				grid.Set(x+r, y, texel(r, [4]float64{float64(m[r]), float64(m[4+r]), float64(m[8+r]), float64(m[12+r])}))
			}
		}
	}
	if format == VATFormatPNG16 {
		res.BoneImage = grid.png(16, func(v [4]float64) [4]float64 { return v })
	} else {
		res.BoneEXR = grid.Linear()
	}
	return res, vatClips
}

// vatBoneRangeOf returns the range a png16 bones texture remaps every bone matrix of every frame into.
func vatBoneRangeOf(frameMats [][]math3d.Mat4) VATBoneRange {
	r := VATBoneRange{TranslationMin: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, TranslationMax: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	for _, mats := range frameMats {
		for _, m := range mats {
			for row := range vatBoneTexels {
				for c := range 3 {
					r.Scale = max(r.Scale, math.Abs(float64(m[c*4+row])))
				}
				t := float64(m[12+row])
				r.TranslationMin[row], r.TranslationMax[row] = min(r.TranslationMin[row], t), max(r.TranslationMax[row], t)
			}
		}
	}
	if r.Scale <= 1e-12 {
		r.Scale = 1
	}
	return r
}

// encode remaps row of a bone matrix, its three rotation and scale entries and its translation, into 0..1 as VATBoneRange describes.
func (r VATBoneRange) encode(row int, v [4]float64) [4]float64 {
	t := 0.0
	if span := r.TranslationMax[row] - r.TranslationMin[row]; span > 1e-12 {
		t = vatClamp01((v[3] - r.TranslationMin[row]) / span)
	}
	return [4]float64{vatClamp01(0.5 + 0.5*v[0]/r.Scale), vatClamp01(0.5 + 0.5*v[1]/r.Scale), vatClamp01(0.5 + 0.5*v[2]/r.Scale), t}
}

// staticSkin binds every part of a bones-mode mesh.glb to one skin of identity joints, one per bone in texture order, so JOINTS_0 indexes the texture's bones and importers keep the attribute.
func (bt *vatBoneTable) staticSkin() *vatStaticSkin {
	return &vatStaticSkin{names: bt.names(), joints: bt.joints, weights: bt.weights}
}

func (bt *vatBoneTable) names() []string {
	out := make([]string, len(bt.bones))
	for i, b := range bt.bones {
		out[i] = b.name
	}
	return out
}

// vatStaticSkin is the skin buildVATStaticGLB writes: joint names, and each baked vertex's joints and weights.
type vatStaticSkin struct {
	names   []string
	joints  [][4]uint16
	weights []math3d.Vec4
}
