import { NextRequest, NextResponse } from "next/server";
import { launchRecovery } from "@/lib/romino-backend";
import { handleRouteError, IDEMPOTENCY_HEADER, requireUser } from "@/app/api/_utils";
import { getServerContainer } from "@/server/core/container";

export async function POST(
    request: NextRequest,
    { params }: { params: Promise<{ userId: string }> },
) {
    const auth = await requireUser(request, "operator");
    if (auth.response) {
        return auth.response;
    }

    try {
        const { userId } = await params;
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.recover.${userId}`,
            idempotencyKey,
            () => launchRecovery(userId, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
