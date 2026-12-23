### Removed

- Remove `kiln gen mesh goalpost`: it answers with where its goals went, `-style soccer` to `kiln gen mesh soccer`, `-style football` to `kiln gen mesh football -preset goalpost` and `-style hockey` to `kiln gen mesh hockey -preset goal`, whose goals are not the same models (#3138 by @houko)
- Remove the presets that copied a generator of their own, each now a usage error that names it: `gen mesh drill -preset press` (`gen mesh drillpress`), `gen mesh golf -preset cart` (`gen mesh golfcart`), `gen mesh doghouse -style coop` (`gen mesh henhouse`) and `gen mesh divingboard -preset lifeguard` (`gen mesh lifeguardchair`) (#3138 by @houko)

### Changed

- The style or preset help of 25 generators names the generator that makes the full version of one of its styles, such as `gen mesh campfire`'s brazier and bonfire pointing at `gen mesh brazier` and `gen mesh bonfire` (#3138 by @houko)
