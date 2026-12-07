import { safeNext } from "@/components/auth/auth-card";
import { ApiError, errorMessage, toApiError } from "@/lib/api/errors";
import { formatMoney, fromMinor, humanize, initials, relativeTime, toMinor } from "@/lib/format";
import { describe, expect, it } from "vitest";

describe("money in minor units", () => {
    it("parses typed amounts without floats", () => {
        expect(toMinor("2,500,000")).toBe("250000000");
        expect(toMinor("25000.5")).toBe("2500050");
        expect(toMinor(" 1 200.05 ")).toBe("120005");
        expect(toMinor("-3.10")).toBe("-310");
        expect(toMinor("90071992547409.93")).toBe("9007199254740993"); // beyond Number.MAX_SAFE_INTEGER
    });
    it("rejects malformed amounts", () => {
        for (const bad of ["", "abc", "1.234", "1..2", "1e5", "KES 5"]) expect(toMinor(bad)).toBeNull();
    });
    it("round-trips through the edit format", () => {
        for (const minor of ["0", "5", "250000000", "2500050", "-310"]) expect(toMinor(fromMinor(minor) || "0")).toBe(minor);
        expect(fromMinor(null)).toBe("");
        expect(fromMinor("-50")).toBe("-0.5");
    });
    it("formats for display", () => {
        expect(formatMoney("250000000", "KES")).toMatch(/2,500,000/);
        expect(formatMoney("2500050", "KES")).toMatch(/25,000\.50/);
        expect(formatMoney("-310", "KES")).toMatch(/^-.*3\.10/);
        expect(formatMoney("150000000", "KES", { compact: true })).toMatch(/1\.5M/);
        expect(formatMoney(null)).toBe("—");
        expect(formatMoney("not-a-number")).toBe("—");
    });
});

describe("text helpers", () => {
    it("humanizes enum values", () => {
        expect(humanize("meta_lead_ads")).toBe("Meta lead ads");
        expect(humanize("contact.merged")).toBe("Contact merged");
        expect(humanize(null)).toBe("—");
    });
    it("builds initials", () => {
        expect(initials("Wanjiru  Kamau Otieno")).toBe("WK");
        expect(initials("  ")).toBe("?");
    });
    it("describes relative times", () => {
        const now = Date.parse("2026-12-07T10:00:00Z");
        expect(relativeTime("2026-12-07T09:59:30Z", now)).toBe("just now");
        expect(relativeTime("2026-12-07T07:00:00Z", now)).toBe("3 hours ago");
        expect(relativeTime("2026-12-09T10:00:00Z", now)).toBe("in 2 days");
        expect(relativeTime(undefined, now)).toBe("—");
    });
});

describe("safeNext", () => {
    it("allows same-origin paths only", () => {
        expect(safeNext("/acme/leads?status=new")).toBe("/acme/leads?status=new");
        for (const bad of ["https://evil.example", "//evil.example", "/\\evil.example", "javascript:alert(1)", "", null, undefined]) expect(safeNext(bad)).toBe("/app");
        expect(safeNext("//x", "/login")).toBe("/login");
    });
});

describe("API errors", () => {
    it("reads problem details with field errors", () => {
        const e = toApiError(422, { type: "/errors/validation", title: "Invalid", status: 422, code: "VALIDATION_ERROR", detail: "Check the fields.", request_id: "req_1", errors: [{ field: "title", message: "Required." }] });
        expect(e).toBeInstanceOf(ApiError);
        expect(e.code).toBe("VALIDATION_ERROR");
        expect(e.fieldErrors).toEqual([{ field: "title", message: "Required." }]);
        expect(errorMessage(e)).toBe("Check the fields.");
    });
    it("keeps the status for unknown bodies and shows a reference for server errors", () => {
        const e = toApiError(500, "<html>");
        expect(e.status).toBe(500);
        expect(e.code).toBe("INTERNAL_ERROR");
        expect(errorMessage(new ApiError(500, "INTERNAL_ERROR", "Something broke.", "req_9"))).toBe("Something broke. (reference req_9)");
        expect(errorMessage(new TypeError("fetch failed"))).toMatch(/connection/);
    });
});
