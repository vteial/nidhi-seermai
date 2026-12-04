package web

import (
	"html/template"
	"io/fs"
	"testing"
)

func TestEmbeddedAssets(t *testing.T) {
	tmplBytes, err := fs.ReadFile(Templates, "templates/placeholder.html")
	if err != nil {
		t.Fatalf("failed to read embedded placeholder template: %v", err)
	}
	if len(tmplBytes) == 0 {
		t.Fatal("embedded placeholder template is empty")
	}

	if _, err := template.ParseFS(Templates, "templates/*.html"); err != nil {
		t.Fatalf("failed to parse embedded templates: %v", err)
	}

	staticBytes, err := fs.ReadFile(Static, "static/placeholder.css")
	if err != nil {
		t.Fatalf("failed to read embedded placeholder static file: %v", err)
	}
	if len(staticBytes) == 0 {
		t.Fatal("embedded placeholder static file is empty")
	}
}
