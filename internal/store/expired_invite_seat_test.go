package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tabloy/keygate/internal/model"
	"github.com/tabloy/keygate/internal/store"
)

// A pending invite that expired without being accepted holds nothing:
// nobody ever gained a seat, and nothing sweeps those rows away
// (removed_at stays NULL). Counted, a couple of unanswered invites would
// fill a licence's seats for good and refuse invites the owner has every
// right to send. Backport of upstream ac2268c.
func TestExpiredInviteDoesNotHoldASeat(t *testing.T) {
	s := setupTestDB(t)
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()
	lic := newLicenseOn(t, s, ctx, "subscription", model.StatusActive, nil)
	one := model.Limit{Value: 1}

	staleSeat := seedExpiredInvite(t, s, ctx, lic, "stale-"+lic.Email, one)

	if _, err := s.AddSeatWithinCap(ctx, liveInvite(lic, "fresh-"+lic.Email), one); err != nil {
		t.Fatalf("invite past an expired, unaccepted one = %v, want it to fit", err)
	}
	if n, _ := s.CountActiveSeats(ctx, lic.ID); n != 1 {
		t.Errorf("active seats = %d, want 1 (the expired invite holds none)", n)
	}
	if _, err := s.AddSeatWithinCap(ctx, liveInvite(lic, "third-"+lic.Email), one); !errors.Is(err, store.ErrSeatLimitReached) {
		t.Fatalf("a second live invite on a one-seat cap = %v, want the seat limit", err)
	}

	// Inviting the expired address again would bring its seat back: with
	// the only seat taken, it is refused like any new invite.
	if _, err := s.AddSeatWithinCap(ctx, liveInvite(lic, staleSeat.Email), one); !errors.Is(err, store.ErrSeatLimitReached) {
		t.Fatalf("re-invite of the expired address with the seat taken = %v, want the seat limit", err)
	}
	// With room, it is renewed as before.
	if out, err := s.AddSeatWithinCap(ctx, liveInvite(lic, staleSeat.Email), model.Limit{Value: 2}); err != nil || out != store.SeatRestored {
		t.Fatalf("re-invite of the expired address with room = %v, %v; want restored", out, err)
	}
}

// Seat sign-in accepts a pending invite by email. On an expired one it
// takes a seat the count no longer reserves, so it is accepted only while
// the licence has room; otherwise it is refused as a seat that is gone.
func TestSeatSigninOnExpiredInviteRespectsTheLimit(t *testing.T) {
	s := setupTestDB(t)
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()
	lic := newLicenseOn(t, s, ctx, "subscription", model.StatusActive, nil)
	one := model.Limit{Value: 1}

	staleSeat := seedExpiredInvite(t, s, ctx, lic, "late-"+lic.Email, one)
	if _, err := s.AddSeatWithinCap(ctx, liveInvite(lic, "taker-"+lic.Email), one); err != nil {
		t.Fatal(err)
	}
	approve := func(identifier string, limit model.Limit) error {
		t.Helper()
		token := "invite-link-" + identifier + "-" + lic.ID
		if err := s.CreateDesktopSignin(ctx, &model.DesktopSigninRequest{
			ProductID: lic.ProductID, Email: staleSeat.Email, Identifier: identifier,
			LinkTokenHash: store.HashOpaqueSecret(token), PollSecretHash: "unused",
			ExpiresAt: time.Now().Add(10 * time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
		_, err := s.ApproveDesktopSignin(ctx, store.ApproveParams{
			LinkToken: token, LicenseID: lic.ID, SeatID: staleSeat.ID,
			Policy: lic.SeatDevicePolicy(), Invitations: limit, Now: time.Now(),
		})
		return err
	}

	if err := approve("late-pc-1", one); !errors.Is(err, store.ErrSeatGone) {
		t.Fatalf("sign-in on an expired invite with the seat taken = %v, want ErrSeatGone", err)
	}
	if err := approve("late-pc-2", model.Limit{Value: 2}); err != nil {
		t.Fatalf("sign-in on an expired invite with room = %v, want it accepted", err)
	}
	if n, _ := s.CountActiveSeats(ctx, lic.ID); n != 2 {
		t.Errorf("active seats after the late sign-in = %d, want 2", n)
	}
}

func liveInvite(lic *model.License, email string) *model.Seat {
	until := time.Now().Add(24 * time.Hour)
	_, hash := store.GenerateSeatInviteToken() // as AddSeat mints one
	return &model.Seat{LicenseID: lic.ID, Email: email, Role: "member", InviteTokenHash: hash, InviteExpiresAt: &until}
}

func seedExpiredInvite(t *testing.T, s *store.Store, ctx context.Context, lic *model.License, email string, limit model.Limit) *model.Seat {
	t.Helper()
	expired := time.Now().Add(-time.Hour)
	_, hash := store.GenerateSeatInviteToken()
	seat := &model.Seat{LicenseID: lic.ID, Email: email, Role: "member", InviteTokenHash: hash, InviteExpiresAt: &expired}
	if _, err := s.AddSeatWithinCap(ctx, seat, limit); err != nil {
		t.Fatalf("seed the expired invite: %v", err)
	}
	return seat
}
