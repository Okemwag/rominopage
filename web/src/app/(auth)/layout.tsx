import { cn } from "@/lib";
import { WORKSPACE_A11Y } from "@/lib/a11y";
import { Logo } from "@/components/global/logo";
import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = { robots: { index: false, follow: false } };

/** Sign-in and onboarding pages: the marketing site's dark look, calmer, one centered card. */
export default function AuthLayout({ children }: { children: React.ReactNode }) {
    return (
        <div className={cn("relative flex min-h-dvh flex-col items-center px-4 py-10", WORKSPACE_A11Y)}>
            <div aria-hidden="true" className="pointer-events-none absolute left-1/2 top-0 -z-10 h-72 w-72 -translate-x-1/2 rounded-full bg-blue-600/20 blur-[8rem]" />
            <Link href="/" className="mb-8 rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand" aria-label="SalesFlow home">
                <Logo />
            </Link>
            <main id="main" className="w-full max-w-md has-[[data-wide]]:max-w-xl">{children}</main>
        </div>
    );
}
