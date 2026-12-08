import { WebFormsSettings } from "@/components/settings/web-forms";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Website forms · Settings" };

export default function WebFormsPage() {
    return <WebFormsSettings />;
}
