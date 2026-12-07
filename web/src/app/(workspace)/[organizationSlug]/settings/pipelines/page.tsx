import { PipelinesSettings } from "@/components/settings/pipelines";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Pipelines · Settings" };

export default function Page() {
    return <PipelinesSettings />;
}
