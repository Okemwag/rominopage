"use client";

import { api, unwrap } from "@/lib/api/client";
import { ApiError } from "@/lib/api/errors";
import { useLastOrganization } from "@/stores/ui-store";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { QueryError } from "@/components/workspace/states";

export function WorkspaceRedirect() {
    const router = useRouter();
    const last = useLastOrganization((s) => s.last);
    const orgs = useQuery({ queryKey: ["me", "organizations"], queryFn: () => unwrap(api.GET("/v1/me/organizations")), retry: false });

    useEffect(() => {
        if (orgs.error instanceof ApiError && orgs.error.status === 401) router.replace("/login");
        if (!orgs.data) return;
        const active = orgs.data.filter((o) => o.status === "active");
        if (active.length === 0) return router.replace("/onboarding");
        const target = active.find((o) => o.slug === last) ?? active[0]!;
        router.replace(`/${target.slug}/dashboard`);
    }, [orgs.data, orgs.error, last, router]);

    return (
        <main id="main" className="flex min-h-dvh items-center justify-center p-6">
            {orgs.isError && !(orgs.error instanceof ApiError && orgs.error.status === 401) ? (
                <QueryError error={orgs.error} retry={() => orgs.refetch()} />
            ) : (
                <div role="status" className="flex items-center gap-3 text-sm text-muted-foreground">
                    <div className="size-5 animate-spin rounded-full border-2 border-border border-t-brand" /> Opening your workspace…
                </div>
            )}
        </main>
    );
}
