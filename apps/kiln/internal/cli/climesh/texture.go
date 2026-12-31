package climesh

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepalette"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TextureLibrary is what kiln texture reports of a preset of mediasprite's material library: how it was drawn, how far its edges are from tiling, and the spread of its channels.
type TextureLibrary struct {
	Description      string                      `json:"description"`
	Wear             float64                     `json:"wear"`
	NormalStrength   float64                     `json:"normalStrength"`
	TileabilityError float64                     `json:"tileabilityError"`
	AO               mediasprite.PBRChannelStats `json:"ao"`
	Roughness        mediasprite.PBRChannelStats `json:"roughness"`
	Metallic         mediasprite.PBRChannelStats `json:"metallic"`
}

type TextureResult struct {
	clicore.JSONResult
	Preset        string                 `json:"preset,omitempty"`
	Texture       string                 `json:"texture,omitempty"`
	Bake3D        string                 `json:"bake3d,omitempty"`
	SmartMaterial string                 `json:"smartMaterial,omitempty"`
	Margin        int                    `json:"margin,omitempty"`
	UVCoverage    float64                `json:"uvCoverage,omitempty"`
	From          string                 `json:"from,omitempty"`
	SeamBefore    *float64               `json:"seamBefore,omitempty"`
	SeamAfter     *float64               `json:"seamAfter,omitempty"`
	TilePreview   string                 `json:"tilePreview,omitempty"`
	Strip         string                 `json:"strip,omitempty"`
	Strips        []scenecore3.TrimStrip `json:"strips,omitempty"`
	Input         string                 `json:"input,omitempty"`
	Size          int                    `json:"size"`
	Height        int                    `json:"height"`
	Seed          int64                  `json:"seed"`
	Scale         float64                `json:"scale"`
	TileSize      float64                `json:"tileSize,omitempty"`
	// TexelSize is the metres one texel of a -wear atlas covers.
	TexelSize     float64           `json:"texelSize,omitempty"`
	Triplanar     bool              `json:"triplanar,omitempty"`
	File          string            `json:"file,omitempty"`
	Bytes         int               `json:"bytes,omitempty"`
	MaterialFile  string            `json:"materialFile,omitempty"`
	MapFiles      map[string]string `json:"mapFiles,omitempty"`
	MeanRoughness float64           `json:"meanRoughness"`
	MeanMetallic  float64           `json:"meanMetallic"`
	MeanAO        float64           `json:"meanAO"`
	MeanWear      float64           `json:"meanWear,omitempty"`
	MeanGrime     float64           `json:"meanGrime,omitempty"`
	// Library describes a preset of mediasprite's material library.
	Library *TextureLibrary `json:"library,omitempty"`
	Preview string          `json:"preview,omitempty"`
	// Surfaces says which surface -auto took each material for; plain ones keep their flat colour.
	Surfaces []scenesurface.Slot `json:"surfaces,omitempty"`
	// Mtlx is the MaterialX document -mtlx wrote, and Notes what it leaves out.
	Mtlx  string   `json:"mtlx,omitempty"`
	Notes []string `json:"notes,omitempty"`
}

func DecodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, lfsguard.Explain(path, fmt.Errorf("decode %s: %w", path, err))
	}
	return img, nil
}

func ParseRoughnessRange(s string) ([2]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) == 1 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return [2]float64{}, fmt.Errorf("-roughness %q must be a float or min,max in [0, 1]", s)
		}
		return [2]float64{v, v}, nil
	}
	if len(parts) != 2 {
		return [2]float64{}, fmt.Errorf("-roughness %q must be a float or min,max in [0, 1]", s)
	}
	v0, err0 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	v1, err1 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err0 != nil || err1 != nil || math.IsNaN(v0) || math.IsInf(v0, 0) || math.IsNaN(v1) || math.IsInf(v1, 0) || v0 < 0 || v0 > 1 || v1 < 0 || v1 > 1 {
		return [2]float64{}, fmt.Errorf("-roughness %q values must be in [0, 1]", s)
	}
	return [2]float64{v0, v1}, nil
}

// tiledPreview repeats img n times across and down, shrunk by a power of two until no side exceeds maxSide, so a seam shows wherever it meets itself.
func TiledPreview(img *image.NRGBA, n, maxSide int) *image.NRGBA {
	b := img.Bounds()
	step := 1
	for max(b.Dx(), b.Dy())*n/step > maxSide && step < max(b.Dx(), b.Dy()) {
		step *= 2
	}
	w, h := b.Dx()/step, b.Dy()/step
	out := image.NewNRGBA(image.Rect(0, 0, w*n, h*n))
	for y := range h * n {
		for x := range w * n {
			var acc [4]int
			for j := range step {
				for i := range step {
					c := img.NRGBAAt(b.Min.X+(x%w)*step+i, b.Min.Y+(y%h)*step+j)
					acc[0], acc[1], acc[2], acc[3] = acc[0]+int(c.R), acc[1]+int(c.G), acc[2]+int(c.B), acc[3]+int(c.A)
				}
			}
			k := step * step
			out.SetNRGBA(x, y, color.NRGBA{uint8((acc[0] + k/2) / k), uint8((acc[1] + k/2) / k), uint8((acc[2] + k/2) / k), uint8((acc[3] + k/2) / k)})
		}
	}
	return out
}

// isTextureFile reports whether path names a *.texture.yaml layer stack.
func IsTextureFile(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".texture.yaml") || strings.HasSuffix(lower, ".texture.yml")
}

