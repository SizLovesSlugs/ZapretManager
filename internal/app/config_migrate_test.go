package app

import (
	"testing"

	"zapret-manager/internal/dns"
	"zapret-manager/internal/hosts"
	"zapret-manager/internal/zapret"
)

func TestApplyConfigMigrationsDNSYandex118(t *testing.T) {
	t.Run("cloudflare once", func(t *testing.T) {
		cfg := Config{DNSProfile: dns.IDCloudflare}
		res := applyConfigMigrations(&cfg)
		if !res.needsSave || !res.dnsProfileChanged {
			t.Fatalf("needsSave=%v dnsChanged=%v", res.needsSave, res.dnsProfileChanged)
		}
		if cfg.DNSProfile != dns.IDYandex {
			t.Fatalf("profile=%q want yandex", cfg.DNSProfile)
		}
		if !cfg.Migrations[migrationDNSYandex118] {
			t.Fatal("migration flag not set")
		}

		res2 := applyConfigMigrations(&cfg)
		if res2.needsSave || res2.dnsProfileChanged {
			t.Fatalf("second run should noop: %+v", res2)
		}
	})

	t.Run("google unchanged", func(t *testing.T) {
		cfg := Config{DNSProfile: dns.IDGoogle}
		res := applyConfigMigrations(&cfg)
		if !res.needsSave || res.dnsProfileChanged {
			t.Fatalf("needsSave=%v dnsChanged=%v", res.needsSave, res.dnsProfileChanged)
		}
		if cfg.DNSProfile != dns.IDGoogle {
			t.Fatalf("profile=%q", cfg.DNSProfile)
		}
	})

	t.Run("manual cloudflare after migration", func(t *testing.T) {
		cfg := Config{
			DNSProfile: dns.IDCloudflare,
			Migrations: map[string]bool{
				migrationDNSYandex118:   true,
				migrationGamesAll119:    true,
				migrationGamesOnly119:   true,
				migrationGeoHideBest119: true,
			},
		}
		res := applyConfigMigrations(&cfg)
		if res.needsSave || res.dnsProfileChanged || res.gameStrategiesChanged {
			t.Fatalf("already migrated: %+v", res)
		}
		if cfg.DNSProfile != dns.IDCloudflare {
			t.Fatalf("profile=%q", cfg.DNSProfile)
		}
	})
}

func TestApplyConfigMigrationsGames119(t *testing.T) {
	cfg := Config{
		DNSProfile: dns.IDGoogle,
		Migrations: map[string]bool{migrationDNSYandex118: true},
		GameStrategies: map[string]bool{
			"siz-loves-dbd-1":           false,
			"siz-loves-rocket-league-1": false,
		},
	}
	res := applyConfigMigrations(&cfg)
	if !res.needsSave || !res.gameStrategiesChanged || res.dnsProfileChanged {
		t.Fatalf("%+v", res)
	}
	if cfg.DNSProfile != dns.IDGoogle {
		t.Fatalf("profile=%q", cfg.DNSProfile)
	}
	if len(zapret.GameStrategies()) < 3 {
		t.Fatal("expected all games plus dbd and rocket league")
	}
	for _, g := range zapret.GameStrategies() {
		want := g.ID == zapret.AllGamesStrategyID
		if cfg.GameStrategies[g.ID] != want {
			t.Fatalf("%s enabled=%v want %v", g.ID, cfg.GameStrategies[g.ID], want)
		}
	}

	cfg.GameStrategies[zapret.AllGamesStrategyID] = false
	cfg.GameStrategies["siz-loves-dbd-1"] = true
	cfg.GameStrategies["siz-loves-rocket-league-1"] = true
	res2 := applyConfigMigrations(&cfg)
	if res2.needsSave || res2.gameStrategiesChanged {
		t.Fatalf("second run should noop: %+v", res2)
	}
	if cfg.GameStrategies[zapret.AllGamesStrategyID] {
		t.Fatal("turned all games back on")
	}
	if !cfg.GameStrategies["siz-loves-dbd-1"] || !cfg.GameStrategies["siz-loves-rocket-league-1"] {
		t.Fatal("specific game flags changed on second run")
	}
}

func TestApplyConfigMigrationsGamesOnlyAfterAllThree(t *testing.T) {
	cfg := Config{
		DNSProfile: dns.IDYandex,
		Migrations: map[string]bool{
			migrationDNSYandex118: true,
			migrationGamesAll119:  true,
		},
		GameStrategies: map[string]bool{
			zapret.AllGamesStrategyID:   true,
			"siz-loves-dbd-1":           true,
			"siz-loves-rocket-league-1": true,
		},
	}
	res := applyConfigMigrations(&cfg)
	if !res.needsSave || !res.gameStrategiesChanged {
		t.Fatalf("%+v", res)
	}
	for _, g := range zapret.GameStrategies() {
		want := g.ID == zapret.AllGamesStrategyID
		if cfg.GameStrategies[g.ID] != want {
			t.Fatalf("%s enabled=%v want %v", g.ID, cfg.GameStrategies[g.ID], want)
		}
	}
	got := normalizeGameStrategies(cfg.GameStrategies)
	if !got[zapret.AllGamesStrategyID] || got["siz-loves-dbd-1"] || got["siz-loves-rocket-league-1"] {
		t.Fatalf("normalized: %v", got)
	}
}

func TestApplyConfigMigrationsGeoHideBest(t *testing.T) {
	cfg := Config{
		DNSProfile: dns.IDGoogle,
		GeoProxy:   "5.175.161.40",
		Migrations: map[string]bool{
			migrationDNSYandex118: true,
			migrationGamesAll119:  true,
			migrationGamesOnly119: true,
		},
	}
	res := applyConfigMigrations(&cfg)
	if !res.needsSave || !res.geoProxyChanged || res.dnsProfileChanged || res.gameStrategiesChanged {
		t.Fatalf("%+v", res)
	}
	if cfg.GeoProxy != hosts.DefaultProxyIP {
		t.Fatalf("proxy=%s want %s", cfg.GeoProxy, hosts.DefaultProxyIP)
	}

	cfg.GeoProxy = "5.175.161.3"
	res2 := applyConfigMigrations(&cfg)
	if res2.needsSave || res2.geoProxyChanged {
		t.Fatalf("second run should noop: %+v", res2)
	}
	if cfg.GeoProxy != "5.175.161.3" {
		t.Fatalf("user choice overwritten: %s", cfg.GeoProxy)
	}
}
