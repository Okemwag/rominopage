import { LeadsList } from "@/components/crm/leads/leads-list";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Leads" };

export default function LeadsPage() {
    return <LeadsList />;
}
