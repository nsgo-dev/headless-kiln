package spritesheet

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

// Octahedral impostor mapping modes accepted by -impostor-mode.
const (
	ImpostorModeHemi = "hemi"
	ImpostorModeFull = "full"

	MinImpostorGrid = 2
	MaxImpostorGrid = 32
)

// ImpostorInfo describes an octahedral impostor atlas baked with -impostor, ready for single-quad impostor LOD shaders.
type ImpostorInfo struct {
	Grid           int          `json:"grid"`
	Mode           string       `json:"mode"`
	BoundingRadius float64      `json:"boundingRadius"`
	Center         [3]float64   `json:"center"`
	Directions     [][3]float64 `json:"directions"`
}

// OctahedralDecode maps normalized octahedral grid coordinates (u, v) in [0, 1]^2 to a Y-up unit view direction.
// In "hemi" mode it maps onto the upper hemisphere (Y >= 0); in "full" mode it maps onto the full unit sphere.
func OctahedralDecode(u, v float64, mode string) math3d.Vec3 {
	ox := u*2 - 1
	oz := v*2 - 1
	var x, y, z float64
	if mode == ImpostorModeFull {
		y = 1 - math.Abs(ox) - math.Abs(oz)
		x, z = ox, oz
		if y < 0 {
			sx, sz := 1.0, 1.0
			if x < 0 {
				sx = -1
			}
			if z < 0 {
				sz = -1
			}
			x, z = (1-math.Abs(oz))*sx, (1-math.Abs(ox))*sz
		}
	} else {
		// Standard hemi-octahedron: rotate [-1, 1]^2 by 45 degrees into |x| + |z| <= 1 with y >= 0.
		x = (ox + oz) * 0.5
		z = (ox - oz) * 0.5
		y = 1 - math.Abs(x) - math.Abs(z)
		if y < 0 {
			y = 0
		}
	}
	invLen := 1 / math.Sqrt(x*x+y*y+z*z)
	return math3d.Vec3{
		X: float32(x * invLen),
		Y: float32(y * invLen),
		Z: float32(z * invLen),
	}
}

// OctahedralEncode maps a Y-up unit direction to normalized octahedral coordinates (u, v) in [0, 1]^2.
func OctahedralEncode(dir math3d.Vec3, mode string) (u, v float64) {
	x, y, z := float64(dir.X), float64(dir.Y), float64(dir.Z)
	if mode != ImpostorModeFull && y < 0 {
		y = 0
	}
	l1 := math.Abs(x) + math.Abs(y) + math.Abs(z)
	if l1 < 1e-12 {
		return 0.5, 0.5
	}
	px, py, pz := x/l1, y/l1, z/l1
	if mode == ImpostorModeFull {
		if py < 0 {
			sx, sz := 1.0, 1.0
			if px < 0 {
				sx = -1
			}
			if pz < 0 {
				sz = -1
			}
			px, pz = (1-math.Abs(pz))*sx, (1-math.Abs(px))*sz
		}
		return px*0.5 + 0.5, pz*0.5 + 0.5
	}
	ox := px + pz
	oz := px - pz
	return ox*0.5 + 0.5, oz*0.5 + 0.5
}

// OctahedralGridDirections returns the grid*grid unit camera directions in row-major order (row*grid + col).
func OctahedralGridDirections(grid int, mode string) []math3d.Vec3 {
	dirs := make([]math3d.Vec3, 0, grid*grid)
	denom := float64(grid - 1)
	for row := range grid {
		v := float64(row) / denom
		for col := range grid {
			u := float64(col) / denom
			dirs = append(dirs, OctahedralDecode(u, v, mode))
		}
	}
	return dirs
}

// ImpostorCamera builds an orthographic camera tightly fitted to the bounding sphere (center, radius) viewing from unit direction dir.
func ImpostorCamera(center math3d.Vec3, radius float32, dir math3d.Vec3, aspect float32) *scene3d.Camera {
	if aspect <= 0 {
		aspect = 1
	}
	if radius < 1e-4 {
		radius = 1e-4
	}
	dir = dir.Norm()
	up := safeImpostorUp(dir)
	dist := radius*2.5 + 1.0
	pos := center.Add(dir.Scale(dist))
	orthoH := radius * 2.0
	if aspect < 1 {
		orthoH /= aspect
	}
	cam := scene3d.NewOrthographicCamera(pos, orthoH, aspect, 0.05, dist+radius*2.0+1.0)
	cam.LookAt(center, up)
	return cam
}

func safeImpostorUp(dir math3d.Vec3) math3d.Vec3 {
	if math.Abs(float64(dir.Y)) > 0.995 {
		if dir.Y > 0 {
			return math3d.Vec3{Z: -1}
		}
		return math3d.Vec3{Z: 1}
	}
	return math3d.Vec3{Y: 1}
}

