package climesh

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenebillboardcloud"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	BillboardModeOctahedral = "octahedral"
	BillboardModeCross      = scenevfx.BillboardModeCross
	BillboardModeTri        = scenevfx.BillboardModeTri
	BillboardModeQuad       = scenevfx.BillboardModeQuad
	BillboardModeCloud      = scenevfx.BillboardModeCloud
)

type BillboardResult struct {
	clicore.JSONResult
	Input       string                          `json:"input"`
	Mode        string                          `json:"mode"`
	OutDir      string                          `json:"outDir,omitempty"`
	Albedo      string                          `json:"albedo,omitempty"`
	Normal      string                          `json:"normal,omitempty"`
	Depth       string                          `json:"depth,omitempty"`
	Manifest    string                          `json:"manifest,omitempty"`
	Shaders     []string                        `json:"shaders,omitempty"`
	Material    string                          `json:"material,omitempty"`
	Scene       string                          `json:"scene,omitempty"`
	Model       string                          `json:"model,omitempty"`
	LODDistance float64                         `json:"lodDistance,omitempty"`
	Mesh        string                          `json:"mesh,omitempty"`
	Grid        int                             `json:"grid,omitempty"`
	Hemisphere  bool                            `json:"hemisphere,omitempty"`
	NormalSpace string                          `json:"normalSpace,omitempty"`
	AtlasWidth  int                             `json:"atlasWidth"`
	AtlasHeight int                             `json:"atlasHeight"`
	CellWidth   int                             `json:"cellWidth"`
	CellHeight  int                             `json:"cellHeight"`
	Views       int                             `json:"views"`
	Sphere      *mediatexdelight.ImpostorSphere `json:"boundingSphere,omitempty"`
	MeshStats   *scenevfx.BillboardMeshStats    `json:"meshStats,omitempty"`
	Cloud       *scenebillboardcloud.Report     `json:"cloud,omitempty"`
	Bytes       int                             `json:"bytes,omitempty"`
	PixelSHA256 string                          `json:"pixelSha256,omitempty"`
	clicore.DeviceDoc
	GOARCH string `json:"goarch"`
	MS     int64  `json:"ms"`
}

// parseShaderTargets parses -shader into its distinct targets in impostorshader.Targets order.
func ParseShaderTargets(s string) ([]string, error) {
	names, err := ParseListFlag("-shader", strings.ToLower(s))
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if !slices.Contains(impostorshader.Targets, n) {
			return nil, clicore.Usagef("-shader must be %s, got %q", strings.Join(impostorshader.Targets, ", "), n)
		}
	}
	var out []string
	for _, t := range impostorshader.Targets {
		if slices.Contains(names, t) {
			out = append(out, t)
		}
	}
	return out, nil
}

// WriteImpostorShaders writes the shader files of each target for an impostor baked with p into dir and returns their paths.
func WriteImpostorShaders(dir string, targets []string, p impostorshader.Params) ([]string, error) {
	return WriteShaderFiles(dir, targets, func(t string) ([]impostorshader.File, error) { return impostorshader.Generate(t, p) })
}

