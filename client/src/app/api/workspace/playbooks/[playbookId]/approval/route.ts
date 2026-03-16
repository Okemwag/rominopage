import { NextRequest, NextResponse } from "next/server";
import { requestPlaybookApproval } from "@/lib/romino-backend";
import { getServerContainer } from "@/server/core/container";
import { handleRouteError, IDEMPOTENCY_HEADER, requireUser } from "@/app/api/_utils";

export async function POST(
    request: NextRequest,
    { params }: { params: Promise<{ playbookId: string }> },
) {
    const auth = await requireUser(request, "operator");
    if (auth.response) {
        return auth.response;
    }

    try {
        const { playbookId } = await params;
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.playbook.approval.request.${playbookId}`,
            idempotencyKey,
            () => requestPlaybookApproval(playbookId, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