// boundingSphere returns a tight bounding sphere centered at bounds.Center() enclosing every posed vertex of target (or all visible drawables when target is empty).
func boundingSphere(b *scenemodel.Built, target string, bounds math3d.AABB) (math3d.Vec3, float32, error) {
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

// CompanionCell renders the pixel-aligned camera-space normal and linear depth cells of kiln sprite -normal-map and -depth-map for one beauty cell rendered through cam: depth 0 is sphereRadius in front of sphereCenter and 1 sphereRadius behind it, and with transparent the cells take beauty's alpha.
func CompanionCell(built *scenemodel.Built, cam *scene3d.Camera, beauty *image.RGBA, sphereCenter math3d.Vec3, sphereRadius float32, w, h int, transparent, wantNormal, wantDepth bool) (normalImg, depthImg *image.RGBA) {
	c := renderCompanionCells(built, cam, beauty, sphereCenter, sphereRadius, w, h, transparent, companionWant{normal: wantNormal, depth: wantDepth})
	return c.normal, c.depth
}

// companionWant selects the companion cells renderCompanionCells draws.
type companionWant struct {
	normal, depth, emission, mask bool
}

func (c companionWant) any() bool { return c.normal || c.depth || c.emission || c.mask }

// companionCells are the companion cells of one beauty cell; a cell not wanted is nil.
type companionCells struct {
	normal, depth, emission, mask *image.RGBA
}

// renderCompanionCells rasterizes one deterministic CPU G-buffer for cam and produces the wanted pixel-aligned companion cells, whose alpha matches beauty when transparent is true: camera-space normal, linear depth, the emission pass and the MaskChannels mask.
func renderCompanionCells(
	built *scenemodel.Built,
	cam *scene3d.Camera,
	beauty *image.RGBA,
	sphereCenter math3d.Vec3,
	sphereRadius float32,
	w, h int,
	transparent bool,
	want companionWant,
) companionCells {
	var out companionCells
	if !want.any() {
		return out
	}
	gb := renderpasses.RenderGBuffer(built, cam, w, h, image.Rectangle{})
	right := cam.Right()
	up := cam.Up()
	negFwd := cam.Forward().Scale(-1)

	var nearZ, farZ float32
	if sphereRadius > 1e-4 {
		view := cam.ViewMatrix()
		centerZ := -view.TransformPoint(sphereCenter).Z
		nearZ = max(float32(0), centerZ-sphereRadius)
		farZ = centerZ + sphereRadius
	}
	if farZ <= nearZ {
		nearZ, farZ = cam.Projection.Near, cam.Projection.Far
		if farZ <= nearZ {
			nearZ, farZ = 0.1, 100
		}
	}
	invSpan := float32(1) / (farZ - nearZ)

	if want.normal {
		out.normal = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if want.depth {
		out.depth = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if want.emission {
		out.emission = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if want.mask {
		out.mask = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	put := func(img *image.RGBA, off int, r, g, b, a uint8) {
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = premulRGBA(r, g, b, a)
	}

	for y := range h {
		for x := range w {
			ba := uint8(255)
			if transparent {
				if beauty != nil {
					ba = beauty.Pix[y*beauty.Stride+x*4+3]
				} else {
					ba = 0
				}
				if ba == 0 {
					continue
				}
			}
			idx := y*w + x
			hit := gb.Hit[idx]
			hi := idx
			if !hit && transparent {
				// Dilate from the nearest hit in a 3x3 neighborhood so anti-aliased beauty edges and pixel-art outlines get clean companion values.
				hi, hit = nearestGBufferHit(gb, x, y)
			}
			off := y*w*4 + x*4
			if want.normal {
				var r, g, b uint8 = 128, 128, 255
				if hit {
					r, g, b = encodeCameraNormal(gb.Normal[hi], right, up, negFwd)
				}
				put(out.normal, off, r, g, b, ba)
			}
			if want.depth {
				var g uint8 = 255
				if hit {
					d := (gb.ViewZ[hi] - nearZ) * invSpan
					if d < 0 {
						d = 0
					} else if d > 1 {
						d = 1
					}
					g = clampByte(float64(d) * 255)
				}
				put(out.depth, off, g, g, g, ba)
			}
			if want.emission {
				var r, g, b uint8
				if hit {
					r, g, b = renderpasses.EmissionSRGB(gb.Emission[hi])
				}
				put(out.emission, off, r, g, b, ba)
			}
			if want.mask {
				var r, g, b uint8
				if hit {
					r, g = renderpasses.UnitByte(gb.Metallic[hi]), renderpasses.UnitByte(gb.Roughness[hi])
					b = uint8(min(gb.MatID[hi], 255))
				}
				put(out.mask, off, r, g, b, ba)
			}
		}
	}
	return out
}

// nearestGBufferHit searches the 8 immediate neighbors of (x, y) in deterministic order (cardinals before diagonals) for a hit pixel.
func nearestGBufferHit(gb *renderpasses.GBuffer, x, y int) (int, bool) {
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

// encodeCameraNormal projects a world-space surface normal into camera/tangent space (+X right, +Y up, +Z toward camera) and encodes it into [0..255] RGB.
func encodeCameraNormal(wn, right, up, negFwd math3d.Vec3) (uint8, uint8, uint8) {
	cn := math3d.Vec3{
		X: wn.Dot(right),
		Y: wn.Dot(up),
		Z: wn.Dot(negFwd),
	}
	if cn.LenSq() > 1e-12 {
		cn = cn.Norm()
	} else {
		cn = math3d.Vec3{Z: 1}
	}
	return clampByte(float64(cn.X*0.5+0.5) * 255),
		clampByte(float64(cn.Y*0.5+0.5) * 255),
		clampByte(float64(cn.Z*0.5+0.5) * 255)
}

func premulRGBA(r, g, b, a uint8) (uint8, uint8, uint8, uint8) {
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

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}
