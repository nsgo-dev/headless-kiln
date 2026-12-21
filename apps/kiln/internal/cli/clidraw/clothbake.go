package clidraw

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
)

var ClothbakeCommand = &cliassemble2.Command{
	Name:    "clothbake",
	Args:    "<cloth.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Bake deterministic wind-cloth simulation into morph-target animation GLB, Vertex Animation Texture (VAT) bundle or Alembic geometry cache",
	Define:  defineClothBake,
}

type ClothBakeResult struct {
	clicore.JSONResult
	Input        string                            `json:"input"`
	Format       string                            `json:"format"`
	File         string                            `json:"file,omitempty"`
	OutDir       string                            `json:"outDir,omitempty"`
	PosTexture   string                            `json:"posTexture,omitempty"`
	NormTexture  string                            `json:"normTexture,omitempty"`
	MetadataFile string                            `json:"metadataFile,omitempty"`
	Bytes        int                               `json:"bytes,omitempty"`
	Stats        *authormorph.ClothBakeStats       `json:"stats,omitempty"`
	VAT          *authormorph.ClothBakeVATMetadata `json:"vat,omitempty"`
	Alembic      *authorbuild.AlembicExportReport  `json:"alembic,omitempty"`
	Body         *authormorph.ClothBakeBodyStats   `json:"body,omitempty"`
	SimBones     *sceneclothproxy.SimBonesReport   `json:"simbones,omitempty"`
}

