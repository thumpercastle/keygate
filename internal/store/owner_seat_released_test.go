package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tabloy/keygate/internal/store"
)

// An owner who released their seat leaves every seat bought to members:
// on two seats, two members join, neither is paused, and a third is
// refused.
func TestOwnerSeatReleased_SeatsGoToMembers(t *testing.T) {
	s := setupTestDB(t)
	defer s.Close()
	ctx := context.Background()
	_, _, lic := perSeatLicense(t, s, ctx, 2, false)
	if _, err := s.SetOwnerSeatReleased(ctx, lic, true); err != nil {
		t.Fatal(err)
	}

	alice := acceptedMember(t, s, ctx, lic, "alice")
	bob := acceptedMember(t, s, ctx, lic, "bob")
	paused, err := s.PausedSeats(ctx, lic.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paused[alice.ID] || paused[bob.ID] {
		t.Fatalf("paused %v; want both members working on two seats with the owner's released", paused)
	}

	got, err := s.FindLicenseByID(ctx, lic.ID)
	if err != nil {
		t.Fatal(err)
	}
	seats, _ := got.Limits()
	if seats != 3 {
		t.Fatalf("seat limit %d, want 3 (the owner and two members)", seats)
	}
	if err := invite(s, ctx, lic, 9, seats); !errors.Is(err, store.ErrSeatLimitReached) {
		t.Fatalf("a third member on two seats = %v, want the seat limit", err)
	}
}
