import { VerifyEmail } from "@/components/auth/token-pages";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Verify your email" };

export default async function VerifyEmailPage({ searchParams }: { searchParams: Promise<{ token?: string }> }) {
    const { token } = await searchParams;
    return <VerifyEmail token={token} />;
}
