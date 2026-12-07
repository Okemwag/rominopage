import { z } from "zod";

/** Problem details error body (SPEC §6). */
export const problemSchema = z.object({
    type: z.string(),
    title: z.string(),
    status: z.number(),
    code: z.string(),
    detail: z.string(),
    errors: z.array(z.object({ field: z.string(), message: z.string() })).optional(),
    request_id: z.string().optional(),
});

export type FieldError = { field: string; message: string };

export class ApiError extends Error {
    constructor(
        readonly status: number,
        readonly code: string,
        message: string,
        readonly requestId?: string,
        readonly fieldErrors: FieldError[] = [],
    ) {
        super(message);
        this.name = "ApiError";
    }
}

/** Builds an ApiError from any error body; unknown shapes keep the status. */
export function toApiError(status: number, body: unknown): ApiError {
    const parsed = problemSchema.safeParse(body);
    if (parsed.success) {
        const { code, detail, request_id, errors } = parsed.data;
        return new ApiError(status, code, detail, request_id, errors ?? []);
    }
    return new ApiError(status, "INTERNAL_ERROR", `Unexpected ${status} response from the API.`);
}

/** A message fit for a toast, with the request id for support when present. */
export function errorMessage(error: unknown): string {
    if (error instanceof ApiError) {
        if (error.code === "INTERNAL_ERROR" && error.requestId) return `${error.message} (reference ${error.requestId})`;
        return error.message;
    }
    return "Something went wrong. Check your connection and try again.";
}
