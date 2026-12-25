import { serializeJsonLd } from "@/lib/json-ld";
import type { Metadata } from "next";
import type { Brand } from "@/types";
import { notFound } from "next/navigation";
import { fetchEntity } from "@/lib/fetch-api";
import { metaDescription, pageTitle, siteBase } from "@/lib/seo";

type Props = {
  params: Promise<{ slug: string }>;
  children: React.ReactNode;
};

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const brand = await fetchEntity<Brand>(`/brands/${encodeURIComponent(decodeURIComponent(slug))}`);
  const base = siteBase();

  if (!brand) {
    return {
      title: "Marka bulunamadı",
      robots: { index: false, follow: false },
    };
  }

  const canonical = `${base}/markalar/${brand.slug}`;
  const description = metaDescription(
    brand.meta_description,
    brand.description,
    `${brand.name} ürünlerini ve güncel fiyatlarını inceleyin; İstanbul Vitamin'den güvenle sipariş verin.`
  );

  return {
    title: pageTitle(brand.meta_title || `${brand.name} Ürünleri`),
    description,
    alternates: { canonical },
    openGraph: {
      title: brand.name,
      description,
      type: "website",
      url: canonical,
      images: brand.logo_url ? [{ url: brand.logo_url }] : [],
    },
  };
}

export default async function BrandLayout({ params, children }: Props) {
  const { slug } = await params;
  const brand = await fetchEntity<Brand>(`/brands/${encodeURIComponent(decodeURIComponent(slug))}`);
  if (!brand) notFound();
  const base = siteBase();

  const breadcrumbLd = {
        "@context": "https://schema.org",
        "@type": "BreadcrumbList",
        itemListElement: [
          {
            "@type": "ListItem",
            position: 1,
            name: "Ana Sayfa",
            item: base,
          },
          {
            "@type": "ListItem",
            position: 2,
            name: "Markalar",
            item: `${base}/markalar`,
          },
          {
            "@type": "ListItem",
            position: 3,
            name: brand.name,
            item: `${base}/markalar/${brand.slug}`,
          },
        ],
      };

  return (
    <>
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: serializeJsonLd(breadcrumbLd) }}
      />
      {children}
    </>
  );
}
