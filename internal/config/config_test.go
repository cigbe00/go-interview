package config

import (
	"reflect"
	"testing"
)

func TestLoadAllowedOrigins(t *testing.T) {
	t.Setenv("ALLOWED_ORIGINS", " https://app.example.com, http://localhost:5173,https://app.example.com, ")

	cfg := Load()
	want := []string{"https://app.example.com", "http://localhost:5173"}
	if !reflect.DeepEqual(cfg.AllowedOrigins, want) {
		t.Fatalf("allowed origins = %v, want %v", cfg.AllowedOrigins, want)
	}
}

func TestLoadAllowedOriginsUsesDefault(t *testing.T) {
	t.Setenv("ALLOWED_ORIGINS", "")

	cfg := Load()
	want := []string{"http://localhost:3000"}
	if !reflect.DeepEqual(cfg.AllowedOrigins, want) {
		t.Fatalf("allowed origins = %v, want %v", cfg.AllowedOrigins, want)
	}
}
