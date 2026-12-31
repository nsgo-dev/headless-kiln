package clibakemaps

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type BakemapsResult struct {
	clicore.JSONResult
	// DeviceDoc records where the bake traced its rays.
	clicore.DeviceDoc
	Input     string `json:"input"`
	LowInput  string `json:"lowInput,omitempty"`
	CageInput string `json:"cageInput,omitempty"`
	// Protected are the spheres -protect weighted the auto low-poly decimation toward, presets resolved.
	Protected      []scenemesh.ProtectRegion `json:"protected,omitempty"`
	File           string                    `json:"file,omitempty"`
	Bytes          int                       `json:"bytes,omitempty"`
	HighTriangles  int                       `json:"highTriangles"`
	LowTriangles   int                       `json:"lowTriangles"`
	Size           int                       `json:"size"`
	Maps           []string                  `json:"maps"`
	UVCoverage     float64                   `json:"uvCoverage"`
	RayHitRate     float64                   `json:"rayHitRate"`
	Misses         int                       `json:"misses"`
	CageOffset     float64                   `json:"cageOffset"`
	MaxRayDist     float64                   `json:"maxRayDist"`
	CustomCage     bool                      `json:"customCage,omitempty"`
	BakeToVColor   string                    `json:"bakeToVColor,omitempty"`
	MeanAO         float64                   `json:"meanAO,omitempty"`
	BevelRadius    float64                   `json:"bevelRadius,omitempty"`
	Margin         int                       `json:"margin,omitempty"`
	MarginType     string                    `json:"marginType,omitempty"`
	BitDepth       int                       `json:"bitDepth,omitempty"`
	MaterialPreset string                    `json:"materialPreset,omitempty"`
	IDMode         string                    `json:"idMode,omitempty"`
	// DirectXMaps are the -maps-dir PNGs written with -normal-format directx's inverted green channel.
	DirectXMaps []string                 `json:"directxMaps,omitempty"`
	MapFiles    map[string]string        `json:"mapFiles,omitempty"`
	LODs        []clicore.LodLevelResult `json:"lods,omitempty"`
	Preview     string                   `json:"preview,omitempty"`
	Fast        bool                     `json:"fast,omitempty"`
	// ImportSidecar is the NSGo Game import sidecar written beside a -lods chain.
	ImportSidecar string `json:"importSidecar,omitempty"`
	// Tile names the texture axes a -tile bake wraps.
	Tile string `json:"tile,omitempty"`
	// SetMode and Sets are the -sets texture sets, each with its own maps and low-poly material.
	SetMode string              `json:"setMode,omitempty"`
	Sets    []BakemapsSetResult `json:"sets,omitempty"`
}

type BakemapsSetResult struct {
	sceneassembly.BakeSetResult
	MapFiles map[string]string `json:"mapFiles,omitempty"`
}

func IsSculptFile(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".sculpt.yaml") || strings.HasSuffix(l, ".sculpt.yml")
}

// LoadBakeInput loads any supported 3D input (.glb, .gltf, .obj, .stl, .fbx, *.scene.yaml, *.cad.yaml, *.sculpt.yaml) into a *scene.Scene for a command that takes its geometry once: without the drawables of a coarser LOD level alone, as climesh.LoadMeshInput.
func LoadBakeInput(inPath string) (*sceneclothedit1.Scene, []diag.Diagnostic, string, error) {
	sc, ds, stem, err := loadBakeInput(inPath)
	sc, ds, err = climesh.FinestLevels(sc, ds, err)
	return sc, ds, stem, err
}

// loadBakeInput is LoadBakeInput keeping every drawable, for a command that draws the scene.
func loadBakeInput(inPath string) (*sceneclothedit1.Scene, []diag.Diagnostic, string, error) {
	switch {
	case clicore.IsCADFile(inPath):
		sc, _, ds, err := clicore.CompileCADFile(inPath, clicore.CadOverrides{})
		return sc, ds, clicore.CadStem(inPath), err

	case IsSculptFile(inPath):
		cs, ds, err := clicore.CompileSculptFile(inPath, scenecore3.Vars{})
		if cs == nil {
			return nil, ds, clicore.SculptStem(inPath), err
		}
		_, _ = sceneclinic.PaintSculpt(cs.Sc, cs.Field, math3d.Mat4Identity(), true)
		return cs.Sc, ds, clicore.SculptStem(inPath), err

	case clicore.IsMeshModel(inPath):
		absModel, err := filepath.Abs(inPath)
		if err != nil {
			return nil, nil, "", err
		}
		if _, err := os.Stat(absModel); err != nil {
			return nil, nil, "", err
		}
		mDir := filepath.Dir(absModel)
		stem := strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel))
		mStem := clicore.SanitizeFilePart(stem)
		fsys, name, err := climesh.ModelDirFS(absModel)
		if err != nil {
			return nil, nil, stem, err
		}
		wrapper := filepath.Join(mDir, "_kiln_bakemaps_wrapper.scene.yaml")
		sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, name), scenecore2.LoadOptions{FS: fsys})
		return sc, scenecore4.WrappedModelDiagnostics(wrapper, inPath, ds), stem, err

	default:
		stem := clicore.SceneBase(inPath)
		sc, ds, err := sceneclothedit1.Load(inPath, scenecore2.LoadOptions{})
		return sc, ds, stem, err
	}
}

// Normal map green-channel conventions: OpenGL points +Y up the texture (glTF, Blender, Unity, Godot), DirectX points it down (Unreal, CryEngine), which inverts the green channel.
const (
	NormalFormatOpenGL  = "opengl"
	NormalFormatDirectX = "directx"
)

