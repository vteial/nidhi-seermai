package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/web"
)

type staticAsset struct {
	data        []byte
	etag        string
	contentType string
}

type staticHandler struct {
	assets map[string]staticAsset
}

func newStaticHandler() (*staticHandler, error) {
	sub, err := fs.Sub(web.Static, "static")
	if err != nil {
		return nil, fmt.Errorf("sub static fs: %w", err)
	}

	h := &staticHandler{
		assets: make(map[string]staticAsset),
	}

	err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(sub, p)
		if err != nil {
			return fmt.Errorf("read embedded static %q: %w", p, err)
		}
		sum := sha256.Sum256(data)
		h.assets[p] = staticAsset{
			data:        data,
			etag:        `"` + hex.EncodeToString(sum[:16]) + `"`,
			contentType: contentTypeForPath(p, data),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return h, nil
}

func contentTypeForPath(p string, data []byte) string {
	ext := strings.ToLower(path.Ext(p))
	switch ext {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".webmanifest":
		return "application/manifest+json"
	case ".png":
		return "image/png"
	case ".woff2":
		return "font/woff2"
	case ".md":
		return "text/markdown; charset=utf-8"
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return http.DetectContentType(data)
}

func (h *staticHandler) serve(e *core.RequestEvent) error {
	name := strings.TrimPrefix(e.Request.PathValue("path"), "/")
	if !fs.ValidPath(name) {
		return e.NotFoundError("", nil)
	}

	asset, ok := h.assets[name]
	if !ok {
		return e.NotFoundError("", nil)
	}

	e.Response.Header().Set("ETag", asset.etag)
	e.Response.Header().Set("Cache-Control", "public, max-age=3600, must-revalidate")
	e.Response.Header().Set("Content-Type", asset.contentType)

	if match := e.Request.Header.Get("If-None-Match"); match == asset.etag {
		e.Response.WriteHeader(http.StatusNotModified)
		return nil
	}

	e.Response.WriteHeader(http.StatusOK)
	_, err := e.Response.Write(asset.data)
	return err
}
