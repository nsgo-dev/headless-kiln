### Changed

- Every texture tool that reads one image, and `dilate`, `cardfit`, `spriteslice`, `spritephysics` and `rig2d`, takes it as the argument and as `-in` alike: `kiln texwarp in.png -o out.png` and `kiln texwarp -in in.png -o out.png` write the same file (#PR by @houko)
- The usage lines of `texspec2metal`, `texmetal2spec` and `texheightblend` show the images they need (#PR by @houko)
