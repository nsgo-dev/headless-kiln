package smokensgo

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smokesim"
)

// fogDensity is the model FitFog fits, evaluated at the centre of every cell of a grid of dims cells of dx metres.
func fogDensity(dims [3]int, dx float64, fit FogFit) []float64 {
	out := make([]float64, dims[0]*dims[1]*dims[2])
	f := &fogFitter{g: Grid{Dims: dims, DX: dx}}
	for a := range 3 {
		f.size[a] = float64(dims[a]) * dx
	}
	for k := range dims[2] {
		for j := range dims[1] {
			for i := range dims[0] {
				p := [3]float64{f.cellLo(0, i) + dx/2, f.cellLo(1, j) + dx/2, f.cellLo(2, k) + dx/2}
				var q [3]float64
				for a := range 3 {
					q[a] = (p[a] - fit.Center[a]) / (fit.Size[a] / 2)
				}
				m := surfaceMetric(fit.Shape, q[0], q[1], q[2])
				if m > 1 {
					continue
				}
				h := p[1] - (fit.Center[1] - fit.Size[1]/2)
				out[i+dims[0]*(j+dims[1]*k)] = fit.Density * math.Exp(-fit.HeightFalloff*h) * smoothstep(fit.EdgeFade, 1-m)
			}
		}
	}
	return out
}

// TestFitFogRecoversSyntheticVolumes fits grids drawn from each shape's own model and expects its shape, size, density, height falloff and edge fade back.
func TestFitFogRecoversSyntheticVolumes(t *testing.T) {
	dims, dx := [3]int{24, 40, 24}, 0.05
	for _, want := range []FogFit{
		{Shape: sceneformat.FogVolumeBox, Center: [3]float64{0, 0.8, 0}, Size: [3]float64{0.8, 1.2, 0.7}, Density: 2, HeightFalloff: 0.8, EdgeFade: 0.3},
		{Shape: sceneformat.FogVolumeEllipsoid, Center: [3]float64{0.1, 0.9, 0}, Size: [3]float64{0.9, 1.4, 0.8}, Density: 1.5, HeightFalloff: 0.5, EdgeFade: 0.4},
		{Shape: sceneformat.FogVolumeCylinder, Center: [3]float64{0, 0.75, 0.05}, Size: [3]float64{0.8, 1.3, 0.8}, Density: 1, HeightFalloff: 1.2, EdgeFade: 0.25},
	} {
		got, err := FitFog(Grid{Dims: dims, DX: dx, Density: fogDensity(dims, dx, want)})
		if err != nil {
			t.Fatal(err)
		}
		if got.Shape != want.Shape || got.Error > 0.05 || len(got.ShapeErrors) != 3 {
			t.Fatalf("%s: fitted %s with error %g (%+v)", want.Shape, got.Shape, got.Error, got.ShapeErrors)
		}
		for a := range 3 {
			if math.Abs(got.Size[a]-want.Size[a]) > dx || math.Abs(got.Center[a]-want.Center[a]) > dx {
				t.Fatalf("%s: box %v %v, want %v %v", want.Shape, got.Center, got.Size, want.Center, want.Size)
			}
		}
		if math.Abs(got.Density/want.Density-1) > 0.08 || math.Abs(got.HeightFalloff-want.HeightFalloff) > 0.15 || math.Abs(got.EdgeFade-want.EdgeFade) > 0.08 {
			t.Fatalf("%s: density %g falloff %g edge %g, want %g %g %g", want.Shape, got.Density, got.HeightFalloff, got.EdgeFade, want.Density, want.HeightFalloff, want.EdgeFade)
		}
	}
	if _, err := FitFog(Grid{Dims: dims, DX: dx, Density: make([]float64, dims[0]*dims[1]*dims[2])}); err == nil {
		t.Fatal("an empty grid fitted")
	}
}

type bakedRun struct {
	opts   Options
	baked  *smokesim.BakeResult
	frames []*image.RGBA
}

