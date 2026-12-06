# Vendored Static Assets

All frontend assets are vendored into the repository and embedded in the Go binary (`embed.FS`). No CDN, no runtime network requests, and no JavaScript build step.

The licenses below (MIT, 0BSD, ISC and SIL OFL) are permissive and compatible with Oorangadi's AGPL-3.0 license.

| File | Project | Version | License | License File | Source URL | SHA-256 |
| --- | --- | --- | --- | --- | --- | --- |
| `pico.min.css` | Pico CSS (jade theme: `pico.jade.min.css`) | `v2.1.1` | MIT | [`PICO-LICENSE`](PICO-LICENSE) | `https://github.com/picocss/pico/blob/v2.1.1/css/pico.jade.min.css` | `dc3885c4785f04e3bd458469eec0d18bc071c2b1f1d2fd735e83d00dfe9571b3` |
| `htmx.min.js` | htmx | `v2.0.11` | 0BSD (Zero-Clause BSD) | [`HTMX-LICENSE`](HTMX-LICENSE) | `https://github.com/bigskysoftware/htmx/blob/v2.0.11/dist/htmx.min.js` | `d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717` |
| `fonts/NotoSansTamil-Variable.woff2` | Noto Sans Tamil, variable (wght 100 to 900), Tamil subset from Google Fonts `v31` (covers U+0964-0965, U+0B82-0BFA, U+200C-200D, U+20B9, U+25CC; no Latin) | `v31` | SIL Open Font License 1.1 | [`fonts/NOTO-SANS-TAMIL-LICENSE`](fonts/NOTO-SANS-TAMIL-LICENSE) | `https://fonts.gstatic.com/s/notosanstamil/v31/ieVp2YdFI3GCY6SyQy1KfStzYKZgzN1z4LKDbeZce-048cFpwFNLIdyzxg.woff2` (found through `https://fonts.googleapis.com/css2?family=Noto+Sans+Tamil:wght@100..900`; license text from `https://github.com/google/fonts/blob/main/ofl/notosanstamil/OFL.txt`) | `638b641579abe5d74506bbceeec8f92048baa2a62f0a1b0a19a2fcb7985b7c14` |
| `templates/partials/icon.html` (inline SVG, 18 icons) | Lucide icons | `1.88.0` | ISC (some icons derived from Feather, MIT; both texts in the license file) | [`LUCIDE-LICENSE`](LUCIDE-LICENSE) | `https://github.com/lucide-icons/lucide/tree/1.88.0/icons` (license: `https://github.com/lucide-icons/lucide/blob/1.88.0/LICENSE`) | n/a (paths copied from the files listed below) |

The Tamil font is requested only by pages with `<html lang="ta">` (see the `:lang(ta)` rule in `app.css`). It is served from `/static/fonts/`, so the CSP (`default-src 'self'`) covers it.

## Upstream status

- **Pico CSS is archived upstream.** On 2026-12-05 the Pico README states that v2.1.1 is the final release and the repositories are archived ([README](https://github.com/picocss/pico/blob/main/README.md)). We use that exact version, vendored in this repo and embedded in the binary, so nothing depends on npm, the CDN or picocss.com, and nothing breaks.
- Pico is MIT-licensed. The name and logo are not covered by that licence, so a fork we maintain would need its own name.
- Decision (2026-12-05): keep Pico v2.1.1 for V1. The V2 frontend choice (SvelteKit or Flutter) is made separately and does not depend on this. Revisit sooner only if a browser change breaks the V1 UI, in which case the preferred fix is to patch our vendored copy and `app.css`, not to swap frameworks. See `docs/process/backlog.md`, "Dependency watch".

## Icons (OOR-004)

Lucide `1.88.0`, ISC license (full text, including the MIT notice for icons derived from Feather, in [`LUCIDE-LICENSE`](LUCIDE-LICENSE)). Source files: `https://github.com/lucide-icons/lucide/blob/1.88.0/icons/<name>.svg`. Only the SVG child elements (`path`, `circle`) were copied, once, into `internal/web/templates/partials/icon.html`. The `<svg>` wrapper is ours (`class="icon"`, `aria-hidden`, `1em` size, `currentColor`). Nothing is fetched at runtime, and there is no npm dependency, icon font, sprite or CDN.

| Template name | Lucide file | Used for |
| --- | --- | --- |
| `icon-add` | `plus` | Nav: Add |
| `icon-ledger` | `list` | Nav: Ledger |
| `icon-summary` | `chart-pie` | Nav: Summary |
| `icon-more` | `ellipsis` | Nav: More |
| `icon-save` | `save` | Save |
| `icon-clear` | `eraser` | Clear |
| `icon-edit` | `pencil` | Edit |
| `icon-delete` | `trash` | Delete, More: Trash |
| `icon-undo` | `undo-2` | Undo |
| `icon-restore` | `rotate-ccw` | Restore |
| `icon-export` | `file-down` | Export |
| `icon-import` | `file-up` | Import |
| `icon-backup` | `download` | Download backup |
| `icon-settings` | `settings` | More: Settings |
| `icon-data` | `arrow-left-right` | More: Import / Export |
| `icon-signout` | `log-out` | More: Sign out |
| `icon-categories` | `tags` | More: Categories |
| `icon-theme` | `sun-moon` | Settings theme control (Auto, Light, Dark) |

To change an icon, copy the new paths from the same Lucide tag (or record a new tag here). Go tests in `internal/web/icons_test.go` fail if a template names an icon that does not exist, or if an icon is defined and never used.
