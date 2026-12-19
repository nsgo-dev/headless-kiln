package renderpasses

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DrawLookdevBalls composites Blender/Marmoset-style lookdev calibration spheres
// (chrome mirror sphere and 18% middle-grey matte sphere) and a compact Color Checker strip
// into the bottom-right corner of dst (*image.RGBA or *image.RGBA64).
// Shading is evaluated deterministically in pure Go against b.SceneLights() and b.Environment.
func DrawLookdevBalls(dst image.Image, b *scenemodel.Built, cam *scene3d.Camera, opts renderlookdev.LookdevBallsOptions) {
	if dst == nil {
		return
	}
	bounds := dst.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	layout := renderlookdev.ComputeLookdevBallsLayout(w, h)
	if !layout.Valid {
		return
	}

	// Derive world-space camera basis for orthographic ray-sphere projection.
	camRight := math3d.Vec3{X: 1}
	camUp := math3d.Vec3{Y: 1}
	viewDir := math3d.Vec3{Z: 1} // surface -> camera
	if cam != nil {
		if r := cam.Right(); r.LenSq() > 1e-12 {
			camRight = r.Norm()
		}
		if u := cam.Up(); u.LenSq() > 1e-12 {
			camUp = u.Norm()
		}
		if f := cam.Forward(); f.LenSq() > 1e-12 {
			viewDir = f.Norm().Scale(-1)
		}
	}

	var probePos math3d.Vec3
	var env scenemodel.Environment
	var lights []aovLight
	var ambient math3d.Vec3
	if b != nil {
		if wb, ok := b.WorldBounds(); ok {
			probePos = wb.Center()
		}
		env = b.Environment
		lights = collectAOVLights(b)
		rig, _ := b.SceneLights()
		if rig.Ambient.Intensity > 0 {
			ambient = rig.Ambient.Color.Scale(rig.Ambient.Intensity)
		}
	}

	toneOpts := env.ToneMap
	if opts.ToneMap != nil {
		toneOpts = *opts.ToneMap
	}

	hasSH := renderlookdev.LookdevHasNonZeroSH(env.IBLIrradiance)

	// Draw subtle translucent dark backing panel with a crisp 1px border.
	pr := layout.PanelRect
	bgCol := color.RGBA{R: 14, G: 16, B: 20, A: 148}
	borderCol := color.RGBA{R: 255, G: 255, B: 255, A: 42}
	for y := pr.Min.Y; y < pr.Max.Y; y++ {
		for x := pr.Min.X; x < pr.Max.X; x++ {
			col := bgCol
			if x == pr.Min.X || x == pr.Max.X-1 || y == pr.Min.Y || y == pr.Max.Y-1 {
				col = borderCol
			}
			renderlookdev.BlendOverlayPixel(dst, bounds.Min.X+x, bounds.Min.Y+y, col)
		}
	}

	// Render Chrome sphere (left): metallic=1.0, roughness=0.05, albedo=(1,1,1).
	drawLookdevSphere(
		dst, bounds,
		layout.ChromeCX, layout.ChromeCY, layout.Radius,
		camRight, camUp, viewDir, probePos,
		math3d.Vec3{X: 1, Y: 1, Z: 1}, 1.0, 0.05,
		lights, ambient, env, hasSH, toneOpts, opts.FalseColor, opts.Look,
	)

	// Render 18% Middle-Grey Matte sphere (right): albedo=0.18, roughness=0.85, metallic=0.0.
	drawLookdevSphere(
		dst, bounds,
		layout.MatteCX, layout.MatteCY, layout.Radius,
		camRight, camUp, viewDir, probePos,
		math3d.Vec3{X: 0.18, Y: 0.18, Z: 0.18}, 0.0, 0.85,
		lights, ambient, env, hasSH, toneOpts, opts.FalseColor, opts.Look,
	)

	// Render compact Color Checker strip (Red, Green, Blue, Cyan, Magenta, Yellow + 18% Grey).
	sr := layout.StripRect
	stripW := sr.Dx()
	stripH := sr.Dy()
	if stripW >= len(renderlookdev.LookdevCheckerChips) && stripH >= 2 {
		nChips := len(renderlookdev.LookdevCheckerChips)
		for ci, linCol := range renderlookdev.LookdevCheckerChips {
			x0 := sr.Min.X + ci*stripW/nChips
			x1 := sr.Min.X + (ci+1)*stripW/nChips
			if ci > 0 && x1-x0 > 2 {
				x0++ // 1px dark separator between chips
			}
			disp := toneMapLookdev(linCol, toneOpts, opts.FalseColor, opts.Look)
			c := color.RGBA{
				R: renderlookdev.ClampByte(float64(disp.X) * 255),
				G: renderlookdev.ClampByte(float64(disp.Y) * 255),
				B: renderlookdev.ClampByte(float64(disp.Z) * 255),
				A: 255,
			}
			for y := sr.Min.Y; y < sr.Max.Y; y++ {
				for x := x0; x < x1; x++ {
					renderlookdev.PutOverlayPixel(dst, bounds.Min.X+x, bounds.Min.Y+y, c)
				}
			}
		}
	}
}

