package authormorph

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ClothBakeFormat selects the output asset representation for BakeSoftBody.
type ClothBakeFormat string

const (
	// ClothBakeFormatMorph bakes cloth frames as glTF morph targets plus a sequential weights animation track.
	ClothBakeFormatMorph ClothBakeFormat = "morph"
	// ClothBakeFormatVAT bakes position-delta and normal Vertex Animation Texture PNGs plus shader decode metadata.
	ClothBakeFormatVAT ClothBakeFormat = "vat"
)

const (
	DefaultClothBakeVATMaxWidth = 4096

	MinClothBakeFrames   = 2
	MaxClothBakeFrames   = 600
	MinClothBakeFPS      = 1
	MaxClothBakeFPS      = 120
	clothBakeWeldEps     = 1e-5
	clothBakePosTexName  = "vat_pos.png"
	clothBakeNormTexName = "vat_norm.png"
)

var clothBakeFormats = []ClothBakeFormat{
	ClothBakeFormatMorph,
	ClothBakeFormatVAT,
}

// ClothBakeFormats returns the supported output format names.
func ClothBakeFormats() []string {
	out := make([]string, len(clothBakeFormats))
	for i, f := range clothBakeFormats {
		out[i] = string(f)
	}
	return out
}

// ParseClothBakeFormat validates and normalizes a cloth bake format string.
func ParseClothBakeFormat(raw string) (ClothBakeFormat, error) {
	f := ClothBakeFormat(strings.ToLower(strings.TrimSpace(raw)))
	if f == "" {
		return ClothBakeFormatMorph, nil
	}
	if slices.Contains(clothBakeFormats, f) {
		return f, nil
	}
	return "", fmt.Errorf("unknown format %q (valid: %s)", raw, strings.Join(ClothBakeFormats(), ", "))
}

// ClothBakeVATMetadata is the shader decode sidecar JSON written for -format vat.
type ClothBakeVATMetadata struct {
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
	Frames       int        `json:"frames"`
	FPS          int        `json:"fps"`
	VertexCount  int        `json:"vertexCount"`
	Loop         bool       `json:"loop"`
	TexWidth     int        `json:"texWidth"`
	TexHeight    int        `json:"texHeight"`
	RowsPerFrame int        `json:"rowsPerFrame"`
	BitDepth     int        `json:"bitDepth"`
	PosTexture   string     `json:"posTexture"`
	NormTexture  string     `json:"normTexture"`
	MeshFile     string     `json:"meshFile"`
	// Times holds each frame's clip time in seconds when the bake follows a body: frame i plays at i/fps except the last, at the clip's end.
	Times []float64 `json:"times,omitempty"`
}

// clothBakeNormOpts holds what buildClothBakeVAT reads of a bake.
type clothBakeNormOpts struct {
	meshFileName string
	frames       int
	fps          int
	loop         bool
	vatMaxWidth  int
}

type clothBakePartRef struct {
	drawable  *scenemodel.Drawable
	partIndex int
	baseVert  int
	vertCount int
	tris      []uint32 // the part's triangle-list indices, sequential when its mesh is unindexed
}

type clothBakeMesh struct {
	parts          []clothBakePartRef
	totalVerts     int
	restVerts      [][3]float64
	vertToParticle []int
	particleRest   [][3]float64
	particleVColor []float64 // average COLOR_0.R per particle when vertex colors exist
	hasVColor      bool
	particleTris   [][3]int
}

// clothBakeExport names the nodes, morph targets and clip of a baked asset and says whether its materials render both faces.
type clothBakeExport struct {
	label       string
	doubleSided bool
}

type clothBakeConstraint struct {
	a, b       int
	restLength float64
	isBending  bool
}

// clothBakeTriIndices returns m's triangle-list indices, numbering the positions in order when m is unindexed: render3d.Mesh allows that, and scenemodel builds a glTF primitive without NORMAL that way when it flat-shades it.
func ClothBakeTriIndices(m *render3d.Mesh) []uint32 {
	if len(m.Indices) > 0 {
		return m.Indices
	}
	idx := make([]uint32, len(m.Positions)/3*3)
	for i := range idx {
		idx[i] = uint32(i)
	}
	return idx
}

