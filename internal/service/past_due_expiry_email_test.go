package service

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/tabloy/keygate/internal/model"
)

// As the trial sweep: the customer whose licence the past-due sweep
// expired gets the license-expired email once, with the product named,
// and one still inside its 30 days gets none.
func TestPastDueSweep_EmailsTheCustomerOnce(t *testing.T) {
	s := openNotifyStore(t)
	setNotify(t, s, "license_expired", "")
	ctx := context.Background()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	prod := &model.Product{Name: "Dunning App " + suffix, Slug: "dunning-" + suffix, Type: "desktop"}
	if err := s.CreateProduct(ctx, prod); err != nil {
		t.Fatal(err)
	}
	plan := &model.Plan{ProductID: prod.ID, Name: "Monthly", Slug: "monthly-" + suffix, LicenseType: "subscription", LicenseModel: "standard"}
	if err := s.CreatePlan(ctx, plan); err != nil {
		t.Fatal(err)
	}
	pastDue := func(name string, since time.Duration) *model.License {
		t.Helper()
		at := time.Now().Add(-since)
		lic := &model.License{ProductID: prod.ID, PlanID: plan.ID, Email: name + "-" + suffix + "@example.com",
			LicenseKey: "KEY-" + name + "-" + suffix, Status: model.StatusPastDue, PastDueAt: &at}
		if err := s.CreateLicense(ctx, lic); err != nil {
			t.Fatal(err)
		}
		return lic
	}
	stale := pastDue("stale", 31*24*time.Hour)
	fresh := pastDue("fresh", 29*24*time.Hour)

	var mu sync.Mutex
	sent := map[string][]string{}
	e := NewEmailService("", "", "", "", "", slog.Default(), s)
	e.sendHook = func(to, subject, _ string) error {
		mu.Lock()
		defer mu.Unlock()
		sent[to] = append(sent[to], subject)
		return nil
	}
	c := NewExpiryChecker(s, e, NewWebhookService(s, slog.Default(), time.Second, 1, false), slog.Default())

	c.MarkPastDueAsExpired(ctx)
	c.MarkPastDueAsExpired(ctx)

	// The mail goes out in the background; wait for it, then a little
	// longer for a second one, which must not come.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sent[stale.Email])
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	want := prod.Name + " license expired"
	if got := sent[stale.Email]; len(got) != 1 || got[0] != want {
		t.Fatalf("mail to the expired customer: %q; want [%q] once", got, want)
	}
	if got := sent[fresh.Email]; len(got) != 0 {
		t.Fatalf("mail sent inside the 30 days: %q", got)
	}
}
