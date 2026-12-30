package config

import (
	"os"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	dir := os.Getenv("CONFIG_DIR")
	if dir == "" {
		dir = "../../../configs"
	}
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Matching.MaxAge != 30*time.Second {
		t.Fatal(c.Matching.MaxAge)
	}
	c.Matching.Strategy = "invalid"
	if c.validate() == nil {
		t.Fatal("accepted an unknown strategy")
	}
	c.Matching.Strategy = "batched"
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	window := c.Matching.BatchWindow
	c.Matching.BatchWindow = 0
	if c.validate() == nil {
		t.Fatal("accepted a zero window")
	}
	c.Matching.BatchWindow = window
	c.Matching.MaxAge += time.Nanosecond
	if c.validate() == nil {
		t.Fatal("allowed stale driver locations")
	}
}
