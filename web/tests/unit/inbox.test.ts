import { formatLeft, renderTemplate, windowState } from "@/components/inbox/data";
import { describe, expect, it } from "vitest";

describe("windowState", () => {
    const now = Date.parse("2026-12-08T10:00:00Z");
    it("is closed before the customer writes", () => {
        expect(windowState({ window_expires_at: null }, now)).toEqual({ open: false, msLeft: 0 });
    });
    it("is open until it expires", () => {
        expect(windowState({ window_expires_at: "2026-12-08T12:30:00Z" }, now)).toEqual({ open: true, msLeft: 2.5 * 3_600_000 });
        expect(windowState({ window_expires_at: "2026-12-08T09:59:00Z" }, now)).toEqual({ open: false, msLeft: 0 });
    });
});

describe("formatLeft", () => {
    it("shows minutes, then hours and minutes", () => {
        expect(formatLeft(59 * 60_000)).toBe("59 min");
        expect(formatLeft(23 * 3_600_000 + 10 * 60_000)).toBe("23 h 10 min");
    });
});

describe("renderTemplate", () => {
    it("fills numbered placeholders and keeps unfilled ones visible", () => {
        expect(renderTemplate("Hi {{1}}, viewing on {{ 2 }}.", ["Achieng", "Saturday"])).toBe("Hi Achieng, viewing on Saturday.");
        expect(renderTemplate("Hi {{1}}, viewing on {{2}}.", ["Achieng", " "])).toBe("Hi Achieng, viewing on {{2}}.");
    });
});
