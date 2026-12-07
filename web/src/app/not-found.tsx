import { Logo } from "@/components/global/logo";
import { Button } from "@/components/ui/button";
import { ArrowLeftIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = { title: "Page not found", robots: { index: false } };

export default function NotFound() {
    return (
        <main id="main" className="flex min-h-dvh flex-col items-center justify-center px-4 text-center">
            <Logo />
            <p className="mt-10 text-sm font-semibold text-brand">404</p>
            <h1 className="mt-2 text-3xl font-bold md:text-4xl">We couldn&apos;t find that page</h1>
            <p className="mt-4 max-w-md text-muted-foreground">Check the address, or head back to the home page.</p>
            <Button asChild variant="outline" className="mt-8">
                <Link href="/">
                    <ArrowLeftIcon /> Back home
                </Link>
            </Button>
        </main>
    );
}
