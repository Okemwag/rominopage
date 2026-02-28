import "@/styles/globals.css";
import { cn } from "@/lib";
import { generateMetadata } from "@/utils";
import { base, heading } from "@/constants";
import { Toaster } from "@/components/ui/sonner";
import { subheading } from "@/constants/fonts";
import { StructuredData } from "@/components/seo/structured-data";
import { GoogleAnalytics } from "@/components/seo/google-analytics";
import { AppProviders } from "@/components/providers/app-providers";

export const metadata = generateMetadata();

export default function RootLayout({
    children,
}: Readonly<{
    children: React.ReactNode;
}>) {
    return (
        <html lang="en" suppressHydrationWarning>
            <head>
                <link rel="canonical" href="https://romino.xyz" />
                <meta name="viewport" content="width=device-width, initial-scale=1, maximum-scale=5" />
                <meta httpEquiv="x-ua-compatible" content="ie=edge" />
                <link rel="preconnect" href="https://fonts.googleapis.com" />
                <link rel="dns-prefetch" href="https://fonts.googleapis.com" />
            </head>
            <body
                className={cn(
                    "min-h-screen bg-background text-foreground antialiased font-heading overflow-x-hidden !scrollbar-hide",
                    base.variable,
                    heading.variable,
                    subheading.variable,
                )}
            >
                <AppProviders>
                    <GoogleAnalytics />
                    <StructuredData />
                    <Toaster richColors theme="dark" position="top-right" />
                    {children}
                </AppProviders>
            </body>
        </html>
    );
};
