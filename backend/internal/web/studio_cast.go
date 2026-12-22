//go:build embed

package web

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// Only advertise a complete site-owned pack. The embedded client never needs to
// guess whether an absent static file was served as the SPA's index.html.
var studioCastFiles = []string{
	"layers.json", "credits.txt", "sky0.webp", "sky1.webp",
	"poster.webp", "phone.webp", "mid.webp", "studio-poster.webp",
	"claude.webp", "astra.webp", "gemini.webp", "deepseek.webp",
	"icon-claude.webp", "icon-astra.webp", "icon-gemini.webp", "icon-deepseek.webp",
}

func withStudioCast(html []byte, publicDir string) []byte {
	dir := filepath.Join(publicDir, "studio-cast", "v1")
	for _, name := range studioCastFiles {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return html
		}
	}
	layers, err := os.ReadFile(filepath.Join(dir, "layers.json"))
	if err != nil || !json.Valid(layers) {
		return html
	}
	return bytes.Replace(html, []byte("</head>"), []byte(`<meta name="studio-cast" content="v1"></head>`), 1)
}
