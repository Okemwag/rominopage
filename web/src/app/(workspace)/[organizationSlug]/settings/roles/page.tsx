import { RolesSettings } from "@/components/settings/roles";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Roles · Settings" };

export default function Page() {
    return <RolesSettings />;
}
