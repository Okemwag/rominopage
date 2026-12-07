"use client";

import { useOrg } from "@/components/workspace/org-context";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

export type Deal = Schemas["Deal"];
export type Stage = Schemas["Stage"];

/**
 * Moves a deal with optimistic locking; a stale version is rejected instead of
 * overwriting (T008). Callers roll back any optimistic state first, then call
 * the returned `refresh` so the retry uses the fresh version.
 */
export function useMoveDeal() {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const move = async (deal: Deal, stage: Stage, reasons: { win_reason?: string; loss_reason?: string } = {}): Promise<boolean> => {
        try {
            await unwrap(api.POST("/v1/organizations/{organization_id}/deals/{deal_id}/move", {
                params: { path: { ...path, deal_id: deal.id } },
                body: { target_stage_id: stage.id, expected_version: deal.version, ...reasons },
            }));
            return true;
        } catch (e) {
            if (e instanceof ApiError && e.code === "VERSION_CONFLICT") toast.error("Someone else changed this deal. It has been reloaded; try again.");
            else toast.error(errorMessage(e));
            return false;
        }
    };
    const refresh = () => Promise.all(["deals", "timeline"].map((k) => queryClient.invalidateQueries({ queryKey: ["org", orgId, k] })));
    return Object.assign(move, { refresh });
}
