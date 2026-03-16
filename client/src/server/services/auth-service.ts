import { AccountRecord, AuthUser } from "@/lib/romino-state";
import {
    AuthRepositoryContract,
    PasswordServiceContract,
    SessionServiceContract,
    WorkspaceRepositoryContract,
} from "@/server/core/contracts";
import { ApplicationError, ConflictError, UnauthorizedError } from "@/server/core/errors";
import { AuditService } from "@/server/services/audit-service";

export class AuthService {
    constructor(
        private readonly authRepository: AuthRepositoryContract,
        private readonly workspaceRepository: WorkspaceRepositoryContract,
        private readonly passwordService: PasswordServiceContract,
        private readonly sessionService: SessionServiceContract,
        private readonly auditService: AuditService,
    ) {}

    async getCurrentUser(sessionToken?: string | null): Promise<AuthUser | null> {
        if (!sessionToken) {
            return null;
        }

        const sessions = this.sessionService.prune(await this.authRepository.listSessions());
        const session = sessions.find((item) => item.tokenHash === this.sessionService.hash(sessionToken));
        await this.authRepository.upsertSessions(sessions);

        if (!session) {
            return null;
        }

        const account = await this.authRepository.findAccountById(session.userId);
        return account
            ? {
                  id: account.id,
                  name: account.name,
                  email: account.email,
                  role: account.role,
              }
            : null;
    }

    async login(email: string, password: string) {
        const normalizedEmail = email.trim().toLowerCase();
        const account = await this.authRepository.findAccountByEmail(normalizedEmail);

        if (!account || !this.passwordService.verify(password, account.passwordHash)) {
            throw new UnauthorizedError("Incorrect email or password.");
        }

        const sessions = this.sessionService.prune(await this.authRepository.listSessions());
        const { token, record } = this.sessionService.create(account.id);
        sessions.push(record);
        await this.authRepository.upsertSessions(sessions);
        await this.auditService.record({
            actor: account.email,
            action: "auth.login",
            target: account.id,
            detail: "User signed in.",
        });

        return {
            user: {
                id: account.id,
                name: account.name,
                email: account.email,
                role: account.role,
            },
            token,
        };
    }

    async signup(input: { name: string; email: string; password: string }) {
        const normalizedEmail = input.email.trim().toLowerCase();
        const normalizedName = input.name.trim().replace(/\s+/g, " ");
        const normalizedPassword = input.password.trim();

        if (normalizedName.length < 2) {
            throw new ApplicationError("Enter your full name.", 400, "INVALID_NAME");
        }

        if (normalizedPassword.length < 8) {
            throw new ApplicationError("Password must be at least 8 characters.", 400, "WEAK_PASSWORD");
        }

        const existing = await this.authRepository.findAccountByEmail(normalizedEmail);

        if (existing) {
            throw new ConflictError("An account with that email already exists.");
        }

        const account: AccountRecord = {
            id: `user_${Math.random().toString(36).slice(2, 8)}`,
            name: normalizedName,
            email: normalizedEmail,
            role: "operator",
            passwordHash: this.passwordService.hash(normalizedPassword),
            createdAt: new Date().toISOString(),
        };

        await this.authRepository.createAccount(account);

        const workspace = await this.workspaceRepository.getWorkspace();
        const [firstName, ...rest] = account.name.split(" ");
        workspace.settings.general = {
            ...workspace.settings.general,
            firstName,
            lastName: rest.join(" "),
            email: account.email,
        };
        await this.workspaceRepository.saveWorkspace(workspace);

        const sessions = this.sessionService.prune(await this.authRepository.listSessions());
        const { token, record } = this.sessionService.create(account.id);
        sessions.push(record);
        await this.authRepository.upsertSessions(sessions);
        await this.auditService.record({
            actor: account.email,
            action: "auth.signup",
            target: account.id,
            detail: "User created an account.",
        });

        return {
            user: {
                id: account.id,
                name: account.name,
                email: account.email,
                role: account.role,
            },
            token,
        };
    }

    async logout(sessionToken?: string | null) {
        if (!sessionToken) {
            return;
        }

        const sessionHash = this.sessionService.hash(sessionToken);
        const sessions = this.sessionService
            .prune(await this.authRepository.listSessions())
            .filter((item) => item.tokenHash !== sessionHash);
        await this.authRepository.upsertSessions(sessions);
        await this.auditService.record({
            actor: "system",
            action: "auth.logout",
            target: sessionHash,
            detail: "Session invalidated.",
        });
    }
}
