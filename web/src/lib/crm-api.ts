import "server-only";
import { z } from "zod";
import { apiBaseURL } from "./api/server";
import { toApiError } from "./api/errors";

/** Envelope schemas mirror contracts/openapi.yaml (docs/product/SPEC.md §6). */
export const dataEnvelope = <T extends z.ZodType>(data: T) =>
    z.object({ data, meta: z.object({ request_id: z.string().optional() }) });

export { ApiError, problemSchema as problem, type FieldError } from "./api/errors";

const systemSchema = z.object({
    name: z.literal("salesflow"),
    api_version: z.literal("v1"),
    status: z.string(),
});

export type SystemStatus = z.infer<typeof systemSchema>;

export { apiBaseURL };

/** GET a /v1 resource and validate its data envelope. */
export async function apiGet<T extends z.ZodType>(path: `/v1/${string}`, schema: T, init?: RequestInit): Promise<z.infer<T>> {
    const response = await fetch(new URL(path, apiBaseURL()), {
        cache: "no-store",
        signal: AbortSignal.timeout(5000),
        ...init,
        headers: { Accept: "application/json", ...init?.headers },
    });
    const body: unknown = await response.json().catch(() => null);
    if (!response.ok) throw toApiError(response.status, body);
    const envelope = dataEnvelope(schema).parse(body) as { data: z.infer<T> };
    return envelope.data;
}

/** Returns null when the API is unreachable or not ready. */
export async function getSystemStatus(): Promise<SystemStatus | null> {
    try {
        const readiness = await fetch(new URL("/readyz", apiBaseURL()), { cache: "no-store", signal: AbortSignal.timeout(2500) });
        if (!readiness.ok) return null;
        return await apiGet("/v1/system", systemSchema);
    } catch {
        return null;
    }
}
