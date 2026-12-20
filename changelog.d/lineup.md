### Added

- Add `kiln lineup`, a cast silhouette readability check: it renders each character's silhouette on the CPU from a gameplay view (`-view front|three-quarter|side|iso`) at the same height (`-height-px`), aligns them by the feet, fails pairs whose IoU or radial outline distance make them too alike (`-max-iou`, `-min-distance`) and, with `-backdrop`, figures low in value contrast (`-min-contrast`), and writes a contact sheet with the similarity matrix, `-json` and JUnit or SARIF reports. (#2696 by @houko)
