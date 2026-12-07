"use client";

import { TaskCreateDialog } from "@/components/crm/tasks/task-create";
import { Button } from "@/components/ui/button";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { StatusBadge } from "@/components/workspace/status";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { formatDateTime, humanize } from "@/lib/format";
import { useFilters } from "@/lib/use-filters";
import { cn } from "@/lib";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, CheckSquare, Circle, Repeat } from "lucide-react";
import Link from "next/link";
import { toast } from "sonner";

const VIEWS = [
    { key: "", label: "My open tasks" },
    { key: "overdue", label: "Overdue" },
    { key: "team", label: "All open" },
    { key: "done", label: "Completed" },
] as const;

export function TasksPage() {
    const { path, orgId, can, href, org } = useOrg();
    const queryClient = useQueryClient();
    const filters = useFilters(["view"] as const);
    const view = filters.values.view;
    const query =
        view === "overdue" ? { overdue: "true", open: "true" } :
        view === "team" ? { open: "true" } :
        view === "done" ? { status: "completed" } : { mine: "true", open: "true" };
    const tasks = useQuery({ queryKey: ["org", orgId, "tasks", "list", query], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/tasks", { params: { path, query } })) });

    const setStatus = async (t: Schemas["Task"], action: "complete" | "reopen") => {
        try {
            const p = { params: { path: { ...path, task_id: t.id } } };
            await unwrap(action === "complete" ? api.POST("/v1/organizations/{organization_id}/tasks/{task_id}/complete", p) : api.POST("/v1/organizations/{organization_id}/tasks/{task_id}/reopen", p));
            if (action === "complete" && t.recurrence) toast.success("Done. The next one is scheduled.");
            await Promise.all(["tasks", "calendar", "timeline"].map((k) => queryClient.invalidateQueries({ queryKey: ["org", orgId, k] })));
        } catch (e) {
            toast.error(errorMessage(e));
        }
    };

    return (
        <>
            <PageHeader title="Tasks" description="Follow-ups, calls and visits. Overdue work is shown first." actions={can("task.manage") && <TaskCreateDialog />} />
            <nav aria-label="Task views" className="mb-4 flex gap-1 overflow-x-auto">
                {VIEWS.map((v) => (
                    <button key={v.key} type="button" aria-pressed={view === v.key} onClick={() => filters.set({ view: v.key })}
                        className={cn("whitespace-nowrap rounded-full border px-3 py-1.5 text-sm", view === v.key ? "border-brand bg-brand/10" : "border-border text-muted-foreground hover:text-foreground")}>{v.label}</button>
                ))}
            </nav>
            {tasks.isPending ? <ListSkeleton /> : tasks.isError ? <QueryError error={tasks.error} retry={() => tasks.refetch()} /> : tasks.data.length === 0 ? (
                <EmptyState icon={CheckSquare} title={view === "overdue" ? "Nothing overdue" : view === "done" ? "No completed tasks yet" : "You're all caught up"} description="Add a task from any lead, deal or contact so every follow-up has a date." />
            ) : (
                <ul className="divide-y divide-border rounded-xl border border-border">
                    {tasks.data.map((t) => {
                        const done = t.status === "completed" || t.status === "cancelled";
                        const link = t.lead_id ? { href: `/leads/${t.lead_id}`, label: t.lead_title } : t.deal_id ? { href: `/deals/${t.deal_id}`, label: t.deal_title } : t.contact_id ? { href: `/contacts/${t.contact_id}`, label: t.contact_name } : null;
                        return (
                            <li key={t.id} className="flex items-start gap-3 px-3 py-3">
                                <Button variant="ghost" size="iconlg" className="shrink-0 hover:translate-y-0" disabled={!can("task.manage")} aria-label={done ? `Reopen ${t.title}` : `Complete ${t.title}`} onClick={() => setStatus(t, done ? "reopen" : "complete")}>
                                    {done ? <CheckCircle2 className="text-success" /> : <Circle />}
                                </Button>
                                <div className="min-w-0 flex-1">
                                    <p className={cn("text-sm font-medium", done && "text-muted-foreground line-through")}>{t.title}</p>
                                    <p className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                                        <span>{humanize(t.task_type)}</span>
                                        {t.priority !== "normal" && <StatusBadge value={t.priority} />}
                                        {t.recurrence && <span className="inline-flex items-center gap-1"><Repeat className="size-3" aria-hidden="true" /> {humanize(t.recurrence.frequency)}</span>}
                                        {link && <Link className="underline-offset-4 hover:underline" href={href(link.href)}>{link.label ?? "Open record"}</Link>}
                                        {t.owner_name && <span>· {t.owner_name}</span>}
                                    </p>
                                </div>
                                <span className={cn("whitespace-nowrap text-xs", t.is_overdue ? "font-medium text-danger" : "text-muted-foreground")}>
                                    {t.is_overdue && "Overdue · "}{t.due_at ? formatDateTime(t.due_at, org.timezone) : "No due date"}
                                </span>
                            </li>
                        );
                    })}
                </ul>
            )}
        </>
    );
}
