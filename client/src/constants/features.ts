import {
    ChartColumnBigIcon,
    DatabaseIcon,
    TrendingUpIcon,
    WandSparklesIcon,
    ZapIcon
} from "lucide-react";

export const FEATURES = [
    {
        title: "Predictive Resolution",
        description: "AI agents detect and resolve issues before customers notice them",
        icon: WandSparklesIcon,
        image: "/images/feature-two.svg",
    },
    {
        title: "Behavioral Intelligence",
        description: "Infer satisfaction from hesitation, repetition, and user behavior patterns",
        icon: ChartColumnBigIcon,
        image: "/images/feature-one.svg",
    },
    {
        title: "Autonomous Actions",
        description: "End-to-end issue resolution without human escalation or coordination",
        icon: DatabaseIcon,
        image: "/images/feature-three.svg",
    },
    {
        title: "Zero-Effort Experience",
        description: "Remove cognitive load while maintaining transparency and control",
        icon: TrendingUpIcon,
        image: "/images/feature-four.svg",
    },
    {
        title: "Continuous Understanding",
        description: "Real-time adaptation to individual constraints and context",
        icon: ZapIcon,
        image: "/images/feature-five.svg",
    }
]