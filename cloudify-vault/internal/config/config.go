package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Vault VaultConfig
	NNTP  NNTPConfig
}

type VaultConfig struct {
	Port          int
	PublicBaseURL string
	DBPath        string
	NZBDir        string
	FilesDir      string
	TmpDir        string
	ShareTTL      time.Duration
	APIKey        string
}

type NNTPConfig struct {
	Host        string
	Port        int
	TLS         bool
	User        string
	Pass        string
	Connections int
	Newsgroup   string
}

func Load() (*Config, error) {
	cfg := &Config{
		Vault: VaultConfig{
			Port:          envInt("VAULT_PORT", 8090),
			PublicBaseURL: envStr("VAULT_PUBLIC_BASE_URL", "http://localhost:8090"),
			DBPath:        envStr("VAULT_DB_PATH", "/data/vault/vault.db"),
			NZBDir:        envStr("VAULT_NZB_DIR", "/data/vault/nzb"),
			FilesDir:      envStr("VAULT_FILES_DIR", "/data/vault/files"),
			TmpDir:        envStr("VAULT_TMP_DIR", "/data/vault/tmp"),
			ShareTTL:      time.Duration(envInt("VAULT_SHARE_TTL_DAYS", 30)) * 24 * time.Hour,
			APIKey:        envStr("VAULT_API_KEY", ""),
		},
		NNTP: NNTPConfig{
			Host:        envStr("NNTP_HOST", ""),
			Port:        envInt("NNTP_PORT", 563),
			TLS:         envBool("NNTP_TLS", true),
			User:        envStr("NNTP_USER", ""),
			Pass:        envStr("NNTP_PASS", ""),
			Connections: envInt("NNTP_CONNECTIONS", 8),
			Newsgroup:   envStr("NNTP_NEWSGROUP", "alt.binaries.test"),
		},
	}
	return cfg, cfg.Validate()
}

func (c *Config) Validate() error {
	var missing []string
	if c.NNTP.Host == "" {
		missing = append(missing, "NNTP_HOST")
	}
	if c.NNTP.User == "" {
		missing = append(missing, "NNTP_USER")
	}
	if c.NNTP.Pass == "" {
		missing = append(missing, "NNTP_PASS")
	}
	if len(missing) > 0 {
		return fmt.Errorf("config: missing required env vars: %s", strings.Join(missing, ", "))
	}
	return nil
}

func envStr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		switch strings.ToLower(v) {
		case "true", "1", "yes", "on":
			return true
		case "false", "0", "no", "off":
			return false
		}
	}
	return fallback
}
