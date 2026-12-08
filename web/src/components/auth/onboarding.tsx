"use client";

import { AuthCard } from "@/components/auth/auth-card";
import { applyApiError, Field, FormError } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input, Select } from "@/components/ui/input";
import { CURRENCIES, INDUSTRIES } from "@/constants/crm";
import { api, idempotencyKey, shouldRotateKey, unwrap } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { cn } from "@/lib";
import { useLastOrganization } from "@/stores/ui-store";
import { zodResolver } from "@hookform/resolvers/zod";
import { Building2, Check, Facebook, FileText, MessageCircle, PenLine, Plus, Timer, Trash2, UserPlus, type LucideIcon } from "lucide-react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

const schema = z.object({
    name: z.string().trim().min(2, "Enter your business name.").max(200),
    industry: z.string().min(1, "Choose the closest industry."),
    currency: z.string().length(3),
});

type Created = { id: string; slug: string; name: string; membershipId?: string };

const STEPS: { title: string; icon: LucideIcon }[] = [
    { title: "Business", icon: Building2 },
    { title: "Team", icon: UserPlus },
    { title: "Leads", icon: Timer },
];

/**
 * Three short steps: the business (creates the workspace with an industry
 * pipeline), the team, and where leads come from plus how fast to answer.
 * Steps 2 and 3 can be skipped; everything is editable later in Settings.
 */
export function Onboarding() {
    const router = useRouter();
    const params = useSearchParams();
    // Progress lives in the URL (?org=<slug>&step=n), so a refresh resumes
    // instead of creating a second workspace.
    const slug = params.get("org");
    const step = slug ? Math.min(Math.max(Number(params.get("step")) || 1, 1), 2) : 0;
    const orgs = useQuery({
        queryKey: ["me", "organizations"],
        // Same key and shape as the workspace shell's query, which shares the cache.
        queryFn: () => unwrap(api.GET("/v1/me/organizations")),
        enabled: Boolean(slug),
    });
    const found = orgs.data?.find((o) => o.slug === slug);
    const org: Created | undefined = found && { id: found.id, slug: found.slug, name: found.name, membershipId: found.membership_id };
    const go = (s: string, n: number) => router.replace(`/onboarding?org=${encodeURIComponent(s)}&step=${n}`);
    const heading = useRef<HTMLDivElement>(null);
    // Announce the new step to screen readers by moving focus to it.
    useEffect(() => { if (step > 0) heading.current?.querySelector<HTMLElement>("h1, h2")?.focus(); }, [step, org?.id]);
    return (
        <div data-wide className="space-y-8">
            <Progress step={step} />
            <div ref={heading} className="[&_h1]:outline-none [&_h2]:outline-none">
                {step === 0 && <BusinessStep onDone={(o) => go(o.slug, 1)} />}
                {step > 0 && orgs.isPending && <div role="status" aria-label="Loading your workspace" className="h-64 animate-pulse rounded-2xl bg-muted" />}
                {step > 0 && orgs.isSuccess && !org && <FormError message="We couldn't find that workspace. Open the app again to pick one." />}
                {step === 1 && org && <TeamStep org={org} onDone={() => go(org.slug, 2)} />}
                {step === 2 && org && <LeadsStep org={org} />}
            </div>
        </div>
    );
}

function Progress({ step }: { step: number }) {
    return (
        <ol className="flex items-center justify-center gap-2 sm:gap-4" aria-label="Setup steps">
            {STEPS.map((s, i) => {
                const done = i < step;
                const current = i === step;
                return (
                    <li key={s.title} className="flex items-center gap-2 sm:gap-4" aria-current={current ? "step" : undefined}>
                        <span className="flex items-center gap-2.5">
                            <span className={cn("flex size-11 items-center justify-center rounded-2xl border transition-colors",
                                done ? "border-success/50 bg-success/15 text-success" : current ? "border-brand bg-brand/15 text-brand" : "border-border text-muted-foreground")}>
                                {done ? <Check className="size-5" aria-hidden="true" /> : <s.icon className="size-5" aria-hidden="true" />}
                            </span>
                            <span className={cn("sr-only text-sm sm:not-sr-only", current ? "font-medium" : "text-muted-foreground")}>
                                {s.title}<span className="sr-only">{done ? " (done)" : current ? " (current step)" : ""}</span>
                            </span>
                        </span>
                        {i < STEPS.length - 1 && <span aria-hidden="true" className={cn("h-px w-6 sm:w-10", done ? "bg-success/60" : "bg-border")} />}
                    </li>
                );
            })}
        </ol>
    );
}

