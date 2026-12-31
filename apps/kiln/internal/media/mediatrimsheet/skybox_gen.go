package mediatrimsheet

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// SkyboxPreset selects a procedural skybox shader. Its names differ from the mediatexspecaa.TexSkyPreset ones, since kiln gen tex sky offers both sets as one -style.
type SkyboxPreset string

const (
	SkyboxPresetHazyDay     SkyboxPreset = "hazy-day"
	SkyboxPresetDusk        SkyboxPreset = "dusk"
	SkyboxPresetNightStars  SkyboxPreset = "night-stars"
	SkyboxPresetNebula      SkyboxPreset = "nebula"
	SkyboxPresetStormy      SkyboxPreset = "stormy"
	SkyboxPresetAlienRing   SkyboxPreset = "alien-ring"
	SkyboxPresetDungeonVoid SkyboxPreset = "dungeon-void"
)

// SkyboxFormat selects which texture outputs to bake.
type SkyboxFormat string

const (
	SkyboxFormatCubemap  SkyboxFormat = "cubemap"
	SkyboxFormatEquirect SkyboxFormat = "equirect"
	SkyboxFormatBoth     SkyboxFormat = "both"
)

// CubemapFace identifies one of the 6 OpenGL/Unity/Unreal cubemap faces.
type CubemapFace string

const (
	CubemapPX CubemapFace = "px"
	CubemapNX CubemapFace = "nx"
	CubemapPY CubemapFace = "py"
	CubemapNY CubemapFace = "ny"
	CubemapPZ CubemapFace = "pz"
	CubemapNZ CubemapFace = "nz"
)

const (
	DefaultSkyboxPreset   = SkyboxPresetHazyDay
	DefaultSkyboxFormat   = SkyboxFormatCubemap
	DefaultSkyboxFaceSize = 512
	MinSkyboxFaceSize     = 16
	MaxSkyboxFaceSize     = 4096
	DefaultSkyboxSeed     = int64(1)
)

// SkyboxPresets returns all valid preset names in canonical order.
func SkyboxPresets() []string {
	return []string{
		string(SkyboxPresetHazyDay),
		string(SkyboxPresetDusk),
		string(SkyboxPresetNightStars),
		string(SkyboxPresetNebula),
		string(SkyboxPresetStormy),
		string(SkyboxPresetAlienRing),
		string(SkyboxPresetDungeonVoid),
	}
}

// ParseSkyboxPreset normalizes and validates a preset name.
func ParseSkyboxPreset(s string) (SkyboxPreset, error) {
	switch SkyboxPreset(strings.ToLower(strings.TrimSpace(s))) {
	case SkyboxPresetHazyDay:
		return SkyboxPresetHazyDay, nil
	case SkyboxPresetDusk:
		return SkyboxPresetDusk, nil
	case SkyboxPresetNightStars:
		return SkyboxPresetNightStars, nil
	case SkyboxPresetNebula:
		return SkyboxPresetNebula, nil
	case SkyboxPresetStormy:
		return SkyboxPresetStormy, nil
	case SkyboxPresetAlienRing:
		return SkyboxPresetAlienRing, nil
	case SkyboxPresetDungeonVoid:
		return SkyboxPresetDungeonVoid, nil
	default:
		return "", fmt.Errorf("unknown preset %q (expected one of: %s)", s, strings.Join(SkyboxPresets(), ", "))
	}
}

// SkyboxFormats returns all valid format names in canonical order.
func SkyboxFormats() []string {
	return []string{
		string(SkyboxFormatCubemap),
		string(SkyboxFormatEquirect),
		string(SkyboxFormatBoth),
	}
}

// ParseSkyboxFormat normalizes and validates a format name.
func ParseSkyboxFormat(s string) (SkyboxFormat, error) {
	switch SkyboxFormat(strings.ToLower(strings.TrimSpace(s))) {
	case SkyboxFormatCubemap:
		return SkyboxFormatCubemap, nil
	case SkyboxFormatEquirect:
		return SkyboxFormatEquirect, nil
	case SkyboxFormatBoth:
		return SkyboxFormatBoth, nil
	default:
		return "", fmt.Errorf("unknown format %q (expected one of: %s)", s, strings.Join(SkyboxFormats(), ", "))
	}
}

// CubemapFaces returns the 6 cubemap faces in canonical order.
func CubemapFaces() []CubemapFace {
	return []CubemapFace{
		CubemapPX,
		CubemapNX,
		CubemapPY,
		CubemapNY,
		CubemapPZ,
		CubemapNZ,
	}
}

// SkyboxOptions controls procedural skybox generation.
type SkyboxOptions struct {
	Preset       SkyboxPreset
	Format       SkyboxFormat
	FaceSize     int
	Width        int     // equirectangular width in pixels (0 = 2*FaceSize)
	Height       int     // equirectangular height in pixels (0 = FaceSize)
	SunAzimuth   float64 // degrees; 0=+X, 90=+Z
	SunElevation float64 // degrees; -90..90
	Clouds       float64 // 0..1
	Stars        float64 // 0..1
	Seed         int64
}

// DefaultSkyboxOptions returns preset-tuned defaults for preset (or hazy-day if empty).
func DefaultSkyboxOptions(preset SkyboxPreset) SkyboxOptions {
	if preset == "" {
		preset = DefaultSkyboxPreset
	}
	opts := SkyboxOptions{
		Preset:       preset,
		Format:       DefaultSkyboxFormat,
		FaceSize:     DefaultSkyboxFaceSize,
		SunAzimuth:   45,
		SunElevation: 32,
		Clouds:       0.45,
		Stars:        0.0,
		Seed:         DefaultSkyboxSeed,
	}
	switch preset {
	case SkyboxPresetHazyDay:
		opts.SunAzimuth = 45
		opts.SunElevation = 36
		opts.Clouds = 0.45
		opts.Stars = 0.0
	case SkyboxPresetDusk:
		opts.SunAzimuth = 250
		opts.SunElevation = 6
		opts.Clouds = 0.55
		opts.Stars = 0.18
	case SkyboxPresetNightStars:
		opts.SunAzimuth = 215
		opts.SunElevation = 34
		opts.Clouds = 0.12
		opts.Stars = 0.90
	case SkyboxPresetNebula:
		opts.SunAzimuth = 120
		opts.SunElevation = 18
		opts.Clouds = 0.80
		opts.Stars = 0.95
	case SkyboxPresetStormy:
		opts.SunAzimuth = 60
		opts.SunElevation = 28
		opts.Clouds = 0.85
		opts.Stars = 0.0
	case SkyboxPresetAlienRing:
		opts.SunAzimuth = 310
		opts.SunElevation = 24
		opts.Clouds = 0.28
		opts.Stars = 0.65
	case SkyboxPresetDungeonVoid:
		opts.SunAzimuth = 180
		opts.SunElevation = 10
		opts.Clouds = 0.50
		opts.Stars = 0.35
	}
	return opts
}

// Validate checks all SkyboxOptions fields.
func (o SkyboxOptions) Validate() error {
	if _, err := ParseSkyboxPreset(string(o.Preset)); err != nil {
		return err
	}
	if _, err := ParseSkyboxFormat(string(o.Format)); err != nil {
		return err
	}
	if o.FaceSize < MinSkyboxFaceSize || o.FaceSize > MaxSkyboxFaceSize {
		return fmt.Errorf("face-size must be between %d and %d, got %d", MinSkyboxFaceSize, MaxSkyboxFaceSize, o.FaceSize)
	}
	if o.Width < 0 || o.Height < 0 {
		return fmt.Errorf("width and height must not be negative, got %dx%d", o.Width, o.Height)
	}
	if math.IsNaN(o.SunAzimuth) || math.IsInf(o.SunAzimuth, 0) {
		return fmt.Errorf("sun-azimuth must be finite, got %v", o.SunAzimuth)
	}
	if math.IsNaN(o.SunElevation) || math.IsInf(o.SunElevation, 0) || o.SunElevation < -90 || o.SunElevation > 90 {
		return fmt.Errorf("sun-elevation must be in [-90, 90], got %v", o.SunElevation)
	}
	if math.IsNaN(o.Clouds) || math.IsInf(o.Clouds, 0) || o.Clouds < 0 || o.Clouds > 1 {
		return fmt.Errorf("clouds must be in [0, 1], got %v", o.Clouds)
	}
	if math.IsNaN(o.Stars) || math.IsInf(o.Stars, 0) || o.Stars < 0 || o.Stars > 1 {
		return fmt.Errorf("stars must be in [0, 1], got %v", o.Stars)
	}
	return nil
}

