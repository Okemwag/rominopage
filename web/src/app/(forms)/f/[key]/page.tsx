import { PublicLeadForm } from "@/components/forms/public/public-lead-form";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Contact form", robots: { index: false, follow: false } };

/** Hosted website lead form (E14b). `?embed=1` drops the page chrome for iframes. */
export default async function PublicFormPage({ params, searchParams }: { params: Promise<{ key: string }>; searchParams: Promise<{ embed?: string }> }) {
    const { key } = await params;
    const { embed } = await searchParams;
    return <PublicLeadForm formKey={key} embedded={embed === "1"} />;
}
