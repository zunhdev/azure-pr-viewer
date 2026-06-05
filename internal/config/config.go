// Package config resolves application settings from, in decreasing order of
// precedence: command-line flags, environment variables, an optional JSON
// config file, and built-in defaults.
package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Defaults.
const (
	defaultRefresh  = 60 * time.Second
	minRefresh      = 10 * time.Second
	defaultHTTPTime = 30 * time.Second
)

// Config holds the resolved application settings.
type Config struct {
	Org             string
	RefreshInterval time.Duration
	HTTPTimeout     time.Duration
	Notify          bool
	Debug           bool
	LogFile         string
}

// fileConfig is the on-disk JSON shape.
type fileConfig struct {
	Org            string `json:"org"`
	RefreshSeconds int    `json:"refreshSeconds"`
	Notify         *bool  `json:"notify"` // pointer so absence != false
}

// Load resolves configuration from args (excluding the program name) and the
// environment. It returns flag.ErrHelp when -h/-help was requested.
func Load(args []string) (Config, error) {
	// Start from defaults, then layer the file, env, and flags. Org has no
	// default — it identifies the user's Azure DevOps organization and must be
	// supplied via --org, AZDO_ORG, or the config file.
	cfg := Config{
		RefreshInterval: defaultRefresh,
		HTTPTimeout:     defaultHTTPTime,
		Notify:          true,
		LogFile:         defaultLogFile(),
	}

	if fc, err := loadFile(defaultConfigPath()); err != nil {
		return Config{}, err
	} else if fc != nil {
		if fc.Org != "" {
			cfg.Org = fc.Org
		}
		if fc.RefreshSeconds > 0 {
			cfg.RefreshInterval = time.Duration(fc.RefreshSeconds) * time.Second
		}
		if fc.Notify != nil {
			cfg.Notify = *fc.Notify
		}
	}

	applyEnv(&cfg)

	// Flags override everything; their defaults are the values resolved so far.
	fs := flag.NewFlagSet("prviewer", flag.ContinueOnError)
	org := fs.String("org", cfg.Org, "Azure DevOps organization name")
	refresh := fs.Duration("refresh", cfg.RefreshInterval, "auto-refresh interval (e.g. 30s, 2m)")
	notify := fs.Bool("notify", cfg.Notify, "desktop notifications for new reviews/comments (--notify=false to disable)")
	debug := fs.Bool("debug", cfg.Debug, "write debug logs to the log file")
	logFile := fs.String("log-file", cfg.LogFile, "path for debug logs")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	cfg.Org = *org
	cfg.RefreshInterval = *refresh
	cfg.Notify = *notify
	cfg.Debug = *debug
	cfg.LogFile = *logFile

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	if c.Org == "" {
		return errors.New("organization is required (set --org, AZDO_ORG, or the config file)")
	}
	if c.RefreshInterval < minRefresh {
		return fmt.Errorf("refresh interval too small: minimum is %s", minRefresh)
	}
	return nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("AZDO_ORG"); v != "" {
		cfg.Org = v
	}
	if v := os.Getenv("AZDO_REFRESH"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.RefreshInterval = d
		}
	}
	if v := os.Getenv("AZDO_DEBUG"); v == "1" || v == "true" {
		cfg.Debug = true
	}
	if v := os.Getenv("AZDO_NOTIFY"); v == "0" || v == "false" || v == "no" {
		cfg.Notify = false
	}
}

// loadFile reads the optional JSON config. A missing file is not an error.
func loadFile(path string) (*fileConfig, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading config %s: %w", path, err)
	}
	var fc fileConfig
	if err := json.Unmarshal(data, &fc); err != nil {
		return nil, fmt.Errorf("parsing config %s: %w", path, err)
	}
	return &fc, nil
}

// defaultConfigPath returns ~/.config/azure-pr-viewer/config.json (honoring
// XDG_CONFIG_HOME).
func defaultConfigPath() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "azure-pr-viewer", "config.json")
}

// defaultLogFile returns a path under the OS cache/temp dir.
func defaultLogFile() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "azure-pr-viewer", "debug.log")
}
