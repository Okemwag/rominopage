import { NextRequest, NextResponse } from "next/server";
import { configureIntegration } from "@/lib/romino-backend";
import { getServerContainer } from "@/server/core/container";
import { handleRouteError, IDEMPOTENCY_HEADER, jsonError, requireUser } from "@/app/api/_utils";

const VALID_AUTH_MODES = new Set(["api-key", "oauth", "webhook"]);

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
            typeof body.authMode !== "string" ||
            !VALID_AUTH_MODES.has(body.authMode) ||
            !body.values ||
            typeof body.values !== "object"
        ) {
            return jsonError("Invalid integration configuration payload.", 400);
        }

        const values = Object.entries(body.values).reduce<Record<string, string>>((result, [key, value]) => {
            if (typeof value === "string") {
                result[key] = value;
            }

            return result;
        }, {});

        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.integration.config.${integrationId}`,
            idempotencyKey,
            () => configureIntegration(integrationId, body.authMode, values, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
