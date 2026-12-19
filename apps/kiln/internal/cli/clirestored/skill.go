package clirestored

import (
	"flag"
	"io/fs"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/skills"
)

// skillCommand prints the agent skill Kiln ships, so an agent that has only the kiln command can learn its workflow.
var SkillCommand = &cliassemble2.Command{
	Name:    "skill",
	Summary: "Print the agent skill (SKILL.md) that teaches the Kiln workflow end to end: author or import, check, review, match concept pictures, bake, rig, animate, export and present",
	Define:  defineSkill,
}

func defineSkill(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("skill takes no arguments, got %d", len(args))
		}
		data, err := SkillText()
		if err != nil {
			return err
		}
		_, err = a.Stdout.Write(data)
		return err
	}
}

// skillText is the kiln skill's SKILL.md.
func SkillText() ([]byte, error) {
	return fs.ReadFile(skills.Kiln(), "SKILL.md")
}
