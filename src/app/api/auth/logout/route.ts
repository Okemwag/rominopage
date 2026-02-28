import { NextRequest, NextResponse } from "next/server";
import { logoutAccount } from "@/lib/romino-backend";
import { SESSION_COOKIE } from "@/app/api/_utils";

export async function POST(request: NextRequest) {
    const token = request.cookies.get(SESSION_COOKIE)?.value;
    await logoutAccount(token);

    const response = NextResponse.json({ success: true });
    response.cookies.set(SESSION_COOKIE, "", {
        httpOnly: true,
        sameSite: "lax",
        secure: process.env.NODE_ENV === "production",
        path: "/",
        maxAge: 0,
    });

    return response;
}
