/**
 * Server-side API fetch helper.
 * Does NOT use localStorage — safe for Server Components.
 */

import type { Brand } from "@/types";

const API_URL =
  process.env.API_URL ||
  process.env.NEXT_PUBLIC_API_URL ||
  "http://localhost:8080/api/v1";

export async function fetchAPI<T>(
  endpoint: string,
  options?: { revalidate?: number }
): Promise<T | null> {
  try {
    const res = await fetch(`${API_URL}${endpoint}`, {
      ...(options?.revalidate ? { next: { revalidate: options.revalidate } } : { cache: "no-store" as const }),
    });
    if (!res.ok) return null;
    const json = await res.json();
    return unwrap(json) as T;
  } catch {
    return null;
  }
}

/**
 * Tek bir kaydı getirir. Yalnız 404 "yok" sayılır; API'ye ulaşılamadığında hata fırlatır ki
 * geçici bir kesinti sayfaların arama motorlarına 404 olarak görünmesine yol açmasın.
 */
export async function fetchEntity<T>(endpoint: string): Promise<T | null> {
  const res = await fetch(`${API_URL}${endpoint}`, { cache: "no-store" });
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`API ${res.status}: ${endpoint}`);
  return unwrap(await res.json()) as T;
}

function unwrap(json: unknown): unknown {
  if (!json || typeof json !== "object") return json;
  const obj = json as Record<string, unknown>;
  const data = "data" in obj ? obj.data : obj;
  if (!data || typeof data !== "object" || Array.isArray(data)) return data;
  // Backend sık sık {category:{...}} / {product:{...}} / {orders:[...]} şeklinde sarar
  const keys = Object.keys(data as Record<string, unknown>);
  if (keys.length === 1) {
    return (data as Record<string, unknown>)[keys[0]];
  }
  return data;
}

/** Bütün markalar; API tek istekte en çok 500 kayıt döndürür. */
export async function fetchAllBrands(): Promise<Brand[] | null> {
  const all: Brand[] = [];
  for (let page = 1; ; page++) {
    const res = await fetchPaginatedAPI<Brand>(`/brands?per_page=500&page=${page}`, { revalidate: 300 });
    if (!res) return null;
    all.push(...res.data);
    if (!res.data.length || page >= res.pagination.total_pages) return all;
  }
}

export async function fetchPaginatedAPI<T>(
  endpoint: string,
  options?: { revalidate?: number }
): Promise<{ data: T[]; pagination: { page: number; per_page: number; total: number; total_pages: number } } | null> {
  try {
    const res = await fetch(`${API_URL}${endpoint}`, {
      ...(options?.revalidate ? { next: { revalidate: options.revalidate } } : { cache: "no-store" as const }),
    });
    if (!res.ok) return null;
    const json = await res.json();
    return {
      data: json.data ?? [],
      pagination: json.pagination ?? { page: 1, per_page: 20, total: 0, total_pages: 0 },
    };
  } catch {
    return null;
  }
}
