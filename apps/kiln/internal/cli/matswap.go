package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var matswapCommand = &command{
	name:    "matswap",
	args:    "<input.glb>",
	summary: "Inspect, override or reskin PBR material slots in a GLB with presets or direct parameter flags",
	define:  defineMatSwap,
}

type matswapResult struct {
	result
	Operation string `json:"operation"`
	Input     string `json:"input"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	author.MatSwapReport
}

func defineMatSwap(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		list             bool
		slot             string
		preset           string
		colorHex         string
		tintHex          string
		alpha            float64
		metallic         float64
		roughness        float64
		emissiveHex      string
		emissiveStrength float64
		alphaMode        string
		doubleSidedStr   string
		stripTextures    bool
		out              string
		asJSON           bool
	)

	fs.BoolVar(&list, "list", false, "list every material slot's PBR parameters and exit (no -o required)")
	fs.StringVar(&slot, "slot", "*", "target material slot `selector`: *, exact name, substring/glob or index list (e.g. 0,2)")
	fs.StringVar(&preset, "preset", "", "built-in PBR skin `preset`: "+strings.Join(author.MatSwapPresetNames(), ", "))
	fs.StringVar(&colorHex, "color", "", "base color RGB override `#RRGGBB` or `RRGGBB`")
	fs.StringVar(&tintHex, "tint", "", "non-destructive base color tint multiplier `#RRGGBB` or `RRGGBB`")
	fs.Float64Var(&alpha, "alpha", 1, "base color alpha override in `[0, 1]`")
	fs.Float64Var(&metallic, "metallic", 0, "metallic factor override in `[0, 1]`")
	fs.Float64Var(&roughness, "roughness", 0, "roughness factor override in `[0, 1]`")
	fs.StringVar(&emissiveHex, "emissive", "", "emissive color RGB override `#RRGGBB` or `RRGGBB`")
	fs.Float64Var(&emissiveStrength, "emissive-strength", 1, "emissive intensity `multiplier` (>= 0, default 1.0 when -emissive is set)")
	fs.StringVar(&alphaMode, "alpha-mode", "", "glTF alpha `mode`: opaque, mask or blend")
	fs.StringVar(&doubleSidedStr, "double-sided", "", "double-sided shading `flag`: true or false")
	fs.BoolVar(&stripTextures, "strip-textures", false, "remove baseColorTexture from targeted slots so color overrides show cleanly")
	fs.StringVar(&out, "o", "", "output GLB `file` (required unless -list is set)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("matswap takes one input GLB file, got %d arguments", len(args))
		}
		inPath := args[0]

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if list {
			for _, name := range []string{"preset", "color", "tint", "alpha", "metallic", "roughness", "emissive", "emissive-strength", "alpha-mode", "double-sided", "strip-textures", "o"} {
				if set[name] {
					return usagef("-%s is not used with -list", name)
				}
			}
			inBytes, err := os.ReadFile(inPath)
			if err != nil {
				return fmt.Errorf("read %s: %w", inPath, err)
			}
			rep, err := author.ListGLBMaterials(inBytes)
			if err != nil {
				return err
			}
			doc := matswapResult{
				result: result{
					Version:     jsonVersion,
					Command:     "matswap",
					Diagnostics: []diag.Diagnostic{},
				},
				Operation:     "list",
				Input:         inPath,
				MatSwapReport: rep,
			}
			return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
				printMatSwapList(w, rep)
			})
		}

		if strings.TrimSpace(out) == "" {
			return usagef("matswap requires -o <output.glb> (or -list to inspect slots)")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return usagef("-o must end in .glb, got %q", out)
		}

		parsedPreset, err := author.ParseMatSwapPreset(preset)
		if err != nil {
			return usagef("-preset: %v", err)
		}
		parsedAlphaMode, err := author.ParseMatSwapAlphaMode(alphaMode)
		if err != nil {
			return usagef("-alpha-mode: %v", err)
		}

		var doubleSided bool
		if set["double-sided"] {
			switch strings.ToLower(strings.TrimSpace(doubleSidedStr)) {
			case "true":
				doubleSided = true
			case "false":
				doubleSided = false
			default:
				return usagef("-double-sided must be true or false, got %q", doubleSidedStr)
			}
		}

		if set["alpha"] && (math.IsNaN(alpha) || math.IsInf(alpha, 0) || alpha < 0 || alpha > 1) {
			return usagef("-alpha must be in [0, 1], got %v", alpha)
		}
		if set["metallic"] && (math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1) {
			return usagef("-metallic must be in [0, 1], got %v", metallic)
		}
		if set["roughness"] && (math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1) {
			return usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if set["emissive-strength"] && (math.IsNaN(emissiveStrength) || math.IsInf(emissiveStrength, 0) || emissiveStrength < 0) {
			return usagef("-emissive-strength must be >= 0, got %v", emissiveStrength)
		}

		opts := author.MatSwapOptions{
			Slot:                slot,
			Preset:              parsedPreset,
			Color:               colorHex,
			Tint:                tintHex,
			Alpha:               alpha,
			HasAlpha:            set["alpha"],
			Metallic:            metallic,
			HasMetallic:         set["metallic"],
			Roughness:           roughness,
			HasRoughness:        set["roughness"],
			Emissive:            emissiveHex,
			EmissiveStrength:    emissiveStrength,
			HasEmissiveStrength: set["emissive-strength"],
			DoubleSided:         doubleSided,
			HasDoubleSided:      set["double-sided"],
			AlphaMode:           parsedAlphaMode,
			StripTextures:       stripTextures,
		}
		if !opts.HasAnyOverride() {
			return usagef("matswap requires -preset or at least one PBR override flag (-color, -tint, -alpha, -metallic, -roughness, -emissive, -emissive-strength, -alpha-mode, -double-sided, -strip-textures)")
		}

		inBytes, err := os.ReadFile(inPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", inPath, err)
		}
		outBytes, rep, err := author.SwapGLBMaterials(inBytes, opts)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, outBytes); err != nil {
			return err
		}

		doc := matswapResult{
			result: result{
				Version:     jsonVersion,
				Command:     "matswap",
				Diagnostics: []diag.Diagnostic{},
			},
			Operation:     "swap",
			Input:         inPath,
			File:          out,
			Bytes:         len(outBytes),
			MatSwapReport: rep,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			printMatSwapSummary(w, out, len(outBytes), rep)
		})
	}
}