func extractClothBakeMesh(built *scenemodel.Built) (*clothBakeMesh, error) {
	var parts []clothBakePartRef
	totalVerts := 0
	for _, d := range built.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			n := len(m.Positions)
			tris := ClothBakeTriIndices(m)
			if n == 0 || len(tris) < 3 {
				continue
			}
			parts = append(parts, clothBakePartRef{
				drawable:  d,
				partIndex: pi,
				baseVert:  totalVerts,
				vertCount: n,
				tris:      tris,
			})
			totalVerts += n
		}
	}
	if totalVerts == 0 {
		return nil, errors.New("softbody: input has no triangle mesh vertices")
	}

	restVerts := make([][3]float64, totalVerts)
	vertR := make([]float64, totalVerts)
	hasAnyVColor := false
	for _, ref := range parts {
		world := ref.drawable.Node.WorldMatrix()
		p := &ref.drawable.Parts[ref.partIndex]
		m := &p.Mesh
		n := ref.vertCount
		partHasVC := len(p.VertexColors) == n || len(m.LinearColors) == n || len(m.Colors) == n
		if partHasVC {
			hasAnyVColor = true
		}
		for v := range n {
			wp := world.TransformPoint(m.Positions[v])
			vi := ref.baseVert + v
			restVerts[vi] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			switch {
			case len(p.VertexColors) == n:
				vertR[vi] = Clamp01(float64(p.VertexColors[v].X))
			case len(m.LinearColors) == n:
				vertR[vi] = Clamp01(float64(m.LinearColors[v].X))
			case len(m.Colors) == n:
				mc := uint32(m.Colors[v])
				vertR[vi] = Clamp01(float64(uint8(mc>>24)) / 255.0)
			default:
				vertR[vi] = 1.0
			}
		}
	}

	// Weld spatially coincident vertices into shared simulation particles.
	type weldKey struct {
		X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
	}
	weldMap := make(map[weldKey]int, totalVerts)
	vertToParticle := make([]int, totalVerts)
	particleRest := make([][3]float64, 0, totalVerts)
	particleRSum := make([]float64, 0, totalVerts)
	particleRCount := make([]int, 0, totalVerts)

	invEps := 1.0 / clothBakeWeldEps
	for v, p := range restVerts {
		k := weldKey{
			X: int64(math.Round(p[0] * invEps)),
			Y: int64(math.Round(p[1] * invEps)),
			Z: int64(math.Round(p[2] * invEps)),
		}
		pi, ok := weldMap[k]
		if !ok {
			pi = len(particleRest)
			weldMap[k] = pi
			particleRest = append(particleRest, p)
			particleRSum = append(particleRSum, vertR[v])
			particleRCount = append(particleRCount, 1)
		} else {
			particleRSum[pi] += vertR[v]
			particleRCount[pi]++
		}
		vertToParticle[v] = pi
	}

	particleVColor := make([]float64, len(particleRest))
	for i := range particleRest {
		particleVColor[i] = particleRSum[i] / float64(particleRCount[i])
	}

	// Collect non-degenerate particle triangles in deterministic order.
	var particleTris [][3]int
	for _, ref := range parts {
		idx := ref.tris
		for t := 0; t+2 < len(idx); t += 3 {
			a := vertToParticle[ref.baseVert+int(idx[t])]
			b := vertToParticle[ref.baseVert+int(idx[t+1])]
			c := vertToParticle[ref.baseVert+int(idx[t+2])]
			if a == b || b == c || c == a {
				continue
			}
			particleTris = append(particleTris, [3]int{a, b, c})
		}
	}
	if len(particleTris) == 0 {
		return nil, errors.New("softbody: input has no non-degenerate triangles")
	}

	return &clothBakeMesh{
		parts:          parts,
		totalVerts:     totalVerts,
		restVerts:      restVerts,
		vertToParticle: vertToParticle,
		particleRest:   particleRest,
		particleVColor: particleVColor,
		hasVColor:      hasAnyVColor,
		particleTris:   particleTris,
	}, nil
}

