import { DealsBoard } from "@/components/crm/deals/board";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Deals" };

export default function DealsPage() {
    return <DealsBoard />;
}
