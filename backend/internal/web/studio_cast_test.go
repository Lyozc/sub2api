//go:build embed

package web

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStudioCastSurvivesEmbeddedFrontendUpgrade(t *testing.T) {
	public := t.TempDir()
	dir := filepath.Join(public, "studio-cast", "v1")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	old := []byte("<head></head><body>old</body>")
	require.Equal(t, old, loadStudioCast(public).mark(old))
	for _, name := range studioCastFiles {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("invalid"), 0o600))
	}
	require.Equal(t, old, loadStudioCast(public).mark(old))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "layers.json"), []byte(`[{"name":"claude"},{"name":"astra"},{"name":"gemini"},{"name":"deepseek"}]`), 0o600))
	for _, page := range [][]byte{old, []byte("<head></head><body>new</body>")} {
		require.Contains(t, string(loadStudioCast(public).mark(page)), `<meta name="studio-cast" content="v1" data-revision="`)
	}
	require.NoError(t, os.Remove(filepath.Join(dir, "credits.txt")))
	require.Equal(t, old, loadStudioCast(public).mark(old))
}

func testAssetRequest(router http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestWelcomePreloadAndVersionedCast(t *testing.T) {
	public := t.TempDir()
	dir := filepath.Join(public, "studio-cast", "v1")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	for _, name := range studioCastFiles {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("[]"), 0o600))
	}
	provider := &mockSettingsProvider{settings: map[string]any{}}
	server, err := NewFrontendServer(provider)
	require.NoError(t, err)
	server.overrideDir = public
	server.cast = loadStudioCast(public)
	server.baseHTML = server.cast.mark(server.baseHTML)
	router := gin.New()
	router.Use(server.Middleware())
	get := func(path string) *httptest.ResponseRecorder { return testAssetRequest(router, path) }
	base := castRoot + server.cast.revision + "/"
	other := get("/studio")
	require.NotContains(t, other.Body.String(), base)
	for _, route := range []string{"/home", "/", "/home/"} {
		w := get(route)
		require.NotEqual(t, other.Header().Get("ETag"), w.Header().Get("ETag"))
		for _, name := range []string{"phone.webp", "mid.webp", "poster.webp", "layers.json"} {
			require.Contains(t, w.Body.String(), base+name)
			asset := get(base + name)
			require.Equal(t, 200, asset.Code)
			require.Equal(t, staticAssetsCacheControl, asset.Header().Get("Cache-Control"))
			require.Equal(t, "[]", asset.Body.String())
		}
	}
	require.Equal(t, 1, provider.called)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "poster.webp"), []byte("changed"), 0o600))
	require.NotEqual(t, server.cast.revision, loadStudioCast(public).revision)
	require.Equal(t, "[]", get(base+"poster.webp").Body.String())
	raw := get(castRoot + "poster.webp")
	require.Equal(t, "changed", raw.Body.String())
	require.Empty(t, raw.Header().Get("Cache-Control"))
	for _, path := range []string{base + "unknown.webp", castRoot + "wrong/layers.json"} {
		w := get(path)
		require.Equal(t, 404, w.Code)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	}
	for _, settings := range []map[string]any{{"compact_home_enabled": true}, {"home_content": "custom"}} {
		server.InvalidateCache()
		provider.settings = settings
		require.NotContains(t, get("/home").Body.String(), base)
	}
}

func TestLargeLogoIsServedOnceAsRaster(t *testing.T) {
	data := append([]byte("\xff\xd8\xff"), bytes.Repeat([]byte{1}, 5000)...)
	logo := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data)
	provider := &mockSettingsProvider{settings: map[string]string{"site_logo": logo, "site_name": "Test"}}
	server, err := NewFrontendServer(provider)
	require.NoError(t, err)
	router := gin.New()
	router.Use(server.Middleware())
	get := func(path string) *httptest.ResponseRecorder { return testAssetRequest(router, path) }
	page := get("/home")
	require.NotContains(t, page.Body.String(), "data:image/jpeg")
	require.Contains(t, page.Body.String(), `"site_name":"Test"`)
	require.NotNil(t, server.cache.Get().Logo)
	path := server.cache.Get().Logo.path
	require.Equal(t, 2, strings.Count(page.Body.String(), path))
	server.InvalidateCache()
	w := get(path)
	require.Equal(t, staticAssetsCacheControl, w.Header().Get("Cache-Control"))
	require.Equal(t, "image/jpeg", w.Header().Get("Content-Type"))
	require.Equal(t, data, w.Body.Bytes())
	provider.settings = map[string]string{"site_logo": "/new.png"}
	server.InvalidateCache()
	require.Equal(t, 404, get(path).Code)
	require.Contains(t, get("/home").Body.String(), "/new.png")
	for _, v := range []string{"data:image/png;base64,abc", strings.Replace(logo, "jpeg", "png", 1), "data:image/svg+xml;base64," + strings.Repeat("A", 5000)} {
		_, asset := extractLogo([]byte("{}"), v)
		require.Nil(t, asset)
	}
}
