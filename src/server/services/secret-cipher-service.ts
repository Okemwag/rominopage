import { createCipheriv, createDecipheriv, createHash, randomBytes } from "crypto";

type KeyRegistry = Map<string, Buffer>;

function deriveKey(source: string) {
    return createHash("sha256").update(source).digest();
}

function buildRegistry(): { currentVersion: string; keys: KeyRegistry } {
    const currentVersion = process.env.ROMINO_SECRET_KEY_VERSION || "v1";
    const currentSecret = process.env.ROMINO_SECRET_KEY || "romino-dev-secret";
    const keys: KeyRegistry = new Map([[currentVersion, deriveKey(currentSecret)]]);
    const legacyKeys = process.env.ROMINO_SECRET_KEY_LEGACY || "";

    legacyKeys
        .split(",")
        .map((pair) => pair.trim())
        .filter(Boolean)
        .forEach((pair) => {
            const [version, secret] = pair.split("=");
            if (version && secret && !keys.has(version)) {
                keys.set(version, deriveKey(secret));
            }
        });

    return {
        currentVersion,
        keys,
    };
}

export class SecretCipherService {
    private readonly registry = buildRegistry();

    encrypt(value: string) {
        const iv = randomBytes(12);
        const cipher = createCipheriv(
            "aes-256-gcm",
            this.registry.keys.get(this.registry.currentVersion)!,
            iv,
        );
        const encrypted = Buffer.concat([cipher.update(value, "utf8"), cipher.final()]);
        const tag = cipher.getAuthTag();

        return `enc:${this.registry.currentVersion}:${iv.toString("base64")}:${tag.toString("base64")}:${encrypted.toString("base64")}`;
    }

    decrypt(value: string) {
        if (!value.startsWith("enc:")) {
            return value;
        }

        const parts = value.split(":");
        if (parts.length !== 5) {
            throw new Error("Malformed encrypted secret.");
        }

        const [, version, ivRaw, tagRaw, encryptedRaw] = parts;
        const key = this.registry.keys.get(version);

        if (!key) {
            throw new Error(`Missing decryption key for ${version}.`);
        }

        const decipher = createDecipheriv("aes-256-gcm", key, Buffer.from(ivRaw, "base64"));
        decipher.setAuthTag(Buffer.from(tagRaw, "base64"));

        const decrypted = Buffer.concat([
            decipher.update(Buffer.from(encryptedRaw, "base64")),
            decipher.final(),
        ]);

        return decrypted.toString("utf8");
    }

    needsRotation(value: string) {
        return value.startsWith("enc:") && !value.startsWith(`enc:${this.registry.currentVersion}:`);
    }

    encryptRecord(values: Record<string, string>) {
        return Object.fromEntries(
            Object.entries(values).map(([key, value]) => [key, this.encrypt(value)]),
        );
    }

    decryptRecord(values: Record<string, string>) {
        return Object.fromEntries(
            Object.entries(values).map(([key, value]) => [key, this.decrypt(value)]),
        );
    }

    recordNeedsRotation(values: Record<string, string>) {
        return Object.values(values).some((value) => this.needsRotation(value));
    }

    rotateRecord(values: Record<string, string>) {
        return this.encryptRecord(this.decryptRecord(values));
    }

    getCurrentVersion() {
        return this.registry.currentVersion;
    }
}
