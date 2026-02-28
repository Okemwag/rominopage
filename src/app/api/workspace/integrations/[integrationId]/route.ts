import { NextRequest, NextResponse } from "next/server";
import { updateIntegrationStatus } from "@/lib/romino-backend";
import { getServerContainer } from "@/server/core/container";
import { handleRouteError, IDEMPOTENCY_HEADER, jsonError, requireUser } from "@/app/api/_utils";

export async function PATCH(
    request: NextRequest,
    { params }: { params: Promise<{ integrationId: string }> },
) {
    const auth = await requireUser(request, "admin");
    if (auth.response) {
        return auth.response;
    }

    try {
        const body = await request.json();
        const { integrationId } = await params;
        if (
            body.status !== "connected" &&
            body.status !== "disconnected" &&
            body.status !== "degraded"
        ) {
            return jsonError("Invalid integration status.", 400);
        }
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.integration.${integrationId}`,
            idempotencyKey,
            () => updateIntegrationStatus(integrationId, body.status, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