// textureStem is a *.texture.yaml file's name without its suffix.
func TextureStem(path string) string {
	base := filepath.Base(path)
	for _, suffix := range []string{".texture.yaml", ".texture.yml"} {
		if strings.HasSuffix(strings.ToLower(base), suffix) {
			return base[:len(base)-len(suffix)]
		}
	}
	return base
}

// syncBuiltMaterialIDs numbers b's material IDs from 0 in order of first use and sets b.Materials to their count, as the renderer requires; a CAD file's scene numbers them from 1, which only its export reads.
func SyncBuiltMaterialIDs(b *scenemodel.Built) {
	ids := map[uint32]uint32{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			id, ok := ids[p.MaterialID]
			if !ok {
				id = uint32(len(ids))
				ids[p.MaterialID] = id
			}
			p.MaterialID = id
		}
	}
	b.Materials = len(ids)
}

// renderProcTexPreview renders a deterministic studio shader-ball preview of res on shape to outPath.
func RenderProcTexPreview(res *sceneproctex.ProcTexResult, name, shape string, w, h int, outPath string) (string, error) {
	stageYAML := BuildMaterialStageYAML(shape, "")
	sc, ds, err := sceneclothedit1.LoadBytes("_kiln_proctex_preview.scene.yaml", []byte(stageYAML), scenecore2.LoadOptions{})
	if err != nil && sc == nil {
		return "", err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return "", fmt.Errorf("material preview stage failed to build")
	}
	// Apply procedural PBR textures only to the specimen drawable (leave the plinth neutral).
	ApplyProcTexToSpecimen(sc.Built, res, name)
	defer scenecore8.ApplyStudioLighting(sc.Built)()
	aspect := float32(w) / float32(h)
	cam, ok := sc.Built.ActiveCamera(aspect)
	if !ok {
		return "", fmt.Errorf("material preview stage missing camera")
	}
	sess, serr := renderanime.NewSession(sc.Built, rendercore.Options{W: w, H: h, MSAA: 4})
	if serr != nil {
		return "", serr
	}
	defer sess.Close()
	img, _, ferr := sess.Frame(cam)
	if ferr != nil {
		return "", ferr
	}
	if err := WritePNGFile(outPath, img); err != nil {
		return "", err
	}
	return renderanime.PixelHash(img), nil
}

func ApplyProcTexToSpecimen(b *scenemodel.Built, res *sceneproctex.ProcTexResult, name string) {
	if b == nil || res == nil {
		return
	}
	var specDrawables []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d != nil && d.Object == "specimen" {
			specDrawables = append(specDrawables, d)
		}
	}
	if len(specDrawables) == 0 {
		return
	}
	sub := &scenemodel.Built{Drawables: specDrawables}
	_ = sceneproctex.ApplyProcTexToBuilt(sub, res, name, true)
}

// paletteSrc is a YAML file whose written colours a palette holds.
type PaletteSrc struct {
	Path string `json:"-" yaml:"-" xml:"-"`
	Raw  []byte `json:"-" yaml:"-" xml:"-"`
}

// texturePaletteFindings holds the colours srcs write and the colour flags give to the .hex palette at path, one palette-color error each.
func TexturePaletteFindings(path string, srcs []PaletteSrc, flags map[string]string) ([]diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, clicore.Usagef("palette: %v", err)
	}
	pal, err := scenepalette.ParsePalette(path, raw)
	if err != nil {
		return nil, clicore.Usagef("palette: %v", err)
	}
	var ds []diag.Diagnostic
	for _, s := range srcs {
		ds = append(ds, scenepalette.LintPalette(s.Path, s.Raw, pal)...)
	}
	for _, name := range []string{"color", "wear-color", "grime-color"} {
		hex := flags[name]
		if hex == "" {
			continue
		}
		f, _ := sceneproctex.ParseHexColorRGB(hex)
		c := [3]uint8{uint8(math.Round(f[0] * 255)), uint8(math.Round(f[1] * 255)), uint8(math.Round(f[2] * 255))}
		if q, ok := pal.Nearest(c); !ok {
			ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodePaletteColor, Stage: diag.StageLint, Field: "-" + name, Message: fmt.Sprintf("-%s %s is not in the palette %s", name, hex, path), Fix: fmt.Sprintf("use #%02x%02x%02x, the palette's nearest colour, or add the colour to the palette", q[0], q[1], q[2])})
		}
	}
	return ds, nil
}

type TextureBake3DArgs struct {
	Bake3DPath       string `json:"-" yaml:"-" xml:"-"`
	SmartMaterialStr string `json:"-" yaml:"-" xml:"-"`
	PresetStr        string
	StackPath        string `json:"-" yaml:"-" xml:"-"`
	InPath           string
	FromPath         string `json:"-" yaml:"-" xml:"-"`
	Strip            string
	Out              string `json:"-" yaml:"-" xml:"-"`
	Name             string `json:"-" yaml:"-" xml:"-"`
	SizeStr          string
	TileSize         float64 `json:"-" yaml:"-" xml:"-"`
	Seed             int64
	Scale            float64 `json:"-" yaml:"-" xml:"-"`
	Margin           int
	ApplyTo          string `json:"-" yaml:"-" xml:"-"`
	PalettePath      string
	AsJSON           bool `json:"-" yaml:"-" xml:"-"`
}
