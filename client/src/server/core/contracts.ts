import {
    AccountRecord,
    AuditLogRecord,
    BackgroundJobRecord,
    IdempotencyRecord,
    ProviderConfigRecord,
    ReportSnapshotRecord,
    RominoDatabase,
    SessionRecord,
    WorkspaceState,
} from "@/lib/romino-state";

export interface DatabaseAdapter {
    read(): Promise<RominoDatabase>;
    write(database: RominoDatabase): Promise<void>;
    transaction<T>(handler: (database: RominoDatabase) => Promise<T> | T): Promise<T>;
}

export interface AuthRepositoryContract {
    findAccountByEmail(email: string): Promise<AccountRecord | null>;
    findAccountById(id: string): Promise<AccountRecord | null>;
    createAccount(account: AccountRecord): Promise<void>;
    listSessions(): Promise<SessionRecord[]>;
    upsertSessions(sessions: SessionRecord[]): Promise<void>;
}

export interface WorkspaceRepositoryContract {
    getWorkspace(): Promise<WorkspaceState>;
    saveWorkspace(workspace: WorkspaceState): Promise<void>;
    claimDueBackgroundJobs(
        actor: string,
        nowIso: string,
        lockExpiryMs: number,
    ): Promise<string[]>;
    listBackgroundJobs(): Promise<BackgroundJobRecord[]>;
    listReportSnapshots(reportType: ReportSnapshotRecord["reportType"], limit?: number): Promise<ReportSnapshotRecord[]>;
    findProviderConfig(
        targetType: ProviderConfigRecord["targetType"],
        targetId: string,
    ): Promise<ProviderConfigRecord | null>;
    transaction<T>(handler: (workspace: WorkspaceState) => Promise<T> | T): Promise<{ workspace: WorkspaceState; result: T }>;
    databaseTransaction<T>(
        handler: (database: RominoDatabase) => Promise<T> | T,
    ): Promise<{ workspace: WorkspaceState; result: T }>;
}

export interface AuditRepositoryContract {
    listAuditLogs(): Promise<AuditLogRecord[]>;
    append(record: AuditLogRecord): Promise<void>;
}

export interface IdempotencyRepositoryContract {
    find(scope: string, key: string): Promise<IdempotencyRecord | null>;
    save(record: IdempotencyRecord): Promise<void>;
}

export interface PasswordServiceContract {
    hash(password: string): string;
    verify(password: string, hash: string): boolean;
}

export interface SessionServiceContract {
    create(userId: string): { token: string; record: SessionRecord };
    hash(token: string): string;
    prune(sessions: SessionRecord[]): SessionRecord[];
}

export interface AIProviderContract {
    summarizePriority(input: {
        customer: string;
        signalTitle: string;
        severity: string;
        impact: number;
        nextBestAction: string;
    }): Promise<{ headline: string; rationale: string }>;
}
