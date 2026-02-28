import { ReactNode } from "react";
import Link from "next/link";
import Icons from "@/components/global/icons";

export default function AuthLayout({ children }: { children: ReactNode }) {
    return (
        <div className="min-h-screen flex flex-col items-center justify-center bg-background p-4">
            <div className="w-full max-w-md">
                <Link href="/" className="flex items-center justify-center gap-2 mb-8">
                    <Icons.icon className="w-8" />
                    <span className="text-2xl font-semibold">Romino</span>
                </Link>
                {children}
                <div className="mt-6 rounded-lg border border-border/60 bg-muted/30 p-4 text-xs text-muted-foreground">
                    Demo login: <span className="text-foreground">founder@romino.ai</span> / <span className="text-foreground">demo12345</span>
                </div>
            </div>
        </div>
    );
}
