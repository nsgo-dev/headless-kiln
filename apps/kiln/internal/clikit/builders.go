package clikit

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Builder is one of the builders a generator picks from by the type or style it is asked for, such as the leaf-card and the solid builder of kiln gen mesh tree. It is a command of its own, so it keeps its own flags, defaults, checks and document.
type Builder struct {
	Command *Command
	// For says which of the generator's choices it builds, as the help and usage errors put it: "-build solid".
	For string
	// Flags maps a flag of the generator to the builder's own name for it, for a flag whose name another builder uses for something else.
	Flags map[string]string
	// Styles pairs each value of the generator's -style, or of -type for a generator that has no -style, that picks the builder with the builder's own name for it, in help order; only WithStyles reads it.
	Styles [][2]string
}

// flag returns the builder's own name for the generator's flag name, or "" when the builder has a flag of that name that the generator calls something else.
func (b Builder) flag(name string) string {
	if own, ok := b.Flags[name]; ok {
		return own
	}
	if b.generatorFlag(name) != name {
		return ""
	}
	return name
}

// generatorFlag returns the generator's name for the builder's flag own.
func (b Builder) generatorFlag(own string) string {
	for name, o := range b.Flags {
		if o == own {
			return name
		}
	}
	return own
}

// Builders are a generator's builders with their flags joined on the generator's flag set.
type Builders struct {
	fs       *flag.FlagSet
	builders []Builder
	sets     []*flag.FlagSet
	runs     []func([]string) error
	joined   map[string]bool
}

// JoinBuilders defines on fs every flag of builders that fs does not define already, so define the flag that picks a builder first. The help of a flag that not every builder has says which has it; a flag two builders share is described as the first describes it.
func JoinBuilders(a *IO, fs *flag.FlagSet, builders ...Builder) *Builders {
	b := &Builders{fs: fs, builders: builders, joined: map[string]bool{}}
	for _, builder := range builders {
		set := flag.NewFlagSet(fs.Name(), flag.ContinueOnError)
		set.SetOutput(io.Discard)
		b.runs = append(b.runs, builder.Command.Define(a, set))
		b.sets = append(b.sets, set)
	}
	for i, set := range b.sets {
		set.VisitAll(func(f *flag.Flag) {
			name := builders[i].generatorFlag(f.Name)
			if shared := fs.Lookup(name); shared != nil {
				if b.joined[name] {
					share(shared, f)
				}
				return
			}
			usage := f.Usage
			if owners := b.owners(name); len(owners) < len(builders) {
				usage += "; for " + strings.Join(owners, " and ")
			}
			b.joined[name] = true
			fs.Var(f.Value, name, usage)
		})
	}
	return b
}

// share keeps the text given for the generator's flag shared when the builder's flag f of that name reads it as another type, such as an -open of 0 or 1 for one builder and any fraction for the other, so that each builder reads it its own way.
func share(shared, f *flag.Flag) {
	if fmt.Sprintf("%T", shared.Value) == fmt.Sprintf("%T", f.Value) {
		return
	}
	if isSwitch(shared) != isSwitch(f) {
		panic(fmt.Sprintf("clikit: -%s is a switch for one builder and takes a value for another; rename it in Builder.Flags", shared.Name))
	}
	if _, ok := shared.Value.(*textValue); !ok {
		shared.Value = &textValue{shared.Value.String()}
	}
}

