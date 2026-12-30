### Added

- Added `kiln review`, which draws one sheet of a finished model, with a large picture, the standard views and close-ups, and names the faults it can measure, worst first, with the command or key that fixes each (#3581 by @houko)
- Added cameras (`orbit=az,el look=x,y,z on=part zoom=N`) beside the named views of `kiln views -views`, and rows of several models or clips on one sheet (#3581 by @houko)

### Changed

- Lit model previews and `-studio` renders with a softbox room that metal and gloss reflect, before a mid-grey backdrop, so that bevels, facets and roughness show (#3581 by @houko)
- Fitted three-quarter, orbit and turntable views to what the camera sees of the model, which now fills about 87 % of the frame (#3581 by @houko)
- Shaded hollows and seams a little in `kiln views`; `-cavity=false` turns that off (#3581 by @houko)
- Drew `.stl`, `.obj` and `.ply` models without a material in a matte mid-grey instead of white (#3581 by @houko)

### Fixed

- Stopped `-cavity` from dotting the outlines of round shapes with dark pixels (#3581 by @houko)
