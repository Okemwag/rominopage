import { NextRequest, NextResponse } from "next/server";
import { rotateProviderSecrets } from "@/lib/romino-backend";
import { getServerContainer } from "@/server/core/container";
import { handleRouteError, IDEMPOTENCY_HEADER, requireUser } from "@/app/api/_utils";

export async function POST(request: NextRequest) {
    const auth = await requireUser(request, "admin");
    if (auth.response) {
        return auth.response;
    }

    try {
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            "workspace.security.rotate-secrets",
            idempotencyKey,
            () => rotateProviderSecrets(auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
