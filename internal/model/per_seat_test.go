package model

import "testing"

// An owner who released their seat only administers the licence: every
// seat bought goes to a member, so the licence holds one more person
// than it was paid for (the owner plus the seats). It changes nothing
// on a plan not sold per seat, and adds no devices.
func TestLicenseLimits_OwnerSeatReleased(t *testing.T) {
	perSeat := &Plan{PerSeat: true, MaxSeats: 1, MaxActivations: 2}
	tests := []struct {
		name               string
		license            *License
		seats, activations int
	}{
		{"per seat, owner holds a seat", &License{Quantity: 3, Plan: perSeat}, 3, 6},
		{"per seat, owner released", &License{Quantity: 3, Plan: perSeat, OwnerSeatReleased: true}, 4, 6},
		{"not per seat, owner released", &License{Quantity: 3, OwnerSeatReleased: true, Plan: &Plan{MaxSeats: 5, MaxActivations: 2}}, 5, 2},
		{"no seat limit, owner released", &License{OwnerSeatReleased: true, Plan: &Plan{MaxActivations: 2}}, 0, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seats, activations := tt.license.Limits()
			if seats != tt.seats || activations != tt.activations {
				t.Errorf("Limits() = %d seats, %d devices; want %d, %d", seats, activations, tt.seats, tt.activations)
			}
			FillLimits(tt.license)
			if *tt.license.SeatLimit != tt.seats || *tt.license.ActivationLimit != tt.activations {
				t.Errorf("FillLimits = %d seats, %d devices; want %d, %d", *tt.license.SeatLimit, *tt.license.ActivationLimit, tt.seats, tt.activations)
			}
		})
	}
}
