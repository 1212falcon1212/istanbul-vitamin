// Package pricing sepet, sipariş ve faturanın aynı kuruşu bulmasını sağlar.
// Ürün fiyatları KDV dahildir; bütün hesaplar kuruş üzerinden yapılır.
package pricing

import (
	"math"
	"strconv"
	"strings"
)

func Cents(amount float64) int64 { return int64(math.Round(amount * 100)) }
func Lira(cents int64) float64   { return float64(cents) / 100 }

// Line KDV dahil satır tutarıdır.
type Line struct {
	Gross int64
	Rate  float64
}

// Split bir satırın indirim sonrası dökümüdür: Net + Tax = Gross - Discount.
type Split struct{ Discount, Net, Tax int64 }

// ExcludeTax KDV dahil tutarın matrahını verir.
func ExcludeTax(gross int64, rate float64) int64 {
	return int64(math.Round(float64(gross) * 100 / (100 + rate)))
}

// SplitLines indirimi satırlara tutarlarıyla orantılı dağıtır ve içindeki KDV'yi
// ayırır. Dağıtılan indirimlerin toplamı kuruşu kuruşuna discount'a eşittir.
func SplitLines(lines []Line, discount int64) []Split {
	var total, seen, given int64
	for _, l := range lines {
		total += l.Gross
	}
	out := make([]Split, len(lines))
	for i, l := range lines {
		seen += l.Gross
		next := int64(0)
		if total > 0 {
			next = int64(math.Round(float64(discount) * float64(seen) / float64(total)))
		}
		share := next - given
		given = next
		net := ExcludeTax(l.Gross-share, l.Rate)
		out[i] = Split{Discount: share, Net: net, Tax: l.Gross - share - net}
	}
	return out
}

// Shipping yönetim panelindeki kargo ayarlarıdır.
type Shipping struct{ Standard, Express, FreeOver int64 }

// ShippingKeys ShippingFrom'un okuduğu ayarlardır.
var ShippingKeys = []string{"default_cargo_fee", "express_cargo_fee", "min_free_shipping"}

// ShippingFrom boş ya da geçersiz ayarlarda sitenin varsayılan ücretlerini kullanır.
func ShippingFrom(settings map[string]string) Shipping {
	read := func(key string, fallback int64) int64 {
		v, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(settings[key]), ",", ".", 1), 64)
		if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
			return fallback
		}
		return Cents(v)
	}
	return Shipping{Standard: read("default_cargo_fee", 3990), Express: read("express_cargo_fee", 5990), FreeOver: read("min_free_shipping", 50000)}
}

// Cost indirimden önceki ürün toplamına göre kargo ücretidir. Hızlı kargo her zaman ücretlidir.
func (s Shipping) Cost(method string, subtotal int64) int64 {
	if method == "express" {
		return s.Express
	}
	if subtotal >= s.FreeOver {
		return 0
	}
	return s.Standard
}
