package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var clothbakeCommand = &command{
	name:    "clothbake",
	args:    "<cloth.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Bake deterministic wind-cloth simulation into morph-target animation GLB, Vertex Animation Texture (VAT) bundle or Alembic geometry cache",
	define:  defineClothBake,
}

type clothBakeResult struct {
	result
	Input        string                       `json:"input"`
	Format       string                       `json:"format"`
	File         string                       `json:"file,omitempty"`
	OutDir       string                       `json:"outDir,omitempty"`
	PosTexture   string                       `json:"posTexture,omitempty"`
	NormTexture  string                       `json:"normTexture,omitempty"`
	MetadataFile string                       `json:"metadataFile,omitempty"`
	Bytes        int                          `json:"bytes,omitempty"`
	Stats        *author.ClothBakeStats       `json:"stats,omitempty"`
	VAT          *author.ClothBakeVATMetadata `json:"vat,omitempty"`
	Alembic      *author.AlembicExportReport  `json:"alembic,omitempty"`
}

func defineClothBake(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		windStr    string
		turbulence float64
		stiffness  float64
		damping    float64
		gravity    float64
		pin        string
		frames     int
		fps        int
		warmup     int
		loop       bool
		format     string
		seed       int64
		out        string
		outDir     string
		asJSON     bool
	)

	fs.StringVar(&windStr, "wind", fmt.Sprintf("%g,%g,%g", author.DefaultClothBakeWind[0], author.DefaultClothBakeWind[1], author.DefaultClothBakeWind[2]), "wind velocity vector `vx,vy,vz` in m/s")
	fs.Float64Var(&turbulence, "turbulence", author.DefaultClothBakeTurbulence, "Perlin wind `turbulence` intensity (>= 0)")
	fs.Float64Var(&stiffness, "stiffness", author.DefaultClothBakeStiffness, "PBD constraint `stiffness` in [0, 1]")
	fs.Float64Var(&damping, "damping", author.DefaultClothBakeDamping, fmt.Sprintf("per-frame velocity `damping` in [%g, %g]", author.MinClothBakeDamping, author.MaxClothBakeDamping))
	fs.Float64Var(&gravity, "gravity", author.DefaultClothBakeGravity, "vertical `gravity` acceleration in m/s^2")
	fs.StringVar(&pin, "pin", string(author.ClothBakePinAuto), fmt.Sprintf("vertex pinning `mode`: %s (auto uses COLOR_0.R==0 pins when present, else top)", strings.Join(author.ClothBakePinModes(), ", ")))
	fs.IntVar(&frames, "frames", author.DefaultClothBakeFrames, fmt.Sprintf("captured animation `frames` (%d-%d)", author.MinClothBakeFrames, author.MaxClothBakeFrames))
	fs.IntVar(&fps, "fps", author.DefaultClothBakeFPS, fmt.Sprintf("simulation and playback `fps` (%d-%d)", author.MinClothBakeFPS, author.MaxClothBakeFPS))
	fs.IntVar(&warmup, "warmup", author.DefaultClothBakeWarmup, fmt.Sprintf("pre-capture settle `frames` (0-%d)", author.MaxClothBakeWarmup))
	fs.BoolVar(&loop, "loop", false, "cross-fade tail frames smoothly into frame 0 for a seamless cycle")
	fs.StringVar(&format, "format", string(author.ClothBakeFormatMorph), fmt.Sprintf("export `format`: %s, or abc, an Alembic geometry cache sampled from the morph bake's clip at -fps", strings.Join(author.ClothBakeFormats(), ", ")))
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed` for wind turbulence")
	fs.StringVar(&out, "o", "", "output `file`: the .glb -format morph writes (required unless -out-dir is set), or the .abc -format abc writes (required)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -format vat bundle (vat_pos.png, vat_norm.png, clothbake.json and base .glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("clothbake takes one input cloth mesh file, got %d", len(args))
		}
		// -format abc bakes the morph clip and samples it into an Alembic archive.
		asABC := strings.EqualFold(strings.TrimSpace(format), "abc")
		if asABC {
			format = string(author.ClothBakeFormatMorph)
		}
		fmtMode, err := author.ParseClothBakeFormat(format)
		if err != nil {
			return usagef("-format: %v", err)
		}
		pinMode, err := author.ParseClothBakePinMode(pin)
		if err != nil {
			return usagef("-pin: %v", err)
		}
		wind, err := parseVec3CSV(windStr)
		if err != nil {
			return usagef("-wind: %v", err)
		}
		if asABC {
			if out == "" || !strings.EqualFold(filepath.Ext(out), ".abc") {
				return usagef("clothbake -format abc needs -o <out.abc>")
			}
			if outDir != "" {
				return usagef("-out-dir does not apply to -format abc")
			}
		} else if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}
		if fmtMode == author.ClothBakeFormatMorph && out == "" && outDir == "" {
			return usagef("clothbake -format morph needs -o <out.glb> or -out-dir <dir>")
		}

		inPath := args[0]
		sc, ds, stem, err := loadBakeInput(inPath)
		if err != nil {
			if asJSON && len(ds) > 0 {
				_ = writeJSON(a.stdout, result{Version: jsonVersion, Command: "clothbake", OK: false, Error: err.Error(), Diagnostics: ds})
				return errReported
			}
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}

		doc := clothBakeResult{
			result: result{
				Version:     jsonVersion,
				Command:     "clothbake",
				Diagnostics: ds,
			},
			Input:  inPath,
			Format: string(fmtMode),
		}
		if diag.HasErrors(ds) {
			return a.finishReport(asJSON, &doc, &doc.result, nil)
		}

		var bundleDir string
		var glbPath string
		meshFileName := stem + ".glb"
		switch fmtMode {
		case author.ClothBakeFormatMorph:
			if out != "" {
				glbPath = out
			} else {
				glbPath = filepath.Join(outDir, stem+"-clothbake.glb")
			}
			meshFileName = filepath.Base(glbPath)
		case author.ClothBakeFormatVAT:
			if outDir != "" {
				bundleDir = outDir
				if out != "" {
					meshFileName = filepath.Base(out)
				}
			} else if out != "" {
				bundleDir = filepath.Dir(out)
				meshFileName = filepath.Base(out)
			} else {
				bundleDir = filepath.Join("out", stem+"-clothbake")
			}
			glbPath = filepath.Join(bundleDir, meshFileName)
		}

		res, err := author.BakeClothCache(sc.Built, author.ClothBakeOptions{
			Name:         stem,
			MeshFileName: meshFileName,
			Wind:         wind,
			Turbulence:   &turbulence,
			Stiffness:    &stiffness,
			Damping:      &damping,
			Gravity:      &gravity,
			Pin:          pinMode,
			Frames:       frames,
			FPS:          fps,
			Warmup:       &warmup,
			Loop:         loop,
			Format:       fmtMode,
			Seed:         seed,
		})
		if err != nil {
			return err
		}

		if asABC {
			msc, err := loadGLBBytes(res.GLB, stem)
			if err != nil {
				return fmt.Errorf("clothbake: read the morph bake back: %w", err)
			}
			data, rep, err := author.ExportAlembic(msc.Built, author.AlembicExportOptions{FPS: fps, Space: "object"})
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, data); err != nil {
				return err
			}
			statsCopy := res.Stats
			doc.Format, doc.File, doc.Bytes, doc.Stats, doc.Alembic = "abc", out, len(data), &statsCopy, &rep
			return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
				fmt.Fprintf(w, "clothbake: wrote %s (%d bytes, abc, %d frames @ %d fps, %d verts, pin=%s)\n", out, len(data), rep.Frames, rep.FPS, rep.Vertices, res.Stats.Pin)
			})
		}

		if fmtMode == author.ClothBakeFormatMorph {
			if err := os.MkdirAll(filepath.Dir(glbPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(glbPath, res.GLB); err != nil {
				return err
			}
			statsCopy := res.Stats
			doc.File = glbPath
			doc.Bytes = len(res.GLB)
			doc.Stats = &statsCopy
			return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
				loopTag := ""
				if res.Stats.Loop {
					loopTag = ", loop"
				}
				fmt.Fprintf(w, "clothbake: wrote %s (%d bytes, morph, %d targets @ %d fps%s, %d verts, pin=%s)\n",
					glbPath, len(res.GLB), res.Stats.MorphTargets, res.Stats.FPS, loopTag, res.Stats.Vertices, res.Stats.Pin)
			})
		}

		if err := os.MkdirAll(bundleDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", bundleDir, err)
		}
		posPath := filepath.Join(bundleDir, res.VATMetadata.PosTexture)
		normPath := filepath.Join(bundleDir, res.VATMetadata.NormTexture)
		metaPath := filepath.Join(bundleDir, "clothbake.json")

		if err := mediaexr.WritePNG(posPath, res.PositionImage); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(normPath, res.NormalImage); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(glbPath, res.GLB); err != nil {
			return err
		}
		var metaBuf bytes.Buffer
		enc := json.NewEncoder(&metaBuf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(res.VATMetadata); err != nil {
			return fmt.Errorf("encode clothbake metadata: %w", err)
		}
		if err := mediaexr.WriteFile(metaPath, metaBuf.Bytes()); err != nil {
			return err
		}

		statsCopy := res.Stats
		vatCopy := *res.VATMetadata
		doc.File = glbPath
		doc.OutDir = bundleDir
		doc.PosTexture = posPath
		doc.NormTexture = normPath
		doc.MetadataFile = metaPath
		doc.Bytes = len(res.GLB)
		doc.Stats = &statsCopy
		doc.VAT = &vatCopy

		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			loopTag := ""
			if res.Stats.Loop {
				loopTag = ", loop"
			}
			fmt.Fprintf(w, "clothbake: wrote VAT bundle to %s (%d verts, %d frames @ %d fps%s, %dx%d 16-bit, pin=%s)\n",
				bundleDir, res.Stats.Vertices, res.Stats.Frames, res.Stats.FPS, loopTag, res.VATMetadata.TexWidth, res.VATMetadata.TexHeight, res.Stats.Pin)
		})
	}
}
