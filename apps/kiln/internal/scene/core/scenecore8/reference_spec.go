package scenecore8

import (
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
)

// ReferenceFormat returns the description of the *.reference.yaml format, read from the Go types ParseReference decodes.
func ReferenceFormat() (*formspec.Format, error) { return scenecore7.InternalReferenceFormat() }
