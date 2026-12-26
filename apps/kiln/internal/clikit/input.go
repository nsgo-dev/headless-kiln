package clikit

import (
	"flag"
	"strings"
)

// InputFlag is the flag that names the input file of a command which reads one file, the same as its argument.
const InputFlag = "in"

// OneInput wraps the Define of a command that reads one input file, so that every such command takes the file both ways: as its argument and as -in. A Define with an -in flag of its own reads the file from that flag, which the argument then sets, and always runs with a file and without arguments; for a Define that reads its argument, OneInput adds the flag and hands its value over as the argument. Giving the file twice is a usage error.
func OneInput[A any](define func(a A, fs *flag.FlagSet) func(args []string) error) func(a A, fs *flag.FlagSet) func(args []string) error {
	return func(a A, fs *flag.FlagSet) func(args []string) error {
		run := define(a, fs)
		reads := fs.Lookup(InputFlag) != nil
		if !reads {
			fs.String(InputFlag, "", "input `file` (the same as the argument)")
		}
		return func(args []string) error {
			in := strings.TrimSpace(fs.Lookup(InputFlag).Value.String())
			switch {
			case in != "" && len(args) > 0:
				return Usagef("give the input file once, as the argument or with -%s: got %s and -%s %s", InputFlag, args[0], InputFlag, in)
			case in != "" && !reads:
				return run([]string{in})
			case in != "" || !reads:
				return run(args)
			case len(args) == 0 || strings.TrimSpace(args[0]) == "":
				return Usagef("the input file is missing: give it as the argument or with -%s", InputFlag)
			case len(args) > 1:
				return Usagef("takes one input file, got %d arguments", len(args))
			}
			if err := fs.Set(InputFlag, args[0]); err != nil {
				return err
			}
			return run(nil)
		}
	}
}