func buildClothBakeConstraints(rest [][3]float64, tris [][3]int) []clothBakeConstraint {
	type edgeKey struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	edgeOpp := make(map[edgeKey][]int, len(tris)*2)
	var structuralEdges []edgeKey
	seenEdge := make(map[edgeKey]bool, len(tris)*2)

	addEdge := func(u, v, opp int) {
		if u > v {
			u, v = v, u
		}
		k := edgeKey{A: u, B: v}
		if !seenEdge[k] {
			seenEdge[k] = true
			structuralEdges = append(structuralEdges, k)
		}
		edgeOpp[k] = append(edgeOpp[k], opp)
	}

	for _, t := range tris {
		addEdge(t[0], t[1], t[2])
		addEdge(t[1], t[2], t[0])
		addEdge(t[2], t[0], t[1])
	}

	// Sort structural edges deterministically.
	slices.SortFunc(structuralEdges, func(x, y edgeKey) int {
		if x.A != y.A {
			return x.A - y.A
		}
		return x.B - y.B
	})

	constraints := make([]clothBakeConstraint, 0, len(structuralEdges)*2)
	for _, e := range structuralEdges {
		d := dist3(rest[e.A], rest[e.B])
		if d > 1e-12 {
			constraints = append(constraints, clothBakeConstraint{
				a:          e.A,
				b:          e.B,
				restLength: d,
				isBending:  false,
			})
		}
	}

	// Add bending constraints between opposite vertices of triangles sharing an edge.
	seenBend := make(map[edgeKey]bool, len(structuralEdges))
	for _, e := range structuralEdges {
		opps := edgeOpp[e]
		if len(opps) != 2 {
			continue
		}
		u, v := opps[0], opps[1]
		if u == v {
			continue
		}
		if u > v {
			u, v = v, u
		}
		bk := edgeKey{A: u, B: v}
		if seenEdge[bk] || seenBend[bk] {
			continue
		}
		seenBend[bk] = true
		d := dist3(rest[u], rest[v])
		if d > 1e-12 {
			constraints = append(constraints, clothBakeConstraint{
				a:          u,
				b:          v,
				restLength: d,
				isBending:  true,
			})
		}
	}
	return constraints
}

// projectClothBakeConstraint moves the two ends of c toward its rest length, weighted by inverse mass. With alpha 0 it is the plain PBD projection scaled by stiff; softbody passes stiff 1 and an XPBD compliance alpha (already divided by the squared substep), so the same constraint becomes a spring whose strength holds across substep counts.
func projectClothBakeConstraint(pos [][3]float64, invMass []float64, c clothBakeConstraint, stiff, alpha float64) {
	wa := invMass[c.a]
	wb := invMass[c.b]
	wSum := wa + wb
	if wSum == 0 {
		return
	}
	pa := pos[c.a]
	pb := pos[c.b]
	dx := pb[0] - pa[0]
	dy := pb[1] - pa[1]
	dz := pb[2] - pa[2]
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist <= 1e-12 {
		return
	}
	corr := ((dist - c.restLength) / dist) * (stiff / (wSum + alpha))
	if wa > 0 {
		pos[c.a][0] += dx * corr * wa
		pos[c.a][1] += dy * corr * wa
		pos[c.a][2] += dz * corr * wa
	}
	if wb > 0 {
		pos[c.b][0] -= dx * corr * wb
		pos[c.b][1] -= dy * corr * wb
		pos[c.b][2] -= dz * corr * wb
	}
}

func expandClothBakeFrame(m *clothBakeMesh, particles [][3]float64) ([]math3d.Vec3, []math3d.Vec3, [][3]float64) {
	nParticles := len(particles)
	pNorm := make([][3]float64, nParticles)
	for _, t := range m.particleTris {
		p0, p1, p2 := particles[t[0]], particles[t[1]], particles[t[2]]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		cr := [3]float64{
			e1[1]*e2[2] - e1[2]*e2[1],
			e1[2]*e2[0] - e1[0]*e2[2],
			e1[0]*e2[1] - e1[1]*e2[0],
		}
		for _, vi := range t {
			pNorm[vi][0] += cr[0]
			pNorm[vi][1] += cr[1]
			pNorm[vi][2] += cr[2]
		}
	}
	for i := range pNorm {
		l := math.Sqrt(pNorm[i][0]*pNorm[i][0] + pNorm[i][1]*pNorm[i][1] + pNorm[i][2]*pNorm[i][2])
		if l > 1e-12 {
			pNorm[i][0] /= l
			pNorm[i][1] /= l
			pNorm[i][2] /= l
		} else {
			pNorm[i] = [3]float64{0, 0, 1}
		}
	}

	nVerts := m.totalVerts
	pos32 := make([]math3d.Vec3, nVerts)
	nrm32 := make([]math3d.Vec3, nVerts)
	nrm64 := make([][3]float64, nVerts)
	for v, pi := range m.vertToParticle {
		p := particles[pi]
		n := pNorm[pi]
		pos32[v] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		nrm32[v] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		nrm64[v] = n
	}
	return pos32, nrm32, nrm64
}

