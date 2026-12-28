package clitexpack

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

// defineTerrainNoiseFlags registers the noise basis, warp, terrace and falloff overrides shared by terrain and terraintile. The returned function reads them after parsing; flags left unset keep the preset's own choice.
func defineTerrainNoiseFlags(fs *flag.FlagSet) func() (sceneterraingen.TerrainNoiseControls, error) {
	var c sceneterraingen.TerrainNoiseControls
	var basis, falloff string
	fs.StringVar(&basis, "noise", "", fmt.Sprintf("noise `basis` replacing the preset's primary noise: %s", strings.Join(sceneterraingen.TerrainNoiseBases(), ", ")))
	fs.Float64Var(&c.Warp, "warp", 0, fmt.Sprintf("domain warp `amount` (0-%g) replacing the preset's (mountains 0.32, hills 0.2, others 0)", sceneterraingen.MaxTerrainWarp))
	fs.IntVar(&c.Terraces, "terraces", 0, fmt.Sprintf("strata step count `N` (0-%d) replacing the preset's (canyon 6, terraced-valley 5, others 0)", sceneterraingen.MaxTerrainTerraces))
	fs.StringVar(&falloff, "falloff", "", fmt.Sprintf("edge falloff `shape` to base height replacing the preset's (island and round-island have a radial coast): %s", strings.Join(sceneterraingen.TerrainFalloffs(), ", ")))
	fs.Float64Var(&c.FalloffWidth, "falloff-width", sceneterraingen.DefaultTerrainFalloffWidth, "-falloff ramp width as a `fraction` (0-1] of the half-extent")
	return func() (sceneterraingen.TerrainNoiseControls, error) {
		if basis != "" {
			if err := clikit.CheckValue("noise", basis, sceneterraingen.TerrainNoiseBases()...); err != nil {
				return c, err
			}
		}
		if falloff != "" {
			if err := clikit.CheckValue("falloff", falloff, sceneterraingen.TerrainFalloffs()...); err != nil {
				return c, err
			}
		}
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "warp":
				c.WarpSet = true
			case "terraces":
				c.TerracesSet = true
			}
		})
		c.Basis = sceneterraingen.TerrainNoiseBasis(basis)
		c.Falloff = sceneterraingen.TerrainFalloff(falloff)
		return c, nil
	}
}
