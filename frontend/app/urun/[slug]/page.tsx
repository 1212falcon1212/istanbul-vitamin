import MobileLCP from "@/components/MobileLCP";
import { serializeJsonLd } from "@/lib/json-ld";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import type { Product } from "@/types";
import { fetchAPI, fetchEntity } from "@/lib/fetch-api";
import { metaDescription, pageTitle, siteBase } from "@/lib/seo";
import Header from "@/components/layout/Header";
import Footer from "@/components/layout/Footer";
import Breadcrumb from "@/components/layout/Breadcrumb";
import ProductDetailContent from "@/components/product/ProductDetailContent";
import SimilarProducts from "@/components/product/SimilarProducts";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params;
  const product = await fetchEntity<Product>(`/products/${encodeURIComponent(decodeURIComponent(slug))}`);
  const base = siteBase();

  if (!product) {
    return {
      title: "Ürün Bulunamadı",
      robots: { index: false, follow: false },
    };
  }

  const canonical = `${base}/urun/${product.slug}`;

  const description = metaDescription(
    product.meta_description,
    product.short_description,
    product.description,
    `${product.name} fiyatı ve ürün bilgileri. Orijinal ürün, güvenli ödeme ve hızlı kargo ile İstanbul Vitamin'de.`
  );

  return {
    title: pageTitle(product.meta_title || product.name),
    description,
    alternates: { canonical },
    openGraph: {
      title: product.name,
      description,
      type: "website",
      url: canonical,
      images: product.images?.[0]?.image_url
        ? [{ url: product.images[0].image_url }]
        : undefined,
    },
  };
}

export default async function ProductDetailPage({ params }: Props) {
  const { slug } = await params;
  const product = await fetchEntity<Product>(`/products/${encodeURIComponent(decodeURIComponent(slug))}`);
  if (!product) notFound();

  const breadcrumbItems: { label: string; href?: string }[] = [];
  if (product.categories && product.categories.length > 0) {
    const category = product.categories[0];
    breadcrumbItems.push({ label: category.name, href: `/${category.slug}` });
  }
  breadcrumbItems.push({ label: product.name });

  const categoryId = product.categories?.[0]?.id;
  const relatedResp = categoryId
    ? await fetchAPI<Product[]>(
        `/products?category_id=${categoryId}&per_page=12`
      )
    : [];
  const related = Array.isArray(relatedResp) ? relatedResp : [];
  const relatedProducts = related
    .filter((p) => p.id !== product.id)
    .slice(0, 12);

  const base = siteBase();
  const productUrl = `${base}/urun/${product.slug}`;

  const jsonLd = {
    "@context": "https://schema.org",
    "@type": "Product",
    name: product.name,
    description: metaDescription(product.short_description, product.description, product.name),
    sku: product.sku,
    image: product.images?.map((img) => img.image_url) || [],
    brand: product.brand
      ? { "@type": "Brand", name: product.brand.name }
      : undefined,
    offers: {
      "@type": "Offer",
      price: product.price,
      priceCurrency: product.currency || "TRY",
      availability:
        product.stock > 0
          ? "https://schema.org/InStock"
          : "https://schema.org/OutOfStock",
      url: productUrl,
    },
  };

  // BreadcrumbList JSON-LD: Home -> [Category] -> Product. Category step is
  // included only when the product actually carries category metadata.
  const primaryCategory = product.categories?.[0];
  const breadcrumbListItems: Array<{
    "@type": "ListItem";
    position: number;
    name: string;
    item: string;
  }> = [
    { "@type": "ListItem", position: 1, name: "Ana Sayfa", item: base },
  ];
  if (primaryCategory) {
    breadcrumbListItems.push({
      "@type": "ListItem",
      position: 2,
      name: primaryCategory.name,
      item: `${base}/${primaryCategory.slug}`,
    });
  }
  breadcrumbListItems.push({
    "@type": "ListItem",
    position: breadcrumbListItems.length + 1,
    name: product.name,
    item: productUrl,
  });
  const breadcrumbLd = {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: breadcrumbListItems,
  };

  return (
    <div className="flex flex-col min-h-screen">
      <Header />

      <main className="flex-1 theme-product-detail">
        <MobileLCP page="product" />
        <div className="theme-container pdp-container">
          <Breadcrumb items={breadcrumbItems} />

          <ProductDetailContent key={product.id} product={product} />

          {/* Benzer Ürünler — slider */}
          {relatedProducts.length > 0 && (
            <div className="pdp-related">
              <SimilarProducts products={relatedProducts} />
            </div>
          )}
        </div>

        <script
          type="application/ld+json"
          dangerouslySetInnerHTML={{ __html: serializeJsonLd(jsonLd) }}
        />
        <script
          type="application/ld+json"
          dangerouslySetInnerHTML={{ __html: serializeJsonLd(breadcrumbLd) }}
        />
      </main>

      <Footer />
    </div>
  );
}

