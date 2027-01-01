package handler

import (
	"net/http"
	"strconv"
	"sync"
	"testing"

	"github.com/tabloy/keygate/internal/store"
)

// docs/openapi.yaml: "Limits: 3 codes per address per 10 minutes (then 429
// RATE_LIMITED)". The limiter counts the address's recent codes and then,
// in a separate statement, stores the new one, so parallel requests all
// read a count under the limit and each mails (and stores) a code.
func TestOTPSend_RateLimitHoldsUnderParallelRequests(t *testing.T) {
	f := newSignupFixture(t, nil)

	const addresses, burst = 10, 30
	var responses [addresses][burst]int
	var wg sync.WaitGroup
	start := make(chan struct{})
	for a := range addresses {
		email := "burst" + strconv.Itoa(a) + "-" + f.plan.CheckoutID + "@example.com"
		for i := range burst {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				w, _ := f.call(f.h.SignupSend, http.MethodPost, map[string]any{"email": email})
				responses[a][i] = w.Code
			}()
		}
	}
	close(start)
	wg.Wait()

	for a := range addresses {
		email := "burst" + strconv.Itoa(a) + "-" + f.plan.CheckoutID + "@example.com"
		n, err := f.s.CountRecentOTPCodes(f.ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if n != store.OTPCodesPerWindow {
			t.Errorf("%s: stored %d codes, want %d", email, n, store.OTPCodesPerWindow)
		}
		accepted := 0
		for _, code := range responses[a] {
			switch code {
			case http.StatusOK:
				accepted++
			case http.StatusTooManyRequests:
			default:
				t.Errorf("%s: unexpected response status %d", email, code)
			}
		}
		if accepted != store.OTPCodesPerWindow {
			t.Errorf("%s: accepted %d requests, want %d", email, accepted, store.OTPCodesPerWindow)
		}
	}
}
