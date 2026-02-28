import { UserRole } from "@/lib/romino-state";
import { ForbiddenError } from "@/server/core/errors";

const rank: Record<UserRole, number> = {
    viewer: 1,
    operator: 2,
    admin: 3,
};

export function assertRole(actual: UserRole, minimum: UserRole) {
    if (rank[actual] < rank[minimum]) {
        throw new ForbiddenError("You do not have permission to perform this action.");
    }
}
