package clidraw

import (
	"flag"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// parsePixelArt checks the -pixel-art flags: nil without -pixel-art, when the options that need it must not be set.
func parsePixelArt(fs *flag.FlagSet, on bool, oversample int, filter, paletteArg string, dither bool, outlineArg string) (*spritesheet.PixelArtOptions, error) {
	if !on {
		var need []string
		fs.Visit(func(f *flag.Flag) {
			if slices.Contains([]string{"oversample", "filter", "palette", "dither", "outline"}, f.Name) {
				need = append(need, "-"+f.Name)
			}
		})
		if len(need) > 0 {
			return nil, clicore.Usagef("%s needs -pixel-art", strings.Join(need, ", "))
		}
		return nil, nil
	}
	if oversample < 1 || oversample > 8 {
		return nil, clicore.Usagef("-oversample must be between 1 and 8, got %d", oversample)
	}
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter != "area" && filter != "nearest" {
		return nil, clicore.Usagef("-filter must be area or nearest, got %q", filter)
	}
	pa := &spritesheet.PixelArtOptions{Oversample: oversample, Filter: filter, Dither: dither}
	if p := strings.TrimSpace(paletteArg); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			if n < 2 || n > mediacore.MaxPalette {
				return nil, clicore.Usagef("-palette must be a colour count from 2 to %d or a .hex, .gpl, .pal or .png file, got %d", mediacore.MaxPalette, n)
			}
			pa.Colors = n
		} else {
			pal, err := mediacore.ReadPalette(p)
			if err != nil {
				return nil, clicore.Usagef("-palette: %v", err)
			}
			pa.Palette = pal
		}
	}
	if dither && pa.Colors == 0 && pa.Palette == nil {
		return nil, clicore.Usagef("-dither needs -palette, the colours it dithers between")
	}
	if outlineArg != "" {
		c, err := climesh.ParseNamedHexColor("-outline", outlineArg)
		if err != nil {
			return nil, err
		}
		pa.Outline = &c
	}
	return pa, nil
}
