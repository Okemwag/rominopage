import { NextRequest, NextResponse } from "next/server";
import { executeConnector } from "@/lib/romino-backend";
import { getServerContainer } from "@/server/core/container";
import { handleRouteError, IDEMPOTENCY_HEADER, requireUser } from "@/app/api/_utils";

export async function POST(
    request: NextRequest,
    { params }: { params: Promise<{ connectorId: string }> },
) {
    const auth = await requireUser(request, "operator");
    if (auth.response) {
        return auth.response;
    }

    try {
        const { connectorId } = await params;
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.connector.execute.${connectorId}`,
            idempotencyKey,
            () => executeConnector(connectorId, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
