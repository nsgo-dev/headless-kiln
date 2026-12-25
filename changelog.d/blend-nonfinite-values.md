### Fixed

- `.blend` import leaves out points and curves whose position is infinite or not a number, writes 0 for such values in attributes, UV maps and colours, and reports both, instead of writing an invalid GLB or stopping (#3353 by @houko)
