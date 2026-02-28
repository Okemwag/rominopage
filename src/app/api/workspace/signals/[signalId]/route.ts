import { NextRequest, NextResponse } from "next/server";
import { updateSignal } from "@/lib/romino-backend";
import { handleRouteError, IDEMPOTENCY_HEADER, requireUser } from "@/app/api/_utils";
import { SignalStatus } from "@/lib/romino-state";
import { getServerContainer } from "@/server/core/container";

export async function PATCH(
    request: NextRequest,
    { params }: { params: Promise<{ signalId: string }> },
) {
    const auth = await requireUser(request, "operator");
    if (auth.response) {
        return auth.response;
    }

    try {
        const body = await request.json();
        const { signalId } = await params;
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.signal.${signalId}`,
            idempotencyKey,
            () => updateSignal(signalId, body.status as SignalStatus, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
