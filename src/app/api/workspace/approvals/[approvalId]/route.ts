import { NextRequest, NextResponse } from "next/server";
import { reviewPlaybookApproval } from "@/lib/romino-backend";
import { getServerContainer } from "@/server/core/container";
import { handleRouteError, IDEMPOTENCY_HEADER, jsonError, requireUser } from "@/app/api/_utils";

export async function PATCH(
    request: NextRequest,
    { params }: { params: Promise<{ approvalId: string }> },
) {
    const auth = await requireUser(request, "admin");
    if (auth.response) {
        return auth.response;
    }

    try {
        const body = await request.json();
        if (body.decision !== "approved" && body.decision !== "rejected") {
            return jsonError("Invalid approval decision.", 400);
        }

        const { approvalId } = await params;
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.approval.${approvalId}.${body.decision}`,
            idempotencyKey,
            () => reviewPlaybookApproval(approvalId, body.decision, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
