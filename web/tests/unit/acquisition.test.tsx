import { assignmentReason, SlaBadge, sourceLabel } from "@/components/crm/leads/lead-badges";
import { MODULE_GROUPS, WORKSPACE_MODULES } from "@/constants/workspace";
import { embedSnippet } from "@/lib/embed";
import { renderToStaticMarkup } from "react-dom/server";
import { isUnknownWorkspacePath } from "@/proxy";
import { describe, expect, it } from "vitest";

describe("sidebar groups", () => {
    it("puts every module in a known group, keeping dashboard first and settings last", () => {
        const groups = new Set(MODULE_GROUPS.map((g) => g.key));
        for (const m of WORKSPACE_MODULES) expect(groups.has(m.group)).toBe(true);
        const ordered = MODULE_GROUPS.flatMap((g) => WORKSPACE_MODULES.filter((m) => m.group === g.key).map((m) => m.slug));
        expect(ordered[0]).toBe("dashboard");
        expect(ordered.at(-1)).toBe("settings");
        expect(ordered).toHaveLength(WORKSPACE_MODULES.length);
    });

    it("makes integrations available in Phase 2", () => {
        expect(WORKSPACE_MODULES.find((m) => m.slug === "integrations")?.status).toBe("available");
    });
});

describe("public form routes", () => {
    it("treats /f/<key> as an app route, not an organization", () => {
        expect(isUnknownWorkspacePath("/f/abcdefghijklmnopqrstuvwx")).toBe(false);
        expect(isUnknownWorkspacePath("/acme/integrations")).toBe(false);
        expect(isUnknownWorkspacePath("/acme/not-a-module")).toBe(true);
    });
});

describe("lead badges", () => {
    const now = Date.parse("2026-12-07T09:00:00Z");
    const render = (lead: Parameters<typeof SlaBadge>[0]["lead"]) => renderToStaticMarkup(<SlaBadge lead={lead} now={now} />);

    it("counts down, then shows overdue, and disappears once answered", () => {
        expect(render({ sla_due_at: "2026-12-07T09:10:00Z" })).toContain("Reply in");
        expect(render({ sla_due_at: "2026-12-07T08:59:00Z" })).toContain("Reply overdue");
        expect(render({ sla_due_at: "2026-12-07T09:10:00Z", sla_breached_at: "2026-12-07T08:58:00Z" })).toContain("Reply overdue");
        expect(render({ sla_due_at: "2026-12-07T08:59:00Z", first_response_at: "2026-12-07T08:50:00Z" })).toBe("");
        expect(render({})).toBe("");
    });

    it("names sources and assignment reasons in words", () => {
        expect(sourceLabel("meta_lead_ads")).toBe("Facebook lead ads");
        expect(sourceLabel("website")).toBe("Website");
        expect(assignmentReason("rule:Nairobi floor")).toBe("by rule “Nairobi floor”");
        expect(assignmentReason("sla_escalation")).toBe("reply time ran out");
    });
});

describe("embed snippet", () => {
    it("escapes the title and builds the URL safely", () => {
        const html = embedSnippet("https://app.example.com/f/abcdefghijklmnop", `Talk to "Mama Mboga" <shop>`, "abcdefghijklmnop");
        expect(html).toContain('title="Talk to &quot;Mama Mboga&quot; &lt;shop&gt;"');
        expect(html).toContain('src="https://app.example.com/f/abcdefghijklmnop?embed=1"');
        expect(html).toContain('u.searchParams.set("page",location.href)');
    });

    it("keeps an existing query string", () => {
        expect(embedSnippet("https://app.example.com/f/abcdefghijklmnop?x=1", "Form", "abcdefghijklmnop")).toContain("?x=1&amp;embed=1");
    });
});
