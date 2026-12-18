package setting

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/ini.v1"
)

func TestReadQueryHistorySettings(t *testing.T) {
	load := func(t *testing.T, body string) (*Cfg, error) {
		t.Helper()
		f, err := ini.Load([]byte(body))
		require.NoError(t, err)
		cfg := &Cfg{}
		return cfg, readQueryHistorySettings(f.Section("query_history"), cfg)
	}

	t.Run("defaults when keys absent", func(t *testing.T) {
		cfg, err := load(t, "")
		require.NoError(t, err)
		require.Equal(t, 14, cfg.QueryHistoryRetentionDays)
		require.Equal(t, 200000, cfg.QueryHistoryMaxRows)
		require.Equal(t, 150000, cfg.QueryHistoryMaxStarredRows)
	})

	t.Run("zero values are accepted", func(t *testing.T) {
		cfg, err := load(t, "[query_history]\nretention_days = 0\nmax_rows = 0\nmax_starred_rows = 0\n")
		require.NoError(t, err)
		require.Equal(t, 0, cfg.QueryHistoryRetentionDays)
		require.Equal(t, 0, cfg.QueryHistoryMaxRows)
		require.Equal(t, 0, cfg.QueryHistoryMaxStarredRows)
	})

	t.Run("retention maximum is accepted", func(t *testing.T) {
		cfg, err := load(t, "[query_history]\nretention_days = 3650\n")
		require.NoError(t, err)
		require.Equal(t, 3650, cfg.QueryHistoryRetentionDays)
	})

	invalid := map[string]struct {
		body string
		key  string
	}{
		"negative retention":   {"[query_history]\nretention_days = -1\n", "retention_days"},
		"negative max_rows":    {"[query_history]\nmax_rows = -5\n", "max_rows"},
		"negative starred":     {"[query_history]\nmax_starred_rows = -5\n", "max_starred_rows"},
		"non-integer max_rows": {"[query_history]\nmax_rows = 1.5\n", "max_rows"},
		"text retention":       {"[query_history]\nretention_days = forever\n", "retention_days"},
		"retention above 3650": {"[query_history]\nretention_days = 3651\n", "retention_days"},
		"non-integer starred":  {"[query_history]\nmax_starred_rows = 10k\n", "max_starred_rows"},
	}
	for name, tc := range invalid {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, tc.body)
			require.Error(t, err)
			require.Contains(t, err.Error(), tc.key)
		})
	}
}
