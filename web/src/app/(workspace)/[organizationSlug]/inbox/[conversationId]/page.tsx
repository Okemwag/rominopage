import { Inbox } from "@/components/inbox/inbox";
import type { Metadata } from "next";
import { Suspense } from "react";

export const metadata: Metadata = { title: "Conversation · Inbox" };

export default async function ConversationPage({ params }: { params: Promise<{ conversationId: string }> }) {
    const { conversationId } = await params;
    return <Suspense><Inbox conversationId={conversationId} /></Suspense>;
}
