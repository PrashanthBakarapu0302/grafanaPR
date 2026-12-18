package setting

import (
	"fmt"
	"strconv"

	"gopkg.in/ini.v1"
)

// maxQueryHistoryRetentionDays bounds retention_days so a typo cannot ask for an
// effectively unbounded cutoff; anything above it is a configuration error.
const maxQueryHistoryRetentionDays = 3650

// readQueryHistorySettings parses the retention and row-limit keys of [query_history].
// A value of 0 disables that step; negative or non-integer values fail the load.
func readQueryHistorySettings(section *ini.Section, cfg *Cfg) error {
	var err error
	if cfg.QueryHistoryRetentionDays, err = readQueryHistoryInt(section, "retention_days", 14, maxQueryHistoryRetentionDays); err != nil {
		return err
	}
	if cfg.QueryHistoryMaxRows, err = readQueryHistoryInt(section, "max_rows", 200000, 0); err != nil {
		return err
	}
	if cfg.QueryHistoryMaxStarredRows, err = readQueryHistoryInt(section, "max_starred_rows", 150000, 0); err != nil {
		return err
	}
	return nil
}

// readQueryHistoryInt reads a non-negative decimal integer, using def when the key is absent.
// max is an upper bound when positive; 0 means unbounded.
func readQueryHistoryInt(section *ini.Section, key string, def, max int) (int, error) {
	if !section.HasKey(key) {
		return def, nil
	}
	raw := section.Key(key).String()
	v, err := strconv.ParseInt(raw, 10, 0)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("[query_history] %s must be a non-negative integer, got %q", key, raw)
	}
	if max > 0 && v > int64(max) {
		return 0, fmt.Errorf("[query_history] %s must be at most %d, got %d", key, max, v)
	}
	return int(v), nil
}
