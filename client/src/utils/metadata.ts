import { Metadata } from "next";

interface MetadataProps {
    title?: string;
    description?: string;
    icons?: Metadata["icons"];
    noIndex?: boolean;
    keywords?: string[];
    author?: string;
    twitterHandle?: string;
    type?: "website" | "article" | "profile";
    locale?: string;
    alternates?: Record<string, string>;
    publishedTime?: string;
    modifiedTime?: string;
    image?: string;
    canonical?: string;
}

export const generateMetadata = ({
    title = `Romino - AI Agents for Predictive Customer Satisfaction`,
    description = `Romino uses AI agents to predict and resolve customer issues before they complain. Zero tickets, zero surveys—just invisible, autonomous satisfaction through behavioral intelligence and predictive resolution. Transform customer experience with AI-powered automation.`,
    icons = [
        {
            rel: "icon",
            url: "/icons/icon-dark.png",
            media: "(prefers-color-scheme: light)",
        },
        {
            rel: "icon",
            url: "/icons/icon.png",
            media: "(prefers-color-scheme: dark)",
        },
    ],
    noIndex = false,
    keywords = [
        "AI customer satisfaction",
        "predictive customer service",
        "autonomous support automation",
        "behavioral intelligence platform",
        "zero-effort customer experience",
        "customer engagement AI",
        "proactive support system",
        "AI agents for customer service",
        "customer experience automation",
        "satisfaction prediction software",
        "behavioral pattern detection",
        "autonomous issue resolution",
        "customer success AI",
        "predictive analytics customer service",
        "AI-powered customer support"
    ],
    author = process.env.NEXT_PUBLIC_AUTHOR_NAME || "Romino",
    type = "website",
    image = "/images/dashboard.png",
    canonical,
}: MetadataProps = {}): Metadata => {
    const metadataBase = new URL(process.env.NEXT_PUBLIC_APP_URL || "https://romino.xyz");
    const ogImage = new URL(image, metadataBase).toString();

    return {
        metadataBase,
        title: {
            template: `%s | Romino - AI Customer Satisfaction`,
            default: title
        },
        description,
        keywords,
        authors: [{ name: author }],
        creator: author,
        publisher: "Romino",
        formatDetection: {
            email: false,
            address: false,
            telephone: false,
        },
        icons,
        robots: noIndex ? {
            index: false,
            follow: false,
        } : {
            index: true,
            follow: true,
            googleBot: {
                index: true,
                follow: true,
                'max-video-preview': -1,
                'max-image-preview': 'large',
                'max-snippet': -1,
            },
        },
        openGraph: {
            type,
            locale: 'en_US',
            url: canonical || metadataBase.toString(),
            title,
            description,
            siteName: 'Romino',
            images: [
                {
                    url: ogImage,
                    width: 1200,
                    height: 630,
                    alt: 'Romino - AI Agents for Customer Satisfaction',
                },
            ],
        },
        twitter: {
            card: 'summary_large_image',
            title,
            description,
            images: [ogImage],
            creator: '@romino',
        },
        alternates: {
            canonical: canonical || metadataBase.toString(),
        },
        verification: {
            google: process.env.NEXT_PUBLIC_GOOGLE_SITE_VERIFICATION,
        },
    };
};