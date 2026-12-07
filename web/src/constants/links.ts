/**
 * Where "Get early access" buttons point. Set NEXT_PUBLIC_EARLY_ACCESS_URL to a
 * form or mailto link; until then the buttons scroll to pricing.
 */
export const EARLY_ACCESS_HREF = process.env.NEXT_PUBLIC_EARLY_ACCESS_URL || "#pricing";

export const NAV_LINKS = [
    {
        name: "Features",
        href: "#features"
    },
    {
        name: "Dashboard",
        href: "#dashboard"
    },
    {
        name: "Channels",
        href: "#channels"
    },
    {
        name: "Pricing",
        href: "#pricing"
    },
];
