package meshre

import (
	"flag"
	"fmt"
	"math"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

type mrctResult struct {
	clikit.Result
	authormeshrocket.MeshReactorReport
}

// mrctStyles maps the -style values of gen mesh reactorcore that build the room-scale tokamak, warp, fission, arcane and compact reactor cores kiln gen mesh reactor made, before it was merged into reactorcore, to that builder's own preset names.
var mrctStyles = map[string]string{
	"solenoid-tokamak": "tokamak",
	"dilithium-warp":   "warp",
	"pressure-vessel":  "fission",
	"arcane":           "arcane",
	"compact":          "compact",
}

// mrctOnly are the flags that only those styles read.
var mrctOnly = []string{"rings", "segments", "metal-color", "core-color", "trim-color", "hazard-color"}

// mrctFlags are those styles' own flags.
type mrctFlags struct {
	rings       int
	segments    int
	metalColor  string
	coreColor   string
	trimColor   string
	hazardColor string
}

func (f *mrctFlags) define(fs *flag.FlagSet) {
	defaults := authormeshrocket.DefaultMeshReactorOptions()
	fs.IntVar(&f.rings, "rings", defaults.Rings, "with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, containment, energy, gimbal, or fuel-cell `rings` (2..16)")
	fs.IntVar(&f.segments, "segments", defaults.Segments, "with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, radial lathe and torus `segments` (8..64)")
	fs.StringVar(&f.metalColor, "metal-color", defaults.MetalColor, "with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, armored chassis `color` in #RRGGBB hex")
	fs.StringVar(&f.coreColor, "core-color", defaults.CoreColor, "with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, emissive plasma, warp, or crystal core `color` in #RRGGBB hex")
	fs.StringVar(&f.trimColor, "trim-color", defaults.TrimColor, "with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, copper/brass coils and coolant pipes `color` in #RRGGBB hex")
	fs.StringVar(&f.hazardColor, "hazard-color", defaults.HazardColor, "with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, hazard collar and accent trim `color` in #RRGGBB hex")
}

// mrctArgs are the reactorcore flags those styles read besides their own.
type mrctArgs struct {
	style            string
	diameter, height float64
	coils, pipes     int
	seed             int64
	out              string
	asJSON           bool
	flags            mrctFlags
}

func mrctPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mrctRun builds -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact with those builds' own defaults for every flag left unset: 3.2 m across and 3.2 m high, 12 coils, 6 pipes and seed 1; -diameter is twice the radius that builder takes.
func mrctRun(a *clikit.IO, set map[string]bool, v mrctArgs) error {
	for _, name := range []string{"catwalk", "lit", "material"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	defaults := authormeshrocket.DefaultMeshReactorOptions()
	radius := defaults.Radius
	if set["diameter"] {
		radius = v.diameter / 2
	}
	height := mrctPick(set, "height", v.height, defaults.Height)
	coilCount := mrctPick(set, "coils", v.coils, defaults.CoilCount)
	pipeCount := mrctPick(set, "pipes", v.pipes, defaults.PipeCount)
	seed := mrctPick(set, "seed", v.seed, defaults.Seed)
	rings, segments := v.flags.rings, v.flags.segments

	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
		return clikit.Usagef("-diameter must be finite and > 0 with -style %s, got %v", v.style, v.diameter)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return clikit.Usagef("-height must be finite and > 0 with -style %s, got %v", v.style, height)
	}
	if coilCount < 4 || coilCount > 32 {
		return clikit.Usagef("-coils must be in [4, 32] with -style %s, got %d", v.style, coilCount)
	}
	if pipeCount < 2 || pipeCount > 16 {
		return clikit.Usagef("-pipes must be in [2, 16] with -style %s, got %d", v.style, pipeCount)
	}
	if rings < 2 || rings > 16 {
		return clikit.Usagef("-rings must be in [2, 16], got %d", rings)
	}
	if segments < 8 || segments > 64 {
		return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
	}

	opts := authormeshrocket.MeshReactorOptions{
		Preset:      mrctStyles[v.style],
		Radius:      radius,
		Height:      height,
		CoilCount:   coilCount,
		PipeCount:   pipeCount,
		Rings:       rings,
		Segments:    segments,
		Seed:        seed,
		MetalColor:  v.flags.metalColor,
		CoreColor:   v.flags.coreColor,
		TrimColor:   v.flags.trimColor,
		HazardColor: v.flags.hazardColor,
	}

	rep, err := authormeshrocket.WriteMeshReactorGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mrctResult{
		Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshreactorcore"},
		MeshReactorReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, height=%.2f, coils=%d, pipes=%d, rings=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Preset, rep.Radius, rep.Height, rep.CoilCount, rep.PipeCount, rep.Rings, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// mrctValidStyle reports whether style is one of those styles.
func mrctValidStyle(style string) bool {
	_, ok := mrctStyles[style]
	return ok
}
