import { apiBaseURL } from "@/lib/api/server";
import type { NextRequest } from "next/server";

/**
 * Same-origin proxy to the Go API: the browser calls /api/v1/*, so the
 * HttpOnly sf_session cookie stays first-party and the API's Origin (CSRF)
 * check sees the web origin. Only the headers the API needs are forwarded.
 */
const FORWARD_REQUEST = ["accept", "content-type", "cookie", "origin", "idempotency-key", "x-request-id", "user-agent", "if-match"];
const FORWARD_RESPONSE = ["content-type", "content-disposition", "set-cookie", "x-request-id", "idempotent-replayed", "retry-after", "cache-control"];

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
    // Only the right-most X-Forwarded-For entry is added by our own edge (load
    // balancer); earlier entries are whatever the client sent and could be used
    // to dodge per-IP rate limits or spoof session IPs.
    const clientIP = request.headers.get("x-forwarded-for")?.split(",").pop()?.trim();
    if (clientIP) headers.set("x-forwarded-for", clientIP);

    const hasBody = request.method !== "GET" && request.method !== "HEAD";
    let upstream: Response;
    try {
        upstream = await fetch(target, {
            method: request.method,
            headers,
            body: hasBody ? await request.arrayBuffer() : undefined,
            redirect: "manual",
            cache: "no-store",
            signal: AbortSignal.timeout(30_000),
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
    const body = upstream.status === 204 || upstream.status === 304 ? null : upstream.body;
    return new Response(body, { status: upstream.status, headers: out });
}

export const GET = proxy;
export const POST = proxy;
export const PUT = proxy;
export const PATCH = proxy;
export const DELETE = proxy;
export const dynamic = "force-dynamic";
