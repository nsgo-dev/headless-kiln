### Fixed

- A damaged `.blend` file no longer ends in a stack trace: what is damaged is left out and reported, or the file is refused with an error, so `-json` always prints its document (#3358 by @houko)
