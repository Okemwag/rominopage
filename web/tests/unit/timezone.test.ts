import { safeNext } from "@/components/auth/auth-card";
import { shouldRotateKey } from "@/lib/api/client";
import { ApiError } from "@/lib/api/errors";
import { weekOf } from "@/lib/calendar";
import { currencyExponent, formatMoney, fromLocalInput, fromMinor, toLocalInput, toMinor, zonedDateKey } from "@/lib/format";
import { isUnknownWorkspacePath } from "@/proxy";
import { describe, expect, it } from "vitest";

const NBO = "Africa/Nairobi";

describe("organization time zone", () => {
    it("reads and writes datetime inputs in the org zone, whatever the browser zone", () => {
        expect(fromLocalInput("2026-12-08T10:00", NBO)).toBe("2026-12-08T07:00:00.000Z");
        expect(toLocalInput("2026-12-08T07:00:00Z", NBO)).toBe("2026-12-08T10:00");
        expect(fromLocalInput("2026-12-08T10:00", "UTC")).toBe("2026-12-08T10:00:00.000Z");
        expect(fromLocalInput("", NBO)).toBeUndefined();
    });
    it("puts late-night events on the org's calendar day", () => {
        expect(zonedDateKey("2026-12-07T22:30:00Z", NBO)).toBe("2026-12-08");
        expect(zonedDateKey("2026-12-07T22:30:00Z", "UTC")).toBe("2026-12-07");
    });
    it("moves between weeks (Monday first) without drifting back", () => {
        const now = new Date("2026-12-09T09:00:00Z"); // Wednesday in Nairobi
        const w = weekOf(undefined, NBO, now);
        expect(w.days[0]).toBe("2026-12-07");
        expect(w.days[6]).toBe("2026-12-13");
        expect(w.from.toISOString()).toBe("2026-12-06T21:00:00.000Z");
        expect(w.to.toISOString()).toBe("2026-12-13T21:00:00.000Z");
        const next = weekOf(w.next, NBO, now);
        expect(next.days[0]).toBe("2026-12-14");
        expect(weekOf(next.next, NBO, now).days[0]).toBe("2026-12-21");
        expect(weekOf(w.prev, NBO, now).days[0]).toBe("2026-11-30");
    });
});

describe("currency exponents", () => {
    it("uses no decimals for UGX and RWF", () => {
        expect(currencyExponent("UGX")).toBe(0);
        expect(toMinor("25,000", "UGX")).toBe("25000");
        expect(toMinor("25000.5", "UGX")).toBeNull();
        expect(fromMinor("25000", "UGX")).toBe("25000");
        expect(formatMoney("25000", "UGX")).toMatch(/25,000/);
        expect(formatMoney("25000", "UGX")).not.toMatch(/\.\d/);
    });
    it("uses three decimals for KWD", () => {
        expect(toMinor("1.5", "KWD")).toBe("1500");
        expect(fromMinor("1500", "KWD")).toBe("1.5");
    });
});

describe("idempotency key rotation", () => {
    it("rotates after 4xx only", () => {
        expect(shouldRotateKey(new ApiError(422, "VALIDATION_ERROR", "x"))).toBe(true);
        expect(shouldRotateKey(new ApiError(409, "CONFLICT", "x"))).toBe(true);
        expect(shouldRotateKey(new ApiError(502, "PROVIDER_UNAVAILABLE", "x"))).toBe(false);
        expect(shouldRotateKey(new ApiError(500, "INTERNAL_ERROR", "x"))).toBe(false);
        expect(shouldRotateKey(new TypeError("Failed to fetch"))).toBe(false);
    });
});

describe("routing guards", () => {
    it("rejects redirects that browsers would turn off-site", () => {
        for (const bad of ["/\t/evil.example", "/\n/evil.example", "/%09/evil.example".replace("%09", "\t"), "/\\evil.example"]) expect(safeNext(bad)).toBe("/app");
        expect(safeNext("/acme/leads?view=mine#top")).toBe("/acme/leads?view=mine#top");
    });
    it("404s unknown workspace sections before rendering", () => {
        expect(isUnknownWorkspacePath("/acme/nonexistent-module")).toBe(true);
        expect(isUnknownWorkspacePath("/acme/leads")).toBe(false);
        expect(isUnknownWorkspacePath("/acme/leads/123")).toBe(false);
        expect(isUnknownWorkspacePath("/acme/notifications")).toBe(false);
        expect(isUnknownWorkspacePath("/acme")).toBe(false);
        expect(isUnknownWorkspacePath("/invitations/accept")).toBe(false);
        expect(isUnknownWorkspacePath("/acme/inbox")).toBe(false); // planned module page
    });
});
