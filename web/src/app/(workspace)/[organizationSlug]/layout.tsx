import { WorkspaceShell } from "@/components/workspace/shell";
import { isValidOrganizationSlug } from "@/constants/workspace";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

export const metadata: Metadata = { title: { default: "Workspace", template: "%s | SalesFlow" }, robots: { index: false, follow: false } };

export default async function WorkspaceLayout({ children, params }: { children: React.ReactNode; params: Promise<{ organizationSlug: string }> }) {
    const { organizationSlug } = await params;
    if (!isValidOrganizationSlug(organizationSlug)) notFound();
    return <WorkspaceShell slug={organizationSlug}>{children}</WorkspaceShell>;
}
