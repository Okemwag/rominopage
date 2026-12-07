import { MembersSettings } from "@/components/settings/members";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Members · Settings" };

export default function Page() {
    return <MembersSettings />;
}
