package clirestored

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var meshnoiseCommand = &cliassemble2.Command{
	Name:    "meshnoise",
	Args:    "<input.glb>",
	Summary: "Displace GLB surface vertices with deterministic 3D procedural noise (fbm, ridged, voronoi, turbulence) without tearing UV seams",
	Define:  mnoiDefineMeshNoise,
}

type MnoiMeshNoiseResult struct {
	clicore.JSONResult
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	authormeshcolorbake.MeshNoiseReport
}

func mnoiDefineMeshNoise(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		typeStr       string
		axisStr       string
		amp           float64
		freq          float64
		octaves       int
		pinBottom     bool
		pinMargin     float64
		seed          int64
		recalcNormals bool
		out           string
		asJSON        bool
	)

	fs.StringVar(&typeStr, "type", string(authormeshcolorbake.MeshNoiseTypeFBM),
		"procedural 3D noise `type`: fbm, ridged, voronoi or turbulence")
	fs.StringVar(&axisStr, "axis", string(authormeshcolorbake.MeshNoiseAxisNormal),
		"displacement `axis`: normal, x, y, z or radial")
	fs.Float64Var(&amp, "amp", authormeshcolorbake.DefaultMeshNoiseAmplitude,
		"displacement amplitude in `metres` (>= 0)")
	fs.Float64Var(&freq, "freq", authormeshcolorbake.DefaultMeshNoiseFrequency,
		"spatial `frequency` of the 3D noise field (> 0)")
	fs.IntVar(&octaves, "octaves", authormeshcolorbake.DefaultMeshNoiseOctaves,
		fmt.Sprintf("fractal octave `count` (%d-%d)", authormeshcolorbake.MinMeshNoiseOctaves, authormeshcolorbake.MaxMeshNoiseOctaves))
	fs.BoolVar(&pinBottom, "pin-bottom", false,
		"keep minY vertices flush on the ground with a smooth height ramp")
	fs.Float64Var(&pinMargin, "pin-margin", authormeshcolorbake.DefaultMeshNoisePinMargin,
		fmt.Sprintf("normalized bottom height `fraction` (%.2f-%.2f) for -pin-bottom ramp", authormeshcolorbake.MinMeshNoisePinMargin, authormeshcolorbake.MaxMeshNoisePinMargin))
	fs.Int64Var(&seed, "seed", authormeshcolorbake.DefaultMeshNoiseSeed,
		"deterministic noise `seed`")
	fs.BoolVar(&recalcNormals, "recalc-normals", true,
		"recompute smooth normals and glTF tangents after displacement")
	fs.StringVar(&out, "o", "",
		"output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshnoise takes one input .glb file, got %d arguments", len(args))
		}
		if out == "" {
			return clicore.Usagef("meshnoise needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		noiseType, err := authormeshcolorbake.ParseMeshNoiseType(typeStr)
		if err != nil {
			return clicore.Usagef("-type: %v", err)
		}
		noiseAxis, err := authormeshcolorbake.ParseMeshNoiseAxis(axisStr)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		if math.IsNaN(amp) || math.IsInf(amp, 0) || amp < 0 {
			return clicore.Usagef("-amp must be finite and >= 0, got %v", amp)
		}
		if math.IsNaN(freq) || math.IsInf(freq, 0) || freq <= 0 {
			return clicore.Usagef("-freq must be finite and > 0, got %v", freq)
		}
		if octaves < authormeshcolorbake.MinMeshNoiseOctaves || octaves > authormeshcolorbake.MaxMeshNoiseOctaves {
			return clicore.Usagef("-octaves must be between %d and %d, got %d", authormeshcolorbake.MinMeshNoiseOctaves, authormeshcolorbake.MaxMeshNoiseOctaves, octaves)
		}
		if math.IsNaN(pinMargin) || math.IsInf(pinMargin, 0) ||
			pinMargin < authormeshcolorbake.MinMeshNoisePinMargin || pinMargin > authormeshcolorbake.MaxMeshNoisePinMargin {
			return clicore.Usagef("-pin-margin must be in [%.2f, %.2f], got %v", authormeshcolorbake.MinMeshNoisePinMargin, authormeshcolorbake.MaxMeshNoisePinMargin, pinMargin)
		}

		inPath := args[0]
		rep, err := authormeshcolorbake.ApplyMeshNoiseGLB(inPath, out, authormeshcolorbake.MeshNoiseOptions{
			Type:             noiseType,
			Axis:             noiseAxis,
			Amplitude:        amp,
			Frequency:        freq,
			Octaves:          octaves,
			PinBottom:        pinBottom,
			PinMargin:        pinMargin,
			Seed:             seed,
			RecalcNormals:    recalcNormals,
			RecalcNormalsSet: true,
		})
		if err != nil {
			return err
		}

		info, err := os.Stat(out)
		if err != nil {
			return err
		}

		doc := MnoiMeshNoiseResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "meshnoise",
				Diagnostics: []diag.Diagnostic{},
			},
			File:            out,
			Bytes:           int(info.Size()),
			MeshNoiseReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s (type=%s axis=%s amp=%.4fm mean=%.4fm max=%.4fm verts=%d tris=%d, %d bytes)\n",
				out, rep.Type, rep.Axis, rep.Amplitude, rep.MeanDisp, rep.MaxDisp, rep.Vertices, rep.Triangles, doc.Bytes)
		})
	}
}
