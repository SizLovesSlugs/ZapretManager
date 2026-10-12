package app

import (
	"strings"

	"zapret-manager/internal/dns"
	"zapret-manager/internal/hosts"
	"zapret-manager/internal/zapret"
)

const migrationDNSYandex118 = "dns-yandex-default-1.1.8"
const migrationGamesAll119 = "siz-loves-all-games-1.1.9"
const migrationGeoHideBest119 = "geohide-best-default-1.1.9"

type configMigrationResult struct {
	needsSave             bool
	dnsProfileChanged     bool
	gameStrategiesChanged bool
	geoProxyChanged       bool
}

func applyConfigMigrations(cfg *Config) configMigrationResult {
	if cfg.Migrations == nil {
		cfg.Migrations = map[string]bool{}
	}
	var res configMigrationResult
	if !cfg.Migrations[migrationDNSYandex118] {
		cfg.Migrations[migrationDNSYandex118] = true
		res.needsSave = true
		if strings.EqualFold(strings.TrimSpace(cfg.DNSProfile), dns.IDCloudflare) {
			cfg.DNSProfile = dns.IDYandex
			res.dnsProfileChanged = true
		}
	}
	if !cfg.Migrations[migrationGamesAll119] {
		cfg.Migrations[migrationGamesAll119] = true
		res.needsSave = true
		res.gameStrategiesChanged = true
		if cfg.GameStrategies == nil {
			cfg.GameStrategies = map[string]bool{}
		}
		for _, g := range zapret.GameStrategies() {
			cfg.GameStrategies[g.ID] = g.ID == zapret.AllGamesStrategyID
		}
	}
	if !cfg.Migrations[migrationGeoHideBest119] {
		cfg.Migrations[migrationGeoHideBest119] = true
		res.needsSave = true
		res.geoProxyChanged = true
		cfg.GeoProxy = hosts.DefaultProxyIP
	}
	return res
}
