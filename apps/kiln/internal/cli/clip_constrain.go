package cli

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
)

func init() {
	clipFlags[animconstraints.EditConstrain] = []string{"clip", "map", "constraints", "rule"}
}

// constraintRuleFlags collects repeatable -rule flags.
type constraintRuleFlags []string

func (r *constraintRuleFlags) String() string { return strings.Join(*r, "; ") }

func (r *constraintRuleFlags) Set(v string) error {
	*r = append(*r, v)
	return nil
}

type constrainFlags struct {
	file   string
	rules  constraintRuleFlags
	parsed []animconstraints.BoneConstraint
}

func (cf *constrainFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&cf.file, "constraints", "", "constrain: declarative YAML `file` listing bone constraints evaluated each frame")
	fs.Var(&cf.rules, "rule", "constrain: inline bone constraint `rule` (repeatable), e.g. floor:LeftFoot:0.02 or copy_rotation:Weapon:RightHand:1.0")
}

func (cf *constrainFlags) validate() error {
	if cf.file == "" && len(cf.rules) == 0 {
		return usagef("clip constrain needs -constraints <yaml> or at least one -rule")
	}
	cf.parsed = cf.parsed[:0]
	for _, raw := range cf.rules {
		c, err := animconstraints.ParseConstraintRule(raw)
		if err != nil {
			return usagef("%v", err)
		}
		cf.parsed = append(cf.parsed, c)
	}
	return nil
}

func (cf *constrainFlags) run(model *gltf.Document, src string, bm *anim3d.BoneMap, fps int, doc *clipResult) (scenecore4.GLBNodeAnimation, string, error) {
	var stack []animconstraints.BoneConstraint
	if cf.file != "" {
		data, err := os.ReadFile(cf.file)
		if err != nil {
			return scenecore4.GLBNodeAnimation{}, "", err
		}
		fromFile, err := animconstraints.ParseConstraintYAML(data)
		if err != nil {
			return scenecore4.GLBNodeAnimation{}, "", fmt.Errorf("%s: %w", cf.file, err)
		}
		stack = append(stack, fromFile...)
	}
	stack = append(stack, cf.parsed...)

	an, rep, err := animconstraints.ApplyConstraints(model, animconstraints.ConstrainOptions{
		Clip:        src,
		Constraints: stack,
		Map:         bm,
		FPS:         fps,
	})
	if err != nil {
		return scenecore4.GLBNodeAnimation{}, "", err
	}
	doc.Constrain = &rep
	summary := fmt.Sprintf("constrain of %s (%d constraints), %.4g s, %d frames", rep.Source, rep.Constraints, rep.Duration, rep.Frames)
	for _, ev := range rep.Events {
		summary += fmt.Sprintf(", %s at %.4g s", ev.Name, ev.Time)
	}
	return an, summary, nil
}
