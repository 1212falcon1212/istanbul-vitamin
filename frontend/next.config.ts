import type { NextConfig } from "next";

// deploymentId her build'de yeni bir id üretir. Canlıda açık olan tarayıcı
// deploy olduktan sonra eski chunk hash'lerini prefetch cache'inde tutuyordu;
// Link'e tıklayınca URL pushState ile değişiyor ama yeni RSC fetch'i stale
// bundle'a denk gelip sessizce başarısız oluyor, sayfa olduğu yerde kalıyordu
// (refresh sonrası gidiyor). deploymentId set edilince Next.js chunk fetch'lerine
// dId param'ı ekleyip mismatch'i yakalıyor ve tam page reload tetikliyor.
const deploymentId =
  process.env.NEXT_DEPLOYMENT_ID ||
  process.env.VERCEL_GIT_COMMIT_SHA ||
  String(Date.now());

const nextConfig: NextConfig = {
  deploymentId,
  poweredByHeader: false,
  async headers() {
    return [
      { source: "/:path*", headers: [{key:"X-Content-Type-Options",value:"nosniff"},{key:"Referrer-Policy",value:"strict-origin-when-cross-origin"},{key:"X-Frame-Options",value:"SAMEORIGIN"},{key:"Strict-Transport-Security",value:"max-age=31536000; includeSubDomains"},{key:"Content-Security-Policy",value:"base-uri 'self'; object-src 'none'; frame-ancestors 'self'"},{key:"Permissions-Policy",value:"camera=(self), microphone=(), geolocation=()"}] },
      { source: "/sw.js", headers: [{key:"Cache-Control",value:"no-cache, no-store, must-revalidate"},{key:"Service-Worker-Allowed",value:"/"}] },
      { source: "/manifest.json", headers: [{key:"Cache-Control",value:"no-cache"}] },
    ];
  },
  images: {
    // Next 16 SSRF korumasi: dev'de local backend'den (localhost:8080)
    // gelen gorsellerin optimize edilebilmesi icin sadece dev'de aciyoruz.
    dangerouslyAllowLocalIP: process.env.NODE_ENV !== "production",
    remotePatterns: [
      { protocol: "https", hostname: "www.kozvit.com", pathname: "/images/**" },
      { protocol: "https", hostname: "witcdn.dermoeczanem.com" },
      { hostname: "placehold.co" },
      { hostname: "cdn.myikas.com" },
      { hostname: "*.myikas.com" },
      { hostname: "localhost", port: "8080", pathname: "/uploads/**" },
      { hostname: "localhost" },
      { protocol: "https", hostname: "istanbulvitamin.com", pathname: "/uploads/**" },
      { protocol: "https", hostname: "www.istanbulvitamin.com", pathname: "/uploads/**" },
      { protocol: "https", hostname: "api.istanbulvitamin.com", pathname: "/uploads/**" },
    ],
  },
};

export default nextConfig;
