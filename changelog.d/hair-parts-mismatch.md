### Fixed

- Fix `kiln mesh -hair-parts` panicking with index out of range when the views' hair lies wholly above or below the head template; it now fails with a `hair-views-mismatch` error giving the face registration's IoU, where the hair and scalp lie and a fix (#3080 by @houko)
