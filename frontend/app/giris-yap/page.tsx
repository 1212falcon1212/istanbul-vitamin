"use client";

import { useEffect, useState, type FormEvent, use } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { safeAuthRedirect } from "@/lib/auth-redirect";
import { useAuth } from "@/lib/auth";
import GoogleSignIn from "@/components/auth/GoogleSignIn";
import AuthShell from "@/components/auth/AuthShell";
import Spinner from "@/components/ui/Spinner";

interface GirisYapPageProps {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}

export default function GirisYapPage({ searchParams }: GirisYapPageProps) {
  const sp = use(searchParams);
  const redirect = safeAuthRedirect(sp.redirect);

  const router = useRouter();
  const { login, isAuthenticated, isLoading: authLoading } = useAuth();

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!authLoading && isAuthenticated) {
      router.replace(redirect);
    }
  }, [authLoading, isAuthenticated, redirect, router]);

  if (!authLoading && isAuthenticated) {
    return null;
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");

    if (!email.trim() || !password.trim()) {
      setError("E-posta ve şifre zorunludur");
      return;
    }

    setLoading(true);
    try {
      await login(email, password);
      router.push(redirect);
    } catch (err) {
      const message =
        err instanceof Error
          ? err.message
          : "Giriş başarısız. Lütfen tekrar deneyin.";
      setError(message);
    } finally {
      setLoading(false);
    }
  }

  const inputClass =
    "w-full h-12 px-4 rounded-xl border border-border bg-white text-sm text-text-primary placeholder:text-text-secondary focus:outline-none focus:border-primary focus:ring-2 focus:ring-primary/20 transition-colors";

  return (
    <AuthShell
      title={
        <>
          Tekrar hoş geldin.
          <br />
          <span className="text-primary">Devam edelim.</span>
        </>
      }
      subtitle={
        <>
          Hesabın yok mu?{" "}
          <Link
            href="/kayit-ol"
            className="text-primary font-medium hover:underline"
          >
            Hesap oluştur
          </Link>
        </>
      }
    >
      {error && (
        <div className="bg-red-50 text-red-600 text-sm rounded-lg px-4 py-3 mb-4 border border-red-100">
          {error}
        </div>
      )}

      <form onSubmit={handleSubmit} className="space-y-4">
        <div>
          <label className="block text-xs font-semibold uppercase tracking-widest text-text-secondary mb-2">
            E-posta
          </label>
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="ornek@email.com"
            autoComplete="email"
            className={inputClass}
          />
        </div>

        <div>
          <div className="flex items-center justify-between mb-2">
            <label className="text-xs font-semibold uppercase tracking-widest text-text-secondary">
              Şifre
            </label>
            <Link
              href="/sifremi-unuttum"
              className="text-xs text-primary hover:underline"
            >
              Şifremi unuttum
            </Link>
          </div>
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="••••••••"
            autoComplete="current-password"
            className={inputClass}
          />
        </div>

        <button
          type="submit"
          disabled={loading}
          className="w-full h-12 bg-primary text-white rounded-xl font-semibold hover:bg-primary-hover transition-colors disabled:opacity-50 disabled:cursor-not-allowed flex items-center justify-center gap-2 shadow-sm"
        >
          {loading ? (
            <>
              <Spinner size="sm" className="text-white" />
              Giriş yapılıyor…
            </>
          ) : (
            "Giriş Yap"
          )}
        </button>
      </form>

      {/* Divider */}
      <div className="flex items-center gap-3 my-6">
        <div className="flex-1 h-px bg-border" />
        <span className="text-[11px] uppercase tracking-widest text-text-secondary">
          veya
        </span>
        <div className="flex-1 h-px bg-border" />
      </div>

      <GoogleSignIn />
    </AuthShell>
  );
}
