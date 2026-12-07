"use client";

import { useOrg } from "@/components/workspace/org-context";
import { api, unwrap, unwrapList } from "@/lib/api/client";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";

type Page<T> = { items: T[]; nextCursor?: string };

/**
 * Cursor-paginated list (SPEC §6: meta.next_cursor). `fetchPage` receives the
 * cursor; the key starts with the organization (["org", id, ...]).
 */
export function usePagedList<T>(key: unknown[], fetchPage: (cursor?: string) => Promise<Page<T>>, enabled = true) {
    const { orgId } = useOrg();
    const query = useInfiniteQuery({
        queryKey: ["org", orgId, ...key],
        queryFn: ({ pageParam }) => fetchPage(pageParam),
        initialPageParam: undefined as string | undefined,
        getNextPageParam: (last) => last.nextCursor,
        enabled,
    });
    const items = query.data?.pages.flatMap((p) => p.items) ?? [];
    return { ...query, items };
}

export function useMembers() {
    const { orgId, path } = useOrg();
    return useQuery({
        queryKey: ["org", orgId, "members", "all"],
        queryFn: async () => (await unwrapList(api.GET("/v1/organizations/{organization_id}/members", { params: { path, query: { limit: 100 } } }))).items,
        staleTime: 120_000,
    });
}

export function useTeams() {
    const { orgId, path } = useOrg();
    return useQuery({ queryKey: ["org", orgId, "teams"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/teams", { params: { path } })), staleTime: 120_000 });
}

export function usePipelines() {
    const { orgId, path } = useOrg();
    return useQuery({ queryKey: ["org", orgId, "pipelines"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/pipelines", { params: { path } })), staleTime: 60_000 });
}

export function useLeadSources() {
    const { orgId, path } = useOrg();
    return useQuery({ queryKey: ["org", orgId, "lead-sources"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/lead-sources", { params: { path } })), staleTime: 120_000 });
}

export function useQualification() {
    const { orgId, path } = useOrg();
    return useQuery({ queryKey: ["org", orgId, "qualification"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/lead-qualification", { params: { path } })), staleTime: 120_000 });
}

export function useCustomFields(entityType: string) {
    const { orgId, path } = useOrg();
    return useQuery({
        queryKey: ["org", orgId, "custom-fields"],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/custom-fields", { params: { path } })),
        staleTime: 120_000,
        select: (all) => all.filter((f) => f.entity_type === entityType),
    });
}

export function useTags() {
    const { orgId, path } = useOrg();
    return useQuery({ queryKey: ["org", orgId, "tags"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/tags", { params: { path } })), staleTime: 60_000 });
}
