import { Onboarding } from "@/components/auth/onboarding";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Set up your workspace" };

export default function OnboardingPage() {
    return <Onboarding />;
}
