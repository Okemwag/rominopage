"use client";

import { OwnerSelect } from "@/components/crm/pickers";
import { applyApiError, Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { api, idempotencyKey, shouldRotateKey, unwrap, type Schemas } from "@/lib/api/client";
import { ApiError } from "@/lib/api/errors";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

const schema = z
    .object({
        first_name: z.string().trim().max(100),
        last_name: z.string().trim().max(100),
        phone: z.string().trim().max(32),
        email: z.union([z.literal(""), z.string().trim().email("Enter a valid email address.")]),
        job_title: z.string().trim().max(150),
        owner_membership_id: z.string(),
    })
    .refine((v) => v.first_name || v.last_name, { path: ["first_name"], message: "Enter a name." });

type Values = z.infer<typeof schema>;

export function ContactCreateDialog() {
    const { path, href, orgId, org } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const [matches, setMatches] = useState<Schemas["ContactMatch"][] | null>(null);
    const [idemKey, setIdemKey] = useState(() => idempotencyKey());
    const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { first_name: "", last_name: "", phone: "", email: "", job_title: "", owner_membership_id: org.membership_id } });
    const { errors, isSubmitting } = form.formState;

    const submit = (allowDuplicate: boolean) =>
        form.handleSubmit(async (v) => {
            const body = {
                first_name: v.first_name || undefined,
                last_name: v.last_name || undefined,
                phones: v.phone ? [v.phone] : undefined,
                emails: v.email ? [v.email] : undefined,
                job_title: v.job_title || undefined,
                owner_membership_id: v.owner_membership_id || undefined,
                allow_duplicate: allowDuplicate || undefined,
            };
            try {
                const contact = await unwrap(api.POST("/v1/organizations/{organization_id}/contacts", { params: { path }, body, headers: { "Idempotency-Key": idemKey } }));
                await queryClient.invalidateQueries({ queryKey: ["org", orgId, "contacts"] });
                setOpen(false);
                router.push(href(`/contacts/${contact.id}`));
            } catch (error) {
                if (error instanceof ApiError && error.status === 409) {
                    setIdemKey(idempotencyKey()); // the next attempt is a different request
                    const found = await unwrap(api.POST("/v1/organizations/{organization_id}/contacts/match", { params: { path }, body: { phones: body.phones, emails: body.emails } })).catch(() => []);
                    setMatches(found);
                    return;
                }
                if (shouldRotateKey(error)) setIdemKey(idempotencyKey());
                applyApiError(error, form.setError, ["first_name", "last_name", "job_title", "owner_membership_id"]);
            }
        });

    return (
        <Dialog
            open={open}
            onOpenChange={(o) => {
                setOpen(o);
                if (!o) {
                    form.reset();
                    setMatches(null);
                    setIdemKey(idempotencyKey());
                }
            }}
        >
            <DialogTrigger asChild>
                <Button variant="blue"><Plus /> New contact</Button>
            </DialogTrigger>
            <DialogContent title="New contact" description="Phone numbers are stored in international format (+254…). We check for duplicates before saving.">
                {matches ? (
                    <div className="space-y-4">
                        <div role="alert" className="rounded-md border border-warning/40 bg-warning/10 p-3 text-sm">
                            <p className="font-medium">This contact may already exist.</p>
                            <ul className="mt-2 space-y-1">
                                {matches.map((m) => (
                                    <li key={m.contact_id + m.value}>
                                        <Link className="underline underline-offset-4" href={href(`/contacts/${m.contact_id}`)} onClick={() => setOpen(false)}>{m.display_name}</Link>{" "}
                                        <span className="text-muted-foreground">uses {m.value}</span>
                                    </li>
                                ))}
                            </ul>
                        </div>
                        <div className="flex justify-end gap-2">
                            <Button variant="outline" onClick={() => setMatches(null)}>Back</Button>
                            <Button variant="blue" disabled={isSubmitting} onClick={submit(true)}>Create anyway</Button>
                        </div>
                    </div>
                ) : (
                    <form onSubmit={submit(false)} noValidate className="grid gap-4 sm:grid-cols-2">
                        <Field label="First name" error={errors.first_name?.message}>{(p) => <Input {...p} autoComplete="off" {...form.register("first_name")} />}</Field>
                        <Field label="Last name" error={errors.last_name?.message}>{(p) => <Input {...p} autoComplete="off" {...form.register("last_name")} />}</Field>
                        <Field label="Phone or WhatsApp" hint="e.g. 0712 345 678" error={errors.phone?.message}>{(p) => <Input {...p} type="tel" inputMode="tel" {...form.register("phone")} />}</Field>
                        <Field label="Email" error={errors.email?.message}>{(p) => <Input {...p} type="email" {...form.register("email")} />}</Field>
                        <Field label="Job title" error={errors.job_title?.message}>{(p) => <Input {...p} {...form.register("job_title")} />}</Field>
                        <Field label="Owner" error={errors.owner_membership_id?.message}>{(p) => <OwnerSelect {...p} {...form.register("owner_membership_id")} />}</Field>
                        <div className="flex justify-end gap-2 sm:col-span-2">
                            <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                            <Button type="submit" variant="blue" disabled={isSubmitting}>{isSubmitting ? "Saving…" : "Save contact"}</Button>
                        </div>
                    </form>
                )}
            </DialogContent>
        </Dialog>
    );
}
