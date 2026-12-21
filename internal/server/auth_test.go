package server

import (
	"database/sql"
	"path/filepath"
	"testing"

	dbstore "github.com/live-control/internal/db_store"
)

func setupTestDB(t *testing.T) {
	t.Helper()

	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	dbstore.DB = db

	if err := dbstore.CreateTables(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateAuth(t *testing.T) {
	setupTestDB(t)

	if err := dbstore.AddRemoteUser("doctor@example.com", "1234"); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		email   string
		code    string
		wantErr bool
	}{
		{"correct credentials", "doctor@example.com", "1234", false},
		{"wrong email", "other@example.com", "1234", true},
		{"wrong code", "doctor@example.com", "0000", true},
		{"empty credentials", "", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAuth(tc.email, tc.code)

			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
