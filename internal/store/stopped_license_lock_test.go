package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tabloy/keygate/internal/model"
	"github.com/tabloy/keygate/internal/store"
)

// A caller reads the licence usable, then takes the licence lock to add
// a device or session. An expiry, suspend or revoke that committed in
// between must not be followed by a new device or session on a licence
// that no longer works: each write re-reads the status under the lock.
func TestNewDeviceOrSessionRefusedOnceLicenceStopped(t *testing.T) {
	s := setupTestDB(t)
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()

	for _, status := range []string{model.StatusExpired, model.StatusSuspended, model.StatusRevoked} {
		t.Run(status, func(t *testing.T) {
			lic := newLicenseOn(t, s, ctx, "subscription", model.StatusActive, nil)
			if err := s.ActivateWithinLimit(ctx, &model.Activation{LicenseID: lic.ID, Identifier: "before", IdentifierType: "device"}, 5); err != nil {
				t.Fatalf("activate while active: %v", err)
			}
			if _, err := s.DB.NewRaw("UPDATE licenses SET status = ? WHERE id = ?", status, lic.ID).Exec(ctx); err != nil {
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
