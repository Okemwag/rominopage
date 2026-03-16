import { NextRequest, NextResponse } from "next/server";
import { signupAccount } from "@/lib/romino-backend";
import { SESSION_COOKIE, handleRouteError } from "@/app/api/_utils";

export async function POST(request: NextRequest) {
    try {
        const body = await request.json();
        const { user, token } = await signupAccount(body.name ?? "", body.email ?? "", body.password ?? "");
        const response = NextResponse.json({ user });

        response.cookies.set(SESSION_COOKIE, token, {
            httpOnly: true,
            sameSite: "lax",
            secure: process.env.NODE_ENV === "production",
            path: "/",
            maxAge: 60 * 60 * 24 * 14,
        });

        return response;
    } catch (error) {
        return handleRouteError(error);
    }
}
