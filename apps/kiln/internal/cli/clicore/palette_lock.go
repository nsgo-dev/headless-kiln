package clicore

import (
	"context"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// paletteLock returns the findings of holding the *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file at path to the palette its palette key names: a palette-color error for each colour it writes that the palette lacks, or a schema error when the palette cannot be read. kiln cad, kiln sculpt and kiln assemble build nothing past them, as kiln check fails on them.
func PaletteLock(path string) ([]diag.Diagnostic, error) {
	return authorglb.PaletteFindings(context.Background(), path, "")
}
