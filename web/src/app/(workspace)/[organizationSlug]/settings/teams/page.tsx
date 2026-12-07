import { TeamsSettings } from "@/components/settings/teams";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Teams · Settings" };

export default function Page() {
    return <TeamsSettings />;
}
