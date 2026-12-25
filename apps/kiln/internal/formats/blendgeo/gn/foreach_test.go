package gn

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestForeachTotal checks that the geometry a For Each zone makes is limited over all its elements, not only for each.
func TestForeachTotal(t *testing.T) {
	pc := &PointCloud{}
	pc.Set(&Attribute{Name: "position", Domain: Point, DataType: DFloat3, Data: NewArray(TVector, 2)})
	g := &Geometry{Points: pc}
	n, err := checkGenerated(blend.MaxElements-2, g)
	if n != blend.MaxElements || err != nil {
		t.Errorf("up to the limit: %d, %v", n, err)
	}
	if _, err := checkGenerated(n, g); err == nil {
		t.Error("beyond the limit: no error")
	}
}
