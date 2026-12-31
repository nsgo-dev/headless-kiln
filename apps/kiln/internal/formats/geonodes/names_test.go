package geonodes

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/geonodes/graphform"
)

// The described format has the names the compiler reads.
func TestFormNames(t *testing.T) {
	var reads, in []string
	for _, n := range implicitNames {
		reads = append(reads, n.name)
	}
	for _, d := range domains {
		in = append(in, d.String())
	}
	if !slices.Equal(graphform.Types, kindNames()) || !slices.Equal(graphform.Reads, reads) || !slices.Equal(graphform.Domains, in) {
		t.Errorf("types %v, reads %v and domains %v", kindNames(), reads, in)
	}
}
