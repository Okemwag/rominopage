import { Onboarding } from "@/components/auth/onboarding";
import type { Metadata } from "next";
import { Suspense } from "react";

export const metadata: Metadata = { title: "Set up your workspace" };

export default function OnboardingPage() {
    // Suspense: the wizard reads its step from the URL.
    return <Suspense><Onboarding /></Suspense>;
}
