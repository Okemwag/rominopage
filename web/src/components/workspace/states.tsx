"use client";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/card";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { cn } from "@/lib";
import { Lock, SearchX, TriangleAlert } from "lucide-react";

export function PageHeader({ title, description, actions, back }: { title: string; description?: React.ReactNode; actions?: React.ReactNode; back?: React.ReactNode }) {
    return (
        <div className="mb-6 flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
                {back}
                <h1 className="truncate text-2xl font-semibold">{title}</h1>
                {description && <p className="mt-1 text-sm text-muted-foreground">{description}</p>}
            </div>
            {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
        </div>
    );
}

export function EmptyState({ icon: Icon = SearchX, title, description, action }: { icon?: React.ComponentType<{ className?: string }>; title: string; description?: string; action?: React.ReactNode }) {
    return (
        <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-border px-6 py-12 text-center">
            <Icon className="size-8 text-muted-foreground" aria-hidden="true" />
            <h2 className="mt-3 font-medium">{title}</h2>
            {description && <p className="mt-1 max-w-sm text-sm text-muted-foreground">{description}</p>}
            {action && <div className="mt-4">{action}</div>}
        </div>
    );
}

/** Error, not-found and permission-denied states for a failed query (spec §55.7). */
export function QueryError({ error, retry, className }: { error: unknown; retry?: () => void; className?: string }) {
    const api = error instanceof ApiError ? error : undefined;
    if (api?.status === 403) {
        return <EmptyState icon={Lock} title="You don't have access to this" description="Ask an owner or admin to give your role the permission you need." />;
    }
    if (api?.status === 404) {
        return <EmptyState title="Not found" description="It may have been deleted, merged, or it isn't visible to you." />;
    }
    return (
        <div role="alert" className={cn("rounded-xl border border-danger/40 bg-danger/5 p-6 text-center", className)}>
            <TriangleAlert className="mx-auto size-6 text-danger" aria-hidden="true" />
            <p className="mt-2 text-sm">{errorMessage(error)}</p>
            {retry && <Button className="mt-3" size="sm" variant="outline" onClick={retry}>Try again</Button>}
        </div>
    );
}

export function ListSkeleton({ rows = 6 }: { rows?: number }) {
    return (
        <div role="status" aria-label="Loading" className="space-y-2">
            {Array.from({ length: rows }, (_, i) => <Skeleton key={i} className="h-12 w-full" />)}
        </div>
    );
}

export function LoadMore({ hasMore, loading, onClick }: { hasMore: boolean; loading: boolean; onClick: () => void }) {
    if (!hasMore) return null;
    return (
        <div className="mt-4 flex justify-center">
            <Button variant="outline" size="sm" onClick={onClick} disabled={loading}>{loading ? "Loading…" : "Load more"}</Button>
        </div>
    );
}
