"use client";

import { ContactPicker, useContactById, type PickedContact } from "@/components/crm/contact-picker";
import { AUTO_ASSIGN, EnumSelect, OwnerSelect } from "@/components/crm/pickers";
import { applyApiError, Field, FormError } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input, Select, Textarea } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { PRIORITIES, TIMEFRAMES } from "@/constants/crm";
import { api, idempotencyKey, shouldRotateKey, unwrap } from "@/lib/api/client";
import { ApiError } from "@/lib/api/errors";
import { useLeadSources } from "@/lib/api/hooks";
import { fromLocalInput, toMinor } from "@/lib/format";
import { useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";

export function LeadCreateDialog({ autoOpen, contactId, onClose }: { autoOpen?: boolean; contactId?: string; onClose?: () => void }) {
    const { path, orgId, href, org, can } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const sources = useLeadSources();
    const [opened, setOpen] = useState(false);
    const open = opened || Boolean(autoOpen);
    const [mode, setMode] = useState<"existing" | "new">(contactId ? "existing" : "new");
    // undefined = not chosen yet, so the ?contact_id= preset applies; null = cleared.
    const [chosen, setContact] = useState<PickedContact | null | undefined>(undefined);
    const [formError, setFormError] = useState<string>();
    const preset = useContactById(contactId);
    const [idemKey, setIdemKey] = useState(() => idempotencyKey());
    const contact = chosen !== undefined ? chosen : preset.data ? { id: preset.data.id, display_name: preset.data.display_name } : null;

    const form = useForm({
        defaultValues: {
            title: "", first_name: "", last_name: "", phone: "", email: "", source_id: "", budget: "", priority: "normal", purchase_timeframe: "",
            product_interest: "", requirements: "", owner_membership_id: org.membership_id, next_follow_up_at: "",
        },
    });
    const err = form.formState.errors;

    const save = form.handleSubmit(async (v) => {
        setFormError(undefined);
        const budget = v.budget ? toMinor(v.budget, org.currency) : null;
        if (v.budget && budget === null) return form.setError("budget", { message: "Enter an amount like 250000 or 2,500.50." });
        if (mode === "existing" && !contact) return setFormError("Choose a contact, or switch to a new contact.");
        if (mode === "new" && !v.first_name && !v.last_name && !v.phone && !v.email) return setFormError("Enter at least the contact's name or phone number.");
        try {
            const res = await unwrap(api.POST("/v1/organizations/{organization_id}/leads", {
                params: { path },
                headers: { "Idempotency-Key": idemKey },
                body: {
                    title: v.title.trim(),
                    contact_id: mode === "existing" ? contact!.id : undefined,
                    contact: mode === "new" ? { first_name: v.first_name || undefined, last_name: v.last_name || undefined, phones: v.phone ? [v.phone] : undefined, emails: v.email ? [v.email] : undefined } : undefined,
                    source_id: v.source_id || undefined,
                    budget_minor: budget ?? undefined,
                    currency: org.currency,
                    priority: v.priority,
                    purchase_timeframe: v.purchase_timeframe || undefined,
                    product_interest: v.product_interest || undefined,
                    requirements: v.requirements || undefined,
                    owner_membership_id: v.owner_membership_id && v.owner_membership_id !== AUTO_ASSIGN ? v.owner_membership_id : undefined,
                    unassigned: !v.owner_membership_id || undefined,
                    auto_assign: v.owner_membership_id === AUTO_ASSIGN || undefined,
                    next_follow_up_at: fromLocalInput(v.next_follow_up_at, org.timezone),
                },
            }));
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "leads"] });
            close();
            router.push(href(`/leads/${res.lead.id}`));
        } catch (e) {
            if (shouldRotateKey(e)) setIdemKey(idempotencyKey());
            if (e instanceof ApiError && e.status === 409) {
                setFormError(`${e.message} ${e.fieldErrors.map((f) => f.message).join("; ")}`);
                setMode("existing");
                return;
            }
            applyApiError(e, form.setError, ["title", "source_id", "priority", "purchase_timeframe", "product_interest", "requirements", "owner_membership_id", "next_follow_up_at"]);
        }
    });

    const close = () => {
        setOpen(false);
        form.reset();
        setFormError(undefined);
        setIdemKey(idempotencyKey());
        onClose?.();
    };

    return (
        <Dialog open={open} onOpenChange={(o) => (o ? setOpen(true) : close())}>
            <DialogTrigger asChild><Button variant="blue"><Plus /> New lead</Button></DialogTrigger>
            <DialogContent title="New lead" description="If the phone or email belongs to an existing contact, the lead is linked to them instead of creating a duplicate." wide>
                <form onSubmit={save} noValidate className="grid gap-4 sm:grid-cols-2">
                    <div className="sm:col-span-2 empty:hidden"><FormError message={formError} /></div>
                    <Field label="What are they interested in?" required error={err.title?.message} className="sm:col-span-2">
                        {(p) => <Input {...p} placeholder="e.g. 3-bedroom apartment in Kilimani" {...form.register("title", { required: "Give the lead a short title.", maxLength: 200 })} />}
                    </Field>
                    <fieldset className="space-y-3 sm:col-span-2">
                        <legend className="text-sm font-medium">Contact</legend>
                        <div className="flex gap-4 text-sm">
                            <label className="flex items-center gap-2"><input type="radio" checked={mode === "new"} onChange={() => setMode("new")} /> New contact</label>
                            <label className="flex items-center gap-2"><input type="radio" checked={mode === "existing"} onChange={() => setMode("existing")} /> Existing contact</label>
                        </div>
                        {mode === "existing" ? (
                            <ContactPicker value={contact} onChange={setContact} />
                        ) : (
                            <div className="grid gap-3 sm:grid-cols-2">
                                <Input aria-label="First name" placeholder="First name" {...form.register("first_name")} />
                                <Input aria-label="Last name" placeholder="Last name" {...form.register("last_name")} />
                                <Input aria-label="Phone or WhatsApp" placeholder="Phone, e.g. 0712 345 678" type="tel" {...form.register("phone")} />
                                <Input aria-label="Email" placeholder="Email" type="email" {...form.register("email")} />
                            </div>
                        )}
                    </fieldset>
                    <Field label="Source">
                        {(p) => <Select {...p} {...form.register("source_id")}><option value="">Not set</option>{sources.data?.filter((s) => s.active).map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}</Select>}
                    </Field>
                    <Field label={`Budget (${org.currency})`} error={err.budget?.message}>{(p) => <Input {...p} inputMode="decimal" placeholder="e.g. 250,000" {...form.register("budget")} />}</Field>
                    <Field label="Priority">{(p) => <EnumSelect {...p} values={PRIORITIES} {...form.register("priority")} />}</Field>
                    <Field label="When do they want to buy?">{(p) => <EnumSelect {...p} values={TIMEFRAMES} emptyLabel="Not known yet" {...form.register("purchase_timeframe")} />}</Field>
                    <Field label="Owner" hint={can("lead.assign") ? "Or let your assignment rules choose and start the reply timer." : "Leave unassigned to triage later."}>{(p) => <OwnerSelect {...p} allowAuto={can("lead.assign")} {...form.register("owner_membership_id")} />}</Field>
                    <Field label="Next follow-up">{(p) => <Input {...p} type="datetime-local" {...form.register("next_follow_up_at")} />}</Field>
                    <Field label="Requirements" className="sm:col-span-2">{(p) => <Textarea {...p} placeholder="Location, size, features, timelines…" {...form.register("requirements")} />}</Field>
                    <div className="flex justify-end gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={close}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={form.formState.isSubmitting}>{form.formState.isSubmitting ? "Saving…" : "Create lead"}</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