// buildClothBakeMorphGLB writes one morph target per frame and a clip that keys frame i at i/fps, or at keyTimes[i] when keyTimes is set.
func buildClothBakeMorphGLB(
	meshData *clothBakeMesh,
	restPos32 []math3d.Vec3,
	restNorm32 []math3d.Vec3,
	framePos32 [][]math3d.Vec3,
	frameNorm32 [][]math3d.Vec3,
	fps int,
	keyTimes []float64,
	ex clothBakeExport,
) ([]byte, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	drawableIdx := make(map[*scenemodel.Drawable]int)
	var groupedDrawables []*scenemodel.Drawable
	var groupedParts [][]clothBakePartRef
	for _, ref := range meshData.parts {
		idx, ok := drawableIdx[ref.drawable]
		if !ok {
			idx = len(groupedDrawables)
			drawableIdx[ref.drawable] = idx
			groupedDrawables = append(groupedDrawables, ref.drawable)
			groupedParts = append(groupedParts, nil)
		}
		groupedParts[idx] = append(groupedParts[idx], ref)
	}

	nFrames := len(framePos32)
	usedNames := map[string]int{}
	var meshID uint32 = 1
	var matID uint32 = 1

	for di, srcD := range groupedDrawables {
		baseName := srcD.Node.Name
		if baseName == "" {
			baseName = srcD.Object
		}
		if baseName == "" {
			baseName = fmt.Sprintf("%s_%d", ex.label, di)
		}
		nodeName := baseName
		if c := usedNames[baseName]; c > 0 {
			nodeName = fmt.Sprintf("%s_%d", baseName, c)
		}
		usedNames[baseName]++

		node := scene3d.NewNode(nodeName)
		node.SetVisible(scenecore4.NodeChainVisible(srcD.Node))
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		built.Objects[nodeName] = node

		parts := make([]scenemodel.Part, 0, len(groupedParts[di]))
		for _, ref := range groupedParts[di] {
			origPart := &srcD.Parts[ref.partIndex]
			origMesh := &origPart.Mesh
			n := ref.vertCount

			positions := slices.Clone(restPos32[ref.baseVert : ref.baseVert+n])
			normals := slices.Clone(restNorm32[ref.baseVert : ref.baseVert+n])
			mesh := render3d.Mesh{
				Positions: positions,
				Normals:   normals,
				Indices:   slices.Clone(origMesh.Indices),
			}
			if len(origMesh.UVs) == n {
				mesh.UVs = slices.Clone(origMesh.UVs)
			}
			if len(origMesh.UV2s) == n {
				mesh.UV2s = slices.Clone(origMesh.UV2s)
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

			mat := origPart.Material
			if ex.doubleSided {
				mat.DoubleSided = true
			}
			part := scenemodel.Part{
				Mesh:       mesh,
				MeshID:     meshID,
				MaterialID: matID,
				Material:   mat,
			}
			if len(origPart.VertexColors) == n {
				part.VertexColors = slices.Clone(origPart.VertexColors)
			}
			meshID++
			matID++
			parts = append(parts, part)
		}

		drawable := &scenemodel.Drawable{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}

		for pi, ref := range groupedParts[di] {
			n := ref.vertCount
			targets := make([]scenemodel.MorphTarget, nFrames)
			for fi := range nFrames {
				dp := make([]math3d.Vec3, n)
				dn := make([]math3d.Vec3, n)
				for v := range n {
					gv := ref.baseVert + v
					dp[v] = framePos32[fi][gv].Sub(restPos32[gv])
					dn[v] = frameNorm32[fi][gv].Sub(restNorm32[gv])
				}
				targets[fi] = scenemodel.MorphTarget{
					Name:      fmt.Sprintf("%s_frame_%03d", ex.label, fi),
					Positions: dp,
					Normals:   dn,
				}
			}
			if err := drawable.SetMorphTargets(pi, targets); err != nil {
				return nil, err
			}
		}

		weights := make([]float32, nFrames)
		weights[0] = 1.0
		if err := drawable.SetMorphWeights(weights); err != nil {
			return nil, err
		}

		built.Drawables = append(built.Drawables, drawable)
	}
	built.Meshes = int(meshID - 1)
	built.Materials = int(matID - 1)

	glbBytes, _, err := sceneexportglb.ExportGLBWith(built, scenemodel.ExportOptions{Cameras: true, NodeVisibility: true})
	if err != nil {
		return nil, err
	}

	meshNodes, err := findClothBakeGLBMeshNodes(glbBytes)
	if err != nil {
		return nil, err
	}

	times := make([]float32, nFrames)
	values := make([]float32, nFrames*nFrames)
	for fi := range nFrames {
		times[fi] = float32(float64(fi) / float64(fps))
		if keyTimes != nil {
			times[fi] = float32(keyTimes[fi])
		}
		values[fi*nFrames+fi] = 1.0
	}

	channels := make([]scenecore2.GLBNodeChannel, len(meshNodes))
	for i, nodeIdx := range meshNodes {
		channels[i] = scenecore2.GLBNodeChannel{
			Node:          nodeIdx,
			Path:          "weights",
			Values:        values,
			Interpolation: "LINEAR",
		}
	}

	glbBytes, _, err = scenecore6.AppendGLBAnimations(glbBytes, []scenecore4.GLBNodeAnimation{{
		Name:     ex.label + "_bake",
		Times:    times,
		Channels: channels,
	}})
	if err != nil {
		return nil, err
	}
	return glbBytes, nil
}

func buildClothBakeVAT(
	meshData *clothBakeMesh,
	restPos32 []math3d.Vec3,
	restNorm32 []math3d.Vec3,
	_ [][3]float64,
	frameVertPos [][][3]float64,
	frameVertNorm [][][3]float64,
	norm clothBakeNormOpts,
	ex clothBakeExport,
) (image.Image, image.Image, *ClothBakeVATMetadata, []byte, error) {
	vertexCount := meshData.totalVerts
	frameCount := norm.frames

	texWidth := vertexCount
	rowsPerFrame := 1
	if vertexCount > norm.vatMaxWidth {
		texWidth = norm.vatMaxWidth
		rowsPerFrame = (vertexCount + norm.vatMaxWidth - 1) / norm.vatMaxWidth
	}
	texHeight := frameCount * rowsPerFrame

	// Compute position-delta bounds across all frames and vertices.
	boundsMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for fi := range frameCount {
		fp := frameVertPos[fi]
		for vi := range vertexCount {
			r := meshData.restVerts[vi]
			d := [3]float64{fp[vi][0] - r[0], fp[vi][1] - r[1], fp[vi][2] - r[2]}
			for c := range 3 {
				if d[c] < boundsMin[c] {
					boundsMin[c] = d[c]
				}
				if d[c] > boundsMax[c] {
					boundsMax[c] = d[c]
				}
			}
		}
	}

	// Encode 16-bit NRGBA64 position-delta and normal VAT textures.
	rect := image.Rect(0, 0, texWidth, texHeight)
	posImg := image.NewNRGBA64(rect)
	normImg := image.NewNRGBA64(rect)
	for y := range texHeight {
		for x := range texWidth {
			posImg.SetNRGBA64(x, y, color.NRGBA64{R: 0, G: 0, B: 0, A: 65535})
			normImg.SetNRGBA64(x, y, color.NRGBA64{R: 32768, G: 65535, B: 32768, A: 65535})
		}
	}
	for fi := range frameCount {
		fp := frameVertPos[fi]
		fn := frameVertNorm[fi]
		rowBase := fi * rowsPerFrame
		for vi := range vertexCount {
			r := meshData.restVerts[vi]
			d := [3]float64{fp[vi][0] - r[0], fp[vi][1] - r[1], fp[vi][2] - r[2]}
			pn := normalizeClothBounds(d, boundsMin, boundsMax)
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
				R: uint16(math.Round(Clamp01(0.5*nn[0]+0.5) * 65535.0)),
				G: uint16(math.Round(Clamp01(0.5*nn[1]+0.5) * 65535.0)),
				B: uint16(math.Round(Clamp01(0.5*nn[2]+0.5) * 65535.0)),
				A: 65535,
			})
		}
	}

	// Build static rest-pose GLB with VAT lookup coordinates in UV2 (TEXCOORD_1).
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	drawableIdx := make(map[*scenemodel.Drawable]int)
	var groupedDrawables []*scenemodel.Drawable
	var groupedParts [][]clothBakePartRef
	for _, ref := range meshData.parts {
		idx, ok := drawableIdx[ref.drawable]
		if !ok {
			idx = len(groupedDrawables)
			drawableIdx[ref.drawable] = idx
			groupedDrawables = append(groupedDrawables, ref.drawable)
			groupedParts = append(groupedParts, nil)
		}
		groupedParts[idx] = append(groupedParts[idx], ref)
	}

	if err := sceneuvsets.FreeSecond(&scenemodel.Built{Drawables: groupedDrawables}, nil); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("%s: %w", ex.label, err)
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
			baseName = fmt.Sprintf("%s_%d", ex.label, di)
		}
		nodeName := baseName
		if c := usedNames[baseName]; c > 0 {
			nodeName = fmt.Sprintf("%s_%d", baseName, c)
		}
		usedNames[baseName]++

		node := scene3d.NewNode(nodeName)
		node.SetVisible(scenecore4.NodeChainVisible(srcD.Node))
		if err := root.AddChild(node); err != nil {
			return nil, nil, nil, nil, err
		}
		built.Objects[nodeName] = node

		parts := make([]scenemodel.Part, 0, len(groupedParts[di]))
		for _, ref := range groupedParts[di] {
			origPart := &srcD.Parts[ref.partIndex]
			origMesh := &origPart.Mesh
			n := ref.vertCount

			positions := slices.Clone(restPos32[ref.baseVert : ref.baseVert+n])
			normals := slices.Clone(restNorm32[ref.baseVert : ref.baseVert+n])
			uv2s := make([]math3d.Vec2, n)
			for v := range n {
				vi := ref.baseVert + v
				col := vi % texWidth
				rowOffset := vi / texWidth
				uv2s[v] = math3d.Vec2{
					X: float32((float64(col) + 0.5) / float64(texWidth)),
					Y: float32((float64(rowOffset) + 0.5) / float64(texHeight)),
				}
			}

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

			mat := origPart.Material
			if ex.doubleSided {
				mat.DoubleSided = true
			}
			part := scenemodel.Part{
				Mesh:       mesh,
				MeshID:     meshID,
				MaterialID: matID,
				Material:   mat,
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

	glbBytes, _, err := sceneexportglb.ExportGLBWith(built, scenemodel.ExportOptions{Cameras: true, NodeVisibility: true})
	if err != nil {
		return nil, nil, nil, nil, err
	}

	meta := &ClothBakeVATMetadata{
		BoundsMin:    [3]float64{roundCloth6(boundsMin[0]), roundCloth6(boundsMin[1]), roundCloth6(boundsMin[2])},
		BoundsMax:    [3]float64{roundCloth6(boundsMax[0]), roundCloth6(boundsMax[1]), roundCloth6(boundsMax[2])},
		Frames:       frameCount,
		FPS:          norm.fps,
		VertexCount:  vertexCount,
		Loop:         norm.loop,
		TexWidth:     texWidth,
		TexHeight:    texHeight,
		RowsPerFrame: rowsPerFrame,
		BitDepth:     16,
		PosTexture:   clothBakePosTexName,
		NormTexture:  clothBakeNormTexName,
		MeshFile:     norm.meshFileName,
	}
	return posImg, normImg, meta, glbBytes, nil
}

func findClothBakeGLBMeshNodes(glb []byte) ([]int, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated GLB JSON chunk")
	}
	var doc struct {
		Nodes []struct {
			Mesh *int `json:"mesh"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}
	var out []int
	for i, n := range doc.Nodes {
		if n.Mesh != nil {
			out = append(out, i)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("exported GLB has no mesh node")
	}
	return out, nil
}

func normalizeClothBounds(v, bmin, bmax [3]float64) [3]float64 {
	var out [3]float64
	for c := range 3 {
		span := bmax[c] - bmin[c]
		if span <= 1e-12 {
			out[c] = 0.5
		} else {
			out[c] = Clamp01((v[c] - bmin[c]) / span)
		}
	}
	return out
}

func dist3(a, b [3]float64) float64 {
	dx := b[0] - a[0]
	dy := b[1] - a[1]
	dz := b[2] - a[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func roundCloth6(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}
