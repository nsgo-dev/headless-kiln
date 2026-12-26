### Fixed

- `kiln gen mesh pooltable` shows its cloth, which the wood of the cabinet covered in every style (#3489 by @houko)
- `kiln animrename` refuses a `-clip-map` clip the model does not have, and a `-node-map` of which it has no node, instead of writing an unchanged copy (#3489 by @houko)
- A `-lut` file that is not a `.cube` text file is reported as such instead of printing its bytes (#3489 by @houko)
