import { NextRequest, NextResponse } from "next/server";
import { updateWorkspaceSettings } from "@/lib/romino-backend";
import { handleRouteError, IDEMPOTENCY_HEADER, jsonError, requireUser } from "@/app/api/_utils";
import { getServerContainer } from "@/server/core/container";

export async function PATCH(
    request: NextRequest,
    { params }: { params: Promise<{ section: string }> },
) {
    const auth = await requireUser(request, "admin");
    if (auth.response) {
        return auth.response;
    }

    try {
        const body = await request.json();
        const { section } = await params;
        if (section !== "general" && section !== "ai" && section !== "notifications") {
            return jsonError("Invalid settings section.", 400);
        }
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.settings.${section}`,
            idempotencyKey,
            () => updateWorkspaceSettings(section, body.values ?? {}, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
