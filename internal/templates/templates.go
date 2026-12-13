// Package templates loads the embedded HTML templates.
package templates

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
)

//go:embed files/*.html
var files embed.FS

// Renderer parses and renders page templates.
type Renderer struct {
	pages map[string]*template.Template
}

// New parses the embedded templates and returns a Renderer.
func New() (*Renderer, error) {
	layoutBytes, err := files.ReadFile("files/layout.html")
	if err != nil {
		return nil, err
	}
	pageNames := []string{"index", "book", "confirmation", "bookings"}
	r := &Renderer{pages: make(map[string]*template.Template, len(pageNames))}
	for _, name := range pageNames {
		body, err := fs.ReadFile(files, "files/"+name+".html")
		if err != nil {
			return nil, err
		}
		t, err := template.New("layout").Parse(string(layoutBytes))
		if err != nil {
			return nil, fmt.Errorf("parse layout: %w", err)
		}
		if _, err := t.Parse(string(body)); err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		r.pages[name] = t
	}
	return r, nil
}

// Render writes page `name` to w with data.
func (r *Renderer) Render(w io.Writer, name string, data any) error {
	t, ok := r.pages[name]
	if !ok {
		return fmt.Errorf("unknown template: %s", name)
	}
	return t.ExecuteTemplate(w, "layout", data)
}
