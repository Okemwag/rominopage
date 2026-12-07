import { ResetPassword } from "@/components/auth/token-pages";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Choose a new password" };

export default async function ResetPasswordPage({ searchParams }: { searchParams: Promise<{ token?: string }> }) {
    const { token } = await searchParams;
    return <ResetPassword token={token} />;
}
