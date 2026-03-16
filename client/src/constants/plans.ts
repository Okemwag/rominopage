export type PLAN = {
    id: string;
    title: string;
    desc: string;
    monthlyPrice: number;
    annuallyPrice: number;
    badge?: string;
    buttonText: string;
    features: string[];
    link: string;
};

export const PLANS: PLAN[] = [
    {
        id: "standard",
        title: "Standard",
        desc: "For teams ready to move beyond reactive support and start predicting customer needs.",
        monthlyPrice: 29,
        annuallyPrice: 306,
        buttonText: "Start with Standard",
        features: [
            "Behavioral signal detection",
            "Up to 5,000 user sessions/mo",
            "Basic autonomous resolution",
            "Issue prediction dashboard",
            "Explainable AI actions",
            "5 team members",
            "Email support"
        ],
        link: "#"
    },
    {
        id: "mastermind",
        title: "Pro",
        desc: "For businesses scaling zero-effort experiences with advanced predictive capabilities.",
        monthlyPrice: 79,
        annuallyPrice: 834,
        badge: "Most Popular",
        buttonText: "Upgrade to Pro",
        features: [
            "Unlimited user sessions",
            "Advanced behavioral inference",
            "End-to-end autonomous resolution",
            "Custom constraint modeling",
            "Real-time adaptation engine",
            "Priority support",
            "Up to 25 team members"
        ],
        link: "#"
    },
    // {
    //     id: "enterprise",
    //     title: "Enterprise",
    //     desc: "Full-scale AI marketing solution for large organizations",
    //     monthlyPrice: 199,
    //     annuallyPrice: 2101,
    //     badge: "Custom AI Solutions",
    //     buttonText: "Contact Sales",
    //     features: [
    //         "Unlimited AI content",
    //         "Custom AI model training",
    //         "Advanced automation workflows",
    //         "Multi-brand management",
    //         "API access",
    //         "Unlimited team members",
    //         "24/7 priority support",
    //         "Dedicated success manager",
    //     ],
    //     link: "https://stripe.com/enterprise-plan-link"
    // }
];

export const PLANS_FAQ = [
    {
        id: 1,
        question: "How does predictive resolution work?",
        answer: "Our AI agents continuously observe user behavior patterns—hesitation, repetition, delays—and autonomously resolve issues before customers need to complain or contact support."
    },
    {
        id: 2,
        question: "What makes this different from traditional support?",
        answer: "Instead of waiting for tickets or surveys, we infer satisfaction from behavior and act proactively. The best experience is invisible—issues are resolved before they become visible to customers."
    },
    {
        id: 3,
        question: "Is there a discount for annual billing?",
        answer: "Yes, you can save 15% by choosing annual billing over monthly billing for any of our plans."
    },
    {
        id: 4,
        question: "How do you ensure AI actions are trustworthy?",
        answer: "Every autonomous action is explicit, explainable, and reversible. We optimize for transparency and control, not just speed. You maintain full visibility into what the system does and why."
    },
    {
        id: 5,
        question: "Can this replace our entire support team?",
        answer: "Our goal is to remove the need for coordination, not people. AI agents handle predictable issues autonomously, freeing your team to focus on complex, high-value interactions that require human judgment."
    },
    {
        id: 6,
        question: "What kind of support do you provide?",
        answer: "We offer email support for Standard plans, priority support for Pro plans, and 24/7 dedicated support with a personal account manager for Enterprise plans."
    },
    {
        id: 7,
        question: "Can I upgrade or downgrade my plan?",
        answer: "Yes, you can change your plan at any time. If you upgrade, you'll be prorated for the remainder of your billing period. Downgrades take effect at the next billing cycle."
    },
    {
        id: 8,
        question: "How quickly can we see results?",
        answer: "Most teams see a reduction in support tickets within the first week as the system learns behavioral patterns. Full autonomous resolution capabilities typically mature within 30 days."
    },
    {
        id: 9,
        question: "What security measures do you have in place?",
        answer: "We offer industry-standard security for all plans, with additional features like SSO, audit logs, and custom security policies available in the Enterprise plan."
    }
];

export const PLANS_TABLE = [
    {
        id: 1,
        title: 'Standard',
        priceMonthly: '$29',
        priceYearly: "$290",
        buttonText: 'Start free trial',
        usage: {
            members: '5 members',
            contentGeneration: '5,000 sessions/mo',
            socialChannels: 'Basic resolution',
            brands: '1 workspace',
        },
        features: [
            'Behavioral signal detection',
            'Issue prediction dashboard',
            'Basic autonomous actions',
            'Explainable AI decisions',
            'Action reversibility',
            'Email support',
            'Mobile app access',
            'Community support',
        ],
    },
    {
        id: 2,
        title: 'Pro',
        priceMonthly: '$79',
        priceYearly: "$790",
        buttonText: 'Upgrade to Pro',
        usage: {
            members: '25 members',
            contentGeneration: 'Unlimited sessions',
            socialChannels: 'Advanced resolution',
            brands: '5 workspaces',
        },
        features: [
            'Advanced behavioral inference',
            'End-to-end autonomous resolution',
            'Custom constraint modeling',
            'Real-time adaptation',
            'Priority support',
            'API access',
            'Advanced analytics',
            'Custom workflows',
            'Dedicated success manager',
        ],
    },
    {
        id: 3,
        title: 'Enterprise',
        priceMonthly: '$199',
        priceYearly: "$1990",
        buttonText: 'Contact sales',
        usage: {
            members: 'Unlimited',
            contentGeneration: 'Unlimited',
            socialChannels: 'Custom AI models',
            brands: 'Unlimited',
        },
        features: [
            'Custom AI agent training',
            'Multi-brand management',
            'Advanced security & compliance',
            'Custom integrations',
            '24/7 dedicated support',
            'Custom model training',
            'Enterprise analytics',
            'White-label options',
            'SLA guarantees',
        ],
    },
];
