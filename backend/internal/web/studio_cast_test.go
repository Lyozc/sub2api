//go:build embed

package web

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStudioCastSurvivesEmbeddedFrontendUpgrade(t *testing.T) {
	public := t.TempDir()
	dir := filepath.Join(public, "studio-cast", "v1")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	old := []byte("<head></head><body>old</body>")
	require.Equal(t, old, withStudioCast(old, public))
	for _, name := range studioCastFiles {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("invalid"), 0o600))
	}
	require.Equal(t, old, withStudioCast(old, public))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "layers.json"), []byte(`[{"name":"claude"},{"name":"astra"},{"name":"gemini"},{"name":"deepseek"}]`), 0o600))
	for _, page := range [][]byte{old, []byte("<head></head><body>new</body>")} {
		require.Contains(t, string(withStudioCast(page, public)), `<meta name="studio-cast" content="v1">`)
	}
	require.NoError(t, os.Remove(filepath.Join(dir, "credits.txt")))
	require.Equal(t, old, withStudioCast(old, public))
}
