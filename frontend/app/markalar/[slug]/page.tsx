import Image from "next/image";
import { notFound } from "next/navigation";
import type { Brand } from "@/types";
import { fetchEntity } from "@/lib/fetch-api";
import { fetchInitialListing } from "@/lib/listing";
import Header from "@/components/layout/Header";
import Footer from "@/components/layout/Footer";
import Breadcrumb from "@/components/layout/Breadcrumb";
import ProductListing from "@/components/product/ProductListing";

type Props = { params: Promise<{ slug: string }> };

export default async function BrandDetailPage({ params }: Props) {
  const { slug } = await params;
  const brand = await fetchEntity<Brand>(`/brands/${encodeURIComponent(decodeURIComponent(slug))}`);
  if (!brand) notFound();
  const initial = await fetchInitialListing({ brand_id: brand.id });

  return (
    <div className="flex flex-col min-h-screen">
      <Header />
      <main className="flex-1">
        <div className="theme-container py-4">
          <Breadcrumb
            items={[
              { label: "Markalar", href: "/markalar" },
              { label: brand.name },
            ]}
          />

          {/* Brand header */}
          <div className="flex items-center gap-6 mb-8 p-6 rounded-2xl bg-white border border-border">
            {brand.logo_url && (
              <div className="w-20 h-20 rounded-xl overflow-hidden bg-primary-soft flex items-center justify-center shrink-0">
                <Image
                  src={brand.logo_url}
                  alt={brand.name}
                  width={80}
                  height={80}
                  className="object-contain"
                />
              </div>
            )}
            <div>
              <h1 className="font-display text-3xl text-text-primary">
                {brand.name}
              </h1>
              {brand.description && (
                <p className="text-text-secondary text-sm mt-2 max-w-2xl">
                  {brand.description}
                </p>
              )}
            </div>
          </div>

          <ProductListing
            key={brand.id}
            initial={initial}
            locked={{ brand_id: brand.id }}
            showBrandFilter={false}
          />
        </div>
      </main>
      <Footer />
    </div>
  );
}
