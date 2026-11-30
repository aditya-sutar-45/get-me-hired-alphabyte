package main

import (
	"net/url"
	"reflect"
	"testing"
)

func TestDatabaseConnectionURLPreservesTLSAndOtherParameters(t *testing.T) {
	got, err := databaseConnectionURL("postgres://db.example/app?application_name=api&sslmode=verify-full&sslrootcert=%2Fcerts%2Fca.pem", "", "")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("application_name") != "api" || query.Get("sslmode") != "verify-full" || query.Get("sslrootcert") != "/certs/ca.pem" {
		t.Fatalf("database URL parameters were not preserved: %s", got)
	}
}

func TestDatabaseConnectionURLAppliesOptionalOverrides(t *testing.T) {
	got, err := databaseConnectionURL("postgres://db.example/app?application_name=api&sslmode=prefer", "require", "/run/secrets/ca.pem")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("application_name") != "api" || query.Get("sslmode") != "require" || query.Get("sslrootcert") != "/run/secrets/ca.pem" {
		t.Fatalf("overrides were not applied while preserving parameters: %s", got)
	}
}

func TestConfiguredOrigins(t *testing.T) {
	if got := configuredOrigins(""); !reflect.DeepEqual(got, []string{"http://localhost:5173"}) {
		t.Fatalf("unexpected default origins: %#v", got)
	}
	want := []string{"https://app.example", "https://admin.example"}
	if got := configuredOrigins(" https://app.example, ,https://admin.example "); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected configured origins: got %#v want %#v", got, want)
	}
}
