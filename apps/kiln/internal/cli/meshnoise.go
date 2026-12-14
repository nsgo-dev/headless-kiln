package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

var meshnoiseCommand = &command{
	name:    "meshnoise",
	args:    "<input.glb>",
	summary: "Displace GLB surface vertices with deterministic 3D procedural noise (fbm, ridged, voronoi, turbulence) without tearing UV seams",
	define:  mnoiDefineMeshNoise,
}

type mnoiMeshNoiseResult struct {
	result
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	author.MeshNoiseReport
}

func mnoiDefineMeshNoise(a *app, fs *flag.FlagSet) func(args []string) error {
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

	fs.StringVar(&typeStr, "type", string(author.MeshNoiseTypeFBM),
		"procedural 3D noise `type`: fbm, ridged, voronoi or turbulence")
	fs.StringVar(&axisStr, "axis", string(author.MeshNoiseAxisNormal),
		"displacement `axis`: normal, x, y, z or radial")
	fs.Float64Var(&amp, "amp", author.DefaultMeshNoiseAmplitude,
		"displacement amplitude in `metres` (>= 0)")
	fs.Float64Var(&freq, "freq", author.DefaultMeshNoiseFrequency,
		"spatial `frequency` of the 3D noise field (> 0)")
	fs.IntVar(&octaves, "octaves", author.DefaultMeshNoiseOctaves,
		fmt.Sprintf("fractal octave `count` (%d-%d)", author.MinMeshNoiseOctaves, author.MaxMeshNoiseOctaves))
	fs.BoolVar(&pinBottom, "pin-bottom", false,
		"keep minY vertices flush on the ground with a smooth height ramp")
	fs.Float64Var(&pinMargin, "pin-margin", author.DefaultMeshNoisePinMargin,
		fmt.Sprintf("normalized bottom height `fraction` (%.2f-%.2f) for -pin-bottom ramp", author.MinMeshNoisePinMargin, author.MaxMeshNoisePinMargin))
	fs.Int64Var(&seed, "seed", author.DefaultMeshNoiseSeed,
		"deterministic noise `seed`")
	fs.BoolVar(&recalcNormals, "recalc-normals", true,
		"recompute smooth normals and glTF tangents after displacement")
	fs.StringVar(&out, "o", "",
		"output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshnoise takes one input .glb file, got %d arguments", len(args))
		}
		if out == "" {
			return usagef("meshnoise needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		noiseType, err := author.ParseMeshNoiseType(typeStr)
		if err != nil {
			return usagef("-type: %v", err)
		}
		noiseAxis, err := author.ParseMeshNoiseAxis(axisStr)
		if err != nil {
			return usagef("-axis: %v", err)
		}
		if math.IsNaN(amp) || math.IsInf(amp, 0) || amp < 0 {
			return usagef("-amp must be finite and >= 0, got %v", amp)
		}
		if math.IsNaN(freq) || math.IsInf(freq, 0) || freq <= 0 {
			return usagef("-freq must be finite and > 0, got %v", freq)
		}
		if octaves < author.MinMeshNoiseOctaves || octaves > author.MaxMeshNoiseOctaves {
			return usagef("-octaves must be between %d and %d, got %d", author.MinMeshNoiseOctaves, author.MaxMeshNoiseOctaves, octaves)
		}
		if math.IsNaN(pinMargin) || math.IsInf(pinMargin, 0) ||
			pinMargin < author.MinMeshNoisePinMargin || pinMargin > author.MaxMeshNoisePinMargin {
			return usagef("-pin-margin must be in [%.2f, %.2f], got %v", author.MinMeshNoisePinMargin, author.MaxMeshNoisePinMargin, pinMargin)
		}

		inPath := args[0]
		rep, err := author.ApplyMeshNoiseGLB(inPath, out, author.MeshNoiseOptions{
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

		doc := mnoiMeshNoiseResult{
			result: result{
				Version:     jsonVersion,
				Command:     "meshnoise",
				Diagnostics: []diag.Diagnostic{},
			},
			File:            out,
			Bytes:           int(info.Size()),
			MeshNoiseReport: rep,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "%s (type=%s axis=%s amp=%.4fm mean=%.4fm max=%.4fm verts=%d tris=%d, %d bytes)\n",
				out, rep.Type, rep.Axis, rep.Amplitude, rep.MeanDisp, rep.MaxDisp, rep.Vertices, rep.Triangles, doc.Bytes)
		})
	}
}
