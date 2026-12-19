package clispatial

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
)

func init() {
	ClipFlags[clibakemaps.ClipImportSettings] = []string{"engine", "ikrig-target"}
}
