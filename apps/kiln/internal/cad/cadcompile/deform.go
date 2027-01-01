package cadcompile

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"

// wholeOf is the box around items, which a group is bent, twisted, tapered or sheared in, or nil for a single part, which is deformed by itself.
func wholeOf(items []CompiledPart) *cadcore.BBox {
	if len(items) < 2 {
		return nil
	}
	b := combinedBounds(items)
	return &b
}
