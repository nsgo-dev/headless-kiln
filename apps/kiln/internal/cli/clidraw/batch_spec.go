package clidraw

import (
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
)

func batchFormat() (*formspec.Format, error) {
	return authoruv.BatchFormat()
}
