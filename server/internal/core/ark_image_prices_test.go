package core

import "testing"

// Only the fixed Seedream rows take a reference-picture price, and they
// keep every resolution priced and shown (an empty cell would be free).
func TestArkImagePricesStayComplete(t *testing.T) {
	half := 0.5
	relay := Model{Key: "relay-seedream", Kind: "image", Resolutions: []string{"2k"}}
	if err := (ModelSettings{RefImagePrice: &half}).Validate(relay); err == nil {
		t.Fatal("a relay model given a reference-picture price")
	}
	ark := Model{Key: ArkImagePrefix + "doubao-seedream-5-5-261028", Kind: "image", Resolutions: []string{"1k", "2k"}, Modes: []string{"t2i", "i2i"}}
	priced := ModelSettings{RefImagePrice: &half, PriceMatrix: map[string]map[string]float64{"default": {"1k": 1.3, "2k": 2.3}}}
	if err := priced.Validate(ark); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]ModelSettings{
		"a resolution unpriced":      {RefImagePrice: &half, PriceMatrix: map[string]map[string]float64{"default": {"1k": 1.3}}},
		"no reference price":         {PriceMatrix: priced.PriceMatrix},
		"resolution hidden":          {RefImagePrice: &half, PriceMatrix: priced.PriceMatrix, HideResolution: true},
		"a negative reference price": {RefImagePrice: new(float64(-1)), PriceMatrix: priced.PriceMatrix},
		"a free resolution":          {RefImagePrice: &half, PriceMatrix: map[string]map[string]float64{"default": {"1k": 0, "2k": 2.3}}},
	} {
		if err := s.Validate(ark); err == nil {
			t.Error(name, "accepted")
		}
	}
	narrowed := ModelSettings{RefImagePrice: &half, Resolutions: []string{"2k"}, PriceMatrix: map[string]map[string]float64{"default": {"2k": 2.3}}}
	if err := narrowed.Validate(ark); err != nil {
		t.Fatal("only the offered resolutions need a price", err)
	}
	zero := 0.0
	if err := (ModelSettings{RefImagePrice: &zero, PriceMatrix: priced.PriceMatrix}).Validate(ark); err != nil {
		t.Fatal("input pictures may be free", err)
	}
	// A quality the official model lacks is never added (it would change nothing).
	ark.Settings = ModelSettings{Qualities: []string{"high"}}
	if q := ark.Effective().Qualities; len(q) != 0 {
		t.Fatal("qualities widened", q)
	}
}
