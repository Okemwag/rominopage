import { LeadDetail } from "@/components/crm/leads/lead-detail";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Lead" };

export default async function LeadPage({ params }: { params: Promise<{ leadId: string }> }) {
    const { leadId } = await params;
    return <LeadDetail id={leadId} />;
}
