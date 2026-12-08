import { Inbox } from "@/components/inbox/inbox";
import type { Metadata } from "next";
import { Suspense } from "react";

export const metadata: Metadata = { title: "Inbox" };

export default function InboxPage() {
    // View filters live in the URL (useSearchParams).
    return <Suspense><Inbox /></Suspense>;
}
