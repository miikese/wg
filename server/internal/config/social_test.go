package config

import "testing"

func TestSocialContentConfiguration(t *testing.T) {
	t.Setenv("SOCIAL_CONTENT_PATH", "content/social.json")
	cfg, err := Load()
	if err != nil || cfg.SocialContentPath != "content/social.json" {
		t.Fatal(cfg.SocialContentPath, err)
	}
	t.Setenv("SOCIAL_CONTENT_PATH", "/tmp/custom-social.json")
	cfg, err = Load()
	if err != nil || cfg.SocialContentPath != "/tmp/custom-social.json" {
		t.Fatal(cfg.SocialContentPath, err)
	}
	t.Setenv("SOCIAL_CONTENT_PATH", " ")
	if _, err = Load(); err == nil {
		t.Fatal("empty social path accepted")
	}
}
