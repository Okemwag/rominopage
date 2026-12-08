/**
 * The trusted tail of X-Forwarded-For behind a Google Cloud load balancer,
 * which appends "<client>, <load balancer>". Entries further left are
 * client-supplied and dropped. The API takes the client from the second
 * position from the right (backend/internal/platform/http/router.go).
 */
export function trustedForwardedFor(xff: string | null): string | undefined {
    const parts = (xff ?? "").split(",").map((p) => p.trim()).filter(Boolean);
    return parts.length ? parts.slice(-2).join(", ") : undefined;
}
