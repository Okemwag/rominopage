"use client";

import { ApiError } from "@/lib/api/errors";
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "next-themes";
import { ReactNode, useState } from "react";

/** An expired or revoked session anywhere in the workspace returns to sign-in. */
function onAuthError(error: unknown) {
    if (!(error instanceof ApiError) || error.status !== 401 || typeof window === "undefined") return;
    const { pathname, search } = window.location;
    if (["/login", "/signup", "/invitations/accept", "/verify-email", "/reset-password", "/forgot-password"].includes(pathname)) return;
    window.location.assign(`/login?next=${encodeURIComponent(pathname + search)}`);
}

export function AppProviders({ children }: { children: ReactNode }) {
    // One client per browser session; server state lives here, not in global stores.
    const [queryClient] = useState(
        () =>
            new QueryClient({
                queryCache: new QueryCache({ onError: onAuthError }),
                mutationCache: new MutationCache({ onError: onAuthError }),
                defaultOptions: {
                    queries: {
                        staleTime: 30_000,
                        retry: (count, error) => !(error instanceof ApiError && error.status >= 400 && error.status < 500) && count < 2,
                    },
                },
            }),
    );
    return (
        <QueryClientProvider client={queryClient}>
            <ThemeProvider attribute="class" defaultTheme="dark" enableSystem>
                {children}
            </ThemeProvider>
        </QueryClientProvider>
    );
}