function BusinessStep({ onDone }: { onDone: (org: Created) => void }) {
    const remember = useLastOrganization((s) => s.setLast);
    const queryClient = useQueryClient();
    const form = useForm<z.infer<typeof schema>>({ resolver: zodResolver(schema), defaultValues: { name: "", industry: "", currency: "KES" } });
    const { errors, isSubmitting } = form.formState;
    const onSubmit = form.handleSubmit(async (values) => {
        try {
            const org = await unwrap(api.POST("/v1/organizations", { body: { ...values, country_code: "KE", timezone: "Africa/Nairobi" } }));
            remember(org.slug);
            await queryClient.invalidateQueries({ queryKey: ["me", "organizations"] });
            onDone({ id: org.id, slug: org.slug, name: org.name });
        } catch (error) {
            applyApiError(error, form.setError, ["name", "industry", "currency"]);
        }
    });
    return (
        <AuthCard title="Tell us about your business" description="We'll prepare a sales pipeline and qualification questions for your industry. You can change them later.">
            <form onSubmit={onSubmit} noValidate className="space-y-5">
                <Field label="Business name" error={errors.name?.message}>
                    {(p) => <Input {...p} className="h-11" autoComplete="organization" placeholder="e.g. Kilimani Realty" {...form.register("name")} />}
                </Field>
                <Field label="Industry" error={errors.industry?.message}>
                    {(p) => (
                        <Select {...p} className="h-11" {...form.register("industry")}>
                            <option value="" disabled>Choose an industry</option>
                            {INDUSTRIES.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                        </Select>
                    )}
                </Field>
                <Field label="Main currency" error={errors.currency?.message}>
                    {(p) => <Select {...p} className="h-11" {...form.register("currency")}>{CURRENCIES.map((c) => <option key={c} value={c}>{c}</option>)}</Select>}
                </Field>
                <Button type="submit" variant="blue" className="h-12 w-full text-base" disabled={isSubmitting}>{isSubmitting ? "Setting up…" : "Create workspace"}</Button>
            </form>
        </AuthCard>
    );
}

const INVITE_ROLES = [
    { key: "agent", label: "Sales rep" },
    { key: "manager", label: "Sales manager" },
    { key: "admin", label: "Admin" },
    { key: "marketing", label: "Marketing" },
];

function TeamStep({ org, onDone }: { org: Created; onDone: () => void }) {
    const [rows, setRows] = useState([{ email: "", role: "agent" }, { email: "", role: "agent" }]);
    const [errors, setErrors] = useState<Record<number, string>>({});
    const [sending, setSending] = useState(false);
    const filled = rows.filter((r) => r.email.trim());
    const send = async () => {
        setSending(true);
        const failed: Record<number, string> = {};
        await Promise.all(rows.map(async (r, i) => {
            if (!r.email.trim()) return;
            try {
                await unwrap(api.POST("/v1/organizations/{organization_id}/invitations", { params: { path: { organization_id: org.id } }, body: { email: r.email.trim(), role_key: r.role } }));
            } catch (e) {
                failed[i] = errorMessage(e);
            }
        }));
        setSending(false);
        if (Object.keys(failed).length) {
            // Keep only the rows that failed so they can be fixed and re-sent.
            setRows(rows.filter((_, i) => failed[i]));
            setErrors(Object.fromEntries(Object.values(failed).map((m, j) => [j, m])));
            return;
        }
        onDone();
    };
    return (
        <AuthCard title="Invite your team" description={`Add the people who will answer leads at ${org.name}. They'll get an email to join.`}>
            <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void send(); }} noValidate>
                <ul className="space-y-3">
                    {rows.map((r, i) => (
                        <li key={i} className="space-y-1">
                            <div className="flex gap-2">
                                <Input className="h-11 min-w-0 flex-1" type="email" autoComplete="off" placeholder="name@business.co.ke" aria-label={`Email ${i + 1}`}
                                    aria-invalid={errors[i] ? true : undefined} value={r.email} onChange={(e) => setRows(rows.map((x, j) => j === i ? { ...x, email: e.target.value } : x))} />
                                <Select className="h-11 w-36" aria-label={`Role for invitee ${i + 1}`} value={r.role} onChange={(e) => setRows(rows.map((x, j) => j === i ? { ...x, role: e.target.value } : x))}>
                                    {INVITE_ROLES.map((role) => <option key={role.key} value={role.key}>{role.label}</option>)}
                                </Select>
                                {rows.length > 1 && <Button type="button" variant="ghost" size="icon" className="size-11" aria-label={`Remove invitee ${i + 1}`} onClick={() => setRows(rows.filter((_, j) => j !== i))}><Trash2 /></Button>}
                            </div>
                            {errors[i] && <p className="text-sm text-danger">{errors[i]}</p>}
                        </li>
                    ))}
                </ul>
                {rows.length < 10 && <Button type="button" variant="ghost" size="sm" onClick={() => setRows([...rows, { email: "", role: "agent" }])}><Plus /> Add another</Button>}
                <div className="flex flex-col-reverse gap-2 pt-2 sm:flex-row sm:justify-between">
                    <Button type="button" variant="ghost" className="h-12" onClick={onDone}>Skip for now</Button>
                    <Button type="submit" variant="blue" className="h-12 px-6 text-base" disabled={sending || filled.length === 0}>
                        {sending ? "Sending…" : filled.length > 1 ? `Send ${filled.length} invitations` : "Send invitation"}
                    </Button>
                </div>
            </form>
        </AuthCard>
    );
}

