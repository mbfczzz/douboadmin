package billing

import (
	"doubo/server/internal/core"
	"testing"
)

// The supplier's own example (4.2 seconds at 0.4 of its credits, 100 a 元:
// 30 held as 12, settled as 2), and Managed's ManagedAudioBillingTest.
func TestSoundUnitsFollowTheSuppliersRule(t *testing.T) {
	for _, c := range []struct {
		price, seconds float64
		want           int64
	}{{0.04, 30, 120}, {0.04, 4.2, 20}, {0.24, 7.9, 190}, {0.2, 7.9, 160}, {0.02, 7.9, 20}, {0.05, 12.29, 70}, {0.05, 10, 50}, {0.1, 3, 30}} {
		m := core.Model{}
		m.Settings.SoundPrices = map[string]float64{core.SoundTranslate: c.price}
		if units, err := SoundUnits(m, core.SoundTranslate, c.seconds); err != nil || units != c.want {
			t.Errorf("%v x %v: %d, %v; want %d", c.price, c.seconds, units, err, c.want)
		}
	}
}
