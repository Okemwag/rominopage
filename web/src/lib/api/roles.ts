"use client";

import { useOrg } from "@/components/workspace/org-context";
import { api, unwrap } from "@/lib/api/client";
import { useQuery } from "@tanstack/react-query";

export function useRoles() {
    const { orgId, path } = useOrg();
    return useQuery({ queryKey: ["org", orgId, "roles"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/roles", { params: { path } })), staleTime: 60_000 });
}