// SkyboxSeamReport summarizes pixel continuity across all 12 shared cubemap edges.
type SkyboxSeamReport struct {
	EdgesChecked     int     `json:"edgesChecked"`
	MaxChannelDiff   int     `json:"maxChannelDiff"`
	MeanChannelDiff  float64 `json:"meanChannelDiff"`
	InteriorMeanDiff float64 `json:"interiorMeanDiff"`
	Seamless         bool    `json:"seamless"`
}

// SkyboxMetadata describes a baked skybox for engine integration and skybox.json.
type SkyboxMetadata struct {
	Preset         string            `json:"preset"`
	Format         string            `json:"format"`
	FaceSize       int               `json:"faceSize"`
	EquirectWidth  int               `json:"equirectWidth,omitempty"`
	EquirectHeight int               `json:"equirectHeight,omitempty"`
	Seed           int64             `json:"seed"`
	SunAzimuth     float64           `json:"sunAzimuth"`
	SunElevation   float64           `json:"sunElevation"`
	Clouds         float64           `json:"clouds"`
	Stars          float64           `json:"stars"`
	SunDirection   [3]float64        `json:"sunDirection"`
	ZenithColor    [3]float64        `json:"zenithColor"`
	HorizonColor   [3]float64        `json:"horizonColor"`
	GroundColor    [3]float64        `json:"groundColor"`
	SeamContinuity *SkyboxSeamReport `json:"seamContinuity,omitempty"`
	Files          map[string]string `json:"files,omitempty"`
}

// SkyboxResult holds baked skybox images and metadata.
type SkyboxResult struct {
	Faces    map[CubemapFace]*image.NRGBA
	Equirect *image.NRGBA
	Metadata SkyboxMetadata
}

// CubemapDirection returns the normalized 3D unit direction for a cubemap face
// at face-local coordinates (u, v) in [-1, 1], where u increases left-to-right
// and v increases bottom-to-top (v = +1 at the top edge y = 0).
// Matches OpenGL / Unity / Unreal cubemap face orientation.
func CubemapDirection(face CubemapFace, u, v float64) (dx, dy, dz float64) {
	switch face {
	case CubemapPX:
		dx, dy, dz = 1, v, -u
	case CubemapNX:
		dx, dy, dz = -1, v, u
	case CubemapPY:
		dx, dy, dz = u, 1, -v
	case CubemapNY:
		dx, dy, dz = u, -1, v
	case CubemapPZ:
		dx, dy, dz = u, v, 1
	case CubemapNZ:
		dx, dy, dz = -u, v, -1
	default:
		dx, dy, dz = 0, 1, 0
	}
	inv := 1.0 / math.Sqrt(dx*dx+dy*dy+dz*dz)
	return dx * inv, dy * inv, dz * inv
}

// EquirectDirection returns the normalized 3D unit direction for an equirectangular
// coordinate (u, v) in [0, 1], where u wraps horizontally across 360 degrees
// and v = 0 is zenith (+Y), v = 1 is nadir (-Y).
func EquirectDirection(u, v float64) (dx, dy, dz float64) {
	theta := (u - 0.5) * 2.0 * math.Pi
	phi := (0.5 - v) * math.Pi
	cosPhi := math.Cos(phi)
	return cosPhi * math.Cos(theta), math.Sin(phi), cosPhi * math.Sin(theta)
}

// GenerateSkybox bakes seamless cubemap faces and/or an equirectangular skybox.
func GenerateSkybox(opts SkyboxOptions) (*SkyboxResult, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}

	shader := newSkyboxShader(opts)
	sky := func(dx, dy, dz float64) color.NRGBA { return shader.evalSRGB(sbVec3{dx, dy, dz}) }
	var equirect *image.NRGBA
	if opts.Format != SkyboxFormatCubemap {
		equirect = renderEquirect(shader, cmp.Or(opts.Width, opts.FaceSize*2), cmp.Or(opts.Height, opts.FaceSize))
	}
	return LayOutSky(sky, equirect, SkyboxMetadata{
		Preset:       string(opts.Preset),
		Format:       string(opts.Format),
		FaceSize:     opts.FaceSize,
		Seed:         opts.Seed,
		SunAzimuth:   opts.SunAzimuth,
		SunElevation: opts.SunElevation,
		Clouds:       opts.Clouds,
		Stars:        opts.Stars,
		SunDirection: [3]float64{shader.sunDir.x, shader.sunDir.y, shader.sunDir.z},
	}), nil
}

// SkyColor returns the display colour a sky shows in a unit world direction, with +Y up.
type SkyColor func(dx, dy, dz float64) color.NRGBA

// LayOutSky lays a sky out as meta.Format says: it renders the six faces of meta.FaceSize from sky unless the format is equirect, keeps equirect, the sky's equirectangular image, which is nil for the cubemap format, and fills the metadata measured from them.
func LayOutSky(sky SkyColor, equirect *image.NRGBA, meta SkyboxMetadata) *SkyboxResult {
	for i, v := range meta.SunDirection {
		meta.SunDirection[i] = sbRound4(v)
	}
	meta.ZenithColor = sampleSkyColor(sky, sbVec3{0, 1, 0})
	meta.HorizonColor = sampleHorizonColor(sky)
	meta.GroundColor = sampleSkyColor(sky, sbVec3{0, -1, 0})
	res := &SkyboxResult{Equirect: equirect}
	if meta.Format != string(SkyboxFormatEquirect) {
		res.Faces = make(map[CubemapFace]*image.NRGBA, 6)
		for _, face := range CubemapFaces() {
			res.Faces[face] = renderCubemapFace(sky, face, meta.FaceSize)
		}
		report := VerifyCubemapSeams(res.Faces)
		meta.SeamContinuity = &report
	}
	if equirect != nil {
		meta.EquirectWidth, meta.EquirectHeight = equirect.Rect.Dx(), equirect.Rect.Dy()
	}
	res.Metadata = meta
	return res
}

func renderCubemapFace(sky SkyColor, face CubemapFace, size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	invN := 1.0 / float64(size)
	ParallelRows(size, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			v := 1.0 - 2.0*(float64(y)+0.5)*invN
			rowOff := y * img.Stride
			for x := 0; x < size; x++ {
				u := 2.0*(float64(x)+0.5)*invN - 1.0
				dx, dy, dz := CubemapDirection(face, u, v)
				c := sky(dx, dy, dz)
				off := rowOff + x*4
				img.Pix[off+0] = c.R
				img.Pix[off+1] = c.G
				img.Pix[off+2] = c.B
				img.Pix[off+3] = 255
			}
		}
	})
	return img
}

func renderEquirect(shader *skyboxShader, width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	invW := 1.0 / float64(width)
	invH := 1.0 / float64(height)
	ParallelRows(height, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			v := (float64(y) + 0.5) * invH
			phi := (0.5 - v) * math.Pi
			cosPhi := math.Cos(phi)
			sinPhi := math.Sin(phi)
			rowOff := y * img.Stride
			for x := 0; x < width; x++ {
				u := (float64(x) + 0.5) * invW
				theta := (u - 0.5) * 2.0 * math.Pi
				dir := sbVec3{cosPhi * math.Cos(theta), sinPhi, cosPhi * math.Sin(theta)}
				c := shader.evalSRGB(dir)
				off := rowOff + x*4
				img.Pix[off+0] = c.R
				img.Pix[off+1] = c.G
				img.Pix[off+2] = c.B
				img.Pix[off+3] = 255
			}
		}
	})
	return img
}

