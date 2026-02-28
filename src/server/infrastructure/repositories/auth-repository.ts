import "server-only";

import {
    AccountRecord,
    SessionRecord,
} from "@/lib/romino-state";
import {
    AuthRepositoryContract,
    DatabaseAdapter,
} from "@/server/core/contracts";

export class AuthRepository implements AuthRepositoryContract {
    constructor(private readonly database: DatabaseAdapter) {}

    async findAccountByEmail(email: string) {
        const db = await this.database.read();
        return db.accounts.find((account) => account.email.toLowerCase() === email.toLowerCase()) ?? null;
    }

    async findAccountById(id: string) {
        const db = await this.database.read();
        return db.accounts.find((account) => account.id === id) ?? null;
    }

    async createAccount(account: AccountRecord) {
        await this.database.transaction((db) => {
            db.accounts.push(account);
        });
    }

    async listSessions() {
        const db = await this.database.read();
        return db.sessions;
    }

    async upsertSessions(sessions: SessionRecord[]) {
        await this.database.transaction((db) => {
            db.sessions = sessions;
        });
    }
}
