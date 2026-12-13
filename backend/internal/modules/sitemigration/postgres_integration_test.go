//go:build integration

package sitemigration_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/infrastructure/repository"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pgsql"
)

// Existing opt-in DSNs point to pre-migrated fixtures. Only bootstrap a fresh,
// disposable database when explicitly requested by the integration job.
func TestMain(m *testing.M) {
	if os.Getenv("SITE_MIGRATION_TEST_BOOTSTRAP") == "1" {
		if err := bootstrapSiteFixture(); err != nil {
			fmt.Fprintln(os.Stderr, "site migration fixture:", err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

func bootstrapSiteFixture() error {
	dsn := os.Getenv("SITE_MIGRATION_TEST_DSN")
	if dsn == "" {
		return fmt.Errorf("SITE_MIGRATION_TEST_DSN is required for bootstrap")
	}
	db, err := pgsql.Open(dsn)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := repository.ApplyMigrations(ctx, db); err != nil {
		return err
	}
	// The application normally creates this key after schema migration.
	var key [32]byte
	rand.Read(key[:])
	if _, err := db.ExecContext(ctx, `INSERT INTO security_secrets (key,value)
		VALUES ('totp_encryption_key',$1) ON CONFLICT (key) DO NOTHING`, hex.EncodeToString(key[:])); err != nil {
		return err
	}
	return os.Setenv("SITE_MIGRATION_POLICY_TEST_DSN", dsn)
}
