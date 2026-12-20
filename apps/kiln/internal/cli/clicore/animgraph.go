package clicore

import (
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
)

type AnimgraphResult struct {
	JSONResult
	Inputs      []string `json:"inputs"`
	Output      string   `json:"output,omitempty"`
	MermaidFile string   `json:"mermaidFile,omitempty"`
	Strict      bool     `json:"strict,omitempty"`
	// NSGo is the NSGo Game graph -format nsgo wrote, or would have written but for its errors.
	NSGo *animrootmotion.NSGoAnimGraph `json:"nsgo,omitempty"`
	*animrootmotion.AnimGraphDocument
}

// graphSettings is the repeatable -set flag of kiln clip graph.
type GraphSettings []animclipedit.GraphSetting

func (s *GraphSettings) String() string {
	var parts []string
	for _, v := range *s {
		parts = append(parts, v.Name)
	}
	return strings.Join(parts, ",")
}

func (s *GraphSettings) Set(v string) error {
	set, err := animclipedit.ParseGraphSetting(v)
	if err != nil {
		return err
	}
	*s = append(*s, set)
	return nil
}
