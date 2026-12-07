"use client";

import createClient from "openapi-fetch";
import { ApiError, toApiError } from "./errors";
import type { components, paths } from "./schema";

/** Typed client for the same-origin /api proxy; types are generated from contracts/openapi.yaml. */
export const api = createClient<paths>({ baseUrl: "/api", credentials: "same-origin" });

export type Schemas = components["schemas"];

type Result<D> = { data?: D; error?: unknown; response: Response };

/** Unwraps `{ data, meta }` or throws an ApiError carrying the problem details. */
export async function unwrap<D>(promise: Promise<Result<D>>): Promise<D extends { data: infer T } ? T : void> {
    let result: Result<D>;
    try {
        result = await promise;
    } catch {
        throw new ApiError(0, "NETWORK_ERROR", "Can't reach SalesFlow. Check your connection and try again.");
    }
    const { data, error, response } = result;
    if (!response.ok) throw toApiError(response.status, error);
    return (data && typeof data === "object" && "data" in data ? (data as { data: unknown }).data : undefined) as never;
}

/** Like unwrap, but also returns the list cursor. */
export async function unwrapList<D>(promise: Promise<Result<D>>): Promise<{ items: D extends { data: (infer T)[] } ? T[] : never; nextCursor?: string }> {
    const { data, error, response } = await promise;
    if (!response.ok) throw toApiError(response.status, error);
    const body = data as { data: never[]; meta: { next_cursor?: string } };
    return { items: body.data, nextCursor: body.meta?.next_cursor || undefined } as never;
}

/** Fresh key for Idempotency-Key on create mutations. */
export function idempotencyKey(): string {
    return crypto.randomUUID();
}

/**
 * Whether a create form should use a new Idempotency-Key after this error.
 * The API stores and replays 4xx responses for a key, so a corrected retry
 * needs a new one; after network errors or 5xx the request may have been
 * committed, so the same key must be reused to avoid duplicates.
 */
export function shouldRotateKey(error: unknown): boolean {
    return error instanceof ApiError && error.status >= 400 && error.status < 500;
}
