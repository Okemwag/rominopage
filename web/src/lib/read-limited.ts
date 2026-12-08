/**
 * Reads the body: "too_large" as soon as it passes limit bytes, "aborted" if
 * the client went away mid-upload.
 */
export async function readLimited(body: ReadableStream<Uint8Array> | null, limit: number): Promise<Uint8Array<ArrayBuffer> | "too_large" | "aborted"> {
    if (!body) return new Uint8Array();
    const reader = body.getReader();
    const chunks: Uint8Array[] = [];
    let size = 0;
    for (;;) {
        let chunk: ReadableStreamReadResult<Uint8Array>;
        try {
            chunk = await reader.read();
        } catch {
            return "aborted";
        }
        const { done, value } = chunk;
        if (done) break;
        size += value.byteLength;
        if (size > limit) {
            await reader.cancel().catch(() => {});
            return "too_large";
        }
        chunks.push(value);
    }
    const out = new Uint8Array(new ArrayBuffer(size));
    let offset = 0;
    for (const c of chunks) {
        out.set(c, offset);
        offset += c.byteLength;
    }
    return out;
}
