### Fixed

- The maps of a sculpt with hundreds of locks of hair bake in parts on a GPU whose largest buffer does not hold them at once, instead of failing after minutes of work (#NUM by @houko)
- A model that cannot be built inside a review, a view or a batch says why in one line, without "wrote no report: unexpected end of JSON input" (#NUM by @houko)
