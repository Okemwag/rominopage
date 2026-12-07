import { AuditSettings } from "@/components/settings/audit";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Audit log · Settings" };

export default function Page() {
    return <AuditSettings />;
}
