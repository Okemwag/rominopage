import path from "node:path";
import { defineConfig } from "vitest/config";

export default defineConfig({
    resolve: {
        alias: {
            "@": path.resolve(__dirname, "src"),
            // "server-only" throws outside a React Server environment.
            "server-only": path.resolve(__dirname, "tests/stubs/empty.ts"),
        },
    },
    test: {
        environment: "node",
        include: ["tests/unit/**/*.test.{ts,tsx}"],
        // `pnpm test:coverage` writes coverage/lcov.info for SonarQube.
        coverage: {
            provider: "v8",
            reporter: ["text-summary", "lcov"],
            include: ["src/**/*.{ts,tsx}"],
            exclude: ["src/lib/api/schema.d.ts", "src/**/*.d.ts"],
        },
    },
});