// flipNormalGreen returns a copy of a baked normal map with its green channel inverted, converting between the OpenGL and DirectX conventions; the source stays untouched because the .glb material shares it.
func FlipNormalGreen(img image.Image) image.Image {
	switch m := img.(type) {
	case *image.NRGBA:
		c := *m
		c.Pix = append([]uint8(nil), m.Pix...)
		for o := 1; o < len(c.Pix); o += 4 {
			c.Pix[o] = 255 - c.Pix[o]
		}
		return &c
	case *image.NRGBA64:
		c := *m
		c.Pix = append([]uint8(nil), m.Pix...)
		for o := 2; o+1 < len(c.Pix); o += 8 {
			g := 65535 - (uint16(c.Pix[o])<<8 | uint16(c.Pix[o+1]))
			c.Pix[o], c.Pix[o+1] = uint8(g>>8), uint8(g)
		}
		return &c
	}
	return img
}

// minBakeUVCoverage is the share of the atlas the low-poly UV charts must cover before kiln bakemaps warns that most of the texture is wasted. Kiln's own unwrap of a plain capsule covers about 0.4 at 512 texels, so the threshold sits below that and catches atlases an order of magnitude emptier.
const MinBakeUVCoverage = 0.3

// lowUVCoverage reports that the low-poly UV charts cover only coverage of the atlas, with the fix that fits how the charts were made: packed by the auto low-poly path for packedSize texels, the same charts unwrapped gave a -low mesh, or the -low mesh's own UVs.
func LowUVCoverage(coverage float64, lowPath string, size, packedSize int, unwrapped bool) diag.Diagnostic {
	fix := "raise -size so the padding between UV charts takes a smaller share, or lower -target-tris or -decimate so fewer, larger charts fill the atlas"
	if packedSize > size {
		fix = fmt.Sprintf("pass -size %d, the atlas the UV charts were packed for, or lower -target-tris or -decimate so they fit -size %d", packedSize, size)
	}
	switch {
	case lowPath != "" && unwrapped:
		fix = "raise -size so the padding between UV charts takes a smaller share, or give the -low mesh fewer, larger charts, such as with kiln uv -project smart, and leave out -unwrap-uv"
	case lowPath != "":
		fix = "repack the -low mesh's UVs with -unwrap-uv, or scale its UV charts to fill the 0..1 square"
	}
	return diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeBakeUVCoverageLow,
		Stage:    diag.StageBake,
		File:     lowPath,
		Message:  fmt.Sprintf("the low-poly UV charts cover %.1f%% of the %dx%d atlas, so most of the baked texture is wasted and the maps are blurry", coverage*100, size, size),
		Fix:      fix,
	}
}

// UnwrapLow gives the visible parts of low, the mesh a bake of high draws onto, new UV charts for textures of size texels, and returns the size they were packed for. They share one atlas, or with sets, where each texture set has its own, each part fills one. The texture maps read through the old UVs go: the bake reads them from the high-poly model and replaces them.
func UnwrapLow(low, high *scenemodel.Built, size, margin int, sets bool) (int, error) {
	packed := size
	if sets {
		rep, err := scenemeshops.ApplyMeshModifiers(low, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: size, UnwrapAtlasMax: max(size, 2048), UnwrapReplaceTextures: true})
		if err != nil {
			return 0, err
		}
		packed = rep.UVAtlasSize
	} else {
		var err error
		if packed, err = sceneassembly.UnwrapForBake(low, high, size, margin); err != nil {
			return 0, err
		}
	}
	for _, d := range low.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			for _, t := range sceneuvsets.Textures(&d.Parts[pi].Material) {
				*t.Field = nil
			}
		}
	}
	return packed, nil
}

// MinBakeHitRate is the share of the low-poly texels whose rays must reach the high-poly mesh before kiln bakemaps warns that the two do not match. A cage that wraps the high-poly mesh hits with all but a few texels, at grazing edges and open borders.
const MinBakeHitRate = 0.9

// RaysMissed reports that hitRate of the covered texels found the high-poly mesh and misses did not, with the fix that fits how the low-poly mesh was made.
func RaysMissed(hitRate float64, misses int, lowPath string) diag.Diagnostic {
	fix := "raise -target-tris or -decimate so the low-poly mesh stays closer to the surface, pass one that does as -low, or raise -cage-offset and -max-ray-dist"
	if lowPath != "" {
		fix = "check that the -low mesh lies on the high-poly one, at the same place and scale, then raise -cage-offset and -max-ray-dist or pass a -cage that wraps the high-poly mesh (kiln cage makes one)"
	}
	return diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeBakeRaysMissed,
		Stage:    diag.StageBake,
		File:     lowPath,
		Message:  fmt.Sprintf("the rays of %d texels, %.1f%% of the low-poly surface, do not reach the high-poly mesh, so the maps hold no detail there", misses, (1-hitRate)*100),
		Fix:      fix,
	}
}

// builtSkinned reports whether a visible part of b deforms with a skin.
func BuiltSkinned(b *scenemodel.Built) bool {
	if b == nil {
		return false
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Skin == nil || len(d.Skin.Joints) == 0 || !d.Node.EffectiveVisible() {
			continue
		}
		for pi := range d.Parts {
			if d.Parts[pi].Skin != nil {
				return true
			}
		}
	}
	return false
}

func CountVisibleVertices(b *scenemodel.Built) int {
	if b == nil {
		return 0
	}
	total := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		for pi := range d.Parts {
			total += len(d.Parts[pi].Mesh.Positions)
		}
	}
	return total
}

func SyncBuiltMeshIDs(b *scenemodel.Built) {
	if b == nil {
		return
	}
	var next uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = next
			next++
		}
	}
	b.Meshes = int(next)
}