func isSwitch(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// textValue is a flag's value as given.
type textValue struct{ text string }

func (v *textValue) String() string     { return v.text }
func (v *textValue) Set(s string) error { v.text = s; return nil }

// owners returns what the builders that have the flag name build.
func (b *Builders) owners(name string) []string {
	var owners []string
	for i, set := range b.sets {
		if set.Lookup(b.builders[i].flag(name)) != nil {
			owners = append(owners, b.builders[i].For)
		}
	}
	return owners
}

// Run runs builder i with the joined flags that were given, and with own, the builder's own flags that the generator sets for it. picked is what chose the builder, such as "-style palm", for the usage error on a flag that only other builders have.
func (b *Builders) Run(i int, picked string, own map[string]string, args []string) error {
	set := b.sets[i]
	var err error
	b.fs.Visit(func(f *flag.Flag) {
		if err != nil || !b.joined[f.Name] {
			return
		}
		own := b.builders[i].flag(f.Name)
		if set.Lookup(own) == nil {
			err = Usagef("-%s is for %s, not for %s", f.Name, strings.Join(b.owners(f.Name), " and "), picked)
			return
		}
		if e := set.Set(own, f.Value.String()); e != nil {
			err = Usagef("invalid value %q for flag -%s: %v", f.Value.String(), f.Name, e)
		}
	})
	if err != nil {
		return err
	}
	for name, value := range own {
		if err := set.Set(name, value); err != nil {
			return fmt.Errorf("-%s: %w", name, err)
		}
	}
	return b.runs[i](args)
}

// SameNames pairs each of names, a merged builder's own styles, with itself for Builder.Styles. A pair of renamed gives the style of its second name the first name instead, for a style whose name the generator has already.
func SameNames(names []string, renamed ...[2]string) [][2]string {
	var pairs [][2]string
	for _, n := range names {
		pair := [2]string{n, n}
		for _, r := range renamed {
			if r[1] == n {
				pair = r
			}
		}
		pairs = append(pairs, pair)
	}
	return pairs
}

// WithStyles returns the generator c with the styles of builders beside its own, each builder a kind that was merged into c and still writes what it wrote. The styles are values of -style, or of -type when c has no -style, and builders pick theirs with the flag of the same name. The flags are c's and the builders' together; the help of a flag they share says what is different for a builder's styles, such as its default. It panics when two styles of c and builders have the same name.
func WithStyles(c *Command, builders ...Builder) *Command {
	g := *c
	g.Define = func(a *IO, fs *flag.FlagSet) func(args []string) error {
		probe := flag.NewFlagSet("", flag.ContinueOnError)
		c.Define(a, probe)
		pick := "style"
		if probe.Lookup(pick) == nil {
			pick = "type"
		}
		_, own, _ := strings.Cut(probe.Lookup(pick).Usage, ": ")
		own, _, _ = strings.Cut(own, ";") // a note may follow
		all := []Builder{{Command: c, For: "-" + pick + " " + aside.ReplaceAllString(own, "")}}
		taken := listSeparator.Split(aside.ReplaceAllString(own, ""), -1)
		var added []string
		for _, b := range builders {
			var names []string
			for _, s := range b.Styles {
				if slices.Contains(taken, s[0]) {
					panic(fmt.Sprintf("clikit: %s has two styles named %s; rename the merged one in Builder.Styles", c.Name, s[0]))
				}
				names = append(names, s[0])
				taken = append(taken, s[0])
			}
			added = append(added, names...)
			b.For = "-" + pick + " " + orList(names)
			b.Command = b.restyled(pick)
			all = append(all, b)
		}
		joined := JoinBuilders(a, fs, all...)
		for i := range builders {
			joined.describe(i+1, pick)
		}
		style := fs.Lookup(pick)
		style.Usage = strings.Replace(style.Usage, own, own+"; or "+orList(added), 1)
		return func(args []string) error {
			name := strings.ToLower(strings.TrimSpace(style.Value.String()))
			picked := slices.IndexFunc(all, func(b Builder) bool { return b.ownStyle(name) != "" })
			err := joined.Run(max(picked, 0), "-"+pick+" "+name, nil, args)
			// c's own complaint about a style it does not know lists only its own.
			if u, ok := errors.AsType[*UsageError](err); ok && picked < 0 && strings.Contains(u.Msg, pick) && strings.Contains(u.Msg, strconv.Quote(name)) {
				return Usagef("%s; or -%s %s", u.Msg, pick, orList(added))
			}
			return err
		}
	}
	return &g
}

// aside is a note in parentheses in a list of styles.
var aside = regexp.MustCompile(`\s*\([^)]*\)`)

// listSeparator stands between two styles of a list such as "a, b, or c".
var listSeparator = regexp.MustCompile(`,? or |, `)

// ownStyle returns the builder's own name for the generator's style name, or "" for a style the builder does not make.
func (b Builder) ownStyle(name string) string {
	for _, s := range b.Styles {
		if s[0] == name {
			return s[1]
		}
	}
	return ""
}

// restyled returns the builder's command with the generator's names for its styles, in the flag pick it takes and in its report.
func (b Builder) restyled(pick string) *Command {
	c := *b.Command
	c.Define = func(a *IO, fs *flag.FlagSet) func(args []string) error {
		out := &styleWriter{w: a.Stdout, pick: pick}
		streams := *a
		streams.Stdout = out
		run := b.Command.Define(&streams, fs)
		return func(args []string) error {
			name := strings.ToLower(strings.TrimSpace(fs.Lookup(pick).Value.String()))
			out.style = [2]string{name, b.ownStyle(name)}
			if err := fs.Set(pick, out.style[1]); err != nil {
				return err
			}
			return run(args)
		}
	}
	return &c
}

// describe adds to the help of the flags builder i shares with an earlier builder what is different for builder i than for the first that has the flag; pick is the flag that picks the builder.
func (b *Builders) describe(i int, pick string) {
	b.sets[i].VisitAll(func(f *flag.Flag) {
		name := b.builders[i].generatorFlag(f.Name)
		var first *flag.Flag
		for j := 0; j < i && first == nil; j++ {
			if own := b.builders[j].flag(name); own != "" {
				first = b.sets[j].Lookup(own)
			}
		}
		if first == nil || name == "o" || name == "json" || name == pick || name == "seed" && f.DefValue == first.DefValue {
			return
		}
		_, usage := flag.UnquoteUsage(f)
		_, firstUsage := flag.UnquoteUsage(first)
		if usage == firstUsage && f.DefValue == first.DefValue {
			return
		}
		shared := b.fs.Lookup(name)
		shared.Usage += "; for " + b.builders[i].For + ": " + usage
		if f.DefValue != first.DefValue {
			shared.Usage += ", default " + f.DefValue
		}
	})
}

// styleWriter writes a builder's report with the generator's name for the style in place of the builder's own.
type styleWriter struct {
	w io.Writer
	// pick is the name of the flag that picks the style, which the report has too.
	pick string
	// style is the generator's name and the builder's own.
	style [2]string
}

func (s *styleWriter) Write(p []byte) (int, error) {
	out := p
	for _, form := range []string{`"` + s.pick + `": %q`, "(" + s.pick + "=%s,", "generated %s "} {
		out = bytes.Replace(out, fmt.Appendf(nil, form, s.style[1]), fmt.Appendf(nil, form, s.style[0]), 1)
	}
	if _, err := s.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// CheckValue returns the usage error of the flag name when its value is none of want, in any case and with spaces around it, and nil when it is one; the command checks a flag that takes a fixed set of values with it before it reads or writes anything.
func CheckValue(name, value string, want ...string) error {
	if slices.Contains(want, strings.ToLower(strings.TrimSpace(value))) {
		return nil
	}
	return Usagef("-%s must be %s, got %q", name, orList(want), value)
}

// orList joins names as an English list of alternatives, such as "a, b or c".
func orList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}