const SOURCES: { key: string; label: string; body: string; icon: LucideIcon; soon?: boolean }[] = [
    { key: "facebook", label: "Facebook and Instagram ads", body: "Lead forms on your ads", icon: Facebook },
    { key: "website", label: "My website", body: "We'll make you a contact form", icon: FileText },
    { key: "whatsapp", label: "WhatsApp", body: "Coming in the next release", icon: MessageCircle, soon: true },
    { key: "manual", label: "Calls and walk-ins", body: "You'll add them by hand", icon: PenLine },
];

const REPLY_TIMES = [5, 15, 30, 60];

function LeadsStep({ org }: { org: Created }) {
    const router = useRouter();
    const [sources, setSources] = useState<string[]>(["facebook", "website"]);
    const [reply, setReply] = useState("15");
    const [error, setError] = useState<string>();
    const [saving, setSaving] = useState(false);
    const path = { organization_id: org.id };
    // One key per logical create, kept across retries, and the results of
    // steps that already succeeded: "Finish" can be pressed again safely.
    const keys = useRef({ rule: idempotencyKey(), form: idempotencyKey() });
    const doneRef = useRef<{ rule?: boolean; formId?: string }>({});
    const finish = async () => {
        setError(undefined);
        setSaving(true);
        try {
            if (reply && org.membershipId && !doneRef.current.rule) {
                // New leads go to the owner for now, with a reply timer; add the team to the rule once they join.
                await unwrap(api.POST("/v1/organizations/{organization_id}/assignment-rules", { params: { path }, headers: { "Idempotency-Key": keys.current.rule }, body: {
                    name: "All new leads", strategy: "round_robin", members: [{ membership_id: org.membershipId }], sla_minutes: Number(reply), sla_action: "notify",
                } }));
                doneRef.current.rule = true;
            }
            let next = `/${org.slug}/dashboard`;
            if (sources.includes("website") && !doneRef.current.formId) {
                const form = await unwrap(api.POST("/v1/organizations/{organization_id}/web-forms", { params: { path }, headers: { "Idempotency-Key": keys.current.form }, body: {
                    name: "Website enquiry", title: `Talk to ${org.name}`, description: "Leave your details and we'll get back to you shortly.", submit_label: "Send",
                    fields: [
                        { key: "name", label: "Your name", type: "text", required: true, maps_to: "full_name" },
                        { key: "phone", label: "Phone (WhatsApp)", type: "phone", required: true, maps_to: "phone" },
                        { key: "email", label: "Email", type: "email", required: false, maps_to: "email" },
                        { key: "message", label: "How can we help?", type: "textarea", required: false, maps_to: "message" },
                    ],
                } }));
                doneRef.current.formId = form.id;
            }
            if (doneRef.current.formId) next = `/${org.slug}/settings/web-forms/${doneRef.current.formId}`;
            if (sources.includes("facebook")) next = `/${org.slug}/settings/integrations`;
            router.replace(next);
        } catch (e) {
            // A corrected retry needs fresh keys; a network failure reuses them.
            if (shouldRotateKey(e)) keys.current = { rule: idempotencyKey(), form: idempotencyKey() };
            setError(errorMessage(e));
            setSaving(false);
        }
    };
    return (
        <AuthCard title="Where do your leads come from?" description="Pick all that apply. We'll set them up so every lead lands here and gets a fast reply.">
            <div className="space-y-6">
                <FormError message={error} />
                <fieldset>
                    <legend className="sr-only">Lead sources</legend>
                    <div className="grid gap-3 sm:grid-cols-2">
                        {SOURCES.map((s) => {
                            const on = sources.includes(s.key);
                            return (
                                <label key={s.key} className={cn("flex cursor-pointer items-start gap-3 rounded-2xl border p-4 transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-brand",
                                    on ? "border-brand bg-brand/10" : "border-border hover:border-brand/40", s.soon && "cursor-default opacity-60")}>
                                    <input type="checkbox" className="sr-only" checked={on} disabled={s.soon}
                                        onChange={() => setSources(on ? sources.filter((x) => x !== s.key) : [...sources, s.key])} />
                                    <span className={cn("flex size-12 shrink-0 items-center justify-center rounded-xl", on ? "bg-brand/20 text-brand" : "bg-muted text-muted-foreground")} aria-hidden="true">
                                        <s.icon className="size-6" />
                                    </span>
                                    <span className="min-w-0 flex-1">
                                        <span className="block text-sm font-medium">{s.label}</span>
                                        <span className="block text-xs text-muted-foreground">{s.body}</span>
                                    </span>
                                    {on && <Check className="size-5 shrink-0 text-brand" aria-hidden="true" />}
                                </label>
                            );
                        })}
                    </div>
                </fieldset>
                <fieldset>
                    <legend className="mb-1 text-sm font-medium">How fast should new leads get a reply?</legend>
                    <p className="mb-3 text-xs text-muted-foreground">Leads answered within minutes convert far more often. We’ll alert you when one is waiting too long.</p>
                    <div className="grid grid-cols-5 gap-2">
                        {[...REPLY_TIMES.map(String), ""].map((m) => (
                            <label key={m || "none"} className={cn("flex h-12 cursor-pointer items-center justify-center rounded-xl border text-sm has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-brand",
                                reply === m ? "border-brand bg-brand/10 font-medium" : "border-border text-muted-foreground hover:border-brand/40")}>
                                <input type="radio" name="reply" className="sr-only" value={m} checked={reply === m} onChange={() => setReply(m)} />
                                {m ? (Number(m) < 60 ? `${m} min` : "1 hour") : "No timer"}
                            </label>
                        ))}
                    </div>
                </fieldset>
                <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-between">
                    <Button type="button" variant="ghost" className="h-12" disabled={saving} onClick={() => router.replace(`/${org.slug}/dashboard`)}>Skip to dashboard</Button>
                    <Button type="button" variant="blue" className="h-12 px-6 text-base" disabled={saving} onClick={() => void finish()}>{saving ? "Setting up…" : "Finish setup"}</Button>
                </div>
            </div>
        </AuthCard>
    );
}
