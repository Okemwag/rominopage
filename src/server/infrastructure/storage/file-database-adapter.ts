import "server-only";

import { FileRominoStorageAdapter } from "@/lib/romino-storage";
import { createDefaultDatabase } from "@/lib/romino-state";
import { DatabaseAdapter } from "@/server/core/contracts";

export class FileDatabaseAdapter implements DatabaseAdapter {
    private readonly adapter: FileRominoStorageAdapter;

    constructor(defaultPasswordHash: string) {
        this.adapter = new FileRominoStorageAdapter(() =>
            createDefaultDatabase(defaultPasswordHash),
        );
    }

    read() {
        return this.adapter.read();
    }

    write(database: Awaited<ReturnType<FileRominoStorageAdapter["read"]>>) {
        return this.adapter.write(database);
    }

    transaction<T>(handler: Parameters<FileRominoStorageAdapter["transaction"]>[0]) {
        return this.adapter.transaction(handler) as Promise<T>;
    }
}