func defineClothBake(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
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
		bodyPath   string
		clipName   string
		pinJoint   string
		thickness  float64
		simBones   int
	)

	fs.StringVar(&windStr, "wind", fmt.Sprintf("%g,%g,%g", authormorph.DefaultClothBakeWind[0], authormorph.DefaultClothBakeWind[1], authormorph.DefaultClothBakeWind[2]), "wind velocity vector `vx,vy,vz` in m/s")
	fs.Float64Var(&turbulence, "turbulence", authormorph.DefaultClothBakeTurbulence, "Perlin wind `turbulence` intensity (>= 0)")
	fs.Float64Var(&stiffness, "stiffness", authormorph.DefaultClothBakeStiffness, "PBD constraint `stiffness` in [0, 1]")
	fs.Float64Var(&damping, "damping", authormorph.DefaultClothBakeDamping, fmt.Sprintf("per-frame velocity `damping` in [%g, %g]", authormorph.MinClothBakeDamping, authormorph.MaxClothBakeDamping))
	fs.Float64Var(&gravity, "gravity", authormorph.DefaultClothBakeGravity, "vertical `gravity` acceleration in m/s^2")
	fs.StringVar(&pin, "pin", string(authormorph.ClothBakePinAuto), fmt.Sprintf("vertex pinning `mode`: %s (auto uses COLOR_0.R==0 pins when present, else top)", strings.Join(authormorph.ClothBakePinModes(), ", ")))
	fs.IntVar(&frames, "frames", authormorph.DefaultClothBakeFrames, fmt.Sprintf("captured animation `frames` (%d-%d)", authormorph.MinClothBakeFrames, authormorph.MaxClothBakeFrames))
	fs.IntVar(&fps, "fps", authormorph.DefaultClothBakeFPS, fmt.Sprintf("simulation and playback `fps` (%d-%d)", authormorph.MinClothBakeFPS, authormorph.MaxClothBakeFPS))
	fs.IntVar(&warmup, "warmup", authormorph.DefaultClothBakeWarmup, fmt.Sprintf("pre-capture settle `frames` (0-%d)", authormorph.MaxClothBakeWarmup))
	fs.BoolVar(&loop, "loop", false, "cross-fade tail frames smoothly into frame 0 for a seamless cycle")
	fs.StringVar(&format, "format", string(authormorph.ClothBakeFormatMorph), fmt.Sprintf("export `format`: %s, or abc, an Alembic geometry cache sampled from the morph bake's clip at -fps", strings.Join(authormorph.ClothBakeFormats(), ", ")))
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed` for wind turbulence")
	fs.StringVar(&out, "o", "", "output `file`: the .glb -format morph writes (required unless -out-dir is set), or the .abc -format abc writes (required)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -format vat bundle (vat_pos.png, vat_norm.png, clothbake.json and base .glb)")
	fs.StringVar(&bodyPath, "body", "", "skinned body `file` (.glb, .gltf or scene.yaml) the cloth follows through -clip: it collides with capsules fitted to the body's bones, its pinned vertices follow their joints, and the bake keys one frame per clip frame at -fps")
	fs.StringVar(&clipName, "clip", "", "-body: embedded clip `name` to play (default the first)")
	fs.StringVar(&pinJoint, "pin-joint", "", "-body: joint `name` every pinned vertex follows (default each the heaviest joint of the nearest body vertex)")
	fs.Float64Var(&thickness, "thickness", authormorph.DefaultClothBakeBodyThickness, "-body: clearance in `metres` the cloth keeps from the body's capsules")
	fs.IntVar(&simBones, "simbones", 0, fmt.Sprintf("convert the morph bake into a skinned mesh of `N` fitted bones (1-%d), as kiln simbones does, for engines without vertex animation (0 is off)", sceneclothproxy.MaxSimBonesBones))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("clothbake takes one input cloth mesh file, got %d", len(args))
		}
		// -format abc bakes the morph clip and samples it into an Alembic archive.
		asABC := strings.EqualFold(strings.TrimSpace(format), "abc")
		if asABC {
			format = string(authormorph.ClothBakeFormatMorph)
		}
		fmtMode, err := authormorph.ParseClothBakeFormat(format)
		if err != nil {
			return clicore.Usagef("-format: %v", err)
		}
		pinMode, err := authormorph.ParseClothBakePinMode(pin)
		if err != nil {
			return clicore.Usagef("-pin: %v", err)
		}
		wind, err := clispatial.ParseVec3CSV(windStr)
		if err != nil {
			return clicore.Usagef("-wind: %v", err)
		}
		if asABC {
			if out == "" || !strings.EqualFold(filepath.Ext(out), ".abc") {
				return clicore.Usagef("clothbake -format abc needs -o <out.abc>")
			}
			if outDir != "" {
				return clicore.Usagef("-out-dir does not apply to -format abc")
			}
		} else if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if fmtMode == authormorph.ClothBakeFormatMorph && out == "" && outDir == "" {
			return clicore.Usagef("clothbake -format morph needs -o <out.glb> or -out-dir <dir>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if bodyPath == "" {
			for _, name := range []string{"clip", "pin-joint", "thickness"} {
				if set[name] {
					return clicore.Usagef("-%s needs -body", name)
				}
			}
		} else if set["frames"] {
			return clicore.Usagef("-frames does not apply with -body: the bake keys one frame per clip frame at -fps")
		} else if fps < authormorph.MinClothBakeFPS || fps > authormorph.MaxClothBakeFPS {
			// Checked before the body is sampled, which poses the whole clip at -fps.
			return clicore.Usagef("-fps must be between %d and %d, got %d", authormorph.MinClothBakeFPS, authormorph.MaxClothBakeFPS, fps)
		}
		if simBones < 0 || simBones > sceneclothproxy.MaxSimBonesBones {
			return clicore.Usagef("-simbones must be between 0 and %d, got %d", sceneclothproxy.MaxSimBonesBones, simBones)
		}
		if simBones > 0 && (fmtMode != authormorph.ClothBakeFormatMorph || asABC) {
			return clicore.Usagef("-simbones needs -format morph")
		}

		inPath := args[0]
		sc, ds, stem, err := clibakemaps.LoadBakeInput(inPath)
		if err != nil {
			if asJSON && len(ds) > 0 {
				_ = clicore.WriteJSON(a.Stdout, clicore.JSONResult{Version: clicore.JsonVersion, Command: "clothbake", OK: false, Error: err.Error(), Diagnostics: ds})
				return clicore.ErrReported
			}
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}

		doc := ClothBakeResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "clothbake",
				Diagnostics: ds,
			},
			Input:  inPath,
			Format: string(fmtMode),
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}

		var body *sceneclothproxy.ClothBody
		if bodyPath != "" {
			bsc, bds, _, err := clibakemaps.LoadBakeInput(bodyPath)
			if err != nil {
				return fmt.Errorf("-body: %w", err)
			}
			if diag.HasErrors(bds) {
				doc.Diagnostics = append(doc.Diagnostics, bds...)
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			if body, err = sceneclothproxy.SampleClothBody(bsc.Built, strings.TrimSpace(clipName), fps); err != nil {
				return fmt.Errorf("-body: %w", err)
			}
		}

		var bundleDir string
		var glbPath string
		meshFileName := stem + ".glb"
		switch fmtMode {
		case authormorph.ClothBakeFormatMorph:
			if out != "" {
				glbPath = out
			} else {
				glbPath = filepath.Join(outDir, stem+"-clothbake.glb")
			}
			meshFileName = filepath.Base(glbPath)
		case authormorph.ClothBakeFormatVAT:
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

		res, err := authormorph.BakeClothCache(sc.Built, authormorph.ClothBakeOptions{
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
			Body:         body,
			BodyPinJoint: strings.TrimSpace(pinJoint),
			Thickness:    &thickness,
		})
		if err != nil {
			return err
		}

		doc.Body = res.Body
		// writeBody reports the clip the cloth followed in the text output.
		writeBody := func(w io.Writer) {
			if res.Body != nil {
				fmt.Fprintf(w, "clothbake: followed clip %q of the body (%d frames, %d capsules, pins on %s, max penetration %.4g m, skin outside capsules %.4g m)\n",
					res.Body.Clip, res.Stats.Frames, res.Body.Capsules, strings.Join(res.Body.PinJoints, ","), res.Body.MaxPenetration, res.Body.SkinOutside)
			}
		}

		if asABC {
			msc, err := clibakemaps.LoadGLBBytes(res.GLB, stem)
			if err != nil {
				return fmt.Errorf("clothbake: read the morph bake back: %w", err)
			}
			abcOpts := authorbuild.AlembicExportOptions{FPS: fps, Space: "object"}
			if body != nil {
				// Alembic samples at a uniform rate, so frame i at i/fps holds the cloth's frame i, and the last frame the cloth at the clip's end.
				poser, err := sceneclothproxy.NewClipPoser(msc.Built, "")
				if err == nil && poser == nil {
					err = errors.New("it has no clip")
				}
				if err != nil {
					return fmt.Errorf("clothbake: read the morph bake back: %w", err)
				}
				defer poser.Restore()
				abcOpts.Duration = float64(len(body.Times)-1) / float64(fps)
				abcOpts.Pose = func(t float64) {
					poser.Pose(body.Times[min(len(body.Times)-1, int(math.Round(t*float64(fps))))])
				}
			}
			data, rep, err := authorbuild.ExportAlembic(msc.Built, abcOpts)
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
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "clothbake: wrote %s (%d bytes, abc, %d frames @ %d fps, %d verts, pin=%s)\n", out, len(data), rep.Frames, rep.FPS, rep.Vertices, res.Stats.Pin)
				writeBody(w)
			})
		}

		if fmtMode == authormorph.ClothBakeFormatMorph {
			glb := res.GLB
			if simBones > 0 {
				msc, err := clibakemaps.LoadGLBBytes(res.GLB, stem)
				if err != nil {
					return fmt.Errorf("clothbake: read the morph bake back: %w", err)
				}
				// Without a body the bake keys frame i at i/fps, so sampling it frame for frame needs the count; with one its last frame sits at the clip's end, which simbones keys by itself.
				sbOpts := sceneclothproxy.SimBonesOptions{Bones: simBones, FPS: res.Stats.FPS}
				if res.Body == nil {
					sbOpts.Frames = res.Stats.Frames
				}
				sb, err := sceneclothproxy.BakeSimBones(msc.Built, sbOpts)
				if err != nil {
					return fmt.Errorf("clothbake -simbones: %w", err)
				}
				glb = sb.GLB
				rep := sb.Report
				doc.SimBones = &rep
			}
			if err := os.MkdirAll(filepath.Dir(glbPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(glbPath, glb); err != nil {
				return err
			}
			statsCopy := res.Stats
			doc.File = glbPath
			doc.Bytes = len(glb)
			doc.Stats = &statsCopy
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				loopTag := ""
				if res.Stats.Loop {
					loopTag = ", loop"
				}
				kind := fmt.Sprintf("morph, %d targets", res.Stats.MorphTargets)
				if doc.SimBones != nil {
					kind = fmt.Sprintf("simbones, %d bones, rms %.4g", doc.SimBones.Bones, doc.SimBones.RMSError)
				}
				fmt.Fprintf(w, "clothbake: wrote %s (%d bytes, %s @ %d fps%s, %d verts, pin=%s)\n",
					glbPath, len(glb), kind, res.Stats.FPS, loopTag, res.Stats.Vertices, res.Stats.Pin)
				writeBody(w)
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

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			loopTag := ""
			if res.Stats.Loop {
				loopTag = ", loop"
			}
			fmt.Fprintf(w, "clothbake: wrote VAT bundle to %s (%d verts, %d frames @ %d fps%s, %dx%d 16-bit, pin=%s)\n",
				bundleDir, res.Stats.Vertices, res.Stats.Frames, res.Stats.FPS, loopTag, res.VATMetadata.TexWidth, res.VATMetadata.TexHeight, res.Stats.Pin)
			writeBody(w)
		})
	}
}
