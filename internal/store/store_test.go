package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/MrNechev/CiganskaTorba/internal/store/db"
)

// OpenTest opens a migrated database in a temp dir.
func TestOpenMigrates(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, db.SetSettingParams{Key: "k", Value: "v"}); err != nil {
		t.Fatal(err)
	}
	v, err := s.GetSetting(ctx, "k")
	if err != nil || v != "v" {
		t.Fatalf("got %q %v", v, err)
	}
	_ = s.Close()
	// re-open: migrations are idempotent
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
}
