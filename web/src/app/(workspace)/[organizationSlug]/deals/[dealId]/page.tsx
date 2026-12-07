import { DealDetail } from "@/components/crm/deals/deal-detail";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Deal" };

export default async function DealPage({ params }: { params: Promise<{ dealId: string }> }) {
    const { dealId } = await params;
    return <DealDetail id={dealId} />;
}
