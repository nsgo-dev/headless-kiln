package scenevfx

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported low-poly billboard mesh layouts.
const (
	BillboardModeQuad     = "quad"
	BillboardModeCross    = "cross"
	BillboardModeTri      = "tri"
	BillboardModeImpostor = "impostor"
	// BillboardModeCloud draws BillboardSpec.Cards, the planes of a billboard cloud.
	BillboardModeCloud = "cloud"

	DefaultBillboardAlphaCutoff = 0.5
)

// BillboardSpec configures generation of a game-ready low-poly billboard or
// octahedral impostor card mesh.
type BillboardSpec struct {
	Mode        string
	Name        string
	Center      math3d.Vec3
	Width       float64
	Height      float64
	UVRects     [][4]float64
	Albedo      image.Image
	AlbedoName  string
	Normal      image.Image
	NormalName  string
	AlphaCutoff float64
	Unlit       bool
	// Cards are the quads of BillboardModeCloud, in world space; Center, Width and Height then only describe the cloud in BillboardMeshStats.
	Cards []BillboardCard
}

// BillboardCard is one quad of a billboard cloud: its corners counter-clockwise from the bottom left seen from the front, its front normal, and the [u0, v0, u1, v1] rectangle of the atlas it shows, v0 at the top.
type BillboardCard struct {
	Corners [4]math3d.Vec3
	Normal  math3d.Vec3
	UV      [4]float64
}

