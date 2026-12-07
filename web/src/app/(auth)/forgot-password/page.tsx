import { ForgotPassword } from "@/components/auth/token-pages";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Reset your password" };

export default function ForgotPasswordPage() {
    return <ForgotPassword />;
}
