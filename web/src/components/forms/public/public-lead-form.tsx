"use client";

import { Button } from "@/components/ui/button";
import { Input, Label, Select, Textarea } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/card";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { cn } from "@/lib";
import { WORKSPACE_A11Y } from "@/lib/a11y";
import { useQuery } from "@tanstack/react-query";
import { CircleCheck, FileX } from "lucide-react";
import { useRef, useState } from "react";

const UTM_KEYS = ["utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content", "gclid", "fbclid"];

/** The embedding page's address, passed in by the embed snippet (?page=…). */
function parentPage(): string {
    try {
        const raw = new URLSearchParams(window.location.search).get("page");
        const u = raw ? new URL(raw) : null;
        return u && (u.protocol === "https:" || u.protocol === "http:") ? u.toString() : "";
    } catch {
        return "";
    }
}

/** Attribution the visitor's browser knows: the page they were on and campaign tags. */
export function context(embedded: boolean) {
    // Inside an iframe the interesting page is the parent. Browsers cut the
    // referrer to the bare origin, so the embed snippet passes the full
    // address as ?page=; the referrer is the fallback.
    const parent = embedded ? parentPage() || document.referrer : "";
    const pageURL = embedded && parent ? parent : window.location.href;
    const utm: Record<string, string> = {};
    let parentSearch = "";
    try { parentSearch = parent ? new URL(parent).search : ""; } catch { /* not a URL */ }
    for (const source of [window.location.search, parentSearch]) {
        const params = new URLSearchParams(source);
        for (const k of UTM_KEYS) {
            const v = params.get(k);
            if (v && !utm[k]) utm[k] = v.slice(0, 200);
        }
    }
    return { page_url: pageURL.slice(0, 1000), referrer: embedded ? "" : document.referrer.slice(0, 1000), utm };
}

export function PublicLeadForm({ formKey, embedded }: { formKey: string; embedded: boolean }) {
    const form = useQuery({
        queryKey: ["public-form", formKey],
        queryFn: () => unwrap(api.GET("/v1/public/forms/{key}", { params: { path: { key: formKey } } })),
        retry: (count, e) => !(e instanceof ApiError && e.status === 404) && count < 2,
    });
    return (
        <div className={cn("flex min-h-dvh justify-center", embedded ? "p-0" : "px-4 py-10 md:py-16", WORKSPACE_A11Y)}>
            <main id="main" className={cn("w-full", embedded ? "" : "max-w-xl")}>
                {form.isPending ? (
                    <div role="status" aria-label="Loading form" className="space-y-4 rounded-2xl border border-border bg-card p-6"><Skeleton className="h-8 w-2/3" /><Skeleton className="h-10 w-full" /><Skeleton className="h-10 w-full" /><Skeleton className="h-24 w-full" /></div>
                ) : form.isError ? (
                    <div className="rounded-2xl border border-border bg-card p-8 text-center">
                        <FileX className="mx-auto size-10 text-muted-foreground" aria-hidden="true" />
                        <h1 className="mt-4 text-lg font-semibold">This form isn’t available</h1>
                        <p className="mt-1 text-sm text-muted-foreground">{form.error instanceof ApiError && form.error.status === 404 ? "It may have been closed. Please contact the business directly." : errorMessage(form.error)}</p>
                    </div>
                ) : <LeadForm formKey={formKey} form={form.data} embedded={embedded} />}
                {!embedded && <p className="mt-6 text-center text-xs text-muted-foreground">Powered by SalesFlow</p>}
            </main>
        </div>
    );
}