// bake runs kiln smokesim's simulation of flow with the CLI's defaults and keeps what -engine nsgo -fog-fit hands to Build.
func bake(t *testing.T, flow string, res, frames, size int) bakedRun {
	t.Helper()
	sim := smokesim.Options{
		Res: res, Domain: [3]float64{1, 2, 1}, Flow: flow, Boundary: smokesim.BoundaryOpen, PressureIters: 64,
		BuoyancyDensity: 1, BuoyancyHeat: 1, Vorticity: 0.2, Burn: 0.75, FlameSmoke: 1, IgnitionTemp: 1.5, MaxTemp: 3, Turbulence: 0.3,
		Emitters: []smokesim.Emitter{{Shape: smokesim.ShapeSphere, Center: [3]float64{0, 0.2, 0}, Size: [3]float64{0.25, 0.25, 0.25}, Temperature: 1, Density: 1, FuelAmount: 1}},
	}
	fps := 24
	sim.DT = 1 / float64(fps)
	masses, glow := make([]float64, frames), make([]float64, frames)
	var mean []float64
	w, h, err := smokesim.FrameSize(sim, smokesim.ViewFront, size)
	if err != nil {
		t.Fatal(err)
	}
	light := [3]float64{-1, 1.5, 1}
	baked, err := smokesim.Bake(smokesim.BakeOptions{
		Sim:    sim,
		Render: smokesim.RenderOptions{View: smokesim.ViewFront, Width: w, Height: h, Absorption: 12, Light: light, SelfShadow: true, SmokeColor: [3]float64{0.45, 0.45, 0.45}, FlameIntensity: 25},
		Frames: frames, Substeps: 1, FPS: float64(fps),
		Inspect: func(i int, s *smokesim.Sim) {
			glow[i] = FlameGlow(s.Flame)
			if mean == nil {
				mean = make([]float64, len(s.Density()))
			}
			for c, d := range s.Density() {
				masses[i] += float64(d)
				mean[c] += float64(d) / float64(frames)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	run := bakedRun{baked: baked, opts: Options{
		Name: "smoke", Sim: sim, FPS: fps, Substeps: 1, Frames: frames,
		Look:   Look{Absorption: 12, SmokeColor: "#b3b3b3", FlameIntensity: 25, SelfShadow: true, Light: light},
		Masses: masses, Glow: glow, Fog: &Grid{Dims: baked.Grid, DX: baked.DX, Density: mean}, FogFrame: "mean",
	}}
	for _, f := range baked.Frames {
		run.frames = append(run.frames, f.Color)
	}
	return run
}

// TestBuildSceneRunsOnNSGoGame writes smoke and fire scenes, reloads them through sceneformat's own parser and validator, builds them on scenemodel and steps their smoke domains.
func TestBuildSceneRunsOnNSGoGame(t *testing.T) {
	for _, flow := range []string{smokesim.FlowSmoke, smokesim.FlowBoth} {
		run := bake(t, flow, 16, 8, 16)
		doc, rep, err := Build(run.opts)
		if err != nil {
			t.Fatal(err)
		}
		data, err := sceneformat.Encode(doc)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: "smoke.scene.yaml"})
		if err != nil {
			t.Fatalf("%s: %v\n%s", flow, err, data)
		}
		if err := sceneformat.Validate(parsed); err != nil {
			t.Fatal(err)
		}
		if rep.Grid != run.baked.Grid || rep.StepRate != 24 || rep.CalibrationRuns < 1 || math.Abs(rep.MassRatio-1) > 0.25 || len(rep.Densities) != 1 || !(rep.Densities[0] > 0) {
			t.Fatalf("%s: report %+v", flow, rep)
		}
		if rep.Fog == nil || rep.Fog.Object != FogID || !slices.Contains(FogShapes, rep.Fog.Shape) || !(rep.Fog.Density > 0) || rep.Fog.Error >= 1 {
			t.Fatalf("%s: fog %+v", flow, rep.Fog)
		}
		flags := map[string]bool{}
		for _, u := range rep.Unmapped {
			flags[u.Flag] = true
		}
		if flags["-pressure-iters"] || !flags["-turbulence"] || !flags["-density"] || flags["-flame-rate, -burn"] != (flow != smokesim.FlowSmoke) {
			t.Fatalf("%s: unmapped %+v", flow, rep.Unmapped)
		}
		var domain *sceneformat.SmokeDomainDoc
		for _, obj := range doc.Layers[0].Objects {
			if obj.SmokeDomain != nil {
				domain = obj.SmokeDomain
			}
		}
		if domain.PressureIterations != run.opts.Sim.PressureIters {
			t.Fatalf("%s: pressure iterations %d, want kiln's %d", flow, domain.PressureIterations, run.opts.Sim.PressureIters)
		}
		for i, src := range domain.Sources {
			if src.Mode != sceneformat.SmokeEmitReplace || src.Rate != 0 || src.Density != float32(rep.Densities[i]) {
				t.Fatalf("%s: source %+v, want a replace source at density %g", flow, src, rep.Densities[i])
			}
		}
		built, err := scenemodel.Build(parsed, scene3d.NewScene().Root(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(built.SmokeDomains) != 1 || len(built.FogVolumes) != 1 {
			t.Fatalf("%s: built %d smoke domains and %d fog volumes", flow, len(built.SmokeDomains), len(built.FogVolumes))
		}
		sd := built.SmokeDomains[0]
		if sd.Sources[0] == nil {
			t.Fatalf("%s: the domain's source did not resolve", flow)
		}
		nx, ny, nz := sd.Sim().Dims()
		if [3]int{nx, ny, nz} != run.baked.Grid {
			t.Fatalf("%s: NSGo grid %dx%dx%d, kiln's %v", flow, nx, ny, nz, run.baked.Grid)
		}
		sd.SeekTime(StepTime(4, 24))
		mass := 0.0
		for _, d := range sd.Sim().Density() {
			mass += float64(d)
		}
		if sd.StepCount() != 4 || !(mass > 0) {
			t.Fatalf("%s: %d steps, mass %g", flow, sd.StepCount(), mass)
		}
		if flow == smokesim.FlowBoth {
			f := parsed.Layers[0].Objects[1].SmokeDomain.Fire
			if f == nil || len(f.EmissionRamp) != sceneformat.MaxSmokeEmissionStops || f.Ignition != 0.5 || math.Abs(rep.TemperatureScale-1.0/3) > 1e-9 {
				t.Fatalf("fire %+v, temperature scale %g", f, rep.TemperatureScale)
			}
			if src := parsed.Layers[0].Objects[1].SmokeDomain.Sources[0]; src.Temperature != 1 {
				t.Fatalf("fire source temperature %g, want the flame core's 1", src.Temperature)
			}
			if !(built.SmokeDomains[0].Doc.Cooling > 0) || !(rep.FireIntensity > 0) || float32(rep.FireIntensity) != *f.Intensity {
				t.Fatalf("fire cooling %g, intensity %g", built.SmokeDomains[0].Doc.Cooling, rep.FireIntensity)
			}
		}
	}
}

// TestBuildIsDeterministic builds the same scene twice.
func TestBuildIsDeterministic(t *testing.T) {
	run := bake(t, smokesim.FlowSmoke, 12, 4, 12)
	var out [2][]byte
	for i := range out {
		doc, _, err := Build(run.opts)
		if err != nil {
			t.Fatal(err)
		}
		if out[i], err = sceneformat.Encode(doc); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(out[0], out[1]) {
		t.Fatalf("scenes differ:\n%s\n%s", out[0], out[1])
	}
}

// renderFront ray-marches vol orthographically from the front of a domain of size metres, NSGo Game's CPU reference of its fog shader, lit as kiln smokesim lights its frames.
func renderFront(vol render3d.FogVolume, size [3]float64, w, h int, light [3]float64, bg float64) *image.RGBA {
	l := math3d.Vec3{X: float32(-light[0]), Y: float32(-light[1]), Z: float32(-light[2])}.Norm()
	rig := render3d.LightRig{
		Ambient:     render3d.AmbientLight{Color: math3d.Vec3{X: 1, Y: 1, Z: 1}, Intensity: 0.3},
		Directional: []render3d.DirectionalLight{{Direction: l, Color: math3d.Vec3{X: 1, Y: 1, Z: 1}, Intensity: 1}},
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for py := range h {
		for px := range w {
			x := (float64(px)+0.5)/float64(w)*size[0] - size[0]/2
			y := (1 - (float64(py)+0.5)/float64(h)) * size[1]
			ev := vol.EvaluateRay(math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(size[2])}, math3d.Vec3{Z: -1}, float32(math.Inf(1)), rig)
			rad := [3]float64{float64(ev.Radiance.X), float64(ev.Radiance.Y), float64(ev.Radiance.Z)}
			var c [3]uint8
			for i := range 3 {
				c[i] = srgbByte(rad[i] + float64(ev.Transmittance)*bg)
			}
			img.Set(px, py, color.RGBA{c[0], c[1], c[2], 255})
		}
	}
	return img
}

func srgbByte(v float64) uint8 {
	v = min(max(v, 0), 1)
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(math.Round(v * 255))
}

// overBackground composites a kiln frame, sRGB premultiplied by alpha, over a linear grey.
func overBackground(src *image.RGBA, bg float64) *image.RGBA {
	out := image.NewRGBA(src.Bounds())
	for i := 0; i < len(src.Pix); i += 4 {
		a := float64(src.Pix[i+3]) / 255
		for c := range 3 {
			lin := 0.0
			if a > 0 {
				s := min(float64(src.Pix[i+c])/255/a, 1)
				if s <= 0.04045 {
					lin = s / 12.92
				} else {
					lin = math.Pow((s+0.055)/1.055, 2.4)
				}
			}
			out.Pix[i+c] = srgbByte(lin*a + (1-a)*bg)
		}
		out.Pix[i+3] = 255
	}
	return out
}

// TestWriteComparison writes, when KILN_SMOKENSGO_COMPARE names a directory, kiln's offline frame beside NSGo Game's render of the written scene's smoke domain and fitted fog at the same frame, for smoke and for fire.
func TestWriteComparison(t *testing.T) {
	dir := os.Getenv("KILN_SMOKENSGO_COMPARE")
	if dir == "" {
		t.Skip("set KILN_SMOKENSGO_COMPARE to a directory to write the comparison")
	}
	const scale, bg = 3, 0.05
	for _, flow := range []string{smokesim.FlowSmoke, smokesim.FlowBoth} {
		run := bake(t, flow, 48, 36, 96)
		doc, rep, err := Build(run.opts)
		if err != nil {
			t.Fatal(err)
		}
		fog := &doc.Layers[0].Objects[len(doc.Layers[0].Objects)-1]
		fog.Visible = nil
		built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), nil)
		if err != nil {
			t.Fatal(err)
		}
		sd := built.SmokeDomains[0]
		sd.SeekTime(StepTime(run.opts.Frames, run.opts.FPS))
		size := [3]float64{float64(rep.Grid[0]) * run.baked.DX, float64(rep.Grid[1]) * run.baked.DX, float64(rep.Grid[2]) * run.baked.DX}
		kiln := overBackground(run.frames[len(run.frames)-1], bg)
		w, h := kiln.Bounds().Dx(), kiln.Bounds().Dy()
		light := run.opts.Look.Light
		l := math3d.Vec3{X: float32(-light[0]), Y: float32(-light[1]), Z: float32(-light[2])}.Norm()
		live, ok := sd.RuntimeVolume(nil, render3d.LightRig{Directional: []render3d.DirectionalLight{{Direction: l, Color: math3d.Vec3{X: 1, Y: 1, Z: 1}, Intensity: 1}}})
		if !ok {
			t.Fatal("no smoke domain volume")
		}
		fv, ok := built.FogVolumes[0].RuntimeVolume()
		if !ok {
			t.Fatal("no fog volume")
		}
		panels := []*image.RGBA{kiln, renderFront(live, size, w, h, light, bg), renderFront(fv, size, w, h, light, bg)}
		const gap = 4
		sheet := image.NewRGBA(image.Rect(0, 0, (w*scale+gap)*len(panels)-gap, h*scale))
		for i, p := range panels {
			for y := range h * scale {
				for x := range w * scale {
					sheet.Set(i*(w*scale+gap)+x, y, p.At(x/scale, y/scale))
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, sheet); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, flow+".png"), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		data, _ := sceneformat.Encode(doc)
		if err := os.WriteFile(filepath.Join(dir, flow+".scene.yaml"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: mass ratio %g after %d runs, densities %v, fire intensity %g, fog %s error %g (%+v)", flow, rep.MassRatio, rep.CalibrationRuns, rep.Densities, rep.FireIntensity, rep.Fog.Shape, rep.Fog.Error, rep.Fog.ShapeErrors)
	}
}
