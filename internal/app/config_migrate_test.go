package app

import (
	"testing"

	"zapret-manager/internal/dns"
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
			Migrations: map[string]bool{migrationDNSYandex118: true},
		}
		res := applyConfigMigrations(&cfg)
		if res.needsSave || res.dnsProfileChanged {
			t.Fatalf("already migrated: %+v", res)
		}
		if cfg.DNSProfile != dns.IDCloudflare {
			t.Fatalf("profile=%q", cfg.DNSProfile)
		}
	})
}
