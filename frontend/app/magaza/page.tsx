import type { Metadata } from "next";
import { fetchInitialListing } from "@/lib/listing";
import Header from "@/components/layout/Header";
import Footer from "@/components/layout/Footer";
import Breadcrumb from "@/components/layout/Breadcrumb";
import ProductListing from "@/components/product/ProductListing";

export const metadata: Metadata = {
  title: "Mağaza",
  description: "Dermokozmetik, cilt bakımı, saç bakımı, vitamin ve güneş ürünlerini marka, kategori ve fiyata göre keşfedin.",
  alternates: { canonical: "/magaza" },
};

export default async function MagazaPage() {
  const initial = await fetchInitialListing();
  return (
    <div className="flex flex-col min-h-screen">
      <Header />
      <main className="flex-1">
        <div className="theme-container py-4">
          <Breadcrumb items={[{ label: "Mağaza" }]} />

          <div className="mb-6">
            <h1 className="font-display text-3xl text-text-primary">Mağaza</h1>
            <p className="text-sm text-text-secondary mt-1">
              Tüm ürünleri marka, kategori, fiyat ve stok durumuna göre keşfedin.
            </p>
          </div>

          <ProductListing initial={initial} />
        </div>
      </main>
      <Footer />
    </div>
  );
}
