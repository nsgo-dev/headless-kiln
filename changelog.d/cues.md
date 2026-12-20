### Added

- Add `kiln cues`: write an NSGo Game cue file that maps gameplay events to presentation, from a new `*.cuekit.yaml` manifest or the `action` preset pack (hit, crit, heal, pickup, death and levelup), with `kiln emitter` particles converted to NSGo Game's 2D emitter, `kiln sfx` sounds, camera shakes, sprite flashes in `kiln texspritetint`'s colours and animation states, checking every flash with `kiln flashcheck`'s photosensitivity analysis and every shake against a comfort limit on NSGo Game's own cue runner, with a contact sheet. (#2597 by @houko)
