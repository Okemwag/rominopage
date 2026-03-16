import { NextRequest, NextResponse } from "next/server";
import { sendPlaybookApprovalReminder } from "@/lib/romino-backend";
import { getServerContainer } from "@/server/core/container";
import { handleRouteError, IDEMPOTENCY_HEADER, requireUser } from "@/app/api/_utils";

export async function POST(
    request: NextRequest,
    { params }: { params: Promise<{ approvalId: string }> },
) {
    const auth = await requireUser(request, "operator");
    if (auth.response) {
        return auth.response;
    }

    try {
        const { approvalId } = await params;
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.approval.remind.${approvalId}`,
            idempotencyKey,
            () => sendPlaybookApprovalReminder(approvalId, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
