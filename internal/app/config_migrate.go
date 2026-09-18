package app

import (
	"strings"

	"zapret-manager/internal/dns"
)

const migrationDNSYandex118 = "dns-yandex-default-1.1.8"

type configMigrationResult struct {
	needsSave         bool
	dnsProfileChanged bool
}

func applyConfigMigrations(cfg *Config) configMigrationResult {
	if cfg.Migrations == nil {
		cfg.Migrations = map[string]bool{}
	}
	if cfg.Migrations[migrationDNSYandex118] {
		return configMigrationResult{}
	}
	cfg.Migrations[migrationDNSYandex118] = true

	res := configMigrationResult{needsSave: true}
	if strings.EqualFold(strings.TrimSpace(cfg.DNSProfile), dns.IDCloudflare) {
		cfg.DNSProfile = dns.IDYandex
		res.dnsProfileChanged = true
	}
	return res
}
