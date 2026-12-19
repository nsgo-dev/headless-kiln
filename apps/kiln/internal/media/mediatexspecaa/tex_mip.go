package mediatexspecaa

import (
	"fmt"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexMipFile decodes inPath, generates its mipmap chain, writes each level PNG to outDir when it is not empty and the chain to opts.KTX2Path when that is not, and optionally writes a horizontal preview strip PNG to opts.StripPath. With opts.RoughnessFromNormal it raises the roughness of every level after the first from that normal map's variance first.
func TexMipFile(inPath, outDir string, opts mediacore.TexMipOptions) (mediacore.TexMipReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return mediacore.TexMipReport{}, fmt.Errorf("media: input path is empty")
	}
	ktx2Path := strings.TrimSpace(opts.KTX2Path)
	if strings.TrimSpace(outDir) == "" && ktx2Path == "" && strings.TrimSpace(opts.DDSPath) == "" {
		return mediacore.TexMipReport{}, fmt.Errorf("media: output directory is empty")
	}
	normalPath := strings.TrimSpace(opts.RoughnessFromNormal)
	if normalPath != "" {
		if opts.NormalMap {
			return mediacore.TexMipReport{}, fmt.Errorf("media: the roughness map of roughness-from-normal is not a normal map")
		}
		if opts.AlphaCutout > 0 && opts.Roughness.Channel == 3 {
			return mediacore.TexMipReport{}, fmt.Errorf("media: alpha-cutout and a roughness channel of alpha both rewrite alpha")
		}
		opts.SRGB = false
	}

	img, err := mediacore.TmipDecodeFile(inPath)
	if err != nil {
		return mediacore.TexMipReport{}, err
	}
	mips, report, err := mediacore.TexMip(img, opts)
	if err != nil {
		return mediacore.TexMipReport{}, err
	}
	if normalPath != "" {
		normal, err := mediacore.TmipDecodeFile(normalPath)
		if err != nil {
			return mediacore.TexMipReport{}, err
		}
		aa := opts.Roughness
		aa.Wrap = opts.Wrap
		stats, err := ApplySpecularAA(mips, normal, aa)
		if err != nil {
			return mediacore.TexMipReport{}, err
		}
		for _, st := range stats {
			report.Levels[st.Level].RoughnessRaise = st.Mean
			report.Levels[st.Level].RoughnessRaiseMax = st.Max
		}
		report.RoughnessFromNormal = normalPath
		report.RoughnessChannel = string("rgba"[aa.Channel])
	}

	if outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return mediacore.TexMipReport{}, fmt.Errorf("media: create output directory %s: %w", outDir, err)
		}
		for i, mipImg := range mips {
			dst := filepath.Join(outDir, report.Levels[i].Filename)
			if err := mediaexr.WritePNG(dst, mipImg); err != nil {
				return mediacore.TexMipReport{}, err
			}
		}
	}
	if err := mediacore.TmipWriteCompressed(mips, &report, ktx2Path, strings.TrimSpace(opts.DDSPath), strings.TrimSpace(opts.Format)); err != nil {
		return mediacore.TexMipReport{}, err
	}

	stripPath := strings.TrimSpace(opts.StripPath)
	if stripPath != "" {
		if err := os.MkdirAll(filepath.Dir(stripPath), 0o755); err != nil {
			return mediacore.TexMipReport{}, fmt.Errorf("media: create strip directory for %s: %w", stripPath, err)
		}
		stripImg := mediacore.TmipBuildStrip(mips)
		if err := mediaexr.WritePNG(stripPath, stripImg); err != nil {
			return mediacore.TexMipReport{}, err
		}
		report.Strip = stripPath
	}

	report.Input = inPath
	report.OutDir = outDir
	return report, nil
}
