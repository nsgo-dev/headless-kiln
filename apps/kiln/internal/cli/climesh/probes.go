package climesh

import (
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
)

type ProbesResult struct {
	clicore.JSONResult
	Input     string                      `json:"input"`
	Output    string                      `json:"output,omitempty"`
	DebugGLB  string                      `json:"debugGlb,omitempty"`
	SkyPreset string                      `json:"skyPreset,omitempty"`
	Probes    int                         `json:"probes"`
	Grid      [3]int                      `json:"grid"`
	Spacing   float64                     `json:"spacing"`
	Samples   int                         `json:"samples"`
	Bounces   int                         `json:"bounces"`
	Stats     scenepyramid.ProbeGridStats `json:"stats"`
	ProbeGrid *scenepyramid.ProbeGridData `json:"probeGrid,omitempty"`
	// Reflection is the -reflection placement that ran: rooms or cells.
	Reflection       string                 `json:"reflection,omitempty"`
	ReflectionProbes []BakedReflectionProbe `json:"reflectionProbes,omitempty"`
	// LightProbeData is the baked light probe YAML written for the scene's lightProbeGrid.
	LightProbeData string `json:"lightProbeData,omitempty"`
	// Scene is the scene file -write-scene rewrote.
	Scene string `json:"scene,omitempty"`
}

type BakedReflectionProbe struct {
	scenelighting.ReflectionProbePlacement
	// File is the baked cubemap written for the probe.
	File string `json:"file"`
	Size int    `json:"size"`
}

func ParseProbeGrid3Flag(flagName, raw string) ([3]int, error) {
	parts := strings.Split(raw, ",")
	if len(parts) != 3 {
		return [3]int{}, clicore.Usagef("%s expects nx,ny,nz (3 positive integers), got %q", flagName, raw)
	}
	var out [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 {
			return [3]int{}, clicore.Usagef("%s expects positive integers, got %q", flagName, raw)
		}
		out[i] = n
	}
	return out, nil
}

// makeEquirectSkySampler bilinearly samples a linear HDR equirectangular skybox matching
// render.GenerateNishitaSky's parameterization: u = 0.5 + atan2(z,x)/(2*pi), v = acos(y)/pi.
func MakeEquirectSkySampler(env *renderpasses.LinearImage) func([3]float64) [3]float64 {
	if env == nil || env.Width <= 0 || env.Height <= 0 {
		return nil
	}
	w, h := env.Width, env.Height
	return func(dir [3]float64) [3]float64 {
		dy := max(-1.0, min(1.0, dir[1]))
		phi := math.Atan2(dir[2], dir[0])
		u := 0.5 + phi/(2.0*math.Pi)
		v := math.Acos(dy) / math.Pi

		fx := u*float64(w) - 0.5
		fy := v*float64(h) - 0.5

		x0 := int(math.Floor(fx))
		tx := fx - float64(x0)
		x0 = ((x0 % w) + w) % w
		x1 := (x0 + 1) % w

		y0 := int(math.Floor(fy))
		ty := fy - float64(y0)
		if y0 < 0 {
			y0 = 0
			ty = 0
		} else if y0 >= h-1 {
			y0 = h - 1
			ty = 0
		}
		y1 := min(y0+1, h-1)

		i00 := (y0*w + x0) * 4
		i10 := (y0*w + x1) * 4
		i01 := (y1*w + x0) * 4
		i11 := (y1*w + x1) * 4

		w00 := (1.0 - tx) * (1.0 - ty)
		w10 := tx * (1.0 - ty)
		w01 := (1.0 - tx) * ty
		w11 := tx * ty

		return [3]float64{
			max(0.0, float64(env.Pix[i00+0])*w00+float64(env.Pix[i10+0])*w10+float64(env.Pix[i01+0])*w01+float64(env.Pix[i11+0])*w11),
			max(0.0, float64(env.Pix[i00+1])*w00+float64(env.Pix[i10+1])*w10+float64(env.Pix[i01+1])*w01+float64(env.Pix[i11+1])*w11),
			max(0.0, float64(env.Pix[i00+2])*w00+float64(env.Pix[i10+2])*w10+float64(env.Pix[i01+2])*w01+float64(env.Pix[i11+2])*w11),
		}
	}
}