func ParallelRows(height int, fn func(y0, y1 int)) {
	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	if workers > height {
		workers = height
	}
	if workers <= 1 {
		fn(0, height)
		return
	}
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		y0 := w * height / workers
		y1 := (w + 1) * height / workers
		go func(a, b int) {
			defer wg.Done()
			fn(a, b)
		}(y0, y1)
	}
	wg.Wait()
}

// VerifyCubemapSeams measures pixel differences across all 12 shared edges of a cubemap.
func VerifyCubemapSeams(faces map[CubemapFace]*image.NRGBA) SkyboxSeamReport {
	if len(faces) < 6 {
		return SkyboxSeamReport{}
	}
	px := faces[CubemapPX]
	if px == nil {
		return SkyboxSeamReport{}
	}
	n := px.Bounds().Dx()
	if n <= 0 {
		return SkyboxSeamReport{}
	}

	type edgeCoord func(i int) (int, int)
	top := func(i int) (int, int) { return i, 0 }
	topRev := func(i int) (int, int) { return n - 1 - i, 0 }
	bottom := func(i int) (int, int) { return i, n - 1 }
	bottomRev := func(i int) (int, int) { return n - 1 - i, n - 1 }
	left := func(i int) (int, int) { return 0, i }
	right := func(i int) (int, int) { return n - 1, i }

	type edgePair struct {
		aFace CubemapFace
		aAt   edgeCoord
		bFace CubemapFace
		bAt   edgeCoord
	}
	pairs := []edgePair{
		// 4 equatorial vertical seams
		{CubemapPX, right, CubemapNZ, left},
		{CubemapNZ, right, CubemapNX, left},
		{CubemapNX, right, CubemapPZ, left},
		{CubemapPZ, right, CubemapPX, left},
		// 4 top (+Y) seams
		{CubemapPY, bottom, CubemapPZ, top},
		{CubemapPY, top, CubemapNZ, topRev},
		{CubemapPY, right, CubemapPX, topRev},
		{CubemapPY, left, CubemapNX, top},
		// 4 bottom (-Y) seams
		{CubemapNY, top, CubemapPZ, bottom},
		{CubemapNY, bottom, CubemapNZ, bottomRev},
		{CubemapNY, right, CubemapPX, bottom},
		{CubemapNY, left, CubemapNX, bottomRev},
	}

	maxDiff := 0
	var totalDiff int64
	var totalChannels int64
	var interiorDiff int64
	var interiorChannels int64

	for _, p := range pairs {
		imgA := faces[p.aFace]
		imgB := faces[p.bFace]
		if imgA == nil || imgB == nil {
			continue
		}
		for i := 0; i < n; i++ {
			ax, ay := p.aAt(i)
			bx, by := p.bAt(i)
			aOff := ay*imgA.Stride + ax*4
			bOff := by*imgB.Stride + bx*4
			for ch := 0; ch < 3; ch++ {
				d := int(imgA.Pix[aOff+ch]) - int(imgB.Pix[bOff+ch])
				if d < 0 {
					d = -d
				}
				if d > maxDiff {
					maxDiff = d
				}
				totalDiff += int64(d)
				totalChannels++
			}
			// Compare against 1-pixel interior neighbor along the same boundary for scale-independent continuity check.
			if n >= 2 {
				iax, iay := ax, ay
				if ax == 0 {
					iax = 1
				} else if ax == n-1 {
					iax = n - 2
				} else if ay == 0 {
					iay = 1
				} else if ay == n-1 {
					iay = n - 2
				}
				iaOff := iay*imgA.Stride + iax*4
				for ch := 0; ch < 3; ch++ {
					d := int(imgA.Pix[aOff+ch]) - int(imgA.Pix[iaOff+ch])
					if d < 0 {
						d = -d
					}
					interiorDiff += int64(d)
					interiorChannels++
				}
			}
		}
	}

	meanDiff := 0.0
	if totalChannels > 0 {
		meanDiff = float64(totalDiff) / float64(totalChannels)
	}
	intMean := 0.0
	if interiorChannels > 0 {
		intMean = float64(interiorDiff) / float64(interiorChannels)
	}
	return SkyboxSeamReport{
		EdgesChecked:     len(pairs),
		MaxChannelDiff:   maxDiff,
		MeanChannelDiff:  sbRound4(meanDiff),
		InteriorMeanDiff: sbRound4(intMean),
		Seamless:         meanDiff <= math.Max(8.0, intMean*1.6+2.0),
	}
}

// --- Vector & color math ---

type sbVec3 struct {
	x, y, z float64
}

func (v sbVec3) Add(o sbVec3) sbVec3 { return sbVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v sbVec3) sub(o sbVec3) sbVec3 { return sbVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v sbVec3) mul(s float64) sbVec3 { return sbVec3{v.x * s, v.y * s, v.z * s} }

func (v sbVec3) hadamard(o sbVec3) sbVec3 { return sbVec3{v.x * o.x, v.y * o.y, v.z * o.z} }

