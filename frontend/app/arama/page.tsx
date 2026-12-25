import type { Metadata } from "next";
import Header from "@/components/layout/Header";
import Footer from "@/components/layout/Footer";
import Breadcrumb from "@/components/layout/Breadcrumb";
import SearchResults from "@/components/search/SearchResults";

type Props = { searchParams: Promise<{ q?: string | string[] }> };

async function readQuery(searchParams: Props["searchParams"]): Promise<string> {
  const { q } = await searchParams;
  return typeof q === "string" ? q.trim() : "";
}

export async function generateMetadata({ searchParams }: Props): Promise<Metadata> {
  const query = await readQuery(searchParams);
  return {
    title: query ? `“${query}” arama sonuçları` : "Ürün Ara",
    description: "İstanbul Vitamin'de ürün, marka ve kategori arayın.",
    alternates: { canonical: "/arama" },
    robots: { index: false, follow: true },
  };
}

export default async function AramaPage({ searchParams }: Props) {
  const query = await readQuery(searchParams);
  return (
    <div className="flex flex-col min-h-screen">
      <Header />
      <main className="flex-1">
        <div className="max-w-7xl mx-auto px-4 py-4 mobile-product-rows">
          <Breadcrumb items={[{ label: "Arama" }]} />
          <h1 className="font-display text-xl lg:text-3xl text-text-primary mb-3">Ürün Ara</h1>
          {/* Yeni arama terimi filtreleri ve sayfayı sıfırlar. */}
          <SearchResults key={query} query={query} />
        </div>
      </main>
      <Footer />
    </div>
  );
}
