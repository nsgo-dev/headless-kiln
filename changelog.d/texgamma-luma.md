### Removed

- The luma conversion of `texgamma`, `-op luma` (and `rgb-to-luma`), which duplicated `kiln texgrayscale`'s default Rec.709 luma; it now fails naming the `texgrayscale` command to run (#3034 by @houko)
