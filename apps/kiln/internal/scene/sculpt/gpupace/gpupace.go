// Package gpupace sizes the dispatches of a long computation on the GPU.
package gpupace

import "time"

// A dispatch is meant to take between short and long: Windows resets a GPU that one holds for two seconds, and how long an evaluation takes varies a hundredfold with the detail layers and the GPU.
const (
	short = 100 * time.Millisecond
	long  = 400 * time.Millisecond
	// gain is the most of the time for each item of a smaller dispatch that a larger one may take for it to have paid.
	gain = 0.75
)

// Pace sizes dispatches by how long the ones before took, which counts the wait for the GPU and for a processor too. On a busy machine every dispatch, however small, waits longer than it should take, so the time alone would make them ever smaller and the waits ever more; where a larger one costs less for each item, most of the time is a wait, and the size grows all the same.
type Pace struct {
	// Size is how many items the next dispatch may take, from Least to Most.
	Size, Least, Most int
	// last is how many items the last full dispatch took and each the seconds for one of them, both 0 before the first.
	last int
	each float64
}

// Took sizes the next dispatch after one of n items took d.
func (p *Pace) Took(n int, d time.Duration) {
	if 2*n <= p.Size {
		// No full one, which says nothing of a larger one.
		if d > long {
			p.Size = max(p.Size/2, p.Least)
		}
		return
	}
	each := d.Seconds() / float64(n)
	var paid bool
	switch {
	case p.last == 0:
		paid = d <= long
	case n > p.last:
		paid = each < gain*p.each
	case n < p.last:
		paid = p.each < gain*each
	}
	size := p.Size
	switch {
	case d < short:
		size = max(size, int(float64(n)*min(4, float64(short)/float64(max(d, time.Millisecond)))))
	case paid && (d <= 2*long || n < p.last):
		size = 2 * n
	case !paid && d > long:
		size = n / 2
	}
	p.Size, p.last, p.each = max(p.Least, min(size, p.Most)), n, each
}
