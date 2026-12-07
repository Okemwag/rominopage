import { LeadSettings } from "@/components/settings/lead-settings";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Leads · Settings" };

export default function Page() {
    return <LeadSettings />;
}
