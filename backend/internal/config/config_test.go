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
	c.Matching.MaxAge += time.Nanosecond
	if c.validate() == nil {
		t.Fatal("allowed stale driver locations")
	}
}
