package clidraw

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

func batchFormat() (*formspec.Format, error) {
	return authoruv.BatchFormat()
}
