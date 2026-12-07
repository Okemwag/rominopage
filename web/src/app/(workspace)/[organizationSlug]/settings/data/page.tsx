import { DataSettings } from "@/components/settings/data";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Import and export · Settings" };

export default function Page() {
    return <DataSettings />;
}
