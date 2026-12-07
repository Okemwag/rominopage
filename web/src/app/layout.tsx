import "@/styles/globals.css";
import { AppProviders } from "@/components/providers/app-providers";
import { Toaster } from "@/components/ui/sonner";
import { base, heading, SITE, subheading } from "@/constants";
import { cn } from "@/lib";
import type { Metadata, Viewport } from "next";

export const metadata: Metadata = {
    metadataBase: new URL(process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000"),
    title: { default: `${SITE.name} | WhatsApp-first sales CRM for African businesses`, template: `%s | ${SITE.name}` },
    description: SITE.description,
    icons: [
        { rel: "icon", url: "/icons/icon-dark.png", media: "(prefers-color-scheme: light)" },
        { rel: "icon", url: "/icons/icon.png", media: "(prefers-color-scheme: dark)" },
    ],
    openGraph: { type: "website", siteName: SITE.name, title: SITE.name, description: SITE.description, locale: "en_KE" },
    twitter: { card: "summary", title: SITE.name, description: SITE.description },
};

export const viewport: Viewport = {
    themeColor: [
        { color: "#09090b" },
    ],
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
    return (
        <html lang="en" suppressHydrationWarning>
            <body className={cn("min-h-screen bg-background text-foreground antialiased font-heading overflow-x-hidden !scrollbar-hide", base.variable, heading.variable, subheading.variable)}>
                <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[100] focus:rounded-md focus:bg-background focus:px-4 focus:py-2 focus:shadow">
                    Skip to content
                </a>
                <AppProviders>
                    <Toaster richColors theme="dark" position="top-right" />
                    {children}
                </AppProviders>
            </body>
        </html>
    );
}
