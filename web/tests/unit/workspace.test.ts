import { findModule, isValidOrganizationSlug, WORKSPACE_MODULES } from "@/constants/workspace";
import { describe, expect, it } from "vitest";

describe("workspace modules", () => {
    it("lists the spec §55.4 navigation in order without duplicates", () => {
        const slugs = WORKSPACE_MODULES.map((m) => m.slug);
        expect(slugs[0]).toBe("dashboard");
        expect(slugs.at(-1)).toBe("settings");
        expect(new Set(slugs).size).toBe(slugs.length);
        expect(slugs).toHaveLength(17);
    });

    it("finds modules by slug", () => {
        expect(findModule("leads")?.phase).toBe(1);
        expect(findModule("leads")?.status).toBe("available");
        expect(findModule("inbox")?.status).toBe("available");
        expect(findModule("automations")?.status).toBe("planned");
        expect(findModule("nope")).toBeUndefined();
    });

    it.each([
        ["acme", true],
        ["acme-realty-2", true],
        ["Acme", false],
        ["acme--realty", false],
        ["-acme", false],
        ["a".repeat(64), false],
    ])("validates organization slug %s", (slug, valid) => {
        expect(isValidOrganizationSlug(slug)).toBe(valid);
    });
});
