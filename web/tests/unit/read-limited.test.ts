import { describe, expect, it } from "vitest";
import { readLimited } from "@/lib/read-limited";

const stream = (chunks: number[], fail = false) =>
    new ReadableStream<Uint8Array>({
        start(c) {
            for (const n of chunks) c.enqueue(new Uint8Array(n).fill(1));
            if (fail) c.error(new Error("client went away"));
            else c.close();
        },
    });

describe("readLimited", () => {
    it("joins chunks under the limit", async () => {
        const out = await readLimited(stream([3, 4]), 10);
        expect(out).toBeInstanceOf(Uint8Array);
        expect((out as Uint8Array).byteLength).toBe(7);
    });
    it("stops past the limit without trusting Content-Length", async () => {
        expect(await readLimited(stream([6, 6]), 10)).toBe("too_large");
    });
    it("reports an interrupted upload", async () => {
        expect(await readLimited(stream([2], true), 10)).toBe("aborted");
    });
    it("treats a missing body as empty", async () => {
        expect(((await readLimited(null, 10)) as Uint8Array).byteLength).toBe(0);
    });
});
