package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/tabloy/keygate/internal/model"
)

// Removing a member also signs out the devices they signed in by email
// (bound by seat_email, with no seat_id), and only theirs: the owner's
// signed-in device stays.
func TestRemoveSeat_SignsOutEmailSignedInDevices(t *testing.T) {
	s := setupTestDB(t)
	defer s.Close()
	ctx := context.Background()
	_, _, lic := perSeatLicense(t, s, ctx, 5, false)
	alice := acceptedMember(t, s, ctx, lic, "alice")

	for _, d := range []struct{ email, device string }{
		{strings.ToLower(alice.Email), "alice-signin-pc"},
		{strings.ToLower(lic.Email), "owner-signin-pc"},
	} {
		a := &model.Activation{ID: lic.ID + "-" + d.device, LicenseID: lic.ID, Identifier: d.device, IdentifierType: "device", SeatEmail: d.email}
		if _, err := s.DB.NewInsert().Model(a).Exec(ctx); err != nil {
			t.Fatalf("insert %s: %v", d.device, err)
		}
	}

	removed, now, err := s.RemoveSeat(ctx, alice.ID)
	if err != nil || !now {
		t.Fatalf("remove alice = %v, removed now %v", err, now)
	}
	if len(removed) != 1 || removed[0].Identifier != "alice-signin-pc" {
		t.Fatalf("removing alice removed %v, want her signed-in device only", removed)
	}
	if _, ok := deviceSeat(t, s, ctx, lic, "alice-signin-pc"); ok {
		t.Fatal("alice's signed-in device stayed after she was removed")
	}
	if _, ok := deviceSeat(t, s, ctx, lic, "owner-signin-pc"); !ok {
		t.Fatal("the owner's signed-in device went with alice")
	}
}
