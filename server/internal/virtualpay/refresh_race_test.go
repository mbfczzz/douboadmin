package virtualpay

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"testing"
)

// busyStore finds the row changed by somebody else, so many times.
type busyStore struct {
	store.Store
	left int
}

func (s *busyStore) Atomic(ctx context.Context, do func(store.Transaction) error) error {
	if s.left > 0 {
		s.left--
		return core.ErrConflict
	}
	return s.Store.Atomic(ctx, do)
}

// The notice of a payment and the page that waits for it settle the same order
// at once: whoever comes second looks again.
func TestAPaymentSettledByTwoAtOnce(t *testing.T) {
	for times, ok := range map[int]bool{0: true, 1: true, 3: true, 100: false} {
		f := newFixture(t)
		busy := &busyStore{Store: f.svc.Store, left: times}
		f.svc.Store, f.svc.Billing.Store = busy, busy
		err := f.svc.Refresh(t.Context(), f.row.ID)
		if (err == nil) != ok || !ok && !errors.Is(err, core.ErrConflict) {
			t.Errorf("changed %d times: %v", times, err)
		}
		if wallet, _ := f.svc.Billing.Wallet(t.Context(), "u"); ok && wallet.Available != 10000 {
			t.Errorf("changed %d times: %+v", times, wallet)
		}
	}
	f := newFixture(t)
	f.svc.Store = &busyStore{Store: f.svc.Store, left: 100}
	f.svc.Billing.Store = f.svc.Store
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if err := f.svc.Refresh(gone, f.row.ID); err == nil {
		t.Error("nobody waits any more")
	}
}
