import { apiBaseURL } from "@/lib/api/server";
import type { NextRequest } from "next/server";
import { trustedForwardedFor } from "@/lib/forwarded-for";
import { readLimited } from "@/lib/read-limited";

/**
 * Same-origin proxy to the Go API: the browser calls /api/v1/*, so the
 * HttpOnly sf_session cookie stays first-party and the API's Origin (CSRF)
 * check sees the web origin. Only the headers the API needs are forwarded.
 */
const FORWARD_REQUEST = [
    "accept", "content-type", "cookie", "origin", "idempotency-key", "x-request-id", "user-agent", "if-match",
    // Provider webhooks (signature over the untouched body) and public-form CORS preflights.
    "x-hub-signature-256", "access-control-request-method", "access-control-request-headers",
    // Resuming the live-updates stream after a reconnect.
    "last-event-id",
];
const FORWARD_RESPONSE = [
    "content-type", "content-disposition", "set-cookie", "x-request-id", "idempotent-replayed", "retry-after", "cache-control",
    // OAuth callbacks redirect back to settings; public forms answer CORS themselves.
    "location", "vary", "access-control-allow-origin", "access-control-allow-methods", "access-control-allow-headers", "access-control-max-age",
    // Attachments are served with these so the browser never sniffs or runs them.
    "x-content-type-options", "content-security-policy", "content-length", "x-accel-buffering",
];

/** GET /v1/organizations/{id}/events is a long-lived SSE stream. */
const isStream = (method: string, path: string[]) => method === "GET" && path.length === 3 && path[0] === "organizations" && path[2] === "events";

/** Slightly above the API's own multipart cap, so the API returns the precise 413. */
const MAX_BODY_BYTES = 7 << 20;

const problem = (status: number, code: string, title: string, detail: string) =>
    Response.json({ type: `/errors/${code.toLowerCase().replace(/_/g, "-")}`, title, status, code, detail }, { status, headers: { "content-type": "application/problem+json" } });

async function proxy(request: NextRequest, { params }: { params: Promise<{ path: string[] }> }) {
    const { path } = await params;
    // Dot segments would let the URL parser climb out of /v1.
    if (path.some((segment) => segment === "." || segment === "..")) return problem(404, "NOT_FOUND", "Not found", "No such API path.");
    if (Number(request.headers.get("content-length") ?? 0) > MAX_BODY_BYTES) return problem(413, "PAYLOAD_TOO_LARGE", "Request too large", "The request body is too large.");
    const target = new URL(`/v1/${path.map(encodeURIComponent).join("/")}${request.nextUrl.search}`, apiBaseURL());
    const headers = new Headers();
    for (const name of FORWARD_REQUEST) {
        const value = request.headers.get(name);
        if (value) headers.set(name, value);
    }
    // Google's load balancer appends "<client>, <load balancer>"; anything
    // further left is whatever the client sent (and could dodge per-IP rate
    // limits). Forward just the last two entries; the API reads the client
    // from the same position.
    const forwarded = trustedForwardedFor(request.headers.get("x-forwarded-for"));
    if (forwarded) headers.set("x-forwarded-for", forwarded);

    const hasBody = request.method !== "GET" && request.method !== "HEAD";
    // Content-Length can be absent (chunked uploads), so count while reading.
    let requestBody: Uint8Array<ArrayBuffer> | undefined;
    if (hasBody) {
        const read = await readLimited(request.body, MAX_BODY_BYTES);
        if (read === "too_large") return problem(413, "PAYLOAD_TOO_LARGE", "Request too large", "The request body is too large.");
        if (read === "aborted") return problem(400, "VALIDATION_ERROR", "Upload interrupted", "The request body ended before it was complete.");
        requestBody = read;
    }
    // Streams live as long as the browser keeps them open; everything else
    // gets a deadline.
    const stream = isStream(request.method, path);
    let upstream: Response;
    try {
        upstream = await fetch(target, {
            method: request.method,
            headers,
            body: requestBody,
            redirect: "manual",
            cache: "no-store",
            signal: stream ? request.signal : AbortSignal.timeout(30_000),
        });
    } catch {
        return Response.json(
            { type: "/errors/provider-unavailable", title: "API unavailable", status: 502, code: "PROVIDER_UNAVAILABLE", detail: "The SalesFlow API could not be reached. Try again shortly." },
            { status: 502, headers: { "content-type": "application/problem+json" } },
        );
    }
    const out = new Headers();
    for (const name of FORWARD_RESPONSE) {
        if (name === "set-cookie") {
            for (const cookie of upstream.headers.getSetCookie()) out.append("set-cookie", cookie);
            continue;
        }
        const value = upstream.headers.get(name);
        if (value) out.set(name, value);
    }
    // no-transform stops response compression from buffering the stream.
    if (stream) out.set("cache-control", "no-store, no-transform");
    const body = upstream.status === 204 || upstream.status === 304 ? null : upstream.body;
    return new Response(body, { status: upstream.status, headers: out });
}

export const GET = proxy;
export const POST = proxy;
export const PUT = proxy;
export const PATCH = proxy;
export const DELETE = proxy;
export const OPTIONS = proxy;
export const dynamic = "force-dynamic";
