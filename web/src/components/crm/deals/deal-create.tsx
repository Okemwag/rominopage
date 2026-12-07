"use client";

import { ContactPicker, type PickedContact } from "@/components/crm/contact-picker";
import { OwnerSelect } from "@/components/crm/pickers";
import { applyApiError, Field, FormError } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { api, idempotencyKey, shouldRotateKey, unwrap } from "@/lib/api/client";
import { toMinor } from "@/lib/format";
import { useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";
import { useForm } from "react-hook-form";

export function DealCreateDialog({ pipelineId }: { pipelineId: string }) {
    const { path, orgId, org } = useOrg();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const [contact, setContact] = useState<PickedContact | null>(null);
    const [formError, setFormError] = useState<string>();
    const [idemKey, setIdemKey] = useState(() => idempotencyKey());
    const form = useForm({ defaultValues: { title: "", value: "", expected_close_date: "", owner_membership_id: org.membership_id } });
    const err = form.formState.errors;
    const save = form.handleSubmit(async (v) => {
        setFormError(undefined);
        if (!contact) return setFormError("Choose the contact this deal is with.");
        const minor = v.value ? toMinor(v.value, org.currency) : "0";
        if (minor === null) return form.setError("value", { message: "Enter an amount like 250000." });
        try {
            await unwrap(api.POST("/v1/organizations/{organization_id}/deals", {
                params: { path },
                headers: { "Idempotency-Key": idemKey },
                body: { title: v.title.trim(), contact_id: contact.id, pipeline_id: pipelineId, value_minor: minor, currency: org.currency, expected_close_date: v.expected_close_date || undefined, owner_membership_id: v.owner_membership_id || undefined },
            }));
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "deals"] });
            setOpen(false);
            form.reset();
            setContact(null);
            setIdemKey(idempotencyKey());
        } catch (e) {
            if (shouldRotateKey(e)) setIdemKey(idempotencyKey());
            applyApiError(e, form.setError, ["title", "value_minor", "expected_close_date", "owner_membership_id"]);
        }
    });
    return (
        <Dialog open={open} onOpenChange={(o) => { setOpen(o); if (!o) setIdemKey(idempotencyKey()); }}>
            <DialogTrigger asChild><Button variant="blue"><Plus /> New deal</Button></DialogTrigger>
            <DialogContent title="New deal" description="Starts in the first stage of this pipeline.">
                <form onSubmit={save} noValidate className="space-y-4">
                    <FormError message={formError} />
                    <Field label="Deal title" required error={err.title?.message}>{(p) => <Input {...p} {...form.register("title", { required: "Enter a deal title." })} />}</Field>
                    <Field label="Contact" required>{(p) => <ContactPicker id={p.id} value={contact} onChange={setContact} />}</Field>
                    <Field label={`Value (${org.currency})`} error={err.value?.message}>{(p) => <Input {...p} inputMode="decimal" placeholder="e.g. 1,200,000" {...form.register("value")} />}</Field>
                    <Field label="Expected close date">{(p) => <Input {...p} type="date" {...form.register("expected_close_date")} />}</Field>
                    <Field label="Owner">{(p) => <OwnerSelect {...p} {...form.register("owner_membership_id")} />}</Field>
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={form.formState.isSubmitting}>Create deal</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
