import { WebFormEditor } from "@/components/settings/web-forms";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Website form · Settings" };

export default async function WebFormPage({ params }: { params: Promise<{ formId: string }> }) {
    const { formId } = await params;
    return <WebFormEditor id={formId} />;
}
