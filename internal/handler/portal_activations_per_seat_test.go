package handler

import (
	"testing"

	"github.com/tabloy/keygate/internal/model"
)

func TestMaxActivationsForLicenseUsesEffectiveLimit(t *testing.T) {
	tests := []struct {
		name string
		lic  *model.License
		want int
	}{
		{"per-seat quantity", &model.License{Quantity: 3, Plan: &model.Plan{PerSeat: true, MaxActivations: 2}}, 6},
		{"non per-seat unchanged", &model.License{Quantity: 3, Plan: &model.Plan{MaxActivations: 2}}, 2},
		{"unlimited", &model.License{Quantity: 3, Plan: &model.Plan{PerSeat: true}}, 0},
		{"nil plan retains portal zero", &model.License{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := maxActivationsForLicense(tt.lic); got != tt.want {
				t.Errorf("maxActivationsForLicense() = %d, want %d", got, tt.want)
			}
		})
	}
}

// A member sees their own devices: those their member key activated and
// those they signed in to by email (bound by seat_email, no seat_id),
// never the owner's or another member's.
func TestOwnDevices_IncludesEmailSignedInDevices(t *testing.T) {
	seat := &model.Seat{ID: "seat-m", Email: "Member@Example.com"}
	rows := []*model.Activation{
		{ID: "key-pc", SeatID: "seat-m"},
		{ID: "signin-pc", SeatEmail: "member@example.com"},
		{ID: "owner-pc", SeatEmail: "owner@example.com"},
		{ID: "other-pc", SeatID: "seat-o"},
		{ID: "owner-key-pc"},
	}
	got := OwnDevices(rows, seat)
	if len(got) != 2 || got[0].ID != "key-pc" || got[1].ID != "signin-pc" {
		ids := []string{}
		for _, a := range got {
			ids = append(ids, a.ID)
		}
		t.Fatalf("member's devices = %v, want [key-pc signin-pc]", ids)
	}
}
