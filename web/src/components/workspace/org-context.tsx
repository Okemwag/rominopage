"use client";

import { api, unwrap, type Schemas } from "@/lib/api/client";
import { ApiError } from "@/lib/api/errors";
import { useLastOrganization } from "@/stores/ui-store";
import { useQuery } from "@tanstack/react-query";
import { createContext, useContext, useEffect } from "react";

export type Scope = "own" | "team" | "all";
export type CurrentOrganization = Schemas["Organization"] & { role: string; membership_id: string; permissions: Record<string, Scope> };

type OrgContext = {
    orgId: string;
    slug: string;
    org: CurrentOrganization;
    me: Schemas["User"];
    organizations: Schemas["UserOrganization"][];
    /** Cosmetic only: the API is authoritative (spec §55.2). */
    can: (permission: string) => boolean;
    /** Typed path params for tenant endpoints. */
    path: { organization_id: string };
    href: (sub: string) => string;
};

const Ctx = createContext<OrgContext | null>(null);

export function useOrg(): OrgContext {
    const ctx = useContext(Ctx);
    if (!ctx) throw new Error("useOrg must be used inside the workspace");
    return ctx;
}

export type WorkspaceLoad =
    | { state: "loading" }
    | { state: "not-found" }
    | { state: "error"; error: unknown; retry: () => void }
    | { state: "ready"; value: OrgContext };

export function useWorkspaceLoad(slug: string): WorkspaceLoad {
    const remember = useLastOrganization((s) => s.setLast);
    const me = useQuery({ queryKey: ["me"], queryFn: () => unwrap(api.GET("/v1/me")) });
    const orgs = useQuery({ queryKey: ["me", "organizations"], queryFn: () => unwrap(api.GET("/v1/me/organizations")) });
    const match = orgs.data?.find((o) => o.slug === slug && o.status === "active");
    const org = useQuery({
        queryKey: ["org", match?.id],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}", { params: { path: { organization_id: match!.id } } })),
        enabled: Boolean(match),
    });

    useEffect(() => {
        if (org.data) remember(slug);
    }, [org.data, slug, remember]);

    if (orgs.isSuccess && !match) return { state: "not-found" };
    const failed = [me, orgs, org].find((q) => q.isError);
    if (failed) {
        if (failed.error instanceof ApiError && failed.error.status === 404) return { state: "not-found" };
        return { state: "error", error: failed.error, retry: () => void [me, orgs, org].forEach((q) => q.isError && q.refetch()) };
    }
    if (!me.data || !orgs.data || !org.data || !match) return { state: "loading" };

    const current = org.data as CurrentOrganization;
    return {
        state: "ready",
        value: {
            orgId: match.id,
            slug,
            org: current,
            me: me.data,
            organizations: orgs.data,
            can: (permission) => permission in (current.permissions ?? {}),
            path: { organization_id: match.id },
            href: (sub) => `/${slug}${sub.startsWith("/") ? sub : `/${sub}`}`,
        },
    };
}

export function OrgProvider({ value, children }: { value: OrgContext; children: React.ReactNode }) {
    return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
