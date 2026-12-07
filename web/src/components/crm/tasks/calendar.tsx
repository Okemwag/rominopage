"use client";

import { ContactPicker, type PickedContact } from "@/components/crm/contact-picker";
import { OwnerSelect } from "@/components/crm/pickers";
import { applyApiError, Field } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input, Select, Textarea } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { StatusBadge } from "@/components/workspace/status";
import { api, unwrap } from "@/lib/api/client";
import { weekOf } from "@/lib/calendar";
import { formatTime, fromLocalInput, toLocalInput, zonedDateKey, zonedParts, zonedToUtc } from "@/lib/format";
import { useFilters } from "@/lib/use-filters";
import { cn } from "@/lib";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarPlus, ChevronLeft, ChevronRight, MapPin } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

export function CalendarPage() {
    const { path, orgId, href, org, can } = useOrg();
    const filters = useFilters(["week", "mine"] as const);
    const week = useMemo(() => weekOf(filters.values.week || undefined, org.timezone), [filters.values.week, org.timezone]);
    const days = week.days;
    const query = { from: week.from.toISOString(), to: week.to.toISOString(), owner_membership_id: filters.values.mine ? org.membership_id : undefined };
    const cal = useQuery({ queryKey: ["org", orgId, "calendar", query], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/calendar", { params: { path, query } })) });
    const shift = (weeks: number) => filters.set({ week: weeks < 0 ? week.prev : week.next });
    const today = zonedDateKey(new Date(), org.timezone);
    const dayFmt = new Intl.DateTimeFormat("en-KE", { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" });
    const fmtDay = { format: (key: string) => dayFmt.format(new Date(`${key}T00:00:00Z`)) };

    type Item = { id: string; at: string; title: string; kind: "appointment" | "task"; status: string; href?: string; location?: string | null; end?: string; overdue?: boolean };
    const byDay = new Map<string, Item[]>();
    for (const a of cal.data?.appointments ?? []) {
        const k = zonedDateKey(a.starts_at, org.timezone);
        byDay.set(k, [...(byDay.get(k) ?? []), { id: a.id, at: a.starts_at, end: a.ends_at, title: a.title, kind: "appointment", status: a.status, location: a.location, href: a.lead_id ? `/leads/${a.lead_id}` : a.contact_id ? `/contacts/${a.contact_id}` : undefined }]);
    }
    for (const t of cal.data?.tasks ?? []) {
        if (!t.due_at) continue;
        const k = zonedDateKey(t.due_at, org.timezone);
        byDay.set(k, [...(byDay.get(k) ?? []), { id: t.id, at: t.due_at, title: t.title, kind: "task", status: t.status, overdue: t.is_overdue, href: t.lead_id ? `/leads/${t.lead_id}` : t.deal_id ? `/deals/${t.deal_id}` : t.contact_id ? `/contacts/${t.contact_id}` : undefined }]);
    }

    return (
        <>
            <PageHeader
                title="Calendar"
                description={`${fmtDay.format(days[0])} – ${fmtDay.format(days[6])}`}
                actions={<>
                    <div className="flex">
                        <Button variant="outline" size="icon" className="h-9 w-9 rounded-r-none" aria-label="Previous week" onClick={() => shift(-1)}><ChevronLeft /></Button>
                        <Button variant="outline" className="h-9 rounded-none" onClick={() => filters.set({ week: "" })}>This week</Button>
                        <Button variant="outline" size="icon" className="h-9 w-9 rounded-l-none" aria-label="Next week" onClick={() => shift(1)}><ChevronRight /></Button>
                    </div>
                    <Button variant={filters.values.mine ? "blue" : "outline"} aria-pressed={Boolean(filters.values.mine)} onClick={() => filters.set({ mine: filters.values.mine ? "" : "1" })}>Only mine</Button>
                    {can("task.manage") && <AppointmentDialog />}
                </>}
            />
            {cal.isPending ? <ListSkeleton /> : cal.isError ? <QueryError error={cal.error} retry={() => cal.refetch()} /> : (
                <div className="grid gap-3 md:grid-cols-7">
                    {days.map((d) => {
                        const items = (byDay.get(d) ?? []).sort((a, b) => a.at.localeCompare(b.at));
                        return (
                            <section key={d} aria-label={fmtDay.format(d)} className={cn("min-h-28 rounded-xl border p-2", d === today ? "border-brand/60 bg-brand/5" : "border-border bg-card/40")}>
                                <h2 className={cn("mb-2 text-xs font-semibold", d === today ? "text-brand" : "text-muted-foreground")}>{fmtDay.format(d)}</h2>
                                <ul className="space-y-1.5">
                                    {items.map((i) => {
                                        const body = (
                                            <>
                                                <span className="block text-[11px] text-muted-foreground">{formatTime(i.at, org.timezone)}{i.end ? `–${formatTime(i.end, org.timezone)}` : ""} · {i.kind === "task" ? "Task" : "Meeting"}</span>
                                                <span className={cn("block truncate", i.status === "completed" && "line-through text-muted-foreground")}>{i.title}</span>
                                                {i.location && <span className="flex items-center gap-1 truncate text-[11px] text-muted-foreground"><MapPin className="size-3" aria-hidden="true" />{i.location}</span>}
                                                {i.overdue && <Badge tone="danger" className="mt-1">Overdue</Badge>}
                                                {i.kind === "appointment" && i.status !== "scheduled" && <StatusBadge className="mt-1" value={i.status} />}
                                            </>
                                        );
                                        const cls = cn("block rounded-md border-l-2 bg-card px-2 py-1.5 text-xs", i.kind === "appointment" ? "border-brand" : "border-warning");
                                        return <li key={i.kind + i.id}>{i.href ? <Link className={cn(cls, "hover:bg-muted")} href={href(i.href)}>{body}</Link> : <div className={cls}>{body}</div>}</li>;
                                    })}
                                    {items.length === 0 && <li className="text-xs text-muted-foreground/60">—</li>}
                                </ul>
                            </section>
                        );
                    })}
                </div>
            )}
        </>
    );
}

function AppointmentDialog() {
    const { path, orgId, org } = useOrg();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const [contact, setContact] = useState<PickedContact | null>(null);
    const [startDefault] = useState(() => { const t = zonedParts(new Date(Date.now() + 86_400_000), org.timezone); return toLocalInput(zonedToUtc(t.year, t.month, t.day, 10, 0, org.timezone).toISOString(), org.timezone); });
    const form = useForm({ defaultValues: { title: "", starts_at: startDefault, duration: "60", location: "", description: "", owner_membership_id: org.membership_id, reminder: "60" } });
    const err = form.formState.errors;
    const save = form.handleSubmit(async (v) => {
        const starts = fromLocalInput(v.starts_at, org.timezone)!;
        const ends = new Date(new Date(starts).getTime() + Number(v.duration) * 60_000).toISOString();
        try {
            const appt = await unwrap(api.POST("/v1/organizations/{organization_id}/appointments", {
                params: { path },
                body: { title: v.title.trim(), starts_at: starts, ends_at: ends, location: v.location || undefined, description: v.description || undefined, contact_id: contact?.id, owner_membership_id: v.owner_membership_id || undefined, timezone: org.timezone, reminder_minutes_before: v.reminder ? Number(v.reminder) : undefined },
            }));
            if (appt.conflicts && appt.conflicts.length > 0) toast.warning(`Booked, but it overlaps ${appt.conflicts.map((c) => c.title).join(", ")}.`);
            await Promise.all(["tasks", "calendar", "timeline"].map((k) => queryClient.invalidateQueries({ queryKey: ["org", orgId, k] })));
            setOpen(false);
            form.reset();
            setContact(null);
        } catch (e) {
            applyApiError(e, form.setError, ["title", "starts_at", "location", "description", "owner_membership_id"]);
        }
    });
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild><Button variant="blue"><CalendarPlus /> Book appointment</Button></DialogTrigger>
            <DialogContent title="Book appointment" description="Site visits, demos and meetings. Overlaps with the owner's other appointments are flagged." wide>
                <form onSubmit={save} noValidate className="grid gap-4 sm:grid-cols-2">
                    <Field label="Title" required error={err.title?.message} className="sm:col-span-2">{(p) => <Input {...p} placeholder="e.g. Site visit, Kilimani 3-bed" {...form.register("title", { required: "Enter a title." })} />}</Field>
                    <Field label="Starts" error={err.starts_at?.message}>{(p) => <Input {...p} type="datetime-local" {...form.register("starts_at", { required: "Choose a start time." })} />}</Field>
                    <Field label="Duration">{(p) => <Select {...p} {...form.register("duration")}><option value="30">30 minutes</option><option value="60">1 hour</option><option value="90">1.5 hours</option><option value="120">2 hours</option><option value="240">Half day</option></Select>}</Field>
                    <Field label="With contact">{(p) => <ContactPicker id={p.id} value={contact} onChange={setContact} />}</Field>
                    <Field label="Location">{(p) => <Input {...p} {...form.register("location")} />}</Field>
                    <Field label="Owner">{(p) => <OwnerSelect {...p} {...form.register("owner_membership_id")} />}</Field>
                    <Field label="Reminder">{(p) => <Select {...p} {...form.register("reminder")}><option value="">None</option><option value="15">15 minutes before</option><option value="60">1 hour before</option><option value="1440">1 day before</option></Select>}</Field>
                    <Field label="Notes" className="sm:col-span-2">{(p) => <Textarea {...p} {...form.register("description")} />}</Field>
                    <div className="flex justify-end gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={form.formState.isSubmitting}>Book</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
