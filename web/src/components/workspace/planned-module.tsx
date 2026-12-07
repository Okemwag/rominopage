import { Button } from "@/components/ui/button";
import type { WorkspaceModule } from "@/constants/workspace";
import Link from "next/link";

/** Empty state for a module that is specified but not built yet. */
export function PlannedModule({ module, organizationSlug }: { module: WorkspaceModule; organizationSlug: string }) {
    return (
        <div className="mx-auto flex max-w-lg flex-col items-center rounded-2xl border border-dashed border-border px-6 py-16 text-center">
            <span className="inline-flex size-12 items-center justify-center rounded-xl bg-brand-muted text-brand">
                <module.icon className="size-6" aria-hidden="true" />
            </span>
            <h2 className="mt-5 text-xl font-semibold">{module.label} is not built yet</h2>
            <p className="mt-2 text-sm text-muted-foreground">{module.summary}</p>
            <p className="mt-4 text-xs text-muted-foreground">
                Planned for Phase {module.phase} · specification {module.spec}
            </p>
            <Button asChild variant="outline" className="mt-6">
                <Link href={`/${organizationSlug}/dashboard`}>Back to dashboard</Link>
            </Button>
        </div>
    );
}
