import { fetchPaginatedAPI } from "./fetch-api";
import type { Product } from "@/types";

export interface InitialListing {
  products: Product[];
  total: number;
  hasMore: boolean;
}

/** Listenin ilk sayfası HTML ile gelir; ürün bağlantıları JavaScript çalışmadan da görünür. */
export async function fetchInitialListing(filter: Record<string, string | number> = {}): Promise<InitialListing | undefined> {
  const query = new URLSearchParams({ page: "1", per_page: "24", sort: "newest" });
  for (const [key, value] of Object.entries(filter)) query.set(key, String(value));
  const res = await fetchPaginatedAPI<Product>(`/products?${query}`);
  if (!res) return undefined;
  const raw = res.data as Product[] | { products?: Product[] };
  const products = Array.isArray(raw) ? raw : raw.products ?? [];
  return { products, total: res.pagination.total, hasMore: res.pagination.total_pages > 1 };
}
