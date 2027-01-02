package furcoat

import (
	"os"
	"strconv"
)

func tryNum(name string, d float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil {
		return v
	}
	return d
}

var (
	tryJitter = tryNum("KT_JITTER", 0)
	tryFins   = tryNum("KT_FINS", 0)
	trySpan   = tryNum("KT_SPAN", 1)
	tryShells = tryNum("KT_SHELLS", 0)
)

func (c *coarse) fins(k, shells int) []uint32 {
	if tryFins == 0 {
		return nil
	}
	n, span := uint32(len(c.pos)), int(trySpan)
	var out []uint32
	for t := 0; t < len(c.idx); t += 3 {
		for e := range 3 {
			i, j := c.idx[t+e], c.idx[t+(e+1)%3]
			if i > j {
				continue
			}
			r := mix(uint64(i)*1000003 ^ uint64(j))
			if unitFloat(r) >= tryFins || (int(r%uint64(span))+k)%span != 0 {
				continue
			}
			from := k - span
			if from < 1 {
				continue
			}
			a, b := uint32(k-1)*n, uint32(from-1)*n
			out = append(out, a+i, a+j, b+i, a+j, b+j, b+i, a+j, a+i, b+i, a+j, b+i, b+j)
		}
	}
	return out
}
