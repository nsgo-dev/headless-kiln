// Package skills holds the agent skills Kiln ships, embedded so that the kiln command, through kiln skill, and programs that embed it, through kilncli.Skill, hand agents the copy that matches their commands.
package skills

import (
	"embed"
	"io/fs"
)

//go:embed kiln
var files embed.FS

// Kiln returns the kiln skill's directory, SKILL.md at its root, as an agent's skills directory holds it.
func Kiln() fs.FS {
	sub, err := fs.Sub(files, "kiln")
	if err != nil {
		panic(err) // the embedded directory is fixed at build time
	}
	return sub
}
