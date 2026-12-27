//go:build embed

package web

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const logoPrefix = "/site-branding/logo-"

type publicAsset struct {
	path        string
	contentType string
	body        []byte
}

func (a *publicAsset) serve(c *gin.Context) {
	if a == nil {
		serveMissingAsset(c)
		return
	}
	c.Header("Cache-Control", staticAssetsCacheControl)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, a.contentType, a.body)
	c.Abort()
}

// Only rewrite large raster data URLs in the injected settings. Keep the
// original settings/API intact and never serve active content on the site origin.
func extractLogo(settings []byte, logo string) ([]byte, *publicAsset) {
	if len(logo) < 4096 || !strings.HasPrefix(logo, "data:image/") {
		return settings, nil
	}
	header, encoded, ok := strings.Cut(logo, ",")
	if !ok {
		return settings, nil
	}
	ext := map[string]string{
		"data:image/jpeg;base64": "jpg", "data:image/png;base64": "png",
		"data:image/webp;base64": "webp", "data:image/gif;base64": "gif",
	}[header]
	if ext == "" {
		return settings, nil
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return settings, nil
	}
	kind := http.DetectContentType(data)
	if header != "data:"+kind+";base64" {
		return settings, nil
	}
	hash := sha256.Sum256(data)
	path := logoPrefix + hex.EncodeToString(hash[:12]) + "." + ext
	var fields map[string]json.RawMessage
	if json.Unmarshal(settings, &fields) != nil {
		return settings, nil
	}
	fields["site_logo"], _ = json.Marshal(path)
	updated, err := json.Marshal(fields)
	if err != nil {
		return settings, nil
	}
	return updated, &publicAsset{path, kind, data}
}
