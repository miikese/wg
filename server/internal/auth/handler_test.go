package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeRejectsInvalidRequests(t *testing.T) {
	for _, tc := range []struct {
		body, contentType string
		status            int
	}{
		{`{"name":"Hero","coins":999}`, "application/json", 400},
		{`{"name":"Hero","name":"Other"}`, "application/json", 400},
		{`{"Name":"Hero"}`, "application/json", 400},
		{`{"name":null}`, "application/json", 400},
		{`null`, "application/json", 400},
		{`{"name":"Hero"} {"name":"Other"}`, "application/json", 400},
		{`null`, "text/plain", 415}, {`{`, "application/json", 400},
		{`{"name":"` + strings.Repeat("a", 8192) + `"}`, "application/json", 413},
	} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.contentType)
		recorder := httptest.NewRecorder()
		var input struct {
			Name string `json:"name"`
		}
		if decode(recorder, req, &input) || recorder.Code != tc.status {
			t.Fatalf("decode status=%d want=%d", recorder.Code, tc.status)
		}
	}
}

func TestValidation(t *testing.T) {
	email, err := normalizeEmail("  Hero@EXAMPLE.COM  ")
	if err != nil || email != "hero@example.com" {
		t.Fatalf("email normalization: %s %v", email, err)
	}
	for _, email := range []string{"bad", "Display <hero@example.com>", "hero @example.com", "héro@example.com", strings.Repeat("a", 250) + "@example.com"} {
		if _, err := normalizeEmail(email); err == nil {
			t.Fatalf("invalid email accepted: %s", email)
		}
	}
	for _, name := range []string{"Abc", "Hero_42", "Hero-Test"} {
		if !validName(name) {
			t.Fatal("valid name rejected")
		}
	}
	for _, name := range []string{"ab", "Hero Space", " Hero", "Héro", strings.Repeat("a", 25)} {
		if validName(name) {
			t.Fatal("invalid name accepted")
		}
	}
}
