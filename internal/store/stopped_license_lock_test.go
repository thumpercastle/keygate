package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tabloy/keygate/internal/model"
	"github.com/tabloy/keygate/internal/store"
)

// Each write must re-check access under the lock, including when a
// license has passed its paid-through date or grace period.
func TestNewDeviceOrSessionRefusedOnceLicenceStopped(t *testing.T) {
	s := setupTestDB(t)
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()

	for _, tc := range []struct {
		name   string
		status string
		until  time.Duration
	}{
		{"expired", model.StatusExpired, time.Hour},
		{"suspended", model.StatusSuspended, time.Hour},
		{"revoked", model.StatusRevoked, time.Hour},
		{"canceled immediately", model.StatusCanceled, -time.Second},
		{"active past grace", model.StatusActive, -8 * 24 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status := tc.status
			lic := newLicenseOn(t, s, ctx, "subscription", model.StatusActive, nil)
			if err := s.ActivateWithinLimit(ctx, &model.Activation{LicenseID: lic.ID, Identifier: "before", IdentifierType: "device"}, 5); err != nil {
				t.Fatalf("activate while active: %v", err)
			}
			if _, err := s.DB.NewRaw("UPDATE licenses SET status = ?, valid_until = ? WHERE id = ?",
				status, time.Now().Add(tc.until), lic.ID).Exec(ctx); err != nil {
				t.Fatal(err)
			}

			err := s.ActivateWithinLimit(ctx, &model.Activation{LicenseID: lic.ID, Identifier: "after", IdentifierType: "device"}, 5)
			if !errors.Is(err, store.ErrLicenseStopped) {
				t.Errorf("activate after %s: err = %v, want ErrLicenseStopped", status, err)
			}
			_, err = s.CheckOutFloatingWithLimit(ctx, &model.FloatingSession{LicenseID: lic.ID, Identifier: "after",
				ExpiresAt: time.Now().Add(time.Hour)}, 5)
			if !errors.Is(err, store.ErrLicenseStopped) {
				t.Errorf("checkout after %s: err = %v, want ErrLicenseStopped", status, err)
			}

			// A seat sign-in approved after the stop is refused as the
			// pre-lock check refuses it: the seat no longer holds a licence.
			token := "stopped-link-" + status + "-" + lic.ID
			if err := s.CreateDesktopSignin(ctx, &model.DesktopSigninRequest{
				ProductID: lic.ProductID, Email: lic.Email, Identifier: "signin-after",
				LinkTokenHash: store.HashOpaqueSecret(token), PollSecretHash: "unused",
				ExpiresAt: time.Now().Add(10 * time.Minute),
			}); err != nil {
				t.Fatal(err)
			}
			_, err = s.ApproveDesktopSignin(ctx, store.ApproveParams{
				LinkToken: token, LicenseID: lic.ID, Policy: lic.SeatDevicePolicy(), Now: time.Now(),
			})
			if !errors.Is(err, store.ErrSeatGone) {
				t.Errorf("seat sign-in approved after %s: err = %v, want ErrSeatGone", status, err)
			}

			if n, _ := s.CountActivations(ctx, lic.ID); n != 1 {
				t.Errorf("%s licence has %d activations, want the 1 from before", status, n)
			}
			if n, _ := s.CountActiveFloating(ctx, lic.ID); n != 0 {
				t.Errorf("%s licence has %d floating sessions, want 0", status, n)
			}
		})
	}
}

func TestDeviceAndSessionAllowedOnPaidThroughCancellation(t *testing.T) {
	s := setupTestDB(t)
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()
	until := time.Now().Add(time.Hour)
	lic := newLicenseOn(t, s, ctx, "subscription", model.StatusCanceled, &until)

	if err := s.ActivateWithinLimit(ctx, &model.Activation{LicenseID: lic.ID, Identifier: "paid", IdentifierType: "device"}, 1); err != nil {
		t.Fatalf("activate before paid-through cancellation: %v", err)
	}
	if _, err := s.CheckOutFloatingWithLimit(ctx, &model.FloatingSession{
		LicenseID: lic.ID, Identifier: "paid", ExpiresAt: until,
	}, 1); err != nil {
		t.Fatalf("checkout before paid-through cancellation: %v", err)
	}
}
