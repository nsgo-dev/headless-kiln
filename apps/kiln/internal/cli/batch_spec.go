package cli

import (
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
)

func batchFormat() (*formspec.Format, error) {
	return author.BatchFormat()
}