func drawLookdevSphere(
	dst image.Image,
	bounds image.Rectangle,
	cx, cy float64,
	radius int,
	camRight, camUp, V, probePos math3d.Vec3,
	albedo math3d.Vec3,
	metallic, roughness float32,
	lights []aovLight,
	ambient math3d.Vec3,
	env scenemodel.Environment,
	hasSH bool,
	toneOpts render3d.ToneMapOptions,
	falseColor bool,
	look string,
) {
	w, h := bounds.Dx(), bounds.Dy()
	rf := float64(radius)
	minX := max(0, int(math.Floor(cx-rf-1)))
	maxX := min(w-1, int(math.Ceil(cx+rf+1)))
	minY := max(0, int(math.Floor(cy-rf-1)))
	maxY := min(h-1, int(math.Ceil(cy+rf+1)))

	const pi = float32(math.Pi)
	const invPi = float32(1.0 / math.Pi)

	rough := clamp01(roughness)
	if rough < 0.04 {
		rough = 0.04
	}
	metal := clamp01(metallic)
	f0 := math3d.Vec3{
		X: 0.04*(1-metal) + albedo.X*metal,
		Y: 0.04*(1-metal) + albedo.Y*metal,
		Z: 0.04*(1-metal) + albedo.Z*metal,
	}
	alpha := rough * rough
	a2 := alpha * alpha
	k := (rough + 1) * (rough + 1) / 8.0

	for y := minY; y <= maxY; y++ {
		ny := -(float64(y) - cy) / rf
		for x := minX; x <= maxX; x++ {
			nx := (float64(x) - cx) / rf
			d2 := nx*nx + ny*ny
			d := math.Sqrt(d2)
			cov := (1.0-d)*rf + 0.5
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}

			snx, sny := nx, ny
			if d > 1.0 && d > 1e-9 {
				snx /= d
				sny /= d
			}
			nz2 := 1.0 - snx*snx - sny*sny
			if nz2 < 0 {
				nz2 = 0
			}
			nz := math.Sqrt(nz2)

			N := camRight.Scale(float32(snx)).Add(camUp.Scale(float32(sny))).Add(V.Scale(float32(nz)))
			if N.LenSq() > 1e-12 {
				N = N.Norm()
			} else {
				N = V
			}

			ndotv := N.Dot(V)
			if ndotv < 1e-4 {
				ndotv = 1e-4
			}
			gV := ndotv / (ndotv*(1-k) + k)

			// Direct lights (diffuse + GGX specular).
			var acc math3d.Vec3
			for _, l := range lights {
				L, rad, ok := evalAOVLight(l, probePos)
				if !ok {
					continue
				}
				ndotl := N.Dot(L)
				if ndotl <= 0 {
					continue
				}
				H := V.Add(L)
				if H.LenSq() < 1e-12 {
					continue
				}
				H = H.Norm()
				ndoth := max(float32(0), N.Dot(H))
				vdoth := max(float32(0), V.Dot(H))

				dDenom := ndoth*ndoth*(a2-1) + 1
				D := a2 / (pi * dDenom * dDenom)
				gL := ndotl / (ndotl*(1-k) + k)
				G := gV * gL

				om := 1 - vdoth
				om2 := om * om
				om5 := om2 * om2 * om
				fR := f0.X + (1-f0.X)*om5
				fG := f0.Y + (1-f0.Y)*om5
				fB := f0.Z + (1-f0.Z)*om5

				denom := max(float32(1e-5), 4*ndotv*ndotl)
				specScale := (D * G / denom) * ndotl

				kdR := (1 - fR) * (1 - metal)
				kdG := (1 - fG) * (1 - metal)
				kdB := (1 - fB) * (1 - metal)

				acc.X += (kdR*albedo.X*invPi*ndotl + fR*specScale) * rad.X
				acc.Y += (kdG*albedo.Y*invPi*ndotl + fG*specScale) * rad.Y
				acc.Z += (kdB*albedo.Z*invPi*ndotl + fB*specScale) * rad.Z
			}

			// Environment / IBL / ambient contribution.
			omV := 1 - ndotv
			omV2 := omV * omV
			omV5 := omV2 * omV2 * omV
			maxRough := 1 - rough
			fEnvR := f0.X + (max(maxRough, f0.X)-f0.X)*omV5
			fEnvG := f0.Y + (max(maxRough, f0.Y)-f0.Y)*omV5
			fEnvB := f0.Z + (max(maxRough, f0.Z)-f0.Z)*omV5

			// Specular IBL reflection along R = reflect(-V, N) = 2*(N·V)*N - V.
			R := N.Scale(2 * ndotv).Sub(V)
			if R.LenSq() > 1e-12 {
				R = R.Norm()
			}
			envSpec := sampleLookdevEnv(env, R, rough, ambient)
			acc.X += fEnvR * envSpec.X
			acc.Y += fEnvG * envSpec.Y
			acc.Z += fEnvB * envSpec.Z

			// Diffuse IBL + ambient fill (only for non-metals).
			if metal < 1 {
				diffEnv := ambient
				if env.IBLIntensity > 0 && hasSH {
					ir := env.IBLIrradiance.Evaluate(N)
					s := env.IBLIntensity * invPi
					diffEnv.X += max(float32(0), ir[0]) * s
					diffEnv.Y += max(float32(0), ir[1]) * s
					diffEnv.Z += max(float32(0), ir[2]) * s
				} else if env.SkyCubemap != nil {
					skyN := sampleLookdevEnv(env, N, 1.0, math3d.Vec3{})
					diffEnv = diffEnv.Add(skyN.Scale(0.35))
				}
				kdR := (1 - fEnvR) * (1 - metal)
				kdG := (1 - fEnvG) * (1 - metal)
				kdB := (1 - fEnvB) * (1 - metal)
				acc.X += kdR * albedo.X * diffEnv.X
				acc.Y += kdG * albedo.Y * diffEnv.Y
				acc.Z += kdB * albedo.Z * diffEnv.Z
			}

			disp := toneMapLookdev(acc, toneOpts, falseColor, look)
			col := color.RGBA{
				R: renderlookdev.ClampByte(float64(disp.X) * 255),
				G: renderlookdev.ClampByte(float64(disp.Y) * 255),
				B: renderlookdev.ClampByte(float64(disp.Z) * 255),
				A: renderlookdev.ClampByte(cov * 255),
			}
			renderlookdev.BlendOverlayPixel(dst, bounds.Min.X+x, bounds.Min.Y+y, col)
		}
	}
}

