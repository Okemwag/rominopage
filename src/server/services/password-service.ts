import { randomBytes, scryptSync, timingSafeEqual } from "crypto";
import { PasswordServiceContract } from "@/server/core/contracts";

export class PasswordService implements PasswordServiceContract {
    hash(password: string) {
        const salt = randomBytes(16).toString("hex");
        const digest = scryptSync(password, salt, 64).toString("hex");
        return `${salt}:${digest}`;
    }

    verify(password: string, hash: string) {
        const [salt, digest] = hash.split(":");
        if (!salt || !digest) {
            return false;
        }

        const derived = scryptSync(password, salt, 64);
        const digestBuffer = Buffer.from(digest, "hex");

        if (digestBuffer.length !== derived.length) {
            return false;
        }

        return timingSafeEqual(digestBuffer, derived);
    }
}
