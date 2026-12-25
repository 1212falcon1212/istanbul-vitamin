"use client";

import {
  createContext,
  useContext,
  useState,
  useEffect,
  useCallback,
  useRef,
  type ReactNode,
} from "react";
import React from "react";
import { trackCommerce } from "@/lib/marketing";
import type { Cart, CartItem } from "@/types";

const API_BASE_URL =
  process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1";

function getSessionId(): string {
  if (typeof window === "undefined") return "";
  let sessionId = localStorage.getItem("cart_session_id");
  if (!sessionId) {
    sessionId = crypto.randomUUID();
    localStorage.setItem("cart_session_id", sessionId);
  }
  return sessionId;
}


async function cartRequest<T>(
  endpoint: string,
  method: string = "GET",
  body?: unknown
): Promise<T> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    "X-Session-ID": getSessionId(),
  };


  const res = await fetch(`${API_BASE_URL}${endpoint}`, {
    method,
    headers,
    body: body ? JSON.stringify(body) : undefined,
    credentials: "include",
  });

  const data = await res.json();
  if (!res.ok) {
    throw new Error(data.error || "Bir hata oluştu");
  }
  return data as T;
}

interface CartContextType {
  cartId: number | null;
  items: CartItem[];
  itemCount: number;
  subtotal: number;
  isLoading: boolean;
  addItem: (productId: number, quantity: number, variantId?: number) => Promise<void>;
  updateItem: (itemId: number, quantity: number) => Promise<void>;
  removeItem: (itemId: number) => Promise<void>;
  clearCart: () => void;
  refreshCart: () => Promise<void>;
  coupon: CouponState;
  applyCoupon: (code: string) => Promise<void>;
  removeCoupon: () => void;
}

interface CouponState {
  code: string;
  discount: number;
  error: string;
  loading: boolean;
}

const NO_COUPON: CouponState = { code: "", discount: 0, error: "", loading: false };
const COUPON_KEY = "cart_coupon";

const CartContext = createContext<CartContextType | undefined>(undefined);

export function CartProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<CartItem[]>([]);
  const [cartId, setCartId] = useState<number | null>(null);
  const [isLoading, setIsLoading] = useState(true);

  const fetchCart = useCallback(async () => {
    try {
      // Backend cevabı: {success, data: {cart: {items: [...]}}} şeklinde sarmalı.
      const res = await cartRequest<{
        success: boolean;
        data?: Cart | { cart?: Cart };
      }>("/cart");
      const payload = res.data as Cart | { cart?: Cart } | undefined;
      const cart =
        payload && "cart" in (payload as { cart?: Cart })
          ? (payload as { cart?: Cart }).cart
          : (payload as Cart | undefined);
      setItems(cart?.items ?? []);
      setCartId(cart?.id ?? null);
    } catch {
      setItems([]);
      setCartId(null);
    } finally {
      setIsLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchCart();
  }, [fetchCart]);

  // Login/logout sonrası sepeti yeniden yükle — aksi halde guest cart item ID'leri stale kalır.
  useEffect(() => {
    if (typeof window === "undefined") return;
    function onAuthChange() {
      fetchCart();
    }
    window.addEventListener("auth-changed", onAuthChange);
    return () => window.removeEventListener("auth-changed", onAuthChange);
  }, [fetchCart]);

  const itemCount = items.reduce((sum, item) => sum + item.quantity, 0);

  const subtotal = items.reduce((sum, item) => {
    const price = item.variant?.price ?? item.product?.price ?? 0;
    return sum + price * item.quantity;
  }, 0);

  const [coupon, setCoupon] = useState<CouponState>(NO_COUPON);
  const couponRequest = useRef(0);

  const applyCoupon = useCallback(async (raw: string) => {
    const code = raw.trim().toUpperCase();
    if (!code) return;
    const request = ++couponRequest.current;
    setCoupon((current) => ({ ...current, error: "", loading: true }));
    try {
      const res = await cartRequest<{ data?: { discount_amount?: number } }>("/cart/coupon", "POST", { code });
      const discount = Number(res.data?.discount_amount);
      if (!(discount > 0)) throw new Error("Kupon uygulanamadı");
      if (request !== couponRequest.current) return;
      sessionStorage.setItem(COUPON_KEY, code);
      setCoupon({ code, discount, error: "", loading: false });
    } catch (err) {
      if (request !== couponRequest.current) return;
      sessionStorage.removeItem(COUPON_KEY);
      setCoupon({ ...NO_COUPON, error: err instanceof Error ? err.message : "Kupon uygulanamadı" });
    }
  }, []);

  const removeCoupon = useCallback(() => {
    couponRequest.current++;
    sessionStorage.removeItem(COUPON_KEY);
    setCoupon(NO_COUPON);
  }, []);

  // Sepet değiştikçe kuponu yeniden doğrula: indirim tutarı ve alt limit sepete bağlıdır.
  useEffect(() => {
    const code = sessionStorage.getItem(COUPON_KEY);
    if (code && subtotal > 0) void applyCoupon(code);
  }, [subtotal, applyCoupon]);

  const addItem = useCallback(
    async (productId: number, quantity: number, variantId?: number) => {
      setIsLoading(true);
      try {
        const added = await cartRequest<{data:{cart:Cart}}>("/cart/items", "POST", {
          product_id: productId,
          quantity,
          variant_id: variantId,
        });
        const item = added.data?.cart?.items?.find(i => i.product_id === productId && (i.variant_id ?? undefined) === variantId);
        if (item) trackCommerce("add_to_cart", [{item_id:String(productId),price:item.variant?.price ?? item.product?.price ?? 0,quantity}]);
        await fetchCart();
      } finally {
        setIsLoading(false);
      }
    },
    [fetchCart]
  );

  const updateItem = useCallback(
    async (itemId: number, quantity: number) => {
      setIsLoading(true);
      try {
        await cartRequest(`/cart/items/${itemId}`, "PUT", { quantity });
        await fetchCart();
      } finally {
        setIsLoading(false);
      }
    },
    [fetchCart]
  );

  const removeItem = useCallback(
    async (itemId: number) => {
      setIsLoading(true);
      try {
        await cartRequest(`/cart/items/${itemId}`, "DELETE");
      } catch (err) {
        // Item zaten yoksa (stale ID — ör. login sonrası merge) hatayı yutup senkronla.
        const msg = err instanceof Error ? err.message : "";
        if (!msg.includes("bulunamadı")) {
          await fetchCart();
          throw err;
        }
      }
      await fetchCart();
      setIsLoading(false);
    },
    [fetchCart]
  );

  const clearCart = useCallback(() => {
    setItems([]);
    setCartId(null);
    removeCoupon();
  }, [removeCoupon]);

  return React.createElement(
    CartContext.Provider,
    {
      value: {
        cartId,
        items,
        itemCount,
        subtotal,
        isLoading,
        addItem,
        updateItem,
        removeItem,
        clearCart,
        refreshCart: fetchCart,
        coupon,
        applyCoupon,
        removeCoupon,
      },
    },
    children
  );
}

export function useCart() {
  const context = useContext(CartContext);
  if (context === undefined) {
    throw new Error("useCart must be used within a CartProvider");
  }
  return context;
}