// WriteShaderFiles writes the files generate returns for each target into dir and returns their paths.
func WriteShaderFiles(dir string, targets []string, generate func(target string) ([]impostorshader.File, error)) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var paths []string
	for _, t := range targets {
		files, err := generate(t)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			path := filepath.Join(dir, f.Name)
			if err := mediaexr.WriteFile(path, f.Data); err != nil {
				return nil, err
			}
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// crossCard is a cross-card far-LOD billboard baked from a model: one albedo view per card, and optionally one normal view, packed into a horizontal strip whose UVRects BuildBillboardMesh maps onto the cards, and the card's size and center in world space.
type CrossCard struct {
	Mode          string
	Albedo        *image.RGBA
	Normal        *image.RGBA
	UVRects       [][4]float64
	Center        math3d.Vec3
	Width, Height float64
	CellW, CellH  int
	Views         int
}

// spec is the BillboardSpec of k's card mesh, named name, with the albedo and normal textures named albedoName and normalName.
func (k *CrossCard) Spec(name, albedoName, normalName string, alphaCutoff float64, unlit bool) scenevfx.BillboardSpec {
	s := scenevfx.BillboardSpec{
		Mode:        k.Mode,
		Name:        name,
		Center:      k.Center,
		Width:       k.Width,
		Height:      k.Height,
		UVRects:     k.UVRects,
		Albedo:      k.Albedo,
		AlbedoName:  albedoName,
		AlphaCutoff: alphaCutoff,
		Unlit:       unlit,
	}
	if k.Normal != nil {
		s.Normal = k.Normal
		s.NormalName = normalName
	}
	return s
}

func ImpostorOrthoCamera(center math3d.Vec3, radius float32, dir math3d.Vec3) *scene3d.Camera {
	if radius < 1e-4 {
		radius = 1e-4
	}
	dir = dir.Norm()
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.995 {
		if dir.Y > 0 {
			up = math3d.Vec3{Z: -1}
		} else {
			up = math3d.Vec3{Z: 1}
		}
	}
	dist := radius*2.5 + 1.0
	pos := center.Add(dir.Scale(dist))
	cam := scene3d.NewOrthographicCamera(pos, radius*2.0, 1.0, 0.05, dist+radius*2.0+1.0)
	cam.LookAt(center, up)
	return cam
}

func RenderBillboardCompanions(
	built *scenemodel.Built,
	cam *scene3d.Camera,
	beauty *image.RGBA,
	sphereCenter math3d.Vec3,
	sphereRadius float32,
	w, h int,
	wantNormal bool,
	normalSpace string,
	wantDepth bool,
) (normalImg, depthImg *image.RGBA) {
	gb := renderpasses.RenderGBuffer(built, cam, w, h, image.Rectangle{})
	right := cam.Right()
	up := cam.Up()
	negFwd := cam.Forward().Scale(-1)

	view := cam.ViewMatrix()
	centerZ := -view.TransformPoint(sphereCenter).Z
	nearZ := max(float32(0), centerZ-sphereRadius)
	farZ := centerZ + sphereRadius
	if farZ <= nearZ {
		nearZ, farZ = 0.1, 100
	}
	invSpan := float32(1) / (farZ - nearZ)

	if wantNormal {
		normalImg = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if wantDepth {
		depthImg = image.NewRGBA(image.Rect(0, 0, w, h))
	}

	for y := range h {
		for x := range w {
			ba := beauty.Pix[y*beauty.Stride+x*4+3]
			if ba == 0 {
				continue
			}
			idx := y*w + x
			hit := gb.Hit[idx]
			hi := idx
			if !hit {
				hi, hit = billboardNearestHit(gb, x, y)
			}
			off := y*w*4 + x*4
			if wantNormal {
				var r, g, b uint8 = 128, 128, 255
				if hit {
					wn := gb.Normal[hi]
					var enc math3d.Vec3
					if normalSpace == mediatexdelight.ImpostorNormalSpaceWorld {
						enc = wn
					} else {
						enc = math3d.Vec3{X: wn.Dot(right), Y: wn.Dot(up), Z: wn.Dot(negFwd)}
					}
					if enc.LenSq() > 1e-12 {
						enc = enc.Norm()
					} else {
						enc = math3d.Vec3{Z: 1}
					}
					r = billboardClampByte(float64(enc.X*0.5+0.5) * 255)
					g = billboardClampByte(float64(enc.Y*0.5+0.5) * 255)
					b = billboardClampByte(float64(enc.Z*0.5+0.5) * 255)
				}
				pr, pg, pb, pa := billboardPremul(r, g, b, ba)
				normalImg.Pix[off+0] = pr
				normalImg.Pix[off+1] = pg
				normalImg.Pix[off+2] = pb
				normalImg.Pix[off+3] = pa
			}
			if wantDepth {
				var g uint8 = 255
				if hit {
					d := (gb.ViewZ[hi] - nearZ) * invSpan
					if d < 0 {
						d = 0
					} else if d > 1 {
						d = 1
					}
					g = billboardClampByte(float64(d) * 255)
				}
				pr, pg, pb, pa := billboardPremul(g, g, g, ba)
				depthImg.Pix[off+0] = pr
				depthImg.Pix[off+1] = pg
				depthImg.Pix[off+2] = pb
				depthImg.Pix[off+3] = pa
			}
		}
	}
	return normalImg, depthImg
}

func billboardNearestHit(gb *renderpasses.GBuffer, x, y int) (int, bool) {
	offsets := [8][2]int{
		{0, -1}, {-1, 0}, {1, 0}, {0, 1},
		{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
	}
	for _, o := range offsets {
		nx, ny := x+o[0], y+o[1]
		if nx < 0 || nx >= gb.W || ny < 0 || ny >= gb.H {
			continue
		}
		if idx := ny*gb.W + nx; gb.Hit[idx] {
			return idx, true
		}
	}
	return 0, false
}

func billboardPremul(r, g, b, a uint8) (uint8, uint8, uint8, uint8) {
	if a == 255 {
		return r, g, b, 255
	}
	if a == 0 {
		return 0, 0, 0, 0
	}
	aa := uint32(a)
	return uint8((uint32(r)*aa + 127) / 255),
		uint8((uint32(g)*aa + 127) / 255),
		uint8((uint32(b)*aa + 127) / 255),
		a
}

func billboardClampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func BillboardRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}
