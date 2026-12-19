package clitest1

import (
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
)

// fakeTerm is a scripted terminal: answers feed the yes/no questions, secrets feed hidden reads, and opened records the browser.
type FakeTerm struct {
	Tty      bool `json:"-" yaml:"-" xml:"-"`
	Answers  []string
	Secrets  []string
	Asked    int      `json:"-" yaml:"-" xml:"-"`
	Opened   []string `json:"-" yaml:"-" xml:"-"`
	OpenFail bool
}

func (f *FakeTerm) Term(env map[string]string) *climesh.AssetsTerm {
	pop := func(q *[]string) (string, error) {
		if len(*q) == 0 {
			return "", errors.New("EOF")
		}
		s := (*q)[0]
		*q = (*q)[1:]
		return s, nil
	}
	return &climesh.AssetsTerm{
		IsTTY:      func() bool { return f.Tty },
		ReadLine:   func() (string, error) { f.Asked++; return pop(&f.Answers) },
		ReadSecret: func() (string, error) { return pop(&f.Secrets) },
		Open: func(u string) error {
			f.Opened = append(f.Opened, u)
			if f.OpenFail {
				return errors.New("no browser")
			}
			return nil
		},
		Getenv: func(k string) string { return env[k] },
	}
}
