package clikit

import (
	"flag"
	"fmt"
	"strconv"
)

// OpenSwitchVar defines an -open flag that takes a number, as the generators whose -open is a fraction in [0, 1] do, on a generator that has only a closed and an open pose: 0 stores false and 1 true in p, and any other value fails, so -open 1 means the same on every generator and a bare -open is a usage error rather than a switch.
func OpenSwitchVar(fs *flag.FlagSet, p *bool, name string, value bool, usage string) {
	*p = value
	fs.Var(openSwitch{p}, name, usage)
}

type openSwitch struct{ p *bool }

func (o openSwitch) String() string {
	if o.p != nil && *o.p {
		return "1"
	}
	return "0"
}

func (o openSwitch) Set(s string) error {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("takes 0 (closed) or 1 (open)")
	}
	switch v {
	case 0:
		*o.p = false
	case 1:
		*o.p = true
	default:
		return fmt.Errorf("takes 0 (closed) or 1 (open): this generator has no partial opening")
	}
	return nil
}
