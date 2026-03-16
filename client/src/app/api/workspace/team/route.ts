import { NextRequest, NextResponse } from "next/server";
import { addTeamMember, removeTeamMember } from "@/lib/romino-backend";
import { handleRouteError, IDEMPOTENCY_HEADER, requireUser } from "@/app/api/_utils";
import { getServerContainer } from "@/server/core/container";

export async function POST(request: NextRequest) {
    const auth = await requireUser(request, "admin");
    if (auth.response) {
        return auth.response;
    }

    try {
        const body = await request.json();
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            "workspace.team.add",
            idempotencyKey,
            () => addTeamMember(body.email ?? "", auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}

export async function DELETE(request: NextRequest) {
    const auth = await requireUser(request, "admin");
    if (auth.response) {
        return auth.response;
    }

    try {
        const body = await request.json();
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            "workspace.team.remove",
            idempotencyKey,
            () => removeTeamMember(body.email ?? "", auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
