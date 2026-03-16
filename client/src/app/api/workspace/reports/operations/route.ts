import { NextRequest, NextResponse } from "next/server";
import { getOperationalReport } from "@/lib/romino-backend";
import { handleRouteError, requireUser } from "@/app/api/_utils";

export async function GET(request: NextRequest) {
    const auth = await requireUser(request, "admin");
    if (auth.response) {
        return auth.response;
    }

    try {
        const report = await getOperationalReport();
        return NextResponse.json({ report });
    } catch (error) {
        return handleRouteError(error);
    }
}
