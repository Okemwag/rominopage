import { redirect } from "next/navigation";

export default async function WorkspaceRoot({ params }: { params: Promise<{ organizationSlug: string }> }) {
    const { organizationSlug } = await params;
    redirect(`/${organizationSlug}/dashboard`);
}