func (v sbVec3) dot(o sbVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v sbVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v sbVec3) cross(o sbVec3) sbVec3 {
	return sbVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v sbVec3) norm() sbVec3 {
	l := v.length()
	if l == 0 {
		return sbVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}

func sbMix3(a, b sbVec3, t float64) sbVec3 {
	t = mediatexpack.Clamp01(t)
	return sbVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func sbRound4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// --- Deterministic 3D noise & stars (pure functions of 3D position / direction) ---

func sbHash3(ix, iy, iz int64, seed uint64) uint64 {
	h := seed ^ 0x9e3779b97f4a7c15
	h ^= uint64(ix) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0x94d049bb133111eb
	h ^= uint64(iy) * 0x517cc1b727220a95
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= uint64(iz) * 0xd6e8feb86659fd93
	h ^= h >> 31
	return h
}

func sbHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func sbValueNoise3(p sbVec3, seed uint64) float64 {
	fx := math.Floor(p.x)
	fy := math.Floor(p.y)
	fz := math.Floor(p.z)
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	tx, ty, tz := p.x-fx, p.y-fy, p.z-fz
	// Quintic fade curve for C2 continuity across cell boundaries.
	ux := tx * tx * tx * (tx*(tx*6-15) + 10)
	uy := ty * ty * ty * (ty*(ty*6-15) + 10)
	uz := tz * tz * tz * (tz*(tz*6-15) + 10)

	c000 := sbHashFloat(sbHash3(ix, iy, iz, seed))
	c100 := sbHashFloat(sbHash3(ix+1, iy, iz, seed))
	c010 := sbHashFloat(sbHash3(ix, iy+1, iz, seed))
	c110 := sbHashFloat(sbHash3(ix+1, iy+1, iz, seed))
	c001 := sbHashFloat(sbHash3(ix, iy, iz+1, seed))
	c101 := sbHashFloat(sbHash3(ix+1, iy, iz+1, seed))
	c011 := sbHashFloat(sbHash3(ix, iy+1, iz+1, seed))
	c111 := sbHashFloat(sbHash3(ix+1, iy+1, iz+1, seed))

	x00 := c000 + (c100-c000)*ux
	x10 := c010 + (c110-c010)*ux
	x01 := c001 + (c101-c001)*ux
	x11 := c011 + (c111-c011)*ux

	y0 := x00 + (x10-x00)*uy
	y1 := x01 + (x11-x01)*uy
	return y0 + (y1-y0)*uz
}

func sbFBM3(p sbVec3, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	q := p
	for i := 0; i < octaves; i++ {
		sum += amp * sbValueNoise3(q, seed+uint64(i)*0x9e3779b9)
		norm += amp
		// Rotate + scale slightly per octave to eliminate grid axis alignment.
		q = sbVec3{
			(q.x*0.80 - q.z*0.60) * 2.03,
			q.y * 2.01,
			(q.x*0.60 + q.z*0.80) * 2.03,
		}
		amp *= 0.5
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func sbRidgedFBM3(p sbVec3, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	q := p
	for i := 0; i < octaves; i++ {
		n := sbValueNoise3(q, seed+uint64(i)*0x517cc1b7)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		norm += amp
		q = sbVec3{
			(q.x*0.80 - q.z*0.60) * 2.05,
			q.y * 2.02,
			(q.x*0.60 + q.z*0.80) * 2.05,
		}
		amp *= 0.5
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// --- Procedural Skybox Shader ---

type skyboxShader struct {
	opts       SkyboxOptions
	seed       uint64
	sunDir     sbVec3
	seedOffset sbVec3

	// Alien ringed planet parameters
	planetDir    sbVec3
	planetRight  sbVec3
	planetUp     sbVec3
	planetDist   float64
	planetRadius float64
	ringNormal   sbVec3
	ringInner    float64
	ringOuter    float64

	// Galactic plane basis for night-stars Milky Way
	galNormal sbVec3
	galRight  sbVec3
	galFwd    sbVec3
}

func newSkyboxShader(opts SkyboxOptions) *skyboxShader {
	az := opts.SunAzimuth * math.Pi / 180.0
	el := opts.SunElevation * math.Pi / 180.0
	sunDir := sbVec3{
		math.Cos(el) * math.Cos(az),
		math.Sin(el),
		math.Cos(el) * math.Sin(az),
	}.norm()

	seed := uint64(opts.Seed)*0x9e3779b97f4a7c15 + 0x6a09e667f3bcc909
	offset := sbVec3{
		(sbHashFloat(sbHash3(11, 23, 37, seed)) - 0.5) * 40.0,
		(sbHashFloat(sbHash3(41, 53, 67, seed)) - 0.5) * 40.0,
		(sbHashFloat(sbHash3(71, 83, 97, seed)) - 0.5) * 40.0,
	}

	// Place ringed gas giant opposite-side of sun near the horizon for dramatic crescent lighting.
	planetAz := (opts.SunAzimuth + 135.0) * math.Pi / 180.0
	planetEl := 19.0 * math.Pi / 180.0
	planetDir := sbVec3{
		math.Cos(planetEl) * math.Cos(planetAz),
		math.Sin(planetEl),
		math.Cos(planetEl) * math.Sin(planetAz),
	}.norm()
	worldUp := sbVec3{0, 1, 0}
	planetRight := worldUp.cross(planetDir).norm()
	planetUp := planetDir.cross(planetRight).norm()
	// Tilted ring plane normal relative to planet frame.
	ringNormal := planetUp.mul(0.84).Add(planetRight.mul(0.36)).Add(planetDir.mul(0.40)).norm()

	// Tilted Milky Way galactic plane.
	galNormal := sbVec3{0.42, 0.72, -0.55}.norm()
	galRight := worldUp.cross(galNormal).norm()
	galFwd := galNormal.cross(galRight).norm()

	return &skyboxShader{
		opts:         opts,
		seed:         seed,
		sunDir:       sunDir,
		seedOffset:   offset,
		planetDir:    planetDir,
		planetRight:  planetRight,
		planetUp:     planetUp,
		planetDist:   3.8,
		planetRadius: 1.0,
		ringNormal:   ringNormal,
		ringInner:    1.32,
		ringOuter:    2.35,
		galNormal:    galNormal,
		galRight:     galRight,
		galFwd:       galFwd,
	}
}

func (s *skyboxShader) evalSRGB(dir sbVec3) color.NRGBA {
	lin := s.evalLinear(dir)
	r, g, b := acesToneMapSRGB(lin.x, lin.y, lin.z)
	return color.NRGBA{R: r, G: g, B: b, A: 255}
}

func sampleSkyColor(sky SkyColor, dir sbVec3) [3]float64 {
	c := sky(dir.x, dir.y, dir.z)
	return [3]float64{
		sbRound4(float64(c.R) / 255.0),
		sbRound4(float64(c.G) / 255.0),
		sbRound4(float64(c.B) / 255.0),
	}
}

func sampleHorizonColor(sky SkyColor) [3]float64 {
	var sumR, sumG, sumB float64
	const samples = 16
	for i := 0; i < samples; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(samples)
		dir := sbVec3{math.Cos(ang), 0.04, math.Sin(ang)}.norm()
		c := sky(dir.x, dir.y, dir.z)
		sumR += float64(c.R) / 255.0
		sumG += float64(c.G) / 255.0
		sumB += float64(c.B) / 255.0
	}
	return [3]float64{
		sbRound4(sumR / samples),
		sbRound4(sumG / samples),
		sbRound4(sumB / samples),
	}
}

func (s *skyboxShader) evalLinear(dir sbVec3) sbVec3 {
	switch s.opts.Preset {
	case SkyboxPresetHazyDay:
		return s.evalDay(dir)
	case SkyboxPresetDusk:
		return s.evalSunset(dir)
	case SkyboxPresetNightStars:
		return s.evalNightStars(dir)
	case SkyboxPresetNebula:
		return s.evalNebula(dir)
	case SkyboxPresetStormy:
		return s.evalOvercast(dir)
	case SkyboxPresetAlienRing:
		return s.evalAlienRing(dir)
	case SkyboxPresetDungeonVoid:
		return s.evalDungeonVoid(dir)
	default:
		return s.evalDay(dir)
	}
}

// evalDay renders a Rayleigh/Mie daytime sky with solar disc, wispy clouds, and warm horizon haze.
func (s *skyboxShader) evalDay(dir sbVec3) sbVec3 {
	y := dir.y
	sunDot := dir.dot(s.sunDir)

	// Atmospheric sky gradient (zenith -> mid -> warm horizon haze).
	zenith := sbVec3{0.055, 0.21, 0.62}
	midSky := sbVec3{0.20, 0.50, 0.90}
	horizon := sbVec3{0.72, 0.85, 0.96}
	warmHaze := sbVec3{0.98, 0.86, 0.72}

	tUp := mediatexpack.Clamp01(y)
	sky := sbMix3(horizon, midSky, math.Pow(tUp, 0.42))
	sky = sbMix3(sky, zenith, math.Pow(tUp, 1.15))

	// Warm horizon scattering around the sun azimuth.
	sunSide := math.Pow(mediatexpack.Clamp01(0.5+0.5*sunDot), 3.0)
	hazeBand := math.Exp(-math.Abs(y) * 7.5)
	sky = sbMix3(sky, warmHaze, hazeBand*sunSide*0.42)

	// Mie forward-scattering solar aureole + crisp solar disc with limb darkening.
	if y > -0.1 {
		mieHalo := math.Pow(mediatexpack.Clamp01(sunDot), 10.0)*0.22 + math.Pow(mediatexpack.Clamp01(sunDot), 96.0)*0.85
		sky = sky.Add(sbVec3{1.0, 0.92, 0.78}.mul(mieHalo))

		cosDisc := math.Cos(0.018) // ~1.03 deg radius for clear visual presence
		if sunDot > cosDisc {
			limb := mediatexpack.Clamp01((sunDot - cosDisc) / (1.0 - cosDisc))
			disc := math.Pow(limb, 0.35)
			sky = sky.Add(sbVec3{5.5, 4.9, 4.1}.mul(disc))
		}
	}

	// Optional stars if user explicitly boosts -stars on day preset.
	if s.opts.Stars > 0 && y > 0 {
		stars := s.evalStarfield(dir, s.opts.Stars*0.45, 0)
		sky = sky.Add(stars.mul(Smoothstep(0.05, 0.45, y)))
	}

	// Volumetric wispy clouds above horizon.
	if s.opts.Clouds > 0 && y > 0.005 {
		sky = s.blendClouds(sky, dir, s.opts.Clouds,
			sbVec3{1.10, 1.05, 0.98}, // sunlit top
			sbVec3{0.44, 0.52, 0.66}, // cool shadow base
			sbVec3{1.25, 1.12, 0.94}, // silver lining
			0.85,
		)
	}

	// Ground bounce below horizon with smooth horizon mist blend.
	if y < 0.02 {
		groundHaze := sbVec3{0.50, 0.55, 0.60}
		groundNadir := sbVec3{0.16, 0.19, 0.21}
		ground := sbMix3(groundHaze, groundNadir, math.Pow(mediatexpack.Clamp01(-y), 0.55))
		blend := Smoothstep(-0.04, 0.02, y)
		sky = sbMix3(ground, sky, blend)
	}
	return sky
}

// evalSunset renders golden-hour orange/magenta horizon, indigo zenith, and sunlit cloud undersides.
func (s *skyboxShader) evalSunset(dir sbVec3) sbVec3 {
	y := dir.y
	sunDot := dir.dot(s.sunDir)

	zenith := sbVec3{0.025, 0.038, 0.16}
	midViolet := sbVec3{0.28, 0.12, 0.28}
	horizonCool := sbVec3{0.58, 0.24, 0.32}
	horizonWarm := sbVec3{1.25, 0.42, 0.12}
	horizonGold := sbVec3{1.55, 0.78, 0.24}

	tUp := mediatexpack.Clamp01(y)
	sunSide := math.Pow(mediatexpack.Clamp01(0.5+0.5*sunDot), 2.4)
	horizonCol := sbMix3(horizonCool, horizonWarm, sunSide)
	horizonCol = sbMix3(horizonCol, horizonGold, math.Pow(mediatexpack.Clamp01(sunDot), 6.0)*0.65)

	sky := sbMix3(horizonCol, midViolet, math.Pow(tUp, 0.36))
	sky = sbMix3(sky, zenith, math.Pow(tUp, 0.95))

	// Golden Mie scattering + low solar disc.
	if y > -0.08 {
		glow := math.Pow(mediatexpack.Clamp01(sunDot), 6.0)*0.35 + math.Pow(mediatexpack.Clamp01(sunDot), 48.0)*1.15
		sky = sky.Add(sbVec3{1.2, 0.56, 0.18}.mul(glow))

		cosDisc := math.Cos(0.024)
		if sunDot > cosDisc {
			limb := mediatexpack.Clamp01((sunDot - cosDisc) / (1.0 - cosDisc))
			disc := math.Pow(limb, 0.4)
			sky = sky.Add(sbVec3{5.0, 2.8, 1.1}.mul(disc))
		}
	}

	// Early twilight stars near zenith.
	if s.opts.Stars > 0 && y > 0.12 {
		stars := s.evalStarfield(dir, s.opts.Stars*0.7, 0)
		sky = sky.Add(stars.mul(Smoothstep(0.12, 0.60, y)))
	}

	// Sunlit golden/coral cloud undersides against deep indigo tops.
	if s.opts.Clouds > 0 && y > 0.005 {
		sky = s.blendClouds(sky, dir, s.opts.Clouds,
			sbVec3{0.34, 0.18, 0.30}, // moody dusk top
			sbVec3{1.15, 0.45, 0.18}, // fiery sunlit underside
			sbVec3{1.65, 0.85, 0.30}, // bright golden rim
			1.15,
		)
	}

	if y < 0.02 {
		groundHaze := sbVec3{0.26, 0.14, 0.16}
		groundNadir := sbVec3{0.05, 0.04, 0.07}
		ground := sbMix3(groundHaze, groundNadir, math.Pow(mediatexpack.Clamp01(-y), 0.55))
		blend := Smoothstep(-0.04, 0.02, y)
		sky = sbMix3(ground, sky, blend)
	}
	return sky
}

// evalNightStars renders a deep midnight sky with multi-scale starfield, Milky Way dust band, and moon.
func (s *skyboxShader) evalNightStars(dir sbVec3) sbVec3 {
	y := dir.y
	moonDot := dir.dot(s.sunDir)

	zenith := sbVec3{0.003, 0.006, 0.018}
	horizon := sbVec3{0.018, 0.036, 0.075}
	sky := sbMix3(horizon, zenith, math.Pow(mediatexpack.Clamp01(y), 0.48))

	// Milky Way galactic dust band.
	galLat := dir.dot(s.galNormal)
	bandMask := math.Exp(-galLat * galLat * 14.0)
	if bandMask > 0.01 && y > -0.05 {
		gp := dir.mul(4.5).Add(s.seedOffset)
		warp := sbFBM3(gp.mul(0.8), 3, s.seed+101)
		mwGlow := sbFBM3(gp.Add(sbVec3{warp, warp * 0.7, -warp}), 4, s.seed+211)
		dustLane := sbRidgedFBM3(dir.mul(6.5).Add(s.seedOffset), 3, s.seed+307)
		mwIntensity := bandMask * Smoothstep(0.28, 0.82, mwGlow) * (1.0 - 0.65*Smoothstep(0.45, 0.88, dustLane))
		mwColor := sbMix3(sbVec3{0.07, 0.11, 0.22}, sbVec3{0.24, 0.22, 0.30}, mwGlow)
		horizonFade := Smoothstep(-0.05, 0.22, y)
		sky = sky.Add(mwColor.mul(mwIntensity * horizonFade * (0.35 + 0.65*s.opts.Stars)))
	}

	// Multi-scale crisp twinkling starfield, denser inside the Milky Way band.
	if s.opts.Stars > 0 && y > -0.05 {
		stars := s.evalStarfield(dir, s.opts.Stars, bandMask*0.45)
		sky = sky.Add(stars.mul(Smoothstep(-0.05, 0.10, y)))
	}

	// Moon with procedural lunar maria and atmospheric silver halo.
	if y > -0.10 {
		halo := math.Pow(mediatexpack.Clamp01(moonDot), 12.0)*0.08 + math.Pow(mediatexpack.Clamp01(moonDot), 80.0)*0.28
		sky = sky.Add(sbVec3{0.55, 0.68, 0.90}.mul(halo))

		cosMoon := math.Cos(0.036)
		if moonDot > cosMoon {
			// Local 2D coordinates on lunar disc for subtle maria & crescent/full shading.
			worldUp := sbVec3{0, 1, 0}
			mRight := worldUp.cross(s.sunDir).norm()
			mUp := s.sunDir.cross(mRight).norm()
			rFrac := math.Sqrt(math.Max(0, 1.0-moonDot*moonDot)) / math.Sin(0.036)
			limb := Smoothstep(1.0, 0.90, rFrac)
			maria := sbFBM3(dir.mul(26.0).Add(s.seedOffset), 4, s.seed+409)
			albedo := Lerp(0.68, 1.05, Smoothstep(0.32, 0.72, maria))
			// Subtle crescent phase shading across the disc.
			lx := dir.dot(mRight) / math.Sin(0.036)
			ly := dir.dot(mUp) / math.Sin(0.036)
			lz := math.Sqrt(math.Max(0, 1.0-lx*lx-ly*ly))
			phaseLight := mediatexpack.Clamp01(lx*0.45 + ly*0.15 + lz*0.88)
			moonCol := sbVec3{0.92, 0.95, 1.02}.mul(albedo * (0.28 + 1.45*phaseLight))
			sky = sbMix3(sky, moonCol, limb)
		}
	}

	// Optional faint moonlit nocturnal clouds.
	if s.opts.Clouds > 0 && y > 0.005 {
		sky = s.blendClouds(sky, dir, s.opts.Clouds,
			sbVec3{0.04, 0.06, 0.11},
			sbVec3{0.012, 0.018, 0.032},
			sbVec3{0.20, 0.26, 0.38},
			0.55,
		)
	}

	if y < 0.02 {
		groundHaze := sbVec3{0.014, 0.024, 0.048}
		groundNadir := sbVec3{0.003, 0.005, 0.010}
		ground := sbMix3(groundHaze, groundNadir, math.Pow(mediatexpack.Clamp01(-y), 0.55))
		blend := Smoothstep(-0.04, 0.02, y)
		sky = sbMix3(ground, sky, blend)
	}
	return sky
}

// evalNebula renders a full-sphere deep-space volumetric cosmic nebula with dense star clusters.
func (s *skyboxShader) evalNebula(dir sbVec3) sbVec3 {
	// Deep space background with subtle cosmic gradient.
	bg := sbMix3(sbVec3{0.003, 0.004, 0.014}, sbVec3{0.012, 0.005, 0.022}, 0.5+0.5*dir.y)

	// Domain-warped 3D volumetric nebula layers (full 360° sphere, no horizon cut).
	cloudStrength := 0.25 + 0.75*s.opts.Clouds
	p := dir.mul(1.8).Add(s.seedOffset)
	w1 := sbVec3{
		sbFBM3(p.Add(sbVec3{1.7, 9.2, 3.1}), 3, s.seed+503),
		sbFBM3(p.Add(sbVec3{8.3, 2.8, 5.4}), 3, s.seed+521),
		sbFBM3(p.Add(sbVec3{4.1, 6.5, 1.9}), 3, s.seed+541),
	}
	warped := p.Add(w1.sub(sbVec3{0.5, 0.5, 0.5}).mul(1.45))

	nPrimary := sbFBM3(warped, 4, s.seed+601)
	nFilaments := sbRidgedFBM3(warped.mul(1.4), 4, s.seed+641)
	nDust := sbFBM3(p.mul(1.5).Add(w1.mul(0.9)), 3, s.seed+677)

	// Layer 1: deep violet / magenta H-alpha emission clouds.
	magentaMask := Smoothstep(0.36, 0.80, nPrimary)
	col := bg.Add(sbVec3{0.48, 0.08, 0.34}.mul(magentaMask * 0.85 * cloudStrength))

	// Layer 2: luminous cyan / teal O-III filaments.
	cyanMask := Smoothstep(0.40, 0.88, nFilaments) * Smoothstep(0.30, 0.75, nPrimary)
	col = col.Add(sbVec3{0.06, 0.52, 0.68}.mul(cyanMask * 0.95 * cloudStrength))

	// Layer 3: warm golden star-forming core near sunDir.
	coreDot := mediatexpack.Clamp01(dir.dot(s.sunDir))
	coreGlow := math.Pow(coreDot, 5.0)*0.55 + math.Pow(coreDot, 24.0)*0.85
	col = col.Add(sbVec3{0.95, 0.55, 0.24}.mul(coreGlow * (0.4 + 0.6*nFilaments)))

	// Dark cosmic dust lanes for volumetric depth.
	dustAbsorb := Smoothstep(0.56, 0.84, nDust) * 0.62
	col = col.mul(1.0 - dustAbsorb)

	// Dense multi-scale star clusters concentrated in nebula regions.
	if s.opts.Stars > 0 {
		clusterBoost := mediatexpack.Clamp01(magentaMask*0.6 + cyanMask*0.6 + coreGlow*0.5)
		stars := s.evalStarfield(dir, s.opts.Stars, clusterBoost*0.65)
		col = col.Add(stars)
	}
	return col
}

// evalOvercast renders a soft diffused stormy cloud deck for moody outdoor levels.
func (s *skyboxShader) evalOvercast(dir sbVec3) sbVec3 {
	y := dir.y
	sunDot := dir.dot(s.sunDir)

	zenith := sbVec3{0.18, 0.21, 0.25}
	horizon := sbVec3{0.44, 0.47, 0.50}
	sky := sbMix3(horizon, zenith, math.Pow(mediatexpack.Clamp01(y), 0.52))

	// Soft diffused sun glow bleeding through the overcast deck.
	if y > -0.05 {
		diffusedSun := math.Pow(mediatexpack.Clamp01(sunDot), 5.0) * 0.14
		sky = sky.Add(sbVec3{0.85, 0.87, 0.90}.mul(diffusedSun))
	}

	// Thick billowy overcast cloud deck.
	if s.opts.Clouds > 0 && y > 0.002 {
		// Dome projection for realistic overhead cloud deck perspective.
		domeT := cloudDomeDist(y)
		cp := dir.mul(domeT * 0.48).Add(s.seedOffset)
		base := sbFBM3(cp, 5, s.seed+701)
		detail := sbFBM3(cp.mul(2.4), 3, s.seed+733)
		cover := mediatexpack.Clamp01(base*0.72 + detail*0.28)

		darkUnder := sbVec3{0.13, 0.15, 0.18}
		brightBreak := sbVec3{0.52, 0.55, 0.58}
		cloudCol := sbMix3(darkUnder, brightBreak, Smoothstep(0.28, 0.78, cover))
		// Subtle warm-grey scatter toward hidden sun.
		cloudCol = cloudCol.Add(sbVec3{0.10, 0.10, 0.11}.mul(math.Pow(mediatexpack.Clamp01(sunDot), 4.0) * cover))

		horizonFade := Smoothstep(0.002, 0.18, y)
		sky = sbMix3(sky, cloudCol, horizonFade*(0.35+0.65*s.opts.Clouds))
	}

	if y < 0.02 {
		groundHaze := sbVec3{0.34, 0.36, 0.38}
		groundNadir := sbVec3{0.11, 0.12, 0.13}
		ground := sbMix3(groundHaze, groundNadir, math.Pow(mediatexpack.Clamp01(-y), 0.55))
		blend := Smoothstep(-0.04, 0.02, y)
		sky = sbMix3(ground, sky, blend)
	}
	return sky
}

// evalAlienRing renders an exotic teal/violet atmosphere with a giant ringed gas planet on the horizon.
func (s *skyboxShader) evalAlienRing(dir sbVec3) sbVec3 {
	y := dir.y
	sunDot := dir.dot(s.sunDir)

	zenith := sbVec3{0.035, 0.018, 0.12}
	midTeal := sbVec3{0.035, 0.26, 0.34}
	horizonMint := sbVec3{0.26, 0.68, 0.62}
	horizonViolet := sbVec3{0.44, 0.22, 0.58}

	tUp := mediatexpack.Clamp01(y)
	sunSide := mediatexpack.Clamp01(0.5 + 0.5*sunDot)
	horizon := sbMix3(horizonViolet, horizonMint, sunSide)
	sky := sbMix3(horizon, midTeal, math.Pow(tUp, 0.38))
	sky = sbMix3(sky, zenith, math.Pow(tUp, 1.05))

	// Distant alien sun glow & crisp twin-tinted solar disc.
	if y > -0.05 {
		glow := math.Pow(mediatexpack.Clamp01(sunDot), 12.0)*0.22 + math.Pow(mediatexpack.Clamp01(sunDot), 96.0)*0.75
		sky = sky.Add(sbVec3{0.70, 1.05, 0.98}.mul(glow))
		cosDisc := math.Cos(0.014)
		if sunDot > cosDisc {
			limb := mediatexpack.Clamp01((sunDot - cosDisc) / (1.0 - cosDisc))
			sky = sky.Add(sbVec3{3.5, 4.8, 4.5}.mul(math.Pow(limb, 0.35)))
		}
	}

	// Stars visible through thin upper alien atmosphere.
	if s.opts.Stars > 0 && y > 0.05 {
		stars := s.evalStarfield(dir, s.opts.Stars*0.75, 0)
		sky = sky.Add(stars.mul(Smoothstep(0.05, 0.42, y)))
	}

	// Giant ringed gas planet above the horizon (analytical ray-sphere & ray-ring intersection).
	if y > -0.05 {
		sky = s.compositeRingedPlanet(sky, dir)
	}

	// Exotic translucent clouds drifting in front of the lower planet rim.
	if s.opts.Clouds > 0 && y > 0.005 {
		sky = s.blendClouds(sky, dir, s.opts.Clouds,
			sbVec3{0.45, 0.85, 0.80},
			sbVec3{0.16, 0.12, 0.28},
			sbVec3{0.78, 0.98, 0.94},
			0.75,
		)
	}

	if y < 0.02 {
		groundHaze := sbVec3{0.16, 0.24, 0.28}
		groundNadir := sbVec3{0.03, 0.04, 0.08}
		ground := sbMix3(groundHaze, groundNadir, math.Pow(mediatexpack.Clamp01(-y), 0.55))
		blend := Smoothstep(-0.04, 0.02, y)
		sky = sbMix3(ground, sky, blend)
	}
	return sky
}

func (s *skyboxShader) compositeRingedPlanet(sky, dir sbVec3) sbVec3 {
	// Planet center in viewer-centered coordinates.
	center := s.planetDir.mul(s.planetDist)
	oc := center.mul(-1.0) // origin (0,0,0) - center

	// Ray-sphere intersection: |t*dir - center|^2 = R^2
	b := oc.dot(dir)
	c := oc.dot(oc) - s.planetRadius*s.planetRadius
	disc := b*b - c
	hitPlanet := false
	tPlanet := math.Inf(1)
	if disc >= 0 {
		t := -b - math.Sqrt(disc)
		if t > 0 {
			hitPlanet = true
			tPlanet = t
		}
	}

	// Ray-ring plane intersection: (t*dir - center) . ringNormal = 0
	hitRing := false
	tRing := math.Inf(1)
	var ringHitPos sbVec3
	var ringR float64
	denom := dir.dot(s.ringNormal)
	if math.Abs(denom) > 1e-5 {
		t := center.dot(s.ringNormal) / denom
		if t > 0 {
			p := dir.mul(t).sub(center)
			r := p.length()
			if r >= s.ringInner && r <= s.ringOuter {
				hitRing = true
				tRing = t
				ringHitPos = p
				ringR = r
			}
		}
	}

	if !hitPlanet && !hitRing {
		return sky
	}

	horizonAtm := Smoothstep(-0.02, 0.20, dir.y)

	evalRing := func() (sbVec3, float64) {
		rf := (ringR - s.ringInner) / (s.ringOuter - s.ringInner)
		// Multi-band concentric ring profile with Cassini-like division gap.
		bands := 0.5 + 0.5*math.Sin(rf*38.0)
		fine := 0.5 + 0.5*math.Sin(rf*115.0+1.2)
		cassini := 1.0 - Smoothstep(0.56, 0.59, rf)*(1.0-Smoothstep(0.64, 0.67, rf))
		edgeFade := Smoothstep(0.0, 0.08, rf) * Smoothstep(1.0, 0.90, rf)
		alpha := mediatexpack.Clamp01((0.35 + 0.45*bands + 0.20*fine) * cassini * edgeFade * 0.85)

		// Planet shadow cast onto rings along sunDir.
		shadow := 1.0
		proj := ringHitPos.dot(s.sunDir)
		if proj < 0 {
			perp := ringHitPos.sub(s.sunDir.mul(proj)).length()
			shadow = Smoothstep(s.planetRadius*0.96, s.planetRadius*1.04, perp)
		}

		baseCol := sbMix3(sbVec3{0.58, 0.78, 0.82}, sbVec3{0.86, 0.70, 0.92}, rf)
		ringCol := baseCol.mul(0.18 + 0.95*shadow)
		return ringCol, alpha * horizonAtm
	}

	evalPlanet := func() (sbVec3, float64) {
		hitPos := dir.mul(tPlanet)
		n := hitPos.sub(center).norm()
		// Gas giant turbulent latitude bands.
		lat := n.dot(s.ringNormal)
		turb := sbFBM3(n.mul(3.5).Add(s.seedOffset), 4, s.seed+809) - 0.5
		bandCoord := lat*7.0 + turb*1.6
		band := 0.5 + 0.5*math.Sin(bandCoord*math.Pi)
		albedo := sbMix3(sbVec3{0.18, 0.48, 0.58}, sbVec3{0.62, 0.40, 0.74}, band)
		albedo = sbMix3(albedo, sbVec3{0.82, 0.88, 0.90}, Smoothstep(0.62, 0.92, sbFBM3(n.mul(6.0), 3, s.seed+823))*0.35)

		// Diffuse solar illumination + atmospheric limb scattering.
		ndotl := mediatexpack.Clamp01(n.dot(s.sunDir))
		// Ring shadow cast onto planet surface.
		ringShadow := 1.0
		sDenom := s.sunDir.dot(s.ringNormal)
		if math.Abs(sDenom) > 1e-5 {
			ts := -hitPos.sub(center).dot(s.ringNormal) / sDenom
			if ts > 0 {
				rp := hitPos.sub(center).Add(s.sunDir.mul(ts)).length()
				if rp >= s.ringInner && rp <= s.ringOuter {
					rf := (rp - s.ringInner) / (s.ringOuter - s.ringInner)
					cassini := 1.0 - Smoothstep(0.56, 0.59, rf)*(1.0-Smoothstep(0.64, 0.67, rf))
					ringShadow = 1.0 - 0.65*cassini
				}
			}
		}

		rim := math.Pow(mediatexpack.Clamp01(1.0-math.Abs(n.dot(dir))), 3.0)
		lit := albedo.mul(0.05 + 1.15*ndotl*ringShadow)
		lit = lit.Add(sbVec3{0.30, 0.82, 0.86}.mul(rim * (0.25 + 0.75*ndotl)))

		// Blend planet through foreground atmosphere so the dark side sits behind the sky.
		return lit, horizonAtm * 0.94
	}

	out := sky
	if hitRing && hitPlanet {
		if tRing < tPlanet {
			// Planet behind ring: composite planet first, then ring in front.
			pCol, pAlpha := evalPlanet()
			out = sbMix3(out, pCol, pAlpha)
			rCol, rAlpha := evalRing()
			out = sbMix3(out, rCol, rAlpha)
		} else {
			// Ring behind planet: composite ring first, then planet in front.
			rCol, rAlpha := evalRing()
			out = sbMix3(out, rCol, rAlpha)
			pCol, pAlpha := evalPlanet()
			out = sbMix3(out, pCol, pAlpha)
		}
		return out
	}
	if hitPlanet {
		pCol, pAlpha := evalPlanet()
		return sbMix3(out, pCol, pAlpha)
	}
	rCol, rAlpha := evalRing()
	return sbMix3(out, rCol, rAlpha)
}

// evalDungeonVoid renders a dark mystical cavern/boss-arena gradient with floating embers and mist.
func (s *skyboxShader) evalDungeonVoid(dir sbVec3) sbVec3 {
	y := dir.y
	sunDot := dir.dot(s.sunDir)

	zenith := sbVec3{0.008, 0.006, 0.016}
	midVoid := sbVec3{0.042, 0.024, 0.068}
	horizonMist := sbVec3{0.15, 0.055, 0.085}
	emberGlow := sbVec3{0.42, 0.11, 0.045}

	tUp := mediatexpack.Clamp01(y)
	sky := sbMix3(horizonMist, midVoid, math.Pow(tUp, 0.35))
	sky = sbMix3(sky, zenith, math.Pow(tUp, 0.95))

	// Brooding ember horizon glow modulated by azimuth noise and sunDir.
	hBand := math.Exp(-math.Abs(y) * 6.5)
	emberWave := sbFBM3(dir.mul(4.0).Add(s.seedOffset), 3, s.seed+907)
	sky = sky.Add(emberGlow.mul(hBand * (0.25 + 0.55*emberWave + 0.25*mediatexpack.Clamp01(sunDot))))

	// Curling volumetric cavern mist.
	if s.opts.Clouds > 0 && y > -0.15 {
		mp := dir.mul(3.2).Add(s.seedOffset)
		w := sbFBM3(mp.mul(0.9), 3, s.seed+941)
		mist := sbFBM3(mp.Add(sbVec3{w, w * 0.5, -w}), 4, s.seed+967)
		mistMask := Smoothstep(0.38, 0.82, mist) * math.Exp(-math.Max(0, y)*2.4) * s.opts.Clouds
		mistCol := sbMix3(sbVec3{0.08, 0.04, 0.12}, sbVec3{0.28, 0.09, 0.07}, hBand)
		sky = sbMix3(sky, mistCol, mistMask*0.75)
	}

	// Floating warm arcane embers / sparks drifting near and above the horizon.
	if s.opts.Stars > 0 && y > -0.05 && y < 0.72 {
		emberBand := Smoothstep(-0.05, 0.08, y) * Smoothstep(0.72, 0.18, y)
		embers := s.evalEmbers(dir, s.opts.Stars)
		sky = sky.Add(embers.mul(emberBand))
	}

	if y < 0.02 {
		groundHaze := sbVec3{0.08, 0.032, 0.048}
		groundNadir := sbVec3{0.008, 0.006, 0.012}
		ground := sbMix3(groundHaze, groundNadir, math.Pow(mediatexpack.Clamp01(-y), 0.50))
		blend := Smoothstep(-0.05, 0.02, y)
		sky = sbMix3(ground, sky, blend)
	}
	return sky
}

// cloudDomeDist computes the smooth ray-sphere distance to a curved cloud shell above the horizon.
func cloudDomeDist(dy float64) float64 {
	const earthR = 12.0
	const cloudH = 1.0
	y := math.Max(dy, 0.0)
	return math.Sqrt(earthR*earthR*y*y+2.0*earthR*cloudH+cloudH*cloudH) - earthR*y
}

// blendClouds evaluates volumetric 3D sky-dome clouds with directional self-shadowing and silver lining.
func (s *skyboxShader) blendClouds(sky, dir sbVec3, coverage float64, topCol, shadowCol, rimCol sbVec3, rimStrength float64) sbVec3 {
	domeT := cloudDomeDist(dir.y)
	p := dir.mul(domeT * 0.42).Add(s.seedOffset)

	base := sbFBM3(p, 5, s.seed+1009)
	detail := sbFBM3(p.mul(2.3).Add(sbVec3{3.1, -1.7, 2.4}), 3, s.seed+1031)
	raw := base*0.76 + detail*0.24

	// Coverage controls threshold: 0 -> clear, 1 -> overcast.
	thresh := Lerp(0.74, 0.30, coverage)
	density := Smoothstep(thresh, thresh+0.26, raw)
	if density <= 1e-4 {
		return sky
	}

	// Single-step directional optical depth sample toward sunDir for self-shadowing.
	pSun := p.Add(s.sunDir.mul(0.28))
	sunBase := sbFBM3(pSun, 4, s.seed+1009)
	sunDensity := Smoothstep(thresh, thresh+0.26, sunBase)
	lightTrans := math.Exp(-math.Max(0, sunDensity-density*0.35) * 2.2)

	cloudCol := sbMix3(shadowCol, topCol, mediatexpack.Clamp01(lightTrans))
	sunDot := mediatexpack.Clamp01(dir.dot(s.sunDir))
	silver := math.Pow(sunDot, 8.0) * (1.0 - density*0.55) * rimStrength
	cloudCol = cloudCol.Add(rimCol.mul(silver * 0.45))

	// Smooth horizon atmospheric fade so clouds dissolve seamlessly into horizon haze.
	horizonFade := Smoothstep(0.005, 0.20, dir.y)
	alpha := mediatexpack.Clamp01(density * horizonFade * (0.45 + 0.55*coverage))
	return sbMix3(sky, cloudCol, alpha)
}

// evalStarfield evaluates multi-scale crisp 3D cell stars on the unit sphere (zero UV seams).
func (s *skyboxShader) evalStarfield(dir sbVec3, intensity, clusterBoost float64) sbVec3 {
	var total sbVec3
	// Layer 1: bright hero stars (sparse, slightly larger crisp cores).
	total = total.Add(s.starLayer(dir, 36.0, 0.09+0.08*clusterBoost, 0.0038, 2.6, s.seed+2003))
	// Layer 2: medium field stars.
	total = total.Add(s.starLayer(dir, 78.0, 0.14+0.16*clusterBoost, 0.0024, 1.4, s.seed+2027))
	// Layer 3: faint dense star dust.
	total = total.Add(s.starLayer(dir, 140.0, 0.20+0.24*clusterBoost, 0.0016, 0.75, s.seed+2053))
	return total.mul(intensity)
}

// evalEmbers evaluates warm glowing floating sparks for dungeon-void.
func (s *skyboxShader) evalEmbers(dir sbVec3, intensity float64) sbVec3 {
	var total sbVec3
	scale := 48.0
	scaled := dir.mul(scale)
	cx := int64(math.Floor(scaled.x))
	cy := int64(math.Floor(scaled.y))
	cz := int64(math.Floor(scaled.z))

	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				ix, iy, iz := cx+dx, cy+dy, cz+dz
				h := sbHash3(ix, iy, iz, s.seed+3001)
				if sbHashFloat(h) > 0.11 {
					continue
				}
				rx := sbHashFloat(h ^ 0x123456789abcdef0)
				ry := sbHashFloat(sbHash3(ix, iy, iz, s.seed+3019))
				rz := sbHashFloat(sbHash3(ix, iy, iz, s.seed+3037))
				starPos := sbVec3{float64(ix) + rx, float64(iy) + ry, float64(iz) + rz}.norm()
				diff := dir.sub(starPos)
				d2 := diff.dot(diff)
				rad := 0.0045
				if d2 > rad*rad*9.0 {
					continue
				}
				glow := math.Exp(-d2 / (rad * rad))
				heat := sbHashFloat(sbHash3(ix, iy, iz, s.seed+3061))
				col := sbMix3(sbVec3{1.8, 0.45, 0.08}, sbVec3{2.4, 1.35, 0.35}, heat)
				total = total.Add(col.mul(glow))
			}
		}
	}
	return total.mul(intensity)
}

func (s *skyboxShader) starLayer(dir sbVec3, scale, prob, angularRadius, brightness float64, layerSeed uint64) sbVec3 {
	scaled := dir.mul(scale)
	cx := int64(math.Floor(scaled.x))
	cy := int64(math.Floor(scaled.y))
	cz := int64(math.Floor(scaled.z))

	invR2 := 1.0 / (angularRadius * angularRadius)
	cutoff := angularRadius * angularRadius * 12.0
	var out sbVec3

	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				ix, iy, iz := cx+dx, cy+dy, cz+dz
				h := sbHash3(ix, iy, iz, layerSeed)
				if sbHashFloat(h) > prob {
					continue
				}
				h2 := sbHash3(ix, iy, iz, layerSeed^0x5a5a5a5a5a5a5a5a)
				rx := float64(h2&0xffff) / 65536.0
				ry := float64((h2>>16)&0xffff) / 65536.0
				rz := float64((h2>>32)&0xffff) / 65536.0
				starDir := sbVec3{float64(ix) + rx, float64(iy) + ry, float64(iz) + rz}.norm()
				diff := dir.sub(starDir)
				d2 := diff.dot(diff)
				if d2 > cutoff {
					continue
				}
				// Twinkle / magnitude variation per star.
				mag := 0.30 + 0.70*math.Pow(float64((h2>>48)&0xffff)/65536.0, 1.8)
				core := math.Exp(-d2 * invR2)
				temp := float64((h>>16)&0xffff) / 65536.0
				tint := starTemperatureColor(temp)
				out = out.Add(tint.mul(core * mag * brightness))
			}
		}
	}
	return out
}

