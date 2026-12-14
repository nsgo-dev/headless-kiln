package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var uvCommand = &command{
	name:    "uv",
	args:    "<scene.yaml|model.glb|.gltf|.obj|.stl>",
	summary: "Project, pack and audit 2D [0,1] UVs (Smart UV Project, box/cylinder/sphere/unfold, texel-density packing, coverage and stretch heatmap)",
	define:  defineUV,
}

type uvResult struct {
	result
	Scene       string                         `json:"scene"`
	Object      string                         `json:"object,omitempty"`
	File        string                         `json:"file,omitempty"`
	Format      string                         `json:"format,omitempty"`
	Bytes       int                            `json:"bytes,omitempty"`
	Project     string                         `json:"project,omitempty"`
	Packed      bool                           `json:"packed,omitempty"`
	Charts      int                            `json:"charts,omitempty"`
	Heatmap     string                         `json:"heatmap,omitempty"`
	Size        int                            `json:"size,omitempty"`
	PixelSHA256 string                         `json:"pixelSha256,omitempty"`
	Objects     map[string]scene.UVObjectStats `json:"objects,omitempty"`
}

func defineUV(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		objectID     string
		sz           int
		isolateStr   string
		hideStr      string
		projectMode  string
		angleLimit   float64
		axis         string
		packFlag     bool
		margin       int
		uvSize       int
		texelDensity float64
		noRotate     bool
		stretchFlag  bool
		heatmap      string
		asJSON       bool
	)
	fs.StringVar(&out, "o", "", "output UV layout PNG or UV-modified GLB `file` (default out/<name>-uv.png, or out/<name>-uv.glb with -project or -pack)")
	fs.StringVar(&objectID, "object", "", "optional object `id` (and descendants) to inspect or modify instead of the whole scene")
	fs.IntVar(&sz, "size", 512, "square output PNG image size in `pixels` (64-4096)")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.StringVar(&projectMode, "project", "", "UV projection/unwrap `mode`: smart, box, cylinder, sphere or unfold")
	fs.Float64Var(&angleLimit, "angle-limit", scene.DefaultSmartAngleLimit, "face angle limit in `degrees` (0-90) for -project smart")
	fs.StringVar(&axis, "axis", scene.DefaultProjectAxis, "symmetry `axis` (x, y or z) for -project cylinder and -project sphere")
	fs.BoolVar(&packFlag, "pack", false, "repack UV islands into [0,1]^2 with uniform world-scale texel density")
	fs.IntVar(&margin, "margin", scene.DefaultUVPackMargin, "pixel `margin` between packed UV islands and atlas border (0-256)")
	fs.IntVar(&uvSize, "uv-size", scene.DefaultUVSize, "target atlas size in `pixels` (64-4096) for packing and texel density calculation")
	fs.Float64Var(&texelDensity, "texel-density", 0, "target texel density in `px/m` for packing (0 maximizes atlas fill)")
	fs.BoolVar(&noRotate, "no-rotate", false, "lock UV island orientation during packing")
	fs.BoolVar(&stretchFlag, "stretch", false, "render stretch heatmap PNG (shorthand for -heatmap stretch)")
	fs.StringVar(&heatmap, "heatmap", "coverage", "UV PNG visualization `mode`: coverage or stretch")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("uv takes one scene or model file, got %d arguments", len(args))
		}
		if sz < 64 || sz > 4096 {
			return usagef("-size must be between 64 and 4096, got %d", sz)
		}
		if uvSize < 64 || uvSize > 4096 {
			return usagef("-uv-size must be between 64 and 4096, got %d", uvSize)
		}
		if margin < 0 || margin > 256 {
			return usagef("-margin must be between 0 and 256, got %d", margin)
		}
		if math.IsNaN(texelDensity) || math.IsInf(texelDensity, 0) || texelDensity < 0 {
			return usagef("-texel-density must be >= 0, got %v", texelDensity)
		}
		if math.IsNaN(angleLimit) || math.IsInf(angleLimit, 0) || angleLimit <= 0 || angleLimit >= 90 {
			return usagef("-angle-limit must be in (0, 90) degrees, got %v", angleLimit)
		}
		axis = strings.ToLower(strings.TrimSpace(axis))
		if axis != "x" && axis != "y" && axis != "z" {
			return usagef("-axis must be x, y or z, got %q", axis)
		}
		projectMode = strings.ToLower(strings.TrimSpace(projectMode))
		switch projectMode {
		case "", "smart", "box", "cylinder", "sphere", "unfold":
		default:
			return usagef("-project must be smart, box, cylinder, sphere or unfold, got %q", projectMode)
		}

		heatmapSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "heatmap" {
				heatmapSet = true
			}
		})
		if stretchFlag && !heatmapSet {
			heatmap = "stretch"
		}
		heatmap = strings.ToLower(strings.TrimSpace(heatmap))
		if heatmap != "coverage" && heatmap != "stretch" {
			return usagef("-heatmap must be coverage or stretch, got %q", heatmap)
		}

		modifying := projectMode != "" || packFlag
		scenePath := args[0]
		if out == "" {
			if modifying {
				out = filepath.Join("out", sceneBase(scenePath)+"-uv.glb")
			} else {
				out = filepath.Join("out", sceneBase(scenePath)+"-uv.png")
			}
		}
		ext := strings.ToLower(filepath.Ext(out))
		if ext != ".png" && ext != ".glb" {
			return usagef("-o must end in .png or .glb, got %q", out)
		}
		if ext == ".glb" && !modifying {
			return usagef("-o ending in .glb requires -project or -pack")
		}

		sc, ds, err := loadMeshInput(scenePath)
		if err != nil && sc == nil {
			return err
		}
		doc := uvResult{
			result: result{Version: jsonVersion, Command: "uv", Diagnostics: ds},
			Scene:  scenePath,
			Object: objectID,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		isoIDs, err := parseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := parseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		restoreVis, err := scene.ApplyVisibility(sc.Built, isoIDs, hideIDs)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreVis()

		packOpts := scene.UVPackOptions{
			Size:         uvSize,
			Margin:       margin,
			TexelDensity: texelDensity,
			NoRotate:     noRotate,
		}
		if projectMode != "" {
			projRep, err := scene.ProjectBuiltUVs(sc.Built, objectID, scene.UVProjectOptions{
				Mode:       scene.UVProjectMode(projectMode),
				AngleLimit: angleLimit,
				Axis:       axis,
				Pack:       packFlag,
				PackOpts:   packOpts,
			})
			if err != nil {
				return err
			}
			doc.Project = string(projRep.Mode)
			doc.Packed = packFlag || projectMode == "smart" || projectMode == "box" || projectMode == "unfold"
			doc.Charts = projRep.Charts
		} else if packFlag {
			packRep, err := scene.PackBuiltUVs(sc.Built, objectID, packOpts)
			if err != nil {
				return err
			}
			doc.Packed = true
			doc.Charts = packRep.Charts
		}

		img, stats, err := scene.RenderUVLayoutWithOptions(sc, objectID, scene.UVLayoutOptions{
			Size:    sz,
			UVSize:  uvSize,
			Heatmap: heatmap,
		})
		if err != nil {
			return usagef("%v", err)
		}

		if ext == ".glb" {
			var modelAnims []scenemodel.GLBAnimation
			modelClips, _ := scene.ModelClips(sc.Built, 30)
			for _, mc := range modelClips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			glbBytes, _, err := scene.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return fmt.Errorf("uv export: %w", err)
			}
			if err := writeBytesAtomic(out, glbBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Format = "glb"
			doc.Bytes = len(glbBytes)
		} else {
			if err := writePNGFile(out, img); err != nil {
				return err
			}
			doc.File = out
			doc.Format = "png"
			doc.Size = sz
			doc.Heatmap = heatmap
			doc.PixelSHA256 = render.PixelHash(img)
		}
		doc.Objects = stats

		if !asJSON {
			fmt.Fprintln(a.stdout, out)
			for _, id := range sortedKeys(stats) {
				st := stats[id]
				fmt.Fprintf(a.stdout, "uv %s: hasUV %v, coverage %.1f%%, overlap %.1f%%, oob %d, zero-area %d, area-stretch %.3f, angle-dist %.3f, texel-density %.1f px/m\n",
					id, st.HasUV, st.Coverage*100, st.OverlapRatio*100, st.OutOfBoundsTriangles, st.ZeroAreaUVTriangles,
					st.AreaStretch, st.AngleDistortion, st.TexelDensity)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func writeBytesAtomic(path string, data []byte) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
