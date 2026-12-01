import type { Metadata, Viewport } from "next";
import { Atkinson_Hyperlegible_Next, Literata } from "next/font/google";
import "./globals.css";

const literata = Literata({ subsets: ["latin"], variable: "--font-literata", axes: ["opsz"] });
const atkinson = Atkinson_Hyperlegible_Next({
  subsets: ["latin"],
  variable: "--font-atkinson",
  // Next has no fallback metrics for this family yet.
  adjustFontFallback: false,
});

export const metadata: Metadata = {
  title: { default: "REL", template: "%s · REL" },
  description: "Short, verified cards in decks you finish in one sitting.",
  applicationName: "REL",
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  viewportFit: "cover",
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#f1f3f0" },
    { media: "(prefers-color-scheme: dark)", color: "#121917" },
  ],
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${literata.variable} ${atkinson.variable}`}>
      <body className="antialiased">{children}</body>
    </html>
  );
}
