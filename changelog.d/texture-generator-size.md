### Added

- Give every texture generator that takes `-width` and `-height` a `-size N|WxH` shorthand for them, such as `gen tex fire -size 1024x512`; giving `-size` together with `-width` or `-height` is now a usage error on all of them, where `gen tex braid`, `checker`, `corrugated`, `damascus`, `flow`, `gradient`, `magic`, `scale`, `spark`, `voronoi` and `wave` used to let `-width`/`-height` win (#3183 by @houko)
