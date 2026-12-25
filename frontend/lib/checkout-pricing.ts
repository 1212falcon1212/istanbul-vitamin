/**
 * Ödeme ekranının hesabı. Sunucudaki backend/internal/pricing ile aynı kuralları uygular;
 * fiyatlar KDV dahildir ve bütün hesaplar kuruş üzerinden yapılır.
 */
export interface ShippingRates {
  standard: number;
  express: number;
  freeOver: number;
}

function amount(value: string | undefined, fallback: number): number {
  const parsed = Number((value ?? "").trim().replace(",", ".") || NaN);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : fallback;
}

export function shippingRates(settings: Record<string, string | undefined>): ShippingRates {
  return {
    standard: amount(settings.default_cargo_fee, 39.9),
    express: amount(settings.express_cargo_fee, 59.9),
    freeOver: amount(settings.min_free_shipping, 500),
  };
}

/** Ücretsiz kargo sınırı kupondan önceki ürün toplamına bakar; hızlı kargo her zaman ücretlidir. */
export function shippingCost(rates: ShippingRates, method: string, subtotal: number): number {
  if (method === "express") return rates.express;
  return subtotal >= rates.freeOver ? 0 : rates.standard;
}

const cents = (value: number) => Math.round(value * 100);

export function checkoutTotals(lines: { gross: number; rate: number }[], coupon: number, shipping: number) {
  const subtotal = lines.reduce((sum, line) => sum + cents(line.gross), 0);
  const discount = Math.min(subtotal, cents(coupon));
  let seen = 0;
  let given = 0;
  let tax = 0;
  for (const line of lines) {
    const gross = cents(line.gross);
    seen += gross;
    const next = subtotal > 0 ? Math.round((discount * seen) / subtotal) : 0;
    const paid = gross - (next - given);
    given = next;
    tax += paid - Math.round((paid * 100) / (100 + line.rate));
  }
  return {
    subtotal: subtotal / 100,
    discount: discount / 100,
    shipping,
    tax: tax / 100,
    total: (subtotal - discount + cents(shipping)) / 100,
  };
}
