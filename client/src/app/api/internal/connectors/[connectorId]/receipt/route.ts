import { NextRequest, NextResponse } from "next/server";
import { recordConnectorReceipt } from "@/lib/romino-backend";
import { handleRouteError, jsonError } from "@/app/api/_utils";

export async function POST(
    request: NextRequest,
    { params }: { params: Promise<{ connectorId: string }> },
) {
    const providedKey = request.headers.get("x-romino-ops-key");
    const expectedKey = process.env.ROMINO_OPERATIONS_API_KEY;

    if (!expectedKey || providedKey !== expectedKey) {
        return jsonError("Unauthorized.", 401);
    }

    try {
        const body = await request.json();
        if (body.status !== "delivered" && body.status !== "failed") {
            return jsonError("Invalid receipt status.", 400);
        }

        const { connectorId } = await params;
        const result = await recordConnectorReceipt(
            connectorId,
            {
                status: body.status,
                externalId: typeof body.externalId === "string" ? body.externalId : undefined,
                detail: typeof body.detail === "string" ? body.detail : undefined,
            },
            "system.connector",
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
