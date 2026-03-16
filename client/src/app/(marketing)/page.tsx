import Wrapper from "@/components/global/wrapper";
import Analysis from "@/components/marketing/analysis";
import CTA from "@/components/marketing/cta";
import Features from "@/components/marketing/features";
import Hero from "@/components/marketing/hero";
import Integration from "@/components/marketing/integration";
import Pricing from "@/components/marketing/pricing";
import { generateMetadata } from "@/utils";

export const metadata = generateMetadata({
    title: "Romino - AI Agents for Predictive Customer Satisfaction",
    description: "Transform customer experience with AI agents that predict and resolve issues before complaints. Zero tickets, zero surveys—just invisible, autonomous satisfaction through behavioral intelligence.",
    canonical: "https://romino.xyz",
});

const HomePage = () => {
    return (
        <Wrapper className="py-20 relative">
            <Hero />
            <Features />
            <Analysis />
            <Integration />
            <Pricing />
            <CTA />
        </Wrapper>
    )
};

export default HomePage
