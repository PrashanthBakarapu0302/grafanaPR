package setting

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadMaxRequestBodySettings(t *testing.T) {
	t.Run("defaults to no limit and no exemptions", func(t *testing.T) {
		cfg, err := NewCfgFromBytes([]byte(``))
		require.NoError(t, err)

		assert.Equal(t, int64(0), cfg.MaxRequestBodyBytes)
		assert.Empty(t, cfg.MaxRequestBodyExemptPaths)
	})

	t.Run("parses the limit and exempt paths", func(t *testing.T) {
		iniContent := `
[server]
max_request_body_bytes = 1048576
max_request_body_exempt_paths = /api/ds, /api/upload  /api/import
`
		cfg, err := NewCfgFromBytes([]byte(iniContent))
		require.NoError(t, err)

		assert.Equal(t, int64(1048576), cfg.MaxRequestBodyBytes)
		assert.Equal(t, []string{"/api/ds", "/api/upload", "/api/import"}, cfg.MaxRequestBodyExemptPaths)
	})

	t.Run("zero is accepted and means no limit", func(t *testing.T) {
		cfg, err := NewCfgFromBytes([]byte("[server]\nmax_request_body_bytes = 0\n"))
		require.NoError(t, err)
		assert.Equal(t, int64(0), cfg.MaxRequestBodyBytes)
	})

	t.Run("negative value fails config load", func(t *testing.T) {
		_, err := NewCfgFromBytes([]byte("[server]\nmax_request_body_bytes = -1\n"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "max_request_body_bytes must be >= 0")
	})

	t.Run("non-integer value fails config load", func(t *testing.T) {
		_, err := NewCfgFromBytes([]byte("[server]\nmax_request_body_bytes = 10MB\n"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "max_request_body_bytes must be an integer")
	})
}
