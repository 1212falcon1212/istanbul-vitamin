import { shippingRates } from "./checkout-pricing";

/** Yönetim panelindeki sayfa düzenleyicisinde listelenen alanlar. */
export const PAGE_TOKENS = [
  "telefon", "telefon_link", "whatsapp", "eposta", "adres",
  "standart_kargo", "hizli_kargo", "ucretsiz_kargo",
  "unvan", "vergi_dairesi", "vergi_no", "mersis", "kep",
] as const;

type Token = (typeof PAGE_TOKENS)[number];

function money(value: number): string {
  const digits = Number.isInteger(value) ? 0 : 2;
  return `${value.toLocaleString("tr-TR", { minimumFractionDigits: digits, maximumFractionDigits: digits })} TL`;
}

const escapeHtml = (value: string) =>
  value.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

/**
 * İçerik sayfalarındaki {{telefon}} gibi alanları güncel ayarlarla doldurur; kargo ücreti ya da
 * adres değişince sayfalar kendiliğinden doğru kalır. Bilgisi girilmemiş alanı içeren satır
 * veya paragraf hiç gösterilmez.
 */
export function fillPageTokens(html: string, settings: Record<string, string | undefined>): string {
  const rates = shippingRates(settings);
  const values: Record<Token, string | undefined> = {
    telefon: settings.phone,
    telefon_link: settings.phone?.replace(/[^+0-9]/g, ""),
    whatsapp: settings.whatsapp_number,
    eposta: settings.email,
    adres: settings.address,
    standart_kargo: money(rates.standard),
    hizli_kargo: money(rates.express),
    ucretsiz_kargo: money(rates.freeOver),
    unvan: settings.company_legal_name,
    vergi_dairesi: settings.company_tax_office,
    vergi_no: settings.company_tax_number,
    mersis: settings.company_mersis,
    kep: settings.company_kep,
  };
  const resolve = (name: string) => values[name as Token]?.trim() ?? "";
  const token = /\{\{\s*([a-z_]+)\s*\}\}/g;
  return html
    .replace(/<(li|p)\b[^>]*>(?:(?!<\/?\1\b)[\s\S])*<\/\1>/g, (block) =>
      Array.from(block.matchAll(token)).every((match) => resolve(match[1])) ? block : ""
    )
    .replace(token, (_, name: string) => escapeHtml(resolve(name)));
}
