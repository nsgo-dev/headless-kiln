package animbvh

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

// ParseNLAInfluence parses influence keys written as ParseEnvelope's "time:value,time:value,..." (";" also separates keys) with values in [0, 1].
func ParseNLAInfluence(spec string) ([]animcore.NLAInfluenceKey, error) {
	pts, err := ParseEnvelope(strings.ReplaceAll(spec, ";", ","))
	if err != nil {
		return nil, err
	}
	keys := make([]animcore.NLAInfluenceKey, len(pts))
	for i, p := range pts {
		if p.Weight < 0 || p.Weight > 1 {
			return nil, fmt.Errorf("influence key %g:%g: value must be in [0, 1]", p.Time, p.Weight)
		}
		keys[i] = animcore.NLAInfluenceKey{Time: p.Time, Value: p.Weight}
	}
	return keys, nil
}
