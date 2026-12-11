package web

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"image/png"
	"io"
	"io/fs"
	"reflect"
	"sort"
	"strings"
	"testing"
)

type pngSpec struct {
	name        string
	size        int
	transparent bool
}

var brandPNGs = []pngSpec{
	{"favicon-32.png", 32, true},
	{"icon-192.png", 192, true},
	{"icon-512.png", 512, true},
	{"apple-touch-icon.png", 180, false},
	{"icon-maskable-512.png", 512, false},
}

func brandFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := fs.ReadFile(Static, "static/brand/"+name)
	if err != nil {
		t.Fatalf("read embedded brand file %q: %v", name, err)
	}
	if len(b) == 0 {
		t.Fatalf("brand file %q is empty", name)
	}
	return b
}

func TestBrandFilesEmbedded(t *testing.T) {
	names := []string{"logo.svg", "favicon.svg", "icon-full-bleed.svg", "manifest.webmanifest", "README.md"}
	for _, p := range brandPNGs {
		names = append(names, p.name)
	}
	for _, n := range names {
		brandFile(t, n)
	}
}

func TestBrandPNGs(t *testing.T) {
	for _, p := range brandPNGs {
		t.Run(p.name, func(t *testing.T) {
			b := brandFile(t, p.name)
			if len(b) >= 20*1024 {
				t.Errorf("%s is %d bytes, want under 20 KB", p.name, len(b))
			}
			img, err := png.Decode(bytes.NewReader(b))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			bd := img.Bounds()
			if bd.Dx() != p.size || bd.Dy() != p.size {
				t.Fatalf("size = %dx%d, want %dx%d", bd.Dx(), bd.Dy(), p.size, p.size)
			}
			r, g, bl, a := img.At(0, 0).RGBA()
			if p.transparent {
				if a != 0 {
					t.Errorf("top-left alpha = %d, want transparent", a)
				}
				return
			}
			near := func(got uint32, want int) bool {
				d := int(got>>8) - want
				return d >= -2 && d <= 2
			}
			if a>>8 != 255 || !near(r, 0xbf) || !near(g, 0x53) || !near(bl, 0x33) {
				t.Errorf("top-left = (%d,%d,%d,%d), want opaque #bf5333", r>>8, g>>8, bl>>8, a>>8)
			}
			// fully opaque: check every pixel.
			for y := bd.Min.Y; y < bd.Max.Y; y++ {
				for x := bd.Min.X; x < bd.Max.X; x++ {
					if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
						t.Fatalf("pixel (%d,%d) is not opaque", x, y)
					}
				}
			}
		})
	}
}

func TestBrandSVGs(t *testing.T) {
	forbiddenElems := map[string]bool{"script": true, "style": true, "foreignobject": true, "image": true, "use": true}
	for _, n := range []string{"logo.svg", "favicon.svg", "icon-full-bleed.svg"} {
		t.Run(n, func(t *testing.T) {
			b := brandFile(t, n)
			dec := xml.NewDecoder(bytes.NewReader(b))
			var hasViewBox, hasTitle, hasAccent bool
			for {
				tok, err := dec.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("xml parse: %v", err)
				}
				se, ok := tok.(xml.StartElement)
				if !ok {
					continue
				}
				name := strings.ToLower(se.Name.Local)
				if forbiddenElems[name] {
					t.Errorf("forbidden element <%s>", name)
				}
				if name == "title" {
					hasTitle = true
				}
				for _, a := range se.Attr {
					an := strings.ToLower(a.Name.Local)
					switch {
					case an == "viewbox":
						hasViewBox = true
					case strings.HasPrefix(an, "on"):
						t.Errorf("event handler attribute %q", an)
					case an == "href" || strings.ToLower(a.Name.Space) == "http://www.w3.org/1999/xlink":
						t.Errorf("reference attribute %q", an)
					}
					if an == "fill" && strings.EqualFold(a.Value, "#bf5333") {
						hasAccent = true
					}
					if strings.Contains(strings.ToLower(a.Value), "url(") || strings.Contains(a.Value, "://") && an != "xmlns" {
						t.Errorf("external reference in %s=%q", an, a.Value)
					}
				}
			}
			if !hasViewBox || !hasTitle || !hasAccent {
				t.Errorf("viewBox=%v title=%v accent=%v, want all true", hasViewBox, hasTitle, hasAccent)
			}
		})
	}
	if !bytes.Equal(brandFile(t, "logo.svg"), brandFile(t, "favicon.svg")) {
		t.Error("logo.svg and favicon.svg must be identical")
	}
}

func TestBrandManifest(t *testing.T) {
	b := brandFile(t, "manifest.webmanifest")
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"background_color", "description", "display", "icons", "name", "scope", "short_name", "start_url", "theme_color"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("members = %v, want %v", keys, want)
	}
	for k, v := range map[string]string{
		"name": "Nidhi Seermai", "short_name": "Nidhi Seermai", "description": "Wealth Flow. Every rupee, in its place.",
		"start_url": "/", "scope": "/", "display": "standalone",
		"background_color": "#ffffff", "theme_color": "#bf5333",
	} {
		if m[k] != v {
			t.Errorf("%s = %v, want %q", k, m[k], v)
		}
	}
	var typed struct {
		Icons []struct {
			Src, Sizes, Type, Purpose string
		} `json:"icons"`
	}
	if err := json.Unmarshal(b, &typed); err != nil {
		t.Fatal(err)
	}
	wantIcons := map[string]string{
		"/static/brand/icon-192.png":          "any",
		"/static/brand/icon-512.png":          "any",
		"/static/brand/icon-maskable-512.png": "maskable",
	}
	if len(typed.Icons) != len(wantIcons) {
		t.Fatalf("icons = %d, want %d", len(typed.Icons), len(wantIcons))
	}
	for _, ic := range typed.Icons {
		if wantIcons[ic.Src] != ic.Purpose {
			t.Errorf("icon %s purpose = %q", ic.Src, ic.Purpose)
		}
		if ic.Type != "image/png" {
			t.Errorf("icon %s type = %q", ic.Src, ic.Type)
		}
		data, err := fs.ReadFile(Static, "static/"+strings.TrimPrefix(ic.Src, "/static/"))
		if err != nil {
			t.Errorf("icon %s not embedded: %v", ic.Src, err)
			continue
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Errorf("icon %s: %v", ic.Src, err)
			continue
		}
		got := img.Bounds()
		if declared := strings.Join([]string{itoa(got.Dx()), itoa(got.Dy())}, "x"); declared != ic.Sizes {
			t.Errorf("icon %s sizes = %q, PNG is %s", ic.Src, ic.Sizes, declared)
		}
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
