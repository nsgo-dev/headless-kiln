package clikit

import (
	"flag"
	"io"
	"regexp"
	"slices"
	"strings"
)

// Variant is a generator merged into another one, which runs it for the values Values of its -style or -type. Its flags are the other generator's by name, each with the default and range it had, so the values draw what the merged generator drew.
type Variant struct {
	// Command is the merged generator, which no catalog lists.
	Command *Command
	// Values are the values that run it, as its own flag takes them.
	Values []string
	// Usage replaces what TakeVariants adds to the usage of a flag, by the flag's name, where the merged generator's range does not say how the flag differs.
	Usage map[string]string
}

// TakeVariants gives the generator whose flags fs has the values of merged generators for its flag pick, such as style: it adds the flags only they have to fs and says in the usage of the others where their range or default differs. Call it after every flag of the generator's own is defined. What it returns runs the variant that pick names; ran is false, with no error, when pick has a value of the generator's own and no flag only a variant has is set.
func TakeVariants(streams *IO, fs *flag.FlagSet, pick string, variants ...Variant) func(args []string) (ran bool, err error) {
	type part struct {
		Variant
		fs  *flag.FlagSet
		run func(args []string) error
	}
	own := map[string]bool{}
	fs.VisitAll(func(f *flag.Flag) { own[f.Name] = true })
	parts := make([]part, len(variants))
	var values []string
	// notes are what the usage of each flag adds for the values of the variants, values with the same note together.
	notes := map[string][]variantNote{}
	note := func(name, text string, values []string) {
		for i, n := range notes[name] {
			if n.text == text {
				notes[name][i].values = append(slices.Clone(n.values), values...)
				return
			}
		}
		notes[name] = append(notes[name], variantNote{values, text})
	}
	for i, v := range variants {
		inner := flag.NewFlagSet(pick, flag.ContinueOnError)
		inner.SetOutput(io.Discard)
		parts[i] = part{v, inner, v.Command.Define(streams, inner)}
		values = append(values, v.Values...)
		inner.VisitAll(func(f *flag.Flag) {
			ours := fs.Lookup(f.Name)
			switch usage, ok := v.Usage[f.Name]; {
			case f.Name == pick:
			case ours == nil:
				fs.Var(f.Value, f.Name, f.Usage)
				note(f.Name, ", "+f.Usage, v.Values)
			case ok:
				note(f.Name, ", "+usage, v.Values)
			case f.Name != "o":
				def := ours.DefValue
				if width := fs.Lookup("width"); f.Name == "size" && def == "" && f.DefValue != "" && width != nil {
					def = width.DefValue
				}
				if d := usageDifference(ours.Usage, def, f); d != "" {
					note(f.Name, " "+d, v.Values)
				} else if !own[f.Name] {
					note(f.Name, notes[f.Name][0].text, v.Values)
				}
			}
		})
	}
	fs.Lookup(pick).Usage += ", or " + orList(values)
	for name, list := range notes {
		var usage []string
		if own[name] {
			usage = append(usage, fs.Lookup(name).Usage)
		}
		for _, n := range list {
			usage = append(usage, "with -"+pick+" "+orList(n.values)+n.text)
		}
		fs.Lookup(name).Usage = strings.Join(usage, "; ")
	}
	return func(args []string) (bool, error) {
		value := strings.ToLower(strings.TrimSpace(fs.Lookup(pick).Value.String()))
		i := slices.IndexFunc(parts, func(p part) bool { return slices.Contains(p.Values, value) })
		var err error
		fs.Visit(func(f *flag.Flag) {
			switch {
			case err != nil:
			case i < 0 && !own[f.Name]:
				var values []string
				for _, p := range parts {
					if p.fs.Lookup(f.Name) != nil {
						values = append(values, p.Values...)
					}
				}
				err = Usagef("-%s applies to -%s %s only", f.Name, pick, orList(values))
			case i >= 0 && parts[i].fs.Lookup(f.Name) == nil:
				err = Usagef("-%s does not apply to -%s %s", f.Name, pick, value)
			case i >= 0:
				if e := parts[i].fs.Set(f.Name, f.Value.String()); e != nil {
					err = Usagef("-%s: %v", f.Name, e)
				}
			}
		})
		if err != nil || i < 0 {
			return err != nil, err
		}
		if err := checkTextureOuts(parts[i].Command, parts[i].fs); err != nil {
			return true, err
		}
		return true, parts[i].run(args)
	}
}

// variantNote is what the usage of a flag adds for some values of variants.
type variantNote struct {
	values []string
	text   string
}

// VariantValues are the values of -style or -type of a generator that has variants: its own, then theirs.
func VariantValues(own []string, variants ...Variant) []string {
	all := slices.Clone(own)
	for _, v := range variants {
		all = append(all, v.Values...)
	}
	return all
}

var (
	usageParens = regexp.MustCompile(`\(([^()]*)\)`)
	usageRange  = regexp.MustCompile(`\d+(?:\.\d+)?\.\.\d+(?:\.\d+)?`)
	usageHex    = regexp.MustCompile(`#RGB\b|#RRGGBB\b`)
)

// usageValues is what a flag takes by its usage: the range or list in its last parentheses, a range outside them, or the forms of a hex color.
func usageValues(usage string) string {
	usage = strings.ReplaceAll(usage, "`", "")
	if all := usageParens.FindAllStringSubmatch(usage, -1); len(all) > 0 {
		values, _, _ := strings.Cut(all[len(all)-1][1], ";")
		return values
	}
	if r := usageRange.FindString(usage); r != "" {
		return r
	}
	return strings.Join(usageHex.FindAllString(usage, -1), " or ")
}

// usageDifference says how the values and the default of theirs differ from those of a flag of the same name with this usage and default, or "" when they do not.
func usageDifference(usage, def string, theirs *flag.Flag) string {
	var parts []string
	if v := usageValues(theirs.Usage); v != "" && v != usageValues(usage) {
		parts = append(parts, v)
	}
	if theirs.DefValue != def {
		if theirs.DefValue == "" {
			parts = append(parts, "none by default")
		} else {
			parts = append(parts, "default "+theirs.DefValue)
		}
	}
	return strings.Join(parts, ", ")
}
