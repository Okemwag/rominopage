import { OrganizationSettings } from "@/components/settings/organization";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Organization · Settings" };

export default function Page() {
    return <OrganizationSettings />;
}
