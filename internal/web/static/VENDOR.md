# Vendored Static Assets

All frontend assets are vendored into the repository and embedded in the Go binary (`embed.FS`). No CDN, no runtime network requests, and no JavaScript build step.

Both licenses below (MIT and 0BSD) are permissive and compatible with Oorangadi's AGPL-3.0 license.

| File | Project | Version | License | License File | Source URL | SHA-256 |
| --- | --- | --- | --- | --- | --- | --- |
| `pico.min.css` | Pico CSS (jade theme: `pico.jade.min.css`) | `v2.1.1` | MIT | [`PICO-LICENSE`](PICO-LICENSE) | `https://github.com/picocss/pico/blob/v2.1.1/css/pico.jade.min.css` | `dc3885c4785f04e3bd458469eec0d18bc071c2b1f1d2fd735e83d00dfe9571b3` |
| `htmx.min.js` | htmx | `v2.0.11` | 0BSD (Zero-Clause BSD) | [`HTMX-LICENSE`](HTMX-LICENSE) | `https://github.com/bigskysoftware/htmx/blob/v2.0.11/dist/htmx.min.js` | `d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717` |

## Upstream status

- **Pico CSS is archived upstream.** On 2026-12-05 the Pico README states that v2.1.1 is the final release and the repositories are archived ([README](https://github.com/picocss/pico/blob/main/README.md)). We use that exact version, vendored in this repo and embedded in the binary, so nothing depends on npm, the CDN or picocss.com, and nothing breaks.
- Pico is MIT-licensed. The name and logo are not covered by that licence, so a fork we maintain would need its own name.
- Decision (2026-12-05): keep Pico v2.1.1 for V1. The V2 frontend choice (SvelteKit or Flutter) is made separately and does not depend on this. Revisit sooner only if a browser change breaks the V1 UI, in which case the preferred fix is to patch our vendored copy and `app.css`, not to swap frameworks. See `docs/process/backlog.md`, "Dependency watch".
