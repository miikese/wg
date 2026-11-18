package config

import "testing"

func TestBrowserHubContentPath(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("BROWSER_HUB_CONTENT_PATH", "/tmp/custom-browser-hub.json")
	cfg, err := Load()
	if err != nil || cfg.BrowserHubContentPath != "/tmp/custom-browser-hub.json" {
		t.Fatal(cfg.BrowserHubContentPath, err)
	}
	t.Setenv("BROWSER_HUB_CONTENT_PATH", " ")
	if _, err := Load(); err == nil {
		t.Fatal("empty browser content path accepted")
	}
}
