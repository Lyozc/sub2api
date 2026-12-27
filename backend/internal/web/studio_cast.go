//go:build embed

package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

const castRoot = "/studio-cast/v1/"

// Only advertise a complete site-owned pack. The embedded client never needs to
// guess whether an absent static file was served as the SPA's index.html.
var studioCastFiles = []string{
	"layers.json", "credits.txt", "sky0.webp", "sky1.webp",
	"poster.webp", "phone.webp", "mid.webp", "studio-poster.webp",
	"claude.webp", "astra.webp", "gemini.webp", "deepseek.webp",
	"icon-claude.webp", "icon-astra.webp", "icon-gemini.webp", "icon-deepseek.webp",
}

type studioCast struct {
	revision string
	files    map[string][]byte
}

// Snapshot the pack at startup so a file replacement can never change the
// contents behind an immutable URL. The next restart picks up the new revision.
func loadStudioCast(publicDir string) *studioCast {
	dir := filepath.Join(publicDir, "studio-cast", "v1")
	files := make(map[string][]byte, len(studioCastFiles))
	hash := sha256.New()
	var total int64
	for _, name := range studioCastFiles {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return nil
		}
		total += info.Size()
		if total > 32<<20 {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || int64(len(data)) != info.Size() {
			return nil
		}
		files[name] = data
		fmt.Fprintf(hash, "%s:%d:", name, len(data))
		hash.Write(data)
	}
	if !json.Valid(files["layers.json"]) {
		return nil
	}
	return &studioCast{revision: hex.EncodeToString(hash.Sum(nil)[:12]), files: files}
}

func (pack *studioCast) mark(html []byte) []byte {
	if pack == nil {
		return html
	}
	return bytes.Replace(html, []byte("</head>"), []byte(`<meta name="studio-cast" content="v1" data-revision="`+pack.revision+`"></head>`), 1)
}

func (pack *studioCast) lookup(path string) *publicAsset {
	if pack == nil {
		return nil
	}
	name, ok := strings.CutPrefix(path, castRoot+pack.revision+"/")
	if !ok || pack.files[name] == nil {
		return nil
	}
	return &publicAsset{path, mime.TypeByExtension(filepath.Ext(name)), pack.files[name]}
}

// Match WelcomeCast.vue's picture sources, including portrait tablets. Insert
// after the viewport declaration so mobile browsers select just one poster.
func (pack *studioCast) preload(html []byte) []byte {
	base := castRoot + pack.revision + "/"
	links := `<link rel="preload" as="image" fetchpriority="high" media="(max-width:680px),(max-aspect-ratio:4/5)" href="` + base + `phone.webp">
<link rel="preload" as="image" fetchpriority="high" media="(width > 680px) and (max-width:1000px) and (aspect-ratio > 4/5)" href="` + base + `mid.webp">
<link rel="preload" as="image" fetchpriority="high" media="(width > 1000px) and (aspect-ratio > 4/5)" href="` + base + `poster.webp">
<link rel="preload" as="fetch" crossorigin href="` + base + `layers.json">
<title>`
	return bytes.Replace(html, []byte("<title>"), []byte(links), 1)
}