// BillboardMeshStats summarizes a generated billboard or impostor card mesh.
type BillboardMeshStats struct {
	Mode        string     `json:"mode"`
	Name        string     `json:"name"`
	Cards       int        `json:"cards"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Center      [3]float64 `json:"center"`
	DoubleSided bool       `json:"doubleSided"`
	AlphaMode   string     `json:"alphaMode"`
	AlphaCutoff float64    `json:"alphaCutoff"`
}

// BillboardAngles returns the azimuth angles in degrees for each card in mode.
func BillboardAngles(mode string) ([]float64, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case BillboardModeQuad, BillboardModeImpostor:
		return []float64{0}, nil
	case BillboardModeCross:
		return []float64{0, 90}, nil
	case BillboardModeTri:
		return []float64{0, 60, 120}, nil
	default:
		return nil, fmt.Errorf("scene: unsupported billboard mode %q (want quad, cross, tri or impostor)", mode)
	}
}

// BuildBillboardMesh generates a deterministic, double-sided, alpha-masked low-poly billboard mesh (1, 2 or 3 crossed vertical quads, a single impostor card, or the cards of a billboard cloud) with UVs, normals, glTF tangents and optional embedded albedo/normal textures.
func BuildBillboardMesh(spec BillboardSpec) (*sceneclothedit1.Scene, BillboardMeshStats, error) {
	mode := strings.ToLower(strings.TrimSpace(spec.Mode))
	cards := spec.Cards
	if mode == BillboardModeCloud {
		if len(cards) == 0 {
			return nil, BillboardMeshStats{}, errors.New("scene: billboard cloud has no cards")
		}
	} else {
		angles, err := BillboardAngles(mode)
		if err != nil {
			return nil, BillboardMeshStats{}, err
		}
		if len(spec.UVRects) > 0 && len(spec.UVRects) != len(angles) {
			return nil, BillboardMeshStats{}, fmt.Errorf("scene: billboard mode %q expects %d UV rects, got %d", mode, len(angles), len(spec.UVRects))
		}
		cards = billboardCards(angles, spec)
	}
	if !isFiniteF64(spec.Width) || spec.Width <= 0 {
		return nil, BillboardMeshStats{}, fmt.Errorf("scene: billboard width must be positive, got %v", spec.Width)
	}
	if !isFiniteF64(spec.Height) || spec.Height <= 0 {
		return nil, BillboardMeshStats{}, fmt.Errorf("scene: billboard height must be positive, got %v", spec.Height)
	}

	cutoff := spec.AlphaCutoff
	if cutoff == 0 {
		cutoff = DefaultBillboardAlphaCutoff
	}
	if !isFiniteF64(cutoff) || cutoff < 0 || cutoff > 1 {
		return nil, BillboardMeshStats{}, fmt.Errorf("scene: billboard alpha cutoff must be in [0, 1], got %v", cutoff)
	}

	nodeName := strings.TrimSpace(spec.Name)
	if nodeName == "" {
		nodeName = "billboard_" + mode
	}

	nCards := len(cards)
	positions := make([]math3d.Vec3, 0, nCards*4)
	normals := make([]math3d.Vec3, 0, nCards*4)
	uvs := make([]math3d.Vec2, 0, nCards*4)
	indices := make([]uint32, 0, nCards*6)
	for _, c := range cards {
		u0, v0, u1, v1 := float32(c.UV[0]), float32(c.UV[1]), float32(c.UV[2]), float32(c.UV[3])
		base := uint32(len(positions))
		positions = append(positions, c.Corners[:]...)
		normals = append(normals, c.Normal, c.Normal, c.Normal, c.Normal)
		uvs = append(uvs,
			math3d.Vec2{X: u0, Y: v1}, // bottom-left
			math3d.Vec2{X: u1, Y: v1}, // bottom-right
			math3d.Vec2{X: u1, Y: v0}, // top-right
			math3d.Vec2{X: u0, Y: v0}, // top-left
		)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, BillboardMeshStats{}, fmt.Errorf("scene: billboard tangents: %w", err)
	}

	mat := scenemodel.Material{
		Name:        nodeName + "_mat",
		BaseColor:   math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:   0.85,
		Metallic:    0.0,
		AlphaMode:   render3d.AlphaMask,
		AlphaCutoff: float32(cutoff),
		DoubleSided: true,
		Unlit:       spec.Unlit,
	}
	if spec.Albedo != nil {
		texName := strings.TrimSpace(spec.AlbedoName)
		if texName == "" {
			texName = "albedo.png"
		}
		mat.BaseColorTexture = &scenemodel.Texture{
			Name:    texName,
			Image:   spec.Albedo,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
	}
	if spec.Normal != nil {
		texName := strings.TrimSpace(spec.NormalName)
		if texName == "" {
			texName = "normal.png"
		}
		mat.NormalTexture = &scenemodel.Texture{
			Name:    texName,
			Image:   spec.Normal,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		mat.NormalScale = 1.0
	}

	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, BillboardMeshStats{}, err
	}
	part := scenemodel.Part{
		Mesh:       mesh,
		MeshID:     1,
		MaterialID: 1,
		Material:   mat,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}
	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: mat.Name},
	}
	stats := BillboardMeshStats{
		Mode:        mode,
		Name:        nodeName,
		Cards:       nCards,
		Vertices:    len(mesh.Positions),
		Triangles:   len(mesh.Indices) / 3,
		Width:       scenescatter.Round6(spec.Width),
		Height:      scenescatter.Round6(spec.Height),
		Center:      [3]float64{scenescatter.Round6(float64(spec.Center.X)), scenescatter.Round6(float64(spec.Center.Y)), scenescatter.Round6(float64(spec.Center.Z))},
		DoubleSided: mat.DoubleSided,
		AlphaMode:   "mask",
		AlphaCutoff: scenescatter.Round6(cutoff),
	}
	return sc, stats, nil
}

// billboardCards returns the vertical cards of a regular layout: one per azimuth of angles, spec.Width by spec.Height about spec.Center, each showing its spec.UVRects entry or its share of a horizontal strip.
func billboardCards(angles []float64, spec BillboardSpec) []BillboardCard {
	halfW := float32(spec.Width * 0.5)
	halfH := float32(spec.Height * 0.5)
	up := math3d.Vec3{Y: 1}
	cards := make([]BillboardCard, len(angles))
	for i, azDeg := range angles {
		azRad := azDeg * math.Pi / 180.0
		sinA := float32(math.Sin(azRad))
		cosA := float32(math.Cos(azRad))

		// Camera viewing from azimuth azDeg sits along dir = (sinA, 0, cosA).
		// Its right vector is (-dir) x Y = (cosA, 0, -sinA), so R x Y = dir.
		right := math3d.Vec3{X: cosA, Z: -sinA}
		dx := right.Scale(halfW)
		dy := up.Scale(halfH)
		uv := [4]float64{float64(i) / float64(len(angles)), 0, float64(i+1) / float64(len(angles)), 1}
		if i < len(spec.UVRects) {
			uv = spec.UVRects[i]
		}
		cards[i] = BillboardCard{
			Corners: [4]math3d.Vec3{
				spec.Center.Sub(dx).Sub(dy), // bottom-left
				spec.Center.Add(dx).Sub(dy), // bottom-right
				spec.Center.Add(dx).Add(dy), // top-right
				spec.Center.Sub(dx).Add(dy), // top-left
			},
			Normal: math3d.Vec3{X: sinA, Z: cosA},
			UV:     uv,
		}
	}
	return cards
}

// BoundingSphere returns a tight bounding sphere centered at bounds.Center()
// enclosing every posed vertex of target (or all visible drawables when target is empty).
func BoundingSphere(b *scenemodel.Built, target string, bounds math3d.AABB) (math3d.Vec3, float32, error) {
	if b == nil {
		return math3d.Vec3{}, 0, errors.New("scene: nil built scene")
	}
	center := bounds.Center()
	var maxSq float64
	have := false
	err := scenecore7.VisitPositions(b, target, func(p math3d.Vec3) {
		dx := float64(p.X - center.X)
		dy := float64(p.Y - center.Y)
		dz := float64(p.Z - center.Z)
		if sq := dx*dx + dy*dy + dz*dz; !have || sq > maxSq {
			maxSq = sq
			have = true
		}
	})
	if err != nil {
		return math3d.Vec3{}, 0, err
	}
	radius := float32(math.Sqrt(maxSq))
	if !have || radius < 1e-4 {
		radius = bounds.Size().Len() * 0.5
	}
	if radius < 1e-4 {
		radius = 0.5
	}
	return center, radius, nil
}
