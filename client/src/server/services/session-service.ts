import { createHash, randomBytes } from "crypto";
import { SessionRecord } from "@/lib/romino-state";
import { SessionServiceContract } from "@/server/core/contracts";

const SESSION_TTL_MS = 1000 * 60 * 60 * 24 * 14;

export class SessionService implements SessionServiceContract {
    create(userId: string) {
        const token = randomBytes(32).toString("hex");
        const now = new Date();

        return {
            token,
            record: {
                tokenHash: this.hash(token),
                userId,
                createdAt: now.toISOString(),
                expiresAt: new Date(now.getTime() + SESSION_TTL_MS).toISOString(),
            },
        };
    }

    hash(token: string) {
        return createHash("sha256").update(token).digest("hex");
    }

    prune(sessions: SessionRecord[]) {
        const now = Date.now();
        return sessions.filter((session) => new Date(session.expiresAt).getTime() > now);
    }
}
