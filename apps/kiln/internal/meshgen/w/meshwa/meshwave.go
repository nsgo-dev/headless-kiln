package meshwa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwaveCommand = &clikit.Command{
	Name:    "meshwave",
	Args:    "<input.glb>",
	Summary: "Deform GLB meshes with radial, linear, or crossed sinusoidal waves (Blender Wave modifier)",
	Define:  mwavDefine,
}

type mwavResult struct {
	clikit.Result
	authorseamrepair.MeshWaveReport
}

func mwavDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshWaveOptions()
	var (
		modeStr          string
		axisStr          string
		waveAxisStr      string
		amplitude        float64
		wavelength       float64
		phase            float64
		falloff          float64
		pinBorders       bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&modeStr, "mode", defaults.Mode, "wave `mode`: radial, linear, or crossed")
	fs.StringVar(&axisStr, "axis", defaults.Axis, "displacement `axis`: x, y, or z (case-insensitive)")
	fs.StringVar(&waveAxisStr, "wave-axis", defaults.WaveAxis, "propagation `axis` for linear mode: x, y, or z (default perpendicular to -axis)")
	fs.Float64Var(&amplitude, "amplitude", defaults.Amplitude, "wave peak amplitude in `metres`")
	fs.Float64Var(&wavelength, "wavelength", defaults.Wavelength, "wave crest-to-crest period in `metres` (> 0)")
	fs.Float64Var(&phase, "phase", defaults.Phase, "phase offset in `cycles` (0..1 wraps seamlessly)")
	fs.Float64Var(&falloff, "falloff", defaults.Falloff, "radial attenuation cutoff radius in `metres` (>= 0; 0 disables falloff)")
	fs.BoolVar(&pinBorders, "pin-borders", defaults.PinBorders, "lock perimeter vertices near transverse bounding-box edges to zero displacement")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after wave deformation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshwave takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshwave needs -o <output.glb>")
		}

		mode, err := authorseamrepair.ParseMeshWaveMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		axis, err := authorseamrepair.ParseMeshWaveAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}
		waveAxis := ""
		if strings.TrimSpace(waveAxisStr) != "" {
			waveAxis, err = authorseamrepair.ParseMeshWaveAxis(waveAxisStr)
			if err != nil {
				return clikit.Usagef("-wave-axis: %v", err)
			}
			if mode == "linear" && waveAxis == axis {
				return clikit.Usagef("-wave-axis %q must be perpendicular to -axis %q", waveAxis, axis)
			}
		}
		if math.IsNaN(amplitude) || math.IsInf(amplitude, 0) {
			return clikit.Usagef("-amplitude must be finite, got %v", amplitude)
		}
		if math.IsNaN(wavelength) || math.IsInf(wavelength, 0) || wavelength <= 0 {
			return clikit.Usagef("-wavelength must be finite and > 0, got %v", wavelength)
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}
		if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff < 0 {
			return clikit.Usagef("-falloff must be finite and >= 0, got %v", falloff)
		}

		opts := authorseamrepair.MeshWaveOptions{
			Mode:             mode,
			Axis:             axis,
			WaveAxis:         waveAxis,
			Amplitude:        amplitude,
			Wavelength:       wavelength,
			Phase:            phase,
			Falloff:          falloff,
			PinBorders:       pinBorders,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authorseamrepair.WaveMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mwavResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshwave"},
			MeshWaveReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, %d pinned, mode=%s, axis=%s, amp=%.4g, wl=%.4g, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.VerticesPinned,
				rep.Mode, rep.Axis, rep.Amplitude, rep.Wavelength, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
