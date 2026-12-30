// Package config reads the site settings from config.yaml and the secrets and
// runtime knobs from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Site struct {
		Title    string `yaml:"title"`
		Tagline  string `yaml:"tagline"`
		Timezone string `yaml:"timezone"`
		HomeURL  string `yaml:"home_url"`
	} `yaml:"site"`
	Dinner struct {
		Weekday    string `yaml:"weekday"`
		Time       string `yaml:"time"`
		WeeksAhead int    `yaml:"weeks_ahead"`
	} `yaml:"dinner"`

	Location *time.Location `yaml:"-"`
	Day      time.Weekday   `yaml:"-"`
}

var weekdays = map[string]time.Weekday{
	"sunday": time.Sunday, "monday": time.Monday, "tuesday": time.Tuesday,
	"wednesday": time.Wednesday, "thursday": time.Thursday, "friday": time.Friday,
	"saturday": time.Saturday,
}

// Load reads and validates path, filling in defaults for what is left out.
func Load(path string) (*Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if c.Site.Title == "" {
		c.Site.Title = "Middagsrouletten"
	}
	if c.Site.Timezone == "" {
		c.Site.Timezone = "Europe/Stockholm"
	}
	if c.Location, err = time.LoadLocation(c.Site.Timezone); err != nil {
		return nil, fmt.Errorf("site.timezone: %w", err)
	}
	if c.Dinner.Weekday == "" {
		c.Dinner.Weekday = "saturday"
	}
	d, ok := weekdays[strings.ToLower(c.Dinner.Weekday)]
	if !ok {
		return nil, fmt.Errorf("dinner.weekday: %q is not a weekday", c.Dinner.Weekday)
	}
	c.Day = d
	if c.Dinner.Time == "" {
		c.Dinner.Time = "17:00"
	}
	if _, err := time.Parse("15:04", c.Dinner.Time); err != nil {
		return nil, fmt.Errorf("dinner.time: %q is not HH:MM", c.Dinner.Time)
	}
	if c.Dinner.WeeksAhead <= 0 {
		c.Dinner.WeeksAhead = 10
	}
	return &c, nil
}

// Runtime is what comes from the environment.
type Runtime struct {
	ConfigPath    string
	DBPath        string
	ListenAddr    string
	BaseURL       string
	Password      string
	SessionSecret string
	SessionMaxAge time.Duration
	Demo          bool
}

func LoadRuntime() (Runtime, error) {
	rt := Runtime{
		ConfigPath:    env("CONFIG_PATH", "config.yaml"),
		DBPath:        env("DB_PATH", "data/roulette.db"),
		ListenAddr:    env("LISTEN_ADDR", ":8080"),
		BaseURL:       env("BASE_URL", "http://localhost:8080"),
		Password:      os.Getenv("ROULETTE_PASSWORD"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		Demo:          os.Getenv("DEMO") == "true",
	}
	days, err := strconv.Atoi(env("SESSION_DAYS", "180"))
	if err != nil || days <= 0 {
		return rt, fmt.Errorf("SESSION_DAYS: %q is not a positive number", os.Getenv("SESSION_DAYS"))
	}
	rt.SessionMaxAge = time.Duration(days) * 24 * time.Hour
	if rt.Demo {
		// The demo announces its own password on every page; never let a
		// real one leak into it, and never ask for one.
		rt.Password = "demo"
	}
	if rt.Password == "" {
		return rt, errors.New("ROULETTE_PASSWORD is not set (or run with -demo)")
	}
	return rt, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
