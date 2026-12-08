import { IntegrationsHub } from "@/components/settings/integrations-hub";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Integrations" };

export default function IntegrationsPage() {
    return <IntegrationsHub />;
}