func sampleLookdevEnv(env scenemodel.Environment, dir math3d.Vec3, roughness float32, fallbackAmbient math3d.Vec3) math3d.Vec3 {
	scale := env.IBLIntensity
	if scale <= 0 {
		scale = 1
	}
	if env.IBLPrefilter != nil && roughness > 0.04 {
		lod := roughness * float32(max(0, env.IBLPrefilter.MipLevels()-1))
		s := env.IBLPrefilter.SampleLOD(dir, lod)
		return math3d.Vec3{X: max(float32(0), s[0]) * scale, Y: max(float32(0), s[1]) * scale, Z: max(float32(0), s[2]) * scale}
	}
	if env.SkyCubemap != nil {
		lod := roughness * float32(max(0, env.SkyCubemap.MipLevels()-1))
		s := env.SkyCubemap.SampleLOD(dir, lod)
		return math3d.Vec3{X: max(float32(0), s[0]) * scale, Y: max(float32(0), s[1]) * scale, Z: max(float32(0), s[2]) * scale}
	}
	if env.SkyColor.LenSq() > 0 {
		return env.SkyColor
	}
	if fallbackAmbient.LenSq() > 0 {
		return fallbackAmbient
	}
	// Subtle procedural studio horizon gradient so chrome spheres stay readable in scenes without a sky.
	t := clamp01(dir.Y*0.5 + 0.5)
	ground := math3d.Vec3{X: 0.06, Y: 0.065, Z: 0.075}
	sky := math3d.Vec3{X: 0.22, Y: 0.25, Z: 0.30}
	return math3d.Vec3{
		X: ground.X + (sky.X-ground.X)*t,
		Y: ground.Y + (sky.Y-ground.Y)*t,
		Z: ground.Z + (sky.Z-ground.Z)*t,
	}
}

func toneMapLookdev(lin math3d.Vec3, tone render3d.ToneMapOptions, falseColor bool, look string) math3d.Vec3 {
	if falseColor {
		return rendercore.ApplyFalseColor(lin, tone.Exposure)
	}
	tm := render3d.ApplyToneMap(lin, tone)
	r, g, b := rendercore.ApplyLookRGB(float64(clamp01(tm.X)), float64(clamp01(tm.Y)), float64(clamp01(tm.Z)), look)
	return math3d.Vec3{X: clamp01(float32(r)), Y: clamp01(float32(g)), Z: clamp01(float32(b))}
}
