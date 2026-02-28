import { NextRequest, NextResponse } from "next/server";
import { getCurrentUser } from "@/lib/romino-backend";
import { SESSION_COOKIE } from "@/app/api/_utils";

export async function GET(request: NextRequest) {
    const token = request.cookies.get(SESSION_COOKIE)?.value;
    const user = await getCurrentUser(token);

    return NextResponse.json({
        user,
    });
}
