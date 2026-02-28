import { NextRequest, NextResponse } from "next/server";
import { runAgentCycle } from "@/lib/romino-backend";
import { handleRouteError, IDEMPOTENCY_HEADER, requireUser } from "@/app/api/_utils";
import { getServerContainer } from "@/server/core/container";

export async function POST(request: NextRequest) {
    const auth = await requireUser(request, "operator");
    if (auth.response) {
        return auth.response;
    }

    try {
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            "workspace.agent",
            idempotencyKey,
            () => runAgentCycle(auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