func printMatSwapList(w io.Writer, rep author.MatSwapReport) {
	if len(rep.Slots) == 0 {
		fmt.Fprintln(w, "no materials")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "INDEX\tNAME\tBASE COLOR\tALPHA\tMETALLIC\tROUGHNESS\tEMISSIVE\tALPHA MODE\tDOUBLE SIDED")
	for _, s := range rep.Slots {
		b := s.Before
		fmt.Fprintf(tw, "%d\t%s\t%s\t%.2f\t%.2f\t%.2f\t%s\t%s\t%t\n",
			s.Index, s.Name, b.BaseColorHex, b.Alpha, b.Metallic, b.Roughness, b.EmissiveHex, b.AlphaMode, b.DoubleSided)
	}
	_ = tw.Flush()
}

func printMatSwapSummary(w io.Writer, out string, size int, rep author.MatSwapReport) {
	if rep.Preset != "" {
		fmt.Fprintf(w, "wrote %s (%d bytes): modified %d/%d materials (preset=%s, slot=%s)\n",
			out, size, rep.MaterialsModified, rep.MaterialsTotal, rep.Preset, rep.SlotSelector)
	} else {
		fmt.Fprintf(w, "wrote %s (%d bytes): modified %d/%d materials (slot=%s)\n",
			out, size, rep.MaterialsModified, rep.MaterialsTotal, rep.SlotSelector)
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "INDEX\tNAME\tMODIFIED\tBASE COLOR\tMETALLIC\tROUGHNESS\tEMISSIVE\tALPHA MODE\tDOUBLE SIDED")
	for _, s := range rep.Slots {
		st := s.Before
		if s.After != nil {
			st = *s.After
		}
		fmt.Fprintf(tw, "%d\t%s\t%t\t%s\t%.2f\t%.2f\t%s\t%s\t%t\n",
			s.Index, s.Name, s.Modified, st.BaseColorHex, st.Metallic, st.Roughness, st.EmissiveHex, st.AlphaMode, st.DoubleSided)
	}
	_ = tw.Flush()
}
