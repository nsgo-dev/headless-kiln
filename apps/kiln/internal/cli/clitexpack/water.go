package clitexpack

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

// WaterCommand generates a Gerstner wave water mesh with analytical normals, tangents and a height, Jacobian foam and slope mask in the sceneterraingen.WaveMaskAttribute vertex attribute (not COLOR_0), and/or seamless tileable wave normal, caustics and 2D flow maps.
var WaterCommand = &cliassemble2.Command{
	Name:    "water",
	Summary: "Generate Gerstner ocean/water mesh and seamless wave normal, caustics and flow maps; for animated FFT ocean map sequences use kiln ocean",
	Define:  defineWater,
}

type WaterResult struct {
	clicore.JSONResult
	File        string                          `json:"file,omitempty"`
	Bytes       int                             `json:"bytes,omitempty"`
	Meshes      int                             `json:"meshes,omitempty"`
	Materials   int                             `json:"materials,omitempty"`
	NormalOut   string                          `json:"normalOut,omitempty"`
	CausticsOut string                          `json:"causticsOut,omitempty"`
	FlowmapOut  string                          `json:"flowmapOut,omitempty"`
	TexSize     int                             `json:"texSize,omitempty"`
	FlowMode    string                          `json:"flowMode,omitempty"`
	Stats       *sceneterraingen.WaterMeshStats `json:"stats,omitempty"`
}

