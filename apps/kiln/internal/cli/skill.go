package cli

import (
	"flag"
	"io/fs"

	"github.com/nsgo-dev/kiln-app/apps/kiln/skills"
)

// skillCommand prints the agent skill Kiln ships, so an agent that has only the kiln command can learn its workflow.
var skillCommand = &command{
	name:    "skill",
	summary: "Print the agent skill (SKILL.md) that teaches the Kiln workflow end to end: author or import, check, review, match concept pictures, bake, rig, animate, export and present",
	define:  defineSkill,
}

func defineSkill(a *app, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		if len(args) != 0 {
			return usagef("skill takes no arguments, got %d", len(args))
		}
		data, err := skillText()
		if err != nil {
			return err
		}
		_, err = a.stdout.Write(data)
		return err
	}
}

// skillText is the kiln skill's SKILL.md.
func skillText() ([]byte, error) {
	return fs.ReadFile(skills.Kiln(), "SKILL.md")
}
