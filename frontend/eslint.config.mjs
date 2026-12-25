import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

// Kuralı değiştirebilmek için eklentinin aynı kopyası gerekiyor.
const plugin = (name) =>
  [...nextVitals, ...nextTs].find((entry) => entry.plugins?.[name]).plugins[name];

const eslintConfig = defineConfig([
  ...nextVitals,
  ...nextTs,
  {
    // Node'un kendi test koşucusu CommonJS dosyalarıyla çalışıyor.
    files: ["tests/**/*.cjs"],
    plugins: { "@typescript-eslint": plugin("@typescript-eslint") },
    rules: { "@typescript-eslint/no-require-imports": "off" },
  },
  {
    files: ["**/*.{ts,tsx}"],
    plugins: {
      "react-hooks": plugin("react-hooks"),
      "@typescript-eslint": plugin("@typescript-eslint"),
    },
    rules: {
      // Sayfa açılınca veri çeken ve tarayıcı deposunu okuyan effect'lerde bilinçli
      // kullanılıyor; fazladan bir çizim dışında etkisi yok. Yeni kodda uyarı olarak görünür.
      "react-hooks/set-state-in-effect": "warn",
      "@typescript-eslint/no-unused-vars": ["warn", { argsIgnorePattern: "^_", varsIgnorePattern: "^_" }],
    },
  },
  // Override default ignores of eslint-config-next.
  globalIgnores([
    // Default ignores of eslint-config-next:
    ".next/**",
    "out/**",
    "build/**",
    "next-env.d.ts",
  ]),
]);

export default eslintConfig;
