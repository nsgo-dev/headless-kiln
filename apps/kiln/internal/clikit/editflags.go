package clikit

import (
	"flag"
	"slices"
	"strings"
)

// NeedEdit is a usage error when none of the flags names was given. A command whose defaults leave its input as it is calls it, so that a forgotten flag does not write a copy that passes for the edit.
func NeedEdit(fs *flag.FlagSet, names ...string) error {
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || slices.Contains(names, f.Name) })
	if given {
		return nil
	}
	if len(names) == 1 {
		return Usagef("nothing to change: pass -%s", names[0])
	}
	return Usagef("nothing to change: pass at least one of -%s", strings.Join(names, ", -"))
}

// OnlyWith is a usage error when one of the flags names was given although when, the option it needs such as "-mode colorize", is not on.
func OnlyWith(fs *flag.FlagSet, on bool, when string, names ...string) error {
	if on {
		return nil
	}
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err == nil && slices.Contains(names, f.Name) {
			err = Usagef("-%s needs %s", f.Name, when)
		}
	})
	return err
}
