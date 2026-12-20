# Vendored Static Assets

All frontend assets are vendored into the repository and embedded in the Go binary (`embed.FS`). No CDN, no runtime network requests, and no JavaScript build step.

The licenses below (MIT, 0BSD, ISC and SIL OFL) are permissive and compatible with Nidhi Seermai's AGPL-3.0 license.

| File | Project | Version | License | License File | Source URL | SHA-256 |
| --- | --- | --- | --- | --- | --- | --- |
| `pico.min.css` | Blades CSS (`@sveti/blades` Pico core fork `css/pico.min.css`, 71,584 bytes) | `3.1.4` | MIT | [`BLADES-LICENSE`](BLADES-LICENSE), [`PICO-LICENSE`](PICO-LICENSE) | `https://cdn.jsdelivr.net/npm/@sveti/blades@3.1.4/css/pico.min.css` (cross-checked against `https://github.com/open-sveti/blades/blob/v3.1.4/css/pico.min.css`) | `b73c43f4864c539f530abe0083b510dd4bccf15bee758a3fa4dc8bb64aef89a9` |
| `htmx.min.js` | htmx | `v2.0.11` | 0BSD (Zero-Clause BSD) | [`HTMX-LICENSE`](HTMX-LICENSE) | `https://github.com/bigskysoftware/htmx/blob/v2.0.11/dist/htmx.min.js` | `d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717` |
| `fonts/NotoSansTamil-Variable.woff2` | Noto Sans Tamil, variable (wght 100 to 900), Tamil subset from Google Fonts `v31` (covers U+0964-0965, U+0B82-0BFA, U+200C-200D, U+20B9, U+25CC; no Latin) | `v31` | SIL Open Font License 1.1 | [`fonts/NOTO-SANS-TAMIL-LICENSE`](fonts/NOTO-SANS-TAMIL-LICENSE) | `https://fonts.gstatic.com/s/notosanstamil/v31/ieVp2YdFI3GCY6SyQy1KfStzYKZgzN1z4LKDbeZce-048cFpwFNLIdyzxg.woff2` (found through `https://fonts.googleapis.com/css2?family=Noto+Sans+Tamil:wght@100..900`; license text from `https://github.com/google/fonts/blob/main/ofl/notosanstamil/OFL.txt`) | `638b641579abe5d74506bbceeec8f92048baa2a62f0a1b0a19a2fcb7985b7c14` |
| `templates/partials/icon.html` (inline SVG, 28 icons) | Lucide icons | `1.88.0` | ISC (some icons derived from Feather, MIT; both texts in the license file) | [`LUCIDE-LICENSE`](LUCIDE-LICENSE) | `https://github.com/lucide-icons/lucide/tree/1.88.0/icons` (license: `https://github.com/lucide-icons/lucide/blob/1.88.0/LICENSE`) | n/a (paths copied from the files listed below) |

The Tamil font is requested only by pages with `<html lang="ta">` (see the `:lang(ta)` rule in `app.css`). It is served from `/static/fonts/`, so the CSP (`default-src 'self'`) covers it.

## Upstream status

