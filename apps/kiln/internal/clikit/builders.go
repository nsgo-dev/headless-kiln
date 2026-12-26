package clikit

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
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
	// Styles pairs each -style value of the generator that picks the builder with the builder's own name for the style, in help order; only WithStyles reads it.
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

// WithStyles returns the generator c with the styles of builders beside its own, each builder a kind that was merged into c and still writes what it wrote. The flags are c's and the builders' together; the help of a flag they share says what is different for a builder's styles, such as its default.
func WithStyles(c *Command, builders ...Builder) *Command {
	g := *c
	g.Define = func(a *IO, fs *flag.FlagSet) func(args []string) error {
		probe := flag.NewFlagSet("", flag.ContinueOnError)
		c.Define(a, probe)
		_, own, _ := strings.Cut(probe.Lookup("style").Usage, ": ")
		own, _, _ = strings.Cut(own, ";") // a note may follow
		all := []Builder{{Command: c, For: "-style " + own}}
		var added []string
		for _, b := range builders {
			var names []string
			for _, s := range b.Styles {
				names = append(names, s[0])
			}
			added = append(added, names...)
			b.For = "-style " + orList(names)
			b.Command = b.restyled()
			all = append(all, b)
		}
		joined := JoinBuilders(a, fs, all...)
		for i := range builders {
			joined.describe(i + 1)
		}
		style := fs.Lookup("style")
		style.Usage = strings.Replace(style.Usage, own, own+"; or "+orList(added), 1)
		return func(args []string) error {
			name := strings.ToLower(strings.TrimSpace(style.Value.String()))
			picked := slices.IndexFunc(all, func(b Builder) bool { return b.ownStyle(name) != "" })
			err := joined.Run(max(picked, 0), "-style "+name, nil, args)
			// c's own complaint about a style it does not know lists only its own.
			if u, ok := errors.AsType[*UsageError](err); ok && picked < 0 && strings.Contains(u.Msg, "style") && strings.Contains(u.Msg, strconv.Quote(name)) {
				return Usagef("%s; or -style %s", u.Msg, orList(added))
			}
			return err
		}
	}
	return &g
}

// ownStyle returns the builder's own name for the generator's style name, or "" for a style the builder does not make.
func (b Builder) ownStyle(name string) string {
	for _, s := range b.Styles {
		if s[0] == name {
			return s[1]
		}
	}
	return ""
}

// restyled returns the builder's command with the generator's names for its styles, in the -style it takes and in its report.
func (b Builder) restyled() *Command {
	c := *b.Command
	c.Define = func(a *IO, fs *flag.FlagSet) func(args []string) error {
		out := &styleWriter{w: a.Stdout}
		streams := *a
		streams.Stdout = out
		run := b.Command.Define(&streams, fs)
		return func(args []string) error {
			name := strings.ToLower(strings.TrimSpace(fs.Lookup("style").Value.String()))
			out.style = [2]string{name, b.ownStyle(name)}
			if err := fs.Set("style", out.style[1]); err != nil {
				return err
			}
			return run(args)
		}
	}
	return &c
}

// describe adds to the help of the flags builder i shares with the generator's first builder what is different for builder i.
func (b *Builders) describe(i int) {
	b.sets[i].VisitAll(func(f *flag.Flag) {
		name := b.builders[i].generatorFlag(f.Name)
		first := b.sets[0].Lookup(name)
		if first == nil || name == "o" || name == "json" || name == "style" || name == "seed" && f.DefValue == first.DefValue {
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
	// style is the generator's name and the builder's own.
	style [2]string
}

func (s *styleWriter) Write(p []byte) (int, error) {
	out := p
	for _, form := range []string{`"style": %q`, "(style=%s,"} {
		out = bytes.Replace(out, fmt.Appendf(nil, form, s.style[1]), fmt.Appendf(nil, form, s.style[0]), 1)
	}
	if _, err := s.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// orList joins names as an English list of alternatives, such as "a, b or c".
func orList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}
