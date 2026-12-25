import type { Category } from "@/types";

export const SITE_NAME = "İstanbul Vitamin";

export function siteBase(): string {
  return (process.env.NEXT_PUBLIC_SITE_URL || "http://localhost:3000").replace(/\/+$/, "");
}

/** Yönetimden girilen başlık site adını içeriyorsa kök şablon onu ikinci kez eklemesin. */
export function pageTitle(title: string): string | { absolute: string } {
  return title.includes(SITE_NAME) ? { absolute: title } : title;
}

const ENTITIES: Record<string, string> = { amp: "&", lt: "<", gt: ">", quot: '"', "#39": "'", nbsp: " " };

/** İlk dolu metni düz yazıya çevirir ve arama sonucuna sığacak uzunlukta keser. */
export function metaDescription(...candidates: (string | null | undefined)[]): string | undefined {
  for (const candidate of candidates) {
    const text = (candidate ?? "")
      .replace(/<[^>]*>/g, " ")
      .replace(/&(amp|lt|gt|quot|#39|nbsp);/g, (_, name: string) => ENTITIES[name])
      .replace(/\s+/g, " ")
      .trim();
    if (!text) continue;
    if (text.length <= 160) return text;
    const cut = text.slice(0, 159);
    return `${cut.slice(0, cut.lastIndexOf(" ") > 80 ? cut.lastIndexOf(" ") : 159)}…`;
  }
  return undefined;
}

/** Kategorinin ağaçtaki tek adresi; aynı kategoriye kısa yoldan da ulaşılabiliyor. */
export function categoryPath(nodes: Category[], id: number, prefix = ""): string | null {
  for (const node of nodes) {
    const path = `${prefix}/${node.slug}`;
    if (node.id === id) return path;
    const nested = categoryPath(node.children ?? [], id, path);
    if (nested) return nested;
  }
  return null;
}
