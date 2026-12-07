"use client";

import { EnumSelect, OwnerSelect } from "@/components/crm/pickers";
import { applyApiError, Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input, Select, Textarea } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { PRIORITIES, TASK_TYPES } from "@/constants/crm";
import { api, unwrap } from "@/lib/api/client";
import { fromLocalInput, toLocalInput, zonedParts, zonedToUtc } from "@/lib/format";
import { useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";
import { useForm } from "react-hook-form";

type Links = { contact_id?: string; company_id?: string; lead_id?: string; deal_id?: string };

/** 09:00 tomorrow in the organization's time zone, as a datetime-local value. */
function tomorrowNine(timeZone: string): string {
    const t = zonedParts(new Date(Date.now() + 86_400_000), timeZone);
    return toLocalInput(zonedToUtc(t.year, t.month, t.day, 9, 0, timeZone).toISOString(), timeZone);
}

export function TaskCreateDialog({ defaults = {}, compact }: { defaults?: Links; compact?: boolean }) {
    const { path, orgId, org } = useOrg();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const form = useForm({
        defaultValues: { title: "", task_type: "call", priority: "normal", due_at: tomorrowNine(org.timezone), reminder: "15", description: "", owner_membership_id: org.membership_id, frequency: "" },
    });
    const err = form.formState.errors;
    const save = form.handleSubmit(async (v) => {
        const due = fromLocalInput(v.due_at, org.timezone);
        const reminder = due && v.reminder ? new Date(new Date(due).getTime() - Number(v.reminder) * 60_000).toISOString() : undefined;
        try {
            await unwrap(api.POST("/v1/organizations/{organization_id}/tasks", {
                params: { path },
                body: {
                    ...defaults, title: v.title.trim(), task_type: v.task_type, priority: v.priority, due_at: due, reminder_at: reminder,
                    description: v.description || undefined, owner_membership_id: v.owner_membership_id || undefined,
                    recurrence: v.frequency ? { frequency: v.frequency, interval: 1 } : undefined,
                },
            }));
            await Promise.all(["tasks", "calendar", "timeline"].map((k) => queryClient.invalidateQueries({ queryKey: ["org", orgId, k] })));
            setOpen(false);
            form.reset({ ...form.getValues(), title: "", description: "", due_at: tomorrowNine(org.timezone) });
        } catch (e) {
            applyApiError(e, form.setError, ["title", "task_type", "priority", "due_at", "description", "owner_membership_id"]);
        }
    });
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>
                {compact ? <Button variant="ghost" size="xs"><Plus /> Add</Button> : <Button variant="blue"><Plus /> New task</Button>}
            </DialogTrigger>
            <DialogContent title="New task" description="Due times are in your organization's time zone." wide>
                <form onSubmit={save} noValidate className="grid gap-4 sm:grid-cols-2">
                    <Field label="What needs doing?" required error={err.title?.message} className="sm:col-span-2">
                        {(p) => <Input {...p} placeholder="e.g. Call Amina about the site visit" {...form.register("title", { required: "Enter a task title.", maxLength: 200 })} />}
                    </Field>
                    <Field label="Type">{(p) => <EnumSelect {...p} values={TASK_TYPES} {...form.register("task_type")} />}</Field>
                    <Field label="Priority">{(p) => <EnumSelect {...p} values={PRIORITIES} {...form.register("priority")} />}</Field>
                    <Field label="Due" error={err.due_at?.message}>{(p) => <Input {...p} type="datetime-local" {...form.register("due_at")} />}</Field>
                    <Field label="Remind me">
                        {(p) => <Select {...p} {...form.register("reminder")}><option value="">No reminder</option><option value="0">At due time</option><option value="15">15 minutes before</option><option value="60">1 hour before</option><option value="1440">1 day before</option></Select>}
                    </Field>
                    <Field label="Assignee">{(p) => <OwnerSelect {...p} {...form.register("owner_membership_id")} />}</Field>
                    <Field label="Repeat">
                        {(p) => <Select {...p} {...form.register("frequency")}><option value="">Doesn&apos;t repeat</option><option value="daily">Daily</option><option value="weekly">Weekly</option><option value="monthly">Monthly</option></Select>}
                    </Field>
                    <Field label="Notes" className="sm:col-span-2">{(p) => <Textarea {...p} {...form.register("description")} />}</Field>
                    <div className="flex justify-end gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={form.formState.isSubmitting}>{form.formState.isSubmitting ? "Saving…" : "Create task"}</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
