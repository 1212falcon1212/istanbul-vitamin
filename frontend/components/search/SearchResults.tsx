"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import type { Pagination, Product } from "@/types";
import { api } from "@/lib/api";
import ProductGrid from "@/components/product/ProductGrid";
import Spinner from "@/components/ui/Spinner";

const PER_PAGE = 24;

interface SearchBrand { id: number; name: string; count: number }
interface SearchData { products: Product[]; brands: SearchBrand[] }
interface Results extends SearchData { filter: string; page: number; total: number; totalPages: number; error: string }

const EMPTY: Results = { filter: "", page: 0, products: [], brands: [], total: 0, totalPages: 0, error: "" };

export default function SearchResults({ query }: { query: string }) {
  const router = useRouter();
  const [input, setInput] = useState(query);
  const [sort, setSort] = useState("");
  const [brand, setBrand] = useState("");
  const [page, setPage] = useState(1);
  const [attempt, setAttempt] = useState(0);
  const [results, setResults] = useState<Results>(EMPTY);

  const filter = `${sort}|${brand}|${attempt}`;
  const loading = query !== "" && (results.filter !== filter || results.page !== page);

  useEffect(() => {
    if (!query) return;
    let cancelled = false;
    const params = new URLSearchParams({ q: query, page: String(page), per_page: String(PER_PAGE) });
    if (brand) params.set("brand_id", brand);
    if (sort) params.set("sort", sort);
    api
      .get<SearchData>(`/search?${params}`)
      .then((res) => {
        if (cancelled) return;
        const pagination = (res as { pagination?: Pagination }).pagination;
        const found = res.data?.products ?? [];
        setResults((previous) => ({
          filter,
          page,
          products: page === 1 ? found : [...previous.products, ...found.filter((p) => !previous.products.some((old) => old.id === p.id))],
          brands: res.data?.brands ?? [],
          total: pagination?.total ?? found.length,
          totalPages: pagination?.total_pages ?? 1,
          error: "",
        }));
      })
      .catch((err) => {
        if (cancelled) return;
        setResults((previous) => ({ ...previous, filter, page, error: err instanceof Error ? err.message : "Arama yapılamadı" }));
      });
    return () => { cancelled = true; };
  }, [query, sort, brand, page, filter]);

  function submit(e: React.FormEvent) {
    e.preventDefault();
    const next = input.trim();
    if (next) router.replace(`/arama?q=${encodeURIComponent(next)}`, { scroll: false });
  }

  const firstLoad = loading && page === 1;

  return (
    <>
      <form onSubmit={submit} role="search" className="max-w-2xl mb-4">
        <div className="relative">
          <input
            type="search"
            aria-label="Aranacak ürün, marka veya kategori"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder="Ürün, marka veya kategori ara..."
            className="w-full h-12 pl-5 pr-14 rounded-full border border-border bg-card-bg text-text-primary placeholder:text-text-secondary focus:outline-none focus:border-primary focus:ring-2 focus:ring-primary/20 transition-colors text-base"
          />
          <button
            type="submit"
            className="absolute right-1.5 top-1.5 w-9 h-9 rounded-full bg-primary text-white flex items-center justify-center hover:bg-primary-dark transition-colors"
            aria-label="Ara"
          >
            <SearchIcon className="w-4 h-4" strokeWidth={2} />
          </button>
        </div>
      </form>

      {!query ? (
        <Message title="Aramanızı yapmak için yukarıdaki kutuya yazın." />
      ) : (
        <>
          {results.brands.length > 0 && (
            <div className="search-listing-controls">
              <select aria-label="Markaya göre filtrele" value={brand} onChange={(e) => { setBrand(e.target.value); setPage(1); }}>
                <option value="">Tüm markalar</option>
                {results.brands.map((b) => <option key={b.id} value={b.id}>{b.name} ({b.count})</option>)}
              </select>
              <select aria-label="Arama sonuçlarını sırala" value={sort} onChange={(e) => { setSort(e.target.value); setPage(1); }}>
                <option value="">Önerilen sıralama</option>
                <option value="price_asc">Fiyat: Artan</option>
                <option value="price_desc">Fiyat: Azalan</option>
              </select>
            </div>
          )}

          {firstLoad ? (
            <div className="flex items-center justify-center py-20"><Spinner size="lg" /></div>
          ) : results.error && results.products.length === 0 ? (
            <Message title="Arama yapılamadı." detail={results.error}>
              <button type="button" onClick={() => setAttempt((n) => n + 1)} className="mt-4 h-11 px-6 rounded-xl bg-primary text-white font-medium">Tekrar dene</button>
            </Message>
          ) : results.products.length === 0 ? (
            <Message title="Sonuç bulunamadı." detail="Farklı bir arama terimi deneyin veya filtrelerinizi değiştirin." />
          ) : (
            <>
              <p className="text-sm text-text-secondary mb-6" role="status">
                &quot;{query}&quot; için <strong>{results.total.toLocaleString("tr-TR")}</strong> sonuç bulundu.
              </p>
              <ProductGrid products={results.products} />
              {results.error && <p role="alert" className="mt-6 text-center text-sm text-accent-rose">{results.error}</p>}
              {(page < results.totalPages || results.error) && (
                <div className="mt-8 text-center">
                  <button type="button" disabled={loading} onClick={() => (results.error ? setAttempt((n) => n + 1) : setPage((n) => n + 1))} className="h-12 px-8 rounded-xl border border-border font-medium text-text-primary hover:border-primary hover:text-primary transition-colors disabled:opacity-50">
                    {loading ? "Yükleniyor…" : results.error ? "Tekrar dene" : `Daha fazla göster (${results.products.length} / ${results.total.toLocaleString("tr-TR")})`}
                  </button>
                </div>
              )}
            </>
          )}
        </>
      )}
    </>
  );
}

function Message({ title, detail, children }: { title: string; detail?: string; children?: React.ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center py-16 text-center">
      <SearchIcon className="w-16 h-16 text-border mb-4" strokeWidth={1} />
      <p className="text-text-secondary text-lg">{title}</p>
      {detail && <p className="text-text-secondary text-sm mt-2">{detail}</p>}
      {children}
    </div>
  );
}

function SearchIcon({ className, strokeWidth }: { className: string; strokeWidth: number }) {
  return (
    <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" strokeWidth={strokeWidth} stroke="currentColor" className={className} aria-hidden>
      <path strokeLinecap="round" strokeLinejoin="round" d="M21 21l-5.197-5.197m0 0A7.5 7.5 0 105.196 5.196a7.5 7.5 0 0010.607 10.607z" />
    </svg>
  );
}
