package db

import (
	"strings"
	"testing"
)

func TestConnString(t *testing.T) {
	cfg := Config{
		Host:     "postgres.postgres.svc.cluster.local",
		Port:     "5432",
		User:     "postgres",
		Password: "s3cr3t/p@ss",
		Database: "water_sources",
		SSLMode:  "disable",
	}
	got := cfg.ConnString("water_sources")
	if !strings.HasPrefix(got, "postgres://postgres:s3cr3t%2Fp%40ss@postgres.postgres.svc.cluster.local:5432/water_sources") {
		t.Fatalf("unexpected conn string: %s", got)
	}
	if !strings.Contains(got, "sslmode=disable") {
		t.Fatalf("missing sslmode in conn string: %s", got)
	}
}

func TestValidDBName(t *testing.T) {
	if !validDBName.MatchString("water_sources") {
		t.Fatalf("expected water_sources to be valid")
	}
	if validDBName.MatchString("water-sources; DROP TABLE x") {
		t.Fatalf("expected SQL injection db name to be rejected")
	}
}
