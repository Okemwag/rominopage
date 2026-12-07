import { WorkspaceRedirect } from "@/components/auth/workspace-redirect";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Opening SalesFlow", robots: { index: false } };

/** Post-sign-in landing: opens the last organization, the only one, or onboarding. */
export default function AppEntry() {
    return <WorkspaceRedirect />;
}