function LeadForm({ formKey, form, embedded }: { formKey: string; form: Schemas["PublicForm"]; embedded: boolean }) {
    const [values, setValues] = useState<Record<string, string>>({});
    const [consent, setConsent] = useState(false);
    const [errors, setErrors] = useState<Record<string, string>>({});
    const [formError, setFormError] = useState<string>();
    const [done, setDone] = useState<string>();
    const [sending, setSending] = useState(false);
    // One ID per filled-in form, so a retry after a network error isn't counted twice.
    const submissionId = useRef<string>(undefined);
    const startedAt = useRef<number>(undefined); // performance.now() at first focus
    const honeypot = useRef<HTMLInputElement>(null);

    const touch = () => { startedAt.current ??= performance.now(); };
    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setErrors({});
        setFormError(undefined);
        const missing: Record<string, string> = {};
        for (const f of form.fields) if (f.required && !values[f.key]?.trim()) missing[f.key] = `Fill in ${f.label}.`;
        if (form.consent_text && !consent) missing.consent = "Tick the box to agree before sending.";
        if (Object.keys(missing).length) {
            setErrors(missing);
            document.getElementById(`field-${Object.keys(missing)[0]}`)?.focus();
            return;
        }
        submissionId.current ??= crypto.randomUUID();
        setSending(true);
        try {
            const res = await unwrap(api.POST("/v1/public/forms/{key}/submissions", {
                params: { path: { key: formKey } },
                body: { fields: values, consent, submission_id: submissionId.current, fill_ms: startedAt.current === undefined ? 0 : Math.round(performance.now() - startedAt.current), website: honeypot.current?.value ?? "", ...context(embedded) },
            }));
            if (res.redirect_url) {
                (embedded && window.top ? window.top : window).location.href = res.redirect_url;
                return;
            }
            setDone(res.message);
        } catch (err) {
            if (err instanceof ApiError && err.fieldErrors.length) {
                // Field errors show under their field; anything else (a form-level
                // "fields" error) goes in the banner so the click isn't silent.
                const known = new Set([...form.fields.map((f) => f.key), "consent"]);
                const onFields = err.fieldErrors.filter((f) => known.has(f.field));
                const other = err.fieldErrors.filter((f) => !known.has(f.field));
                setErrors(Object.fromEntries(onFields.map((f) => [f.field, f.message])));
                if (other.length || !onFields.length) setFormError(other[0]?.message ?? errorMessage(err));
            } else {
                setFormError(errorMessage(err));
            }
        } finally {
            setSending(false);
        }
    };

    if (done) {
        return (
            <div role="status" className="rounded-2xl border border-border bg-card p-8 text-center">
                <CircleCheck className="mx-auto size-12 text-success" aria-hidden="true" />
                <h1 className="mt-4 text-xl font-semibold">Sent</h1>
                <p className="mt-2 text-muted-foreground">{done}</p>
            </div>
        );
    }

    return (
        <form onSubmit={submit} onFocus={touch} noValidate className="space-y-5 rounded-2xl border border-border bg-card p-6 md:p-8">
            <div>
                {form.business_name && <p className="text-sm font-medium text-muted-foreground">{form.business_name}</p>}
                <h1 className="text-2xl font-semibold">{form.title}</h1>
                {form.description && <p className="mt-2 whitespace-pre-line text-muted-foreground">{form.description}</p>}
            </div>
            {formError && <p role="alert" className="rounded-lg border border-danger/40 bg-danger/10 p-3 text-sm">{formError}</p>}
            {form.fields.map((f) => {
                const id = `field-${f.key}`;
                const err = errors[f.key];
                const common = {
                    id, name: f.key, required: f.required, placeholder: f.placeholder, value: values[f.key] ?? "",
                    "aria-invalid": err ? true : undefined, "aria-describedby": err ? `${id}-error` : undefined,
                    onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>) => setValues({ ...values, [f.key]: e.target.value }),
                };
                return (
                    <div key={f.key} className="space-y-2">
                        <Label htmlFor={id}>{f.label}{f.required && <span className="text-danger" aria-hidden="true"> *</span>}</Label>
                        {f.type === "textarea" ? <Textarea {...common} rows={4} maxLength={2000} />
                            : f.type === "select" ? (
                                <Select {...common}>
                                    <option value="">Choose…</option>
                                    {f.options?.map((o) => <option key={o} value={o}>{o}</option>)}
                                </Select>
                            ) : <Input {...common} className="h-11" maxLength={2000} type={f.type === "email" ? "email" : f.type === "phone" ? "tel" : "text"}
                                autoComplete={f.type === "email" ? "email" : f.type === "phone" ? "tel" : undefined} inputMode={f.type === "phone" ? "tel" : undefined} />}
                        {err && <p id={`${id}-error`} className="text-sm text-danger">{err}</p>}
                    </div>
                );
            })}
            {/* Honeypot: hidden from people and assistive tech; bots fill it in. */}
            <div aria-hidden="true" className="absolute -left-[9999px] h-0 w-0 overflow-hidden">
                <label>Website<input ref={honeypot} type="text" name="website" tabIndex={-1} autoComplete="off" /></label>
            </div>
            {form.consent_text && (
                <div className="space-y-1">
                    <label className="flex items-start gap-3 text-sm">
                        <input id="field-consent" type="checkbox" className="mt-0.5 size-5 shrink-0 accent-[hsl(var(--brand))]" checked={consent} onChange={(e) => setConsent(e.target.checked)}
                            aria-invalid={errors.consent ? true : undefined} aria-describedby={errors.consent ? "consent-error" : undefined} />
                        <span>{form.consent_text}</span>
                    </label>
                    {errors.consent && <p id="consent-error" className="text-sm text-danger">{errors.consent}</p>}
                </div>
            )}
            <Button type="submit" variant="blue" className="h-12 w-full text-base" disabled={sending}>{sending ? "Sending…" : form.submit_label}</Button>
        </form>
    );
}
