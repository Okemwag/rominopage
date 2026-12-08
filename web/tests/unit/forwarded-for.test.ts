import { describe, expect, it } from "vitest";
import { trustedForwardedFor } from "@/lib/forwarded-for";

describe("trustedForwardedFor", () => {
    it("keeps the load balancer's two entries and drops spoofed ones", () => {
        expect(trustedForwardedFor("6.6.6.6, 203.0.113.9, 34.120.1.1")).toBe("203.0.113.9, 34.120.1.1");
    });
    it("passes a single entry through", () => {
        expect(trustedForwardedFor("203.0.113.9")).toBe("203.0.113.9");
    });
    it("is undefined without a header", () => {
        expect(trustedForwardedFor(null)).toBeUndefined();
        expect(trustedForwardedFor(" , ")).toBeUndefined();
    });
});
