import { NextRequest, NextResponse } from "next/server";
import { getWorkspace } from "@/lib/romino-backend";
import { requireUser } from "@/app/api/_utils";

export async function GET(request: NextRequest) {
    const auth = await requireUser(request);
    if (auth.response) {
        return auth.response;
    }

    const workspace = await getWorkspace();
    return NextResponse.json({ workspace });
}