func defineWater(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		preset      string
		seed        int64
		simTime     float64
		amplitude   float64
		choppiness  float64
		sizeStr     string
		resStr      string
		uvScale     float64
		out         string
		normalOut   string
		causticsOut string
		flowmapOut  string
		texSize     int
		flowMode    string
		asJSON      bool
	)

	fs.StringVar(&preset, "preset", string(sceneterraingen.DefaultWaterPreset),
		fmt.Sprintf("wave spectrum `preset`: %s", strings.Join(sceneterraingen.WaterPresets(), ", ")))
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed` for wave directions, phases and maps")
	fs.Float64Var(&simTime, "time", 0, "wave simulation time in `seconds`")
	fs.Float64Var(&amplitude, "amplitude", 0, "wave vertical amplitude in `metres` (0 uses preset default)")
	fs.Float64Var(&choppiness, "choppiness", 0, "horizontal Gerstner crest `choppiness` (0 uses preset default)")
	fs.StringVar(&sizeStr, "size", strconv.FormatFloat(sceneterraingen.DefaultWaterSize, 'f', -1, 64), "world footprint `W` or WxD in metres (e.g. 64 or 64x32)")
	fs.StringVar(&resStr, "resolution", strconv.Itoa(sceneterraingen.DefaultWaterRes), fmt.Sprintf("mesh grid vertex resolution `N` or NxN (%d-%d per axis)", sceneterraingen.MinWaterRes, sceneterraingen.MaxWaterRes))
	fs.Float64Var(&uvScale, "uv-scale", sceneterraingen.DefaultWaterUVScale, "UV0 repeat `factor` across the water mesh (> 0)")
	fs.StringVar(&out, "o", "", "optional output `.glb` Gerstner water mesh file, with the wave mask (R height, G foam and crest, B slope) in the "+sceneterraingen.WaveMaskAttribute+" VEC4 attribute instead of COLOR_0")
	fs.StringVar(&normalOut, "normal-out", "", "optional output seamless tileable tangent-space wave normal `.png`")
	fs.StringVar(&causticsOut, "caustics-out", "", "optional output seamless tileable Voronoi-ridge caustics `.png`")
	fs.StringVar(&flowmapOut, "flowmap-out", "", "optional output 2D flow-map `.png` (R=flowX*0.5+0.5, G=flowY*0.5+0.5, B=speed)")
	fs.IntVar(&texSize, "tex-size", sceneterraingen.DefaultWaterTexSize, fmt.Sprintf("baked texture width and height in `pixels` (%d-%d)", sceneterraingen.MinWaterTexSize, sceneterraingen.MaxWaterTexSize))
	fs.StringVar(&flowMode, "flow-mode", string(sceneterraingen.DefaultFlowMode),
		fmt.Sprintf("2D flow-map `mode`: %s", strings.Join(sceneterraingen.FlowModes(), ", ")))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("water takes no positional arguments, got %d", len(args))
		}
		if err := clikit.CheckValue("preset", cmp.Or(preset, string(sceneterraingen.DefaultWaterPreset)), sceneterraingen.WaterPresets()...); err != nil {
			return err
		}
		if err := clikit.CheckValue("flow-mode", cmp.Or(flowMode, string(sceneterraingen.DefaultFlowMode)), sceneterraingen.FlowModes()...); err != nil {
			return err
		}
		if out == "" && normalOut == "" && causticsOut == "" && flowmapOut == "" {
			return clicore.Usagef("water needs at least one output: -o <out.glb>, -normal-out, -caustics-out or -flowmap-out")
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if normalOut != "" && !strings.EqualFold(filepath.Ext(normalOut), ".png") {
			return clicore.Usagef("-normal-out must end in .png, got %q", normalOut)
		}
		if causticsOut != "" && !strings.EqualFold(filepath.Ext(causticsOut), ".png") {
			return clicore.Usagef("-caustics-out must end in .png, got %q", causticsOut)
		}
		if flowmapOut != "" && !strings.EqualFold(filepath.Ext(flowmapOut), ".png") {
			return clicore.Usagef("-flowmap-out must end in .png, got %q", flowmapOut)
		}

		resX, resZ, err := parseTerrainRes(resStr)
		if err != nil {
			return clicore.Usagef("-resolution: %v", err)
		}
		sizeX, sizeZ, err := parseTerrainSize(sizeStr)
		if err != nil {
			return clicore.Usagef("-size: %v", err)
		}

		doc := WaterResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "water",
				Diagnostics: []diag.Diagnostic{},
			},
			File:        out,
			NormalOut:   normalOut,
			CausticsOut: causticsOut,
			FlowmapOut:  flowmapOut,
		}

		if out != "" {
			meshRes, err := sceneterraingen.BuildWaterMesh(sceneterraingen.WaterMeshOptions{
				Name:       strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)),
				Preset:     sceneterraingen.WaterPreset(preset),
				Seed:       seed,
				Time:       simTime,
				Amplitude:  amplitude,
				Choppiness: choppiness,
				SizeX:      sizeX,
				SizeZ:      sizeZ,
				ResX:       resX,
				ResZ:       resZ,
				UVScale:    uvScale,
			})
			if err != nil {
				return err
			}
			glbBytes, report, err := sceneexportglb.ExportGLB(meshRes.Scene.Built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, glbBytes); err != nil {
				return err
			}
			doc.Bytes = len(glbBytes)
			doc.Meshes = report.Meshes
			doc.Materials = report.Materials
			statsCopy := meshRes.Stats
			doc.Stats = &statsCopy
		}

		wantMaps := normalOut != "" || causticsOut != "" || flowmapOut != ""
		if wantMaps {
			mapsRes, err := sceneterraingen.BakeWaterMaps(sceneterraingen.WaterMapsOptions{
				Preset:       sceneterraingen.WaterPreset(preset),
				Seed:         seed,
				Time:         simTime,
				Amplitude:    amplitude,
				Choppiness:   choppiness,
				SizeX:        sizeX,
				SizeZ:        sizeZ,
				TexSize:      texSize,
				FlowMode:     sceneterraingen.FlowMode(flowMode),
				WantNormal:   normalOut != "",
				WantCaustics: causticsOut != "",
				WantFlowmap:  flowmapOut != "",
			})
			if err != nil {
				return err
			}
			doc.TexSize = mapsRes.TexSize
			if flowmapOut != "" {
				doc.FlowMode = string(mapsRes.FlowMode)
			}
			if normalOut != "" {
				if err := os.MkdirAll(filepath.Dir(normalOut), 0o755); err != nil {
					return err
				}
				if err := mediaexr.WritePNG(normalOut, mapsRes.NormalMap); err != nil {
					return err
				}
			}
			if causticsOut != "" {
				if err := os.MkdirAll(filepath.Dir(causticsOut), 0o755); err != nil {
					return err
				}
				if err := mediaexr.WritePNG(causticsOut, mapsRes.CausticsMap); err != nil {
					return err
				}
			}
			if flowmapOut != "" {
				if err := os.MkdirAll(filepath.Dir(flowmapOut), 0o755); err != nil {
					return err
				}
				if err := mediaexr.WritePNG(flowmapOut, mapsRes.FlowMap); err != nil {
					return err
				}
			}
		}

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			if doc.Stats != nil {
				fmt.Fprintf(w, "generated %s water mesh (%dx%d, %.1fx%.1f m, amp %.2f m, chop %.2f, %d waves, %d verts, %d tris) -> %s (%d bytes)\n",
					doc.Stats.Preset, doc.Stats.ResX, doc.Stats.ResZ, doc.Stats.SizeX, doc.Stats.SizeZ,
					doc.Stats.Amplitude, doc.Stats.Choppiness, doc.Stats.WaveCount,
					doc.Stats.Vertices, doc.Stats.Triangles, out, doc.Bytes)
			}
			if normalOut != "" {
				fmt.Fprintf(w, "  normal map (%dx%d) -> %s\n", doc.TexSize, doc.TexSize, normalOut)
			}
			if causticsOut != "" {
				fmt.Fprintf(w, "  caustics (%dx%d) -> %s\n", doc.TexSize, doc.TexSize, causticsOut)
			}
			if flowmapOut != "" {
				fmt.Fprintf(w, "  flowmap (%dx%d, %s) -> %s\n", doc.TexSize, doc.TexSize, doc.FlowMode, flowmapOut)
			}
		})
	}
}
