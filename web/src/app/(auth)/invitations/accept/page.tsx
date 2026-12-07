import { AcceptInvitation } from "@/components/auth/accept-invitation";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Join your team" };

export default async function AcceptInvitationPage({ searchParams }: { searchParams: Promise<{ token?: string }> }) {
    const { token } = await searchParams;
    return <AcceptInvitation token={token} />;
}