func starTemperatureColor(t float64) sbVec3 {
	switch {
	case t < 0.25:
		// Hot blue-white O/B star
		return sbMix3(sbVec3{0.68, 0.82, 1.15}, sbVec3{0.88, 0.94, 1.08}, t/0.25)
	case t < 0.65:
		// Crisp white A/F star
		return sbMix3(sbVec3{0.92, 0.95, 1.04}, sbVec3{1.02, 0.98, 0.90}, (t-0.25)/0.40)
	default:
		// Warm golden-orange G/K/M star
		return sbMix3(sbVec3{1.05, 0.92, 0.76}, sbVec3{1.15, 0.72, 0.48}, (t-0.65)/0.35)
	}
}

// acesToneMapSRGB applies an ACES-inspired filmic curve and linear-to-sRGB conversion.
func acesToneMapSRGB(r, g, b float64) (uint8, uint8, uint8) {
	return linearToSRGBByte(acesCurve(r)),
		linearToSRGBByte(acesCurve(g)),
		linearToSRGBByte(acesCurve(b))
}

func acesCurve(x float64) float64 {
	if x <= 0 {
		return 0
	}
	const (
		a = 2.51
		b = 0.03
		c = 2.43
		d = 0.59
		e = 0.14
	)
	return mediatexpack.Clamp01((x * (a*x + b)) / (x*(c*x+d) + e))
}

func linearToSRGBByte(v float64) uint8 {
	v = mediatexpack.Clamp01(v)
	var s float64
	if v <= 0.0031308 {
		s = 12.92 * v
	} else {
		s = 1.055*math.Pow(v, 1.0/2.4) - 0.055
	}
	u := math.Round(mediatexpack.Clamp01(s) * 255.0)
	if u < 0 {
		return 0
	}
	if u > 255 {
		return 255
	}
	return uint8(u)
}
