package pricing

import "testing"

func TestSplitLinesKeepsEveryKurus(t *testing.T) {
	lines := []Line{{3333, 20}, {3333, 10}, {3334, 0}, {1, 20}}
	for _, discount := range []int64{0, 1, 999, 5000, 10001} {
		var given, rest int64
		for i, s := range SplitLines(lines, discount) {
			if s.Net+s.Tax != lines[i].Gross-s.Discount || s.Net < 0 || s.Tax < 0 {
				t.Fatalf("indirim %d satır %d: %+v", discount, i, s)
			}
			given += s.Discount
			rest += s.Net + s.Tax
		}
		if given != discount || rest != 10001-discount {
			t.Fatalf("indirim %d: dağıtılan %d kalan %d", discount, given, rest)
		}
	}
	if s := SplitLines([]Line{{12000, 20}}, 0)[0]; s.Net != 10000 || s.Tax != 2000 {
		t.Fatalf("%+v", s)
	}
}

func TestShippingFallsBackOnInvalidSettings(t *testing.T) {
	for _, v := range []string{"", "abc", "-5", "NaN", "Inf"} {
		if s := ShippingFrom(map[string]string{"default_cargo_fee": v, "min_free_shipping": v, "express_cargo_fee": v}); s != (Shipping{3990, 5990, 50000}) {
			t.Fatalf("%q: %+v", v, s)
		}
	}
	free := ShippingFrom(map[string]string{"min_free_shipping": "0"})
	if free.Cost("standard", 1) != 0 || free.Cost("express", 1) != 5990 {
		t.Fatalf("%+v", free)
	}
}
