import { NextRequest, NextResponse } from "next/server";
import { runDueBackgroundJobs } from "@/lib/romino-backend";
import { handleRouteError, jsonError } from "@/app/api/_utils";

export async function POST(request: NextRequest) {
    const providedKey = request.headers.get("x-romino-ops-key");
    const expectedKey = process.env.ROMINO_OPERATIONS_API_KEY;

    if (!expectedKey || providedKey !== expectedKey) {
        return jsonError("Unauthorized.", 401);
    }

    try {
        const result = await runDueBackgroundJobs("system.scheduler");
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
