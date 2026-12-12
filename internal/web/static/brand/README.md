# Brand artwork

Nidhi Seermai brand artwork: three white rising chevrons on the Parchment accent (`#bf5333`), the lowest one paler (55% opacity). It is copyright Agni Eialarasu and is not licensed for use in forks or derived products (see `NOTICE` at the repo root). English only.

| File | What | Size |
|---|---|---|
| `logo.svg`, `favicon.svg` | Logo with rounded corners (identical files) | 64 viewBox |
| `icon-full-bleed.svg` | Square, no rounded corners, glyph at 80%; source of the apple-touch and maskable PNGs | 64 viewBox |
| `favicon-32.png` | From `logo.svg`, transparent corners | 32x32 |
| `icon-192.png`, `icon-512.png` | From `logo.svg`, transparent corners (manifest purpose `any`) | 192, 512 |
| `apple-touch-icon.png` | From `icon-full-bleed.svg`, opaque | 180x180 |
| `icon-maskable-512.png` | From `icon-full-bleed.svg`, opaque (manifest purpose `maskable`) | 512x512 |
| `manifest.webmanifest` | Web app manifest (English only, not localised) | |

## How the PNGs were made

Headless Chrome (Playwright's `chrome-headless-shell`), one screenshot per file of an HTML page holding the SVG as an `<img>` at the exact pixel size on a transparent background:

```sh
# DIR = this directory; $1 = svg, $2 = pixel size, $3 = output name
W=$(mktemp -d)   # work folder outside the repo; remove it afterwards
printf '<!doctype html><html><body style="margin:0;background:transparent"><img src="file://%s/%s" width="%s" height="%s" style="display:block"></body></html>' "$DIR" "$1" "$2" "$2" > "$W/p.html"
chrome-headless-shell --no-sandbox --hide-scrollbars --default-background-color=00000000 \
  --force-device-scale-factor=1 --window-size=$2,$2 --screenshot="$DIR/$3" "file://$W/p.html"
```

Calls used: `logo.svg 32 favicon-32.png`, `logo.svg 192 icon-192.png`, `logo.svg 512 icon-512.png`, `icon-full-bleed.svg 180 apple-touch-icon.png`, `icon-full-bleed.svg 512 icon-maskable-512.png`. `DIR` is this directory.
