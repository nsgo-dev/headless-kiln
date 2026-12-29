package clispatial

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/ground"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
)

// AreaMap is the -area-map flag of the commands that look for floor without giving it areas.
type AreaMap struct{ pairs string }

// Define declares -area-map on fs.
func (m *AreaMap) Define(fs *flag.FlagSet) {
	fs.StringVar(&m.pairs, "area-map", "", fmt.Sprintf("glob=area `pairs` separated by commas, matched against material names ignoring case, as kiln navmesh -area-map reads them: 'Lava*=walk' makes a liquid floor after all, 'Hedge*=unwalkable' leaves a surface out; any area but unwalkable is floor. By default water, lava, magma and acid, by the material's name or kiln surfacetype tag, are no floor, nor is what lies over %g m under water or at all under the others", ground.WadeDepth))
}

// Rules parses the flag.
func (m *AreaMap) Rules() ([]navarea.MapRule, error) {
	if m.pairs == "" {
		return nil, nil
	}
	rules, err := navarea.ParseMap(m.pairs)
	if err != nil {
		return nil, clicore.Usagef("-area-map: %v", err)
	}
	return rules, nil
}

// LiquidDiagnostics reports the liquids a command took for no floor in the level file.
func LiquidDiagnostics(file string, liquids []navarea.Liquid) []diag.Diagnostic {
	if len(liquids) == 0 {
		return nil
	}
	names := make([]string, len(liquids))
	for i, l := range liquids {
		names[i] = fmt.Sprintf("%s (%s, %.1f m^2)", l.Material, l.Surface, l.Area)
	}
	return []diag.Diagnostic{{Severity: diag.Info, Code: diag.CodeLiquidNoFloor, Stage: diag.StageInspect, File: file,
		Message: "left liquids and what lies too deep under them out of the floor: " + strings.Join(names, ", "),
		Fix:     fmt.Sprintf("to walk on one after all, give its material an area, as in -area-map '%s=walk'", liquids[0].Material)}}
}
