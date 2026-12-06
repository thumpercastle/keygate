package store_test

import (
	"context"
	"os"
	"testing"
)

// Seat sign-in and member keys meet in one migration:
//   - the email bodies saved under the sign-in feature's old template keys
//     move to the keys the email registry uses, never over one already set;
//   - a device signed in by email never counts as one a member key may take
//     over (predates_member_keys), since it already belongs to a seat;
//   - a plan made without a max_quantity takes the registry's default of 100.
//
// The file runs against temporary tables shadowing the real ones, as in
// TestSeatsIncludeOwnerMigration, so other tests' rows are untouched.
func TestSeatSigninReconcileMigration(t *testing.T) {
	s := setupTestDB(t)
	defer s.Close()
	ctx := context.Background()
	sql, err := os.ReadFile("../../db/migrations/20261206_seat_signin_reconcile.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, stmt := range []string{
		"CREATE TEMP TABLE settings (key text PRIMARY KEY, value text NOT NULL DEFAULT '') ON COMMIT DROP",
		"CREATE TEMP TABLE activations (id text PRIMARY KEY, seat_email text, seat_id text, predates_member_keys boolean NOT NULL DEFAULT false) ON COMMIT DROP",
		"CREATE TEMP TABLE plans (id text PRIMARY KEY, max_quantity int NOT NULL DEFAULT 1) ON COMMIT DROP",
		"CREATE TEMP TABLE licenses (id text PRIMARY KEY, quantity int NOT NULL DEFAULT 1) ON COMMIT DROP",
		`INSERT INTO pg_temp.settings VALUES
			('email_template_otp_code', 'otp body'),
			('email_template_payment_overdue', 'overdue body'),
			('email_template_payment_final_notice', 'final body'),
			('email_template_dunning_final', 'already set'),
			('site_name', 'Acme')`,
		`INSERT INTO pg_temp.activations VALUES
			('signed-in', 'a@example.com', NULL, true),
			('key-made', NULL, NULL, true)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if _, err := tx.ExecContext(ctx, string(sql)); err != nil {
		t.Fatalf("migration: %v", err)
	}

	settings := map[string]string{}
	var rows []struct {
		Key   string `bun:"key"`
		Value string `bun:"value"`
	}
	if err := tx.NewRaw("SELECT key, value FROM pg_temp.settings").Scan(ctx, &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		settings[r.Key] = r.Value
	}
	for key, want := range map[string]string{
		"email_template_login_code":     "otp body",
		"email_template_dunning_second": "overdue body",
		"email_template_dunning_final":  "already set", // never overwritten
		"site_name":                     "Acme",
	} {
		if settings[key] != want {
			t.Errorf("%s = %q, want %q", key, settings[key], want)
		}
	}
	for _, gone := range []string{"email_template_otp_code", "email_template_payment_overdue"} {
		if _, ok := settings[gone]; ok {
			t.Errorf("%s still set after its move", gone)
		}
	}

	var signedIn, keyMade bool
	if err := tx.NewRaw("SELECT predates_member_keys FROM pg_temp.activations WHERE id = 'signed-in'").Scan(ctx, &signedIn); err != nil {
		t.Fatal(err)
	}
	if err := tx.NewRaw("SELECT predates_member_keys FROM pg_temp.activations WHERE id = 'key-made'").Scan(ctx, &keyMade); err != nil {
		t.Fatal(err)
	}
	if signedIn || !keyMade {
		t.Errorf("predates_member_keys: signed-in %v (want false), key-made %v (want true)", signedIn, keyMade)
	}

	if _, err := tx.ExecContext(ctx, "INSERT INTO pg_temp.plans (id) VALUES ('p')"); err != nil {
		t.Fatal(err)
	}
	var maxQ int
	if err := tx.NewRaw("SELECT max_quantity FROM pg_temp.plans WHERE id = 'p'").Scan(ctx, &maxQ); err != nil {
		t.Fatal(err)
	}
	if maxQ != 100 {
		t.Errorf("default max_quantity = %d, want 100", maxQ)
	}
}
