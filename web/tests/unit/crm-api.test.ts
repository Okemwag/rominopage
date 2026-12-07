import { ApiError, apiGet, getSystemStatus } from "@/lib/crm-api";
import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";

function respond(status: number, body: unknown) {
    return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

afterEach(() => vi.unstubAllGlobals());

describe("apiGet", () => {
    it("unwraps the data envelope", async () => {
        vi.stubGlobal("fetch", vi.fn().mockResolvedValue(respond(200, { data: { id: "x" }, meta: { request_id: "r1" } })));
        await expect(apiGet("/v1/thing", z.object({ id: z.string() }))).resolves.toEqual({ id: "x" });
    });

    it("raises ApiError from the error envelope", async () => {
        vi.stubGlobal(
            "fetch",
            vi.fn().mockResolvedValue(
                respond(404, { type: "/errors/resource-not-found", title: "Resource not found", status: 404, code: "RESOURCE_NOT_FOUND", detail: "Gone", request_id: "r2" }),
            ),
        );
        const err = await apiGet("/v1/thing", z.object({})).catch((e) => e);
        expect(err).toBeInstanceOf(ApiError);
        expect(err).toMatchObject({ status: 404, code: "RESOURCE_NOT_FOUND", requestId: "r2", message: "Gone" });
    });

    it("rejects a response that does not match the schema", async () => {
        vi.stubGlobal("fetch", vi.fn().mockResolvedValue(respond(200, { data: { id: 1 }, meta: {} })));
        await expect(apiGet("/v1/thing", z.object({ id: z.string() }))).rejects.toThrow();
    });
});

describe("getSystemStatus", () => {
    it("returns null when the API is not ready", async () => {
        vi.stubGlobal("fetch", vi.fn().mockResolvedValue(respond(503, { status: "unavailable" })));
        await expect(getSystemStatus()).resolves.toBeNull();
    });

    it("returns null when the API is unreachable", async () => {
        vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("fetch failed")));
        await expect(getSystemStatus()).resolves.toBeNull();
    });
});
