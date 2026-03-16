import { NextRequest, NextResponse } from "next/server";
import { deletePlaybook, executePlaybook, updatePlaybook } from "@/lib/romino-backend";
import { getServerContainer } from "@/server/core/container";
import { handleRouteError, IDEMPOTENCY_HEADER, jsonError, requireUser } from "@/app/api/_utils";

const VALID_STEP_TYPES = new Set(["notify", "message", "credit", "assign", "webhook"]);
const VALID_RISK_LEVELS = new Set(["low", "medium", "high"]);
const VALID_APPROVAL_POLICIES = new Set(["autonomous", "manager-approval", "admin-approval"]);

function parseStepInput(body: unknown) {
    if (!Array.isArray(body)) {
        return null;
    }

    const steps: Array<{ type: "notify" | "message" | "credit" | "assign" | "webhook"; target: string; config: string }> = [];

    for (const item of body) {
        const record = item as Record<string, unknown>;

        if (
            !item ||
            typeof item !== "object" ||
            typeof record.type !== "string" ||
            typeof record.target !== "string" ||
            typeof record.config !== "string" ||
            !VALID_STEP_TYPES.has(record.type)
        ) {
            return null;
        }

        steps.push({
            type: record.type as "notify" | "message" | "credit" | "assign" | "webhook",
            target: record.target,
            config: record.config,
        });
    }

    return steps;
}

export async function PATCH(
    request: NextRequest,
    { params }: { params: Promise<{ playbookId: string }> },
) {
    const auth = await requireUser(request, "admin");
    if (auth.response) {
        return auth.response;
    }

    try {
        const body = await request.json();
        const { playbookId } = await params;
        const steps = parseStepInput(body.steps);
        if (
            typeof body.name !== "string" ||
            typeof body.trigger !== "string" ||
            typeof body.successMetric !== "string" ||
            typeof body.enabled !== "boolean" ||
            typeof body.riskLevel !== "string" ||
            typeof body.approvalPolicy !== "string" ||
            !VALID_RISK_LEVELS.has(body.riskLevel) ||
            !VALID_APPROVAL_POLICIES.has(body.approvalPolicy) ||
            !steps
        ) {
            return jsonError("Invalid playbook payload.", 400);
        }
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.playbook.update.${playbookId}`,
            idempotencyKey,
            () =>
                updatePlaybook(
                    playbookId,
                    {
                        name: body.name,
                        trigger: body.trigger,
                        successMetric: body.successMetric,
                        enabled: body.enabled,
                        riskLevel: body.riskLevel,
                        approvalPolicy: body.approvalPolicy,
                        steps,
                    },
                    auth.user.email,
                ),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}

export async function DELETE(
    request: NextRequest,
    { params }: { params: Promise<{ playbookId: string }> },
) {
    const auth = await requireUser(request, "admin");
    if (auth.response) {
        return auth.response;
    }

    try {
        const { playbookId } = await params;
        const idempotencyKey = request.headers.get(IDEMPOTENCY_HEADER);
        const result = await getServerContainer().idempotencyService.execute(
            `workspace.playbook.delete.${playbookId}`,
            idempotencyKey,
            () => deletePlaybook(playbookId, auth.user.email),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}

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
            `workspace.playbook.run.${playbookId}`,
            idempotencyKey,
            () => executePlaybook(playbookId, auth.user.email, auth.user.role),
        );
        return NextResponse.json(result);
    } catch (error) {
        return handleRouteError(error);
    }
}
