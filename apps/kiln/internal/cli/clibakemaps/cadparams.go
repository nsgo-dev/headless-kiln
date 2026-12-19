package clibakemaps

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

// requireModelVars returns a usage error when -param is set for path, which is not a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, or -seed for one that is not a *.sculpt.yaml or *.assembly.yaml file.
func RequireModelVars(v clicore.ModelVars, path string) error {
	if len(v.Params) > 0 && !clicore.IsCADFile(path) && !IsSculptFile(path) && !clicore.IsAssemblyFile(path) {
		return clicore.Usagef("-param sets the params of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, and %s is not one", path)
	}
	if v.Seed.InternalSet && !IsSculptFile(path) && !clicore.IsAssemblyFile(path) {
		return clicore.Usagef("-seed sets the seed of a *.sculpt.yaml or *.assembly.yaml file, and %s is not one", path)
	}
	return nil
}
