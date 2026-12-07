import { PlannedModule } from "@/components/workspace/planned-module";
import { findModule } from "@/constants/workspace";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

type Params = Promise<{ organizationSlug: string; module: string }>;

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
    const { module } = await params;
    return { title: findModule(module)?.label ?? "Not found" };
}

export default async function ModulePage({ params }: { params: Params }) {
    const { organizationSlug, module: slug } = await params;
    const workspaceModule = findModule(slug);
    if (!workspaceModule || workspaceModule.status === "available") notFound();
    return (
        <>
            <h1 className="mb-8 text-2xl font-semibold">{workspaceModule.label}</h1>
            <PlannedModule module={workspaceModule} organizationSlug={organizationSlug} />
        </>
    );
}
