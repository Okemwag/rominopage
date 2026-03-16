import { NextRequest, NextResponse } from "next/server";
import { markNotificationRead } from "@/lib/romino-backend";
import { handleRouteError, IDEMPOTENCY_HEADER, requireUser } from "@/app/api/_utils";
import { getServerContainer } from "@/server/core/container";

export async function PATCH(
    request: NextRequest,
    { params }: { params: Promise<{ notificationId: string }> },
) {
    const auth = await requireUser(request, "operator");
    if (auth.response) {
        return auth.response;
    }

    try {
        const { notificationId } = await params;
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.notification.${notificationId}`,
            idempotencyKey,
            () => markNotificationRead(notificationId, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
