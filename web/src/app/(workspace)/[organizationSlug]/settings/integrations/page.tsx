import { IntegrationsSettings } from "@/components/settings/integrations";
import type { Metadata } from "next";
import { Suspense } from "react";

export const metadata: Metadata = { title: "Facebook and Instagram · Settings" };

export default function IntegrationsSettingsPage() {
    // useSearchParams (OAuth result) needs a Suspense boundary.
    return <Suspense><IntegrationsSettings /></Suspense>;
}
