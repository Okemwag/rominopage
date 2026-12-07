import "server-only";

/** Base URL of the Go API as seen from the Next server (compose: http://api:8080). */
export function apiBaseURL(): string {
    return process.env.CRM_API_URL ?? "http://127.0.0.1:8080";
}
