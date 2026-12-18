// Package cmds holds kiln's other commands whose names start with s. Package cli lists them in its command table through Commands; a new one whose name starts with s goes here.
package cmds

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	SanctuaryCommand,
	SawmillCommand,
	ScaffoldCommand,
	SchoolCommand,
	ScrewCommand,
	ShipCommand,
	ShipyardCommand,
	ShogunCommand,
	ShrineCommand,
	SiegeCommand,
	SignCommand,
	SkateparkCommand,
	SkiCommand,
	SkinmeshCommand,
	SkyboxCommand,
	SnapCommand,
	SolarfarmCommand,
	SpaceCommand,
	SpaceportCommand,
	SplineCommand,
	StableCommand,
	StadiumCommand,
	StairsCommand,
	StallCommand,
	StarshipCommand,
	StreetCommand,
	SubmarineCommand,
	SubwayCommand,
	SurfacetypeCommand,
	SushiCommand,
	SwampCommand,
}
