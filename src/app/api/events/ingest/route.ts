import { NextRequest, NextResponse } from "next/server";
import { ingestEvent } from "@/lib/romino-backend";
import { BehaviorEvent } from "@/lib/romino-state";
import { handleRouteError, IDEMPOTENCY_HEADER, jsonError } from "@/app/api/_utils";
import { getServerContainer } from "@/server/core/container";

function isAuthorized(request: NextRequest) {
    const configuredKey = process.env.ROMINO_INGEST_API_KEY;

    if (!configuredKey) {
        return true;
    }

    const headerKey = request.headers.get("x-romino-ingest-key");
    return headerKey === configuredKey;
}

export async function POST(request: NextRequest) {
    if (!isAuthorized(request)) {
        return jsonError("Unauthorized ingest request.", 401);
    }

    try {
        const body = (await request.json()) as BehaviorEvent & { runAutonomously?: boolean };

        if (!body.userId || !body.location || !body.type || typeof body.intensity !== "number") {
            return jsonError("Missing required event fields.", 400);
        }

        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const replayable = await getServerContainer().idempotencyService.execute(
            "events.ingest",
            idempotencyKey,
            () =>
                ingestEvent(
                    {
                        userId: body.userId,
                        location: body.location,
                        type: body.type,
                        intensity: body.intensity,
                        metadata: body.metadata,
                    },
                    body.runAutonomously ?? true,
                ),
        );
        return NextResponse.json(replayable);
    } catch (error) {
        return handleRouteError(error);
    }
}
