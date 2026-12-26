package clikit

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// Builder is one of the builders a generator picks from by the type or style it is asked for, such as the leaf-card and the solid builder of kiln gen mesh tree. It is a command of its own, so it keeps its own flags, defaults, checks and document.
type Builder struct {
	Command *Command
	// For says which of the generator's choices it builds, as the help and usage errors put it: "-build solid".
	For string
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
	for _, set := range b.sets {
		set.VisitAll(func(f *flag.Flag) {
			if fs.Lookup(f.Name) != nil {
				return
			}
			usage := f.Usage
			if owners := b.owners(f.Name); len(owners) < len(builders) {
				usage += "; for " + strings.Join(owners, " and ")
			}
			b.joined[f.Name] = true
			fs.Var(f.Value, f.Name, usage)
		})
	}
	return b
}

// owners returns what the builders that have the flag name build.
func (b *Builders) owners(name string) []string {
	var owners []string
	for i, set := range b.sets {
		if set.Lookup(name) != nil {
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
		if set.Lookup(f.Name) == nil {
			err = Usagef("-%s is for %s, not for %s", f.Name, strings.Join(b.owners(f.Name), " and "), picked)
			return
		}
		err = set.Set(f.Name, f.Value.String())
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
