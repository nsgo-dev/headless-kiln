package cligen

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// withSeparate lifts surfaces that share a plane with another material's off it in every .glb file the generator c writes to -o or -out-dir, so that no part of a stock model z-fights.
func withSeparate(c *cliassemble2.Command, grip gripper) {
	define := c.Define
	c.Define = func(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
		out := &heldWriter{w: a.Stdout}
		inner := *a
		inner.Stdout = out
		run := define(&inner, fs)
		file, dir := fs.Lookup("o"), fs.Lookup("out-dir")
		if file == nil && dir == nil {
			return run
		}
		return func(args []string) error {
			// A directory may hold models of before; -o names one the command replaces.
			old := map[string]time.Time{}
			if dir != nil {
				for _, p := range glbFilesIn(dir.Value.String()) {
					old[p] = modTime(p)
				}
			}
			out.hold = true
			err := run(args)
			out.hold = false
			text := out.held.String()
			if err == nil {
				var made []string
				if file != nil {
					if p := strings.TrimSpace(file.Value.String()); strings.EqualFold(filepath.Ext(p), ".glb") {
						made = append(made, p)
					}
				}
				if dir != nil {
					for _, p := range glbFilesIn(dir.Value.String()) {
						if t, ok := old[p]; !ok || !t.Equal(modTime(p)) {
							made = append(made, p)
						}
					}
				}
				for _, p := range made {
					was, is, serr := separateFile(p)
					if serr == nil && grip != nil {
						is, serr = grip(p, is, fs)
					}
					if serr != nil {
						err = serr
						break
					}
					// The report names the size of the file.
					text = strings.NewReplacer(fmt.Sprintf("%d bytes", was), fmt.Sprintf("%d bytes", is), fmt.Sprintf(`"bytes": %d`, was), fmt.Sprintf(`"bytes": %d`, is)).Replace(text)
				}
			}
			if _, werr := io.WriteString(a.Stdout, text); err == nil {
				err = werr
			}
			return err
		}
	}
}

func modTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// glbFilesIn lists the .glb files in dir and in the folders right in it, where a kit puts its models.
func glbFilesIn(dir string) (files []string) {
	if dir == "" {
		return nil
	}
	for _, pattern := range []string{"*.glb", filepath.Join("*", "*.glb")} {
		found, _ := filepath.Glob(filepath.Join(dir, pattern))
		files = append(files, found...)
	}
	return files
}

// separateFile separates the surfaces of the .glb file at path and returns its size before and after. A generator that wrote no file there is none of its business.
func separateFile(path string) (was, is int, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, nil
	}
	out, n, err := authorglb.SeparateCoplanar(data)
	if err != nil {
		return 0, 0, fmt.Errorf("%s: %w", path, err)
	}
	if n == 0 {
		return len(data), len(data), nil
	}
	return len(data), len(out), mediaexr.WriteFile(path, out)
}