- **Pico CSS is archived upstream.** On 2026-12-05 the Pico README stated that v2.1.1 is the final release and its repositories are archived ([README](https://github.com/picocss/pico/blob/main/README.md)).
- **Blades CSS is a maintained MIT fork of Pico.** Decision 39 (2026-12-08, OOR-020 in `v1.3.0`) swapped the vendored base from Pico `v2.1.1` (`pico.jade.min.css`) to the Blades `3.1.4` Pico core fork (`css/pico.min.css`, `open-sveti/blades`), keeping the `--pico-*` CSS variables and `<details class="dropdown">` markup without adopting Blades' added components, compact mode, popover menu or invoker modal.
- **What changed in the swap:** `pico.min.css` keeps its filename and `layout.html` link (`BLADES-LICENSE` sits beside `PICO-LICENSE`, as the fork keeps Pico's copyright). Because Blades defaults to blue and defines colours with `light-dark()`, `app.css` now defines the 11 light and dark jade `--pico-primary*` / `--pico-text-selection-color` variables unlayered using Pico's `:root:not([data-theme="dark"])` / `[data-theme="light"]` / `@media only screen and (prefers-color-scheme: dark)` / `[data-theme="dark"]` selectors so the Settings theme toggle forces light and dark against the OS setting in Chromium and WebKit, and sets `margin: 0` on `.app-header nav details.dropdown`. Because Blades uses `light-dark()`, the minimum supported browsers rose from Safari 15.4 to Safari 17.5 (iPhone, iPad, Mac) and Chrome 123 (see `docs/product/UI-DESIGN.md`).

## Icons (OOR-004)

Lucide `1.88.0`, ISC license (full text, including the MIT notice for icons derived from Feather, in [`LUCIDE-LICENSE`](LUCIDE-LICENSE)). Source files: `https://github.com/lucide-icons/lucide/blob/1.88.0/icons/<name>.svg`. Only the SVG child elements (`path`, `circle`) were copied, once, into `internal/web/templates/partials/icon.html`. The `<svg>` wrapper is ours (`class="icon"`, `aria-hidden`, `1em` size, `currentColor`). Nothing is fetched at runtime, and there is no npm dependency, icon font, sprite or CDN.

| Template name | Lucide file | Used for |
| --- | --- | --- |
| `icon-add` | `plus` | Nav: Add |
| `icon-ledger` | `list` | Nav: Ledger |
| `icon-summary` | `chart-pie` | Nav: Summary |
| `icon-save` | `save` | Save |
| `icon-clear` | `eraser` | Clear |
| `icon-edit` | `pencil` | Edit |
| `icon-delete` | `trash` | Delete, Nav: Trash |
| `icon-undo` | `undo-2` | Undo |
| `icon-restore` | `rotate-ccw` | Restore |
| `icon-export` | `file-down` | Export |
| `icon-import` | `file-up` | Import |
| `icon-backup` | `download` | Download backup |
| `icon-settings` | `settings` | Column footer: Settings |
| `icon-data` | `arrow-left-right` | Nav: Import / Export |
| `icon-signout` | `log-out` | Column footer: Sign out |
| `icon-categories` | `tag` | Nav: Categories |
| `icon-tags` | `tags` | Nav: Tags |
| `icon-projects` | `folder` | Nav: Projects |
| `icon-bills` | `receipt-indian-rupee` | Nav: Bills |
| `icon-dashboard` | `layout-dashboard` | Nav: Dashboard |
| `icon-monitor` | `monitor` | Column footer: Auto theme |
| `icon-sun` | `sun` | Column footer: Light theme |
| `icon-moon` | `moon` | Column footer: Dark theme |
| `icon-menu` | `menu` | Top bar hamburger (phone) |
| `icon-panel-left` | `panel-left` | Top bar full and icon mode toggle |
| `icon-chevron-down` | `chevron-down` | Column group heading |
| `icon-x` | `x` | Column close button |

To change an icon, copy the new paths from the same Lucide tag (or record a new tag here). Go tests in `internal/web/icons_test.go` fail if a template names an icon that does not exist, or if an icon is defined and never used.
- **Colours (decision 42, OOR-033, `v1.5.0`):** `app.css` now carries the Parchment palette (the same `--pico-*` variables and selector structure as above) in place of the earlier green values; the values are copied from the owner's shared palette file and checked by the last step of `just validate`. The theme switch moved from Settings to the header.
- **App shell (decision 48, NS-047, `v1.7.0`):** the icon cap is 27 (27 defined; `monitor`, `sun` and `moon` came later for the theme buttons). `menu`, `panel-left`, `chevron-down` and `x` were copied from the same Lucide `1.88.0` tag with the same wrapper; `ellipsis` (`icon-more`) was removed with the More menu. The theme switch moved from the header to the account panel, and `app.css` lost the `.app-header`, dropdown, `nav-logout` and theme-menu rules.
- **Projects (decision 49, NS-053, `v1.8.0`):** the icon cap is 28 (`folder` copied from Lucide `1.88.0` for `icon-projects`).
- **Column footer (decision 60, NS-091, `v1.11.0`):** `sun-moon` (`icon-theme`) was removed with the account panel; 27 icons are defined (the cap stays 28).
- **Calculator (decision 69, NS-115, `v1.12.0`):** `calculator` (`icon-calculator`) was copied from Lucide `1.88.0` with the same wrapper; 28 icons are defined (the cap of 28 is reached, so the next icon needs the cap raised by an owner decision). The calculator itself uses no vendored library (`internal/calc` is our own code).
