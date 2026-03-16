import { NextRequest, NextResponse } from "next/server";
import { getCurrentUser } from "@/lib/romino-backend";
import { UserRole } from "@/lib/romino-state";
import { assertRole } from "@/server/core/security";
import { ApplicationError } from "@/server/core/errors";

export const SESSION_COOKIE = "romino_session";
export const IDEMPOTENCY_HEADER = "idempotency-key";

export function jsonError(message: string, status = 400) {
    return NextResponse.json({ error: message }, { status });
}

export function handleRouteError(error: unknown) {
    if (error instanceof ApplicationError) {
        return jsonError(error.message, error.statusCode);
    }

    return jsonError(error instanceof Error ? error.message : "Unexpected error.", 400);
}

export async function requireUser(request: NextRequest, minimumRole?: UserRole) {
    const sessionToken = request.cookies.get(SESSION_COOKIE)?.value;
    const user = await getCurrentUser(sessionToken);

    if (!user) {
        return {
            response: jsonError("Unauthorized.", 401),
            user: null,
        };
    }

    if (minimumRole) {
        try {
            assertRole(user.role, minimumRole);
        } catch (error) {
            return {
                response: handleRouteError(error),
                user: null,
            };
        }
    }

    return { response: null, user };
}
