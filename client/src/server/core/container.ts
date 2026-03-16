import "server-only";

import { FileDatabaseAdapter } from "@/server/infrastructure/storage/file-database-adapter";
import { PostgresDatabaseAdapter } from "@/server/infrastructure/storage/postgres-database-adapter";
import { AuthRepository } from "@/server/infrastructure/repositories/auth-repository";
import { WorkspaceRepository } from "@/server/infrastructure/repositories/workspace-repository";
import { AuditRepository } from "@/server/infrastructure/repositories/audit-repository";
import { IdempotencyRepository } from "@/server/infrastructure/repositories/idempotency-repository";
import { PasswordService } from "@/server/services/password-service";
import { SessionService } from "@/server/services/session-service";
import { AuditService } from "@/server/services/audit-service";
import { IdempotencyService } from "@/server/services/idempotency-service";
import { HeuristicAIProvider } from "@/server/services/ai/heuristic-ai-provider";
import { AIOrchestrator } from "@/server/services/ai/ai-orchestrator";
import { AuthService } from "@/server/services/auth-service";
import { WorkspaceService } from "@/server/services/workspace-service";
import { EventIngestionService } from "@/server/services/event-ingestion-service";
import { OpenAICompatibleProvider } from "@/server/services/ai/openai-compatible-provider";
import { ConnectorExecutionService } from "@/server/services/connector-execution-service";
import { SecretCipherService } from "@/server/services/secret-cipher-service";

const DEMO_PASSWORD = "demo12345";

let singleton: ReturnType<typeof buildContainer> | null = null;

function hasPgPackage() {
    try {
        const runtimeRequire = eval("require") as NodeJS.Require;
        runtimeRequire.resolve("pg");
        return true;
    } catch {
        return false;
    }
}

function buildContainer() {
    const passwordService = new PasswordService();
    const defaultPasswordHash = passwordService.hash(DEMO_PASSWORD);
    const databaseAdapter =
        process.env.DATABASE_PROVIDER === "postgres" &&
        process.env.DATABASE_URL &&
        hasPgPackage()
            ? new PostgresDatabaseAdapter(process.env.DATABASE_URL, defaultPasswordHash)
            : new FileDatabaseAdapter(defaultPasswordHash);
    const authRepository = new AuthRepository(databaseAdapter);
    const workspaceRepository = new WorkspaceRepository(databaseAdapter);
    const auditRepository = new AuditRepository(databaseAdapter);
    const idempotencyRepository = new IdempotencyRepository(databaseAdapter);
    const sessionService = new SessionService();
    const auditService = new AuditService(auditRepository);
    const aiProvider =
        process.env.OPENAI_API_KEY && process.env.OPENAI_MODEL
            ? new OpenAICompatibleProvider({
                  apiKey: process.env.OPENAI_API_KEY,
                  model: process.env.OPENAI_MODEL,
                  baseUrl: process.env.OPENAI_BASE_URL,
              })
            : new HeuristicAIProvider();
    const aiOrchestrator = new AIOrchestrator(aiProvider);
    const idempotencyService = new IdempotencyService(idempotencyRepository);
    const connectorExecutionService = new ConnectorExecutionService();
    const secretCipherService = new SecretCipherService();

    return {
        authService: new AuthService(
            authRepository,
            workspaceRepository,
            passwordService,
            sessionService,
            auditService,
        ),
        workspaceService: new WorkspaceService(
            workspaceRepository,
            auditService,
            aiOrchestrator,
            connectorExecutionService,
            secretCipherService,
        ),
        eventIngestionService: new EventIngestionService(
            workspaceRepository,
            auditService,
            aiOrchestrator,
        ),
        auditService,
        idempotencyService,
    };
}

export function getServerContainer() {
    if (!singleton) {
        singleton = buildContainer();
    }

    return singleton;
}
