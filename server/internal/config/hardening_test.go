package config

import "testing"

func TestHardeningConfiguration(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.1/32, ::1/128")
	cfg, err := Load()
	if err != nil || len(cfg.TrustedProxyCIDRs) != 2 || cfg.APIRateLimit != 300 || cfg.WSMaxConnections != 1024 || cfg.WSMaxPerPlayer != 2 {
		t.Fatalf("hardening defaults: %v", err)
	}
	for _, tc := range []struct{ key, value string }{
		{"TRUSTED_PROXY_CIDRS", "0.0.0.0/0"}, {"TRUSTED_PROXY_CIDRS", "::/0"}, {"TRUSTED_PROXY_CIDRS", "localhost"},
		{"TRUSTED_PROXY_CIDRS", "127.0.0.1/32,"}, {"API_RATE_LIMIT", "0"}, {"API_RATE_WINDOW", "0s"},
		{"API_RATE_WINDOW", "25h"}, {"WS_MAX_CONNECTIONS", "0"}, {"WS_MAX_CONNECTIONS", "bad"}, {"WS_MAX_PER_PLAYER", "1025"},
	} {
		t.Run(tc.key+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("invalid hardening config accepted")
			}
		})
	}
}
