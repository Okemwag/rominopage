export type PLAN = {
    id: string;
    title: string;
    desc: string;
    /** Whole Kenyan shillings. */
    monthlyPrice: number;
    annuallyPrice: number;
    badge?: string;
    buttonText: string;
    features: string[];
    link: string;
};

/** Planned launch pricing (spec §28.1); annual applies the 15% annual discount. */
const annual = (monthly: number) => Math.round(monthly * 12 * 0.85);

export const PLANS: PLAN[] = [
    {
        id: "starter",
        title: "Starter",
        desc: "For small teams moving their leads off spreadsheets and personal phones.",
        monthlyPrice: 2499,
        annuallyPrice: annual(2499),
        buttonText: "Start with Starter",
        features: [
            "3 users",
            "1 WhatsApp number",
            "2 pipelines",
            "Meta lead capture",
            "Basic automation",
            "Standard reports"
        ],
        link: "#"
    },
    {
        id: "growth",
        title: "Growth",
        desc: "For growing sales teams that run ads and close with quotations.",
        monthlyPrice: 5999,
        annuallyPrice: annual(5999),
        badge: "Most Popular",
        buttonText: "Choose Growth",
        features: [
            "10 users",
            "3 WhatsApp numbers",
            "Unlimited pipelines",
            "Advanced automation",
            "AI sales assistant",
            "Quotations and M-Pesa payments",
            "Advanced reporting"
        ],
        link: "#"
    },
    {
        id: "business",
        title: "Business",
        desc: "For larger teams that need control, integrations and scale.",
        monthlyPrice: 14999,
        annuallyPrice: annual(14999),
        buttonText: "Choose Business",
        features: [
            "30 users",
            "10 WhatsApp numbers",
            "Custom roles and permissions",
            "Public API",
            "Higher usage allowances",
            "Priority support"
        ],
        link: "#"
    },
];
