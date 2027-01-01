package service

import (
	"strings"
	"testing"

	"github.com/tabloy/keygate/internal/model"
)

// secondProduct adds another hybrid product with a per-seat plan, and
// a licence on it for email when email is not empty.
func (f *seatFixture) secondProduct(name, email string) (*model.Product, *model.License) {
	f.t.Helper()
	suffix := name + "-" + f.license.ID
	product := &model.Product{Name: name, Slug: "second-" + suffix, Type: model.ProductTypeHybrid}
	if err := f.st.CreateProduct(f.ctx, product); err != nil {
		f.t.Fatal(err)
	}
	plan := &model.Plan{
		ProductID: product.ID, Name: "Per seat", Slug: "per-seat-" + suffix,
		LicenseType: "subscription", LicenseModel: "standard", PerSeat: true,
		MinQuantity: 1, MaxQuantity: 10, MaxActivations: 1, MaxSeats: 1, GraceDays: 7,
		MaxDevicesPerSeat: 1, MaxDeviceMovesPer30d: 2, ReauthDays: 180,
	}
	if err := f.st.CreatePlan(f.ctx, plan); err != nil {
		f.t.Fatal(err)
	}
	if email == "" {
		return product, nil
	}
	lic := &model.License{
		ProductID: product.ID, PlanID: plan.ID, Email: email,
		LicenseKey: "KG-SECOND-" + suffix, Status: model.StatusActive, Quantity: 2,
	}
	if err := f.st.CreateLicense(f.ctx, lic); err != nil {
		f.t.Fatal(err)
	}
	return product, lic
}

// signInAmong runs start → approve → poll for a request that names
// productID and lists productIDs, and returns the licence it got.
func (f *seatFixture) signInAmong(email, productID string, productIDs []string, identifier string) string {
	f.t.Helper()
	res, err := f.svc.Start(f.ctx, SigninStartInput{
		Email: email, ProductID: productID, ProductIDs: productIDs,
		Identifier: identifier, Label: "PC", Fingerprint: "fp-" + identifier,
	})
	if err != nil {
		f.t.Fatalf("start: %v", err)
	}
	link := f.lastLink(strings.ToLower(email))
	if link == "" {
		f.t.Fatal("no link mailed")
	}
	if d, err := f.svc.Approve(f.ctx, link, "198.51.100.8"); err != nil || d.Status != model.SigninApproved {
		f.t.Fatalf("approve = %+v, %v", d, err)
	}
	poll, err := f.svc.Poll(f.ctx, res.RequestID, res.PollSecret)
	if err != nil || poll.SeatSession == nil {
		f.t.Fatalf("poll = %+v, %v", poll, err)
	}
	return poll.SeatSession.LicenseID
}

func TestSeatSignin_ProductListPicksFirstProductWithSeat(t *testing.T) {
	f := newSeatFixture(t)
	empty, _ := f.secondProduct("empty", "")

	// The named product has no seat for this address; a listed one has.
	got := f.signInAmong(f.license.Email, empty.ID, []string{empty.ID, f.product.ID}, "dev-list-1")
	if got != f.license.ID {
		t.Fatalf("signed in to licence %s, want %s", got, f.license.ID)
	}

	// With a seat under both, the first listed product wins.
	other, otherLic := f.secondProduct("other", f.license.Email)
	got = f.signInAmong(f.license.Email, f.product.ID, []string{other.ID, f.product.ID}, "dev-list-2")
	if got != otherLic.ID {
		t.Fatalf("signed in to licence %s, want the first listed product's %s", got, otherLic.ID)
	}
}

func TestSeatSignin_ProductListDoesNotRevealSeats(t *testing.T) {
	f := newSeatFixture(t)
	empty, _ := f.secondProduct("empty", "")
	stranger := "nobody-" + f.license.ID + "@example.com"
	list := []string{empty.ID, f.product.ID}

	known, err := f.svc.Start(f.ctx, SigninStartInput{Email: f.license.Email, ProductID: empty.ID, ProductIDs: list, Identifier: "x"})
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := f.svc.Start(f.ctx, SigninStartInput{Email: stranger, ProductID: empty.ID, ProductIDs: list, Identifier: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if known.Interval != unknown.Interval || known.ExpiresIn != unknown.ExpiresIn ||
		len(known.PollSecret) != len(unknown.PollSecret) || len(known.RequestID) != len(unknown.RequestID) {
		t.Fatalf("responses differ: %+v vs %+v", known, unknown)
	}
	if f.lastLink(stranger) != "" {
		t.Fatal("a stranger was mailed a link")
	}
}

func TestSeatSignin_ProductListIsBounded(t *testing.T) {
	f := newSeatFixture(t)
	long := make([]string, maxSigninProducts+1)
	for i := range long {
		long[i] = f.product.ID
	}
	_, err := f.svc.Start(f.ctx, SigninStartInput{Email: f.license.Email, ProductID: f.product.ID, ProductIDs: long, Identifier: "x"})
	assertCode(t, err, 400, "BAD_REQUEST")
}
