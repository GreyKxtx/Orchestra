// Package config reads the settings of the service.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
)

// Config holds everything that differs between two installations.
type Config struct {
	Addr       string
	Database   string
	APIKey     string
	WebhookURL string
}

// FromEnv reads the settings from the environment.
func FromEnv() (Config, error) {
	cfg := Config{
		Addr:       or("PARCELS_ADDR", ":8080"),
		Database:   or("PARCELS_DB", "parcels.db"),
		APIKey:     os.Getenv("PARCELS_API_KEY"),
		WebhookURL: os.Getenv("PARCELS_WEBHOOK_URL"),
	}
	if cfg.APIKey == "" {
		return Config{}, errors.New("PARCELS_API_KEY is not set")
	}
	if cfg.WebhookURL != "" {
		if u, err := url.Parse(cfg.WebhookURL); err != nil || u.Host == "" {
			return Config{}, fmt.Errorf("PARCELS_WEBHOOK_URL is not an address: %q", cfg.WebhookURL)
		}
	}
	return cfg, nil
}

func or(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
