"use client";

import { NoAccess } from "@/components/settings/nav";
import { applyApiError, Field, FormError } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Input, Select } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { CURRENCIES, INDUSTRIES } from "@/constants/crm";
import { api, unwrap } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

const TIMEZONES = ["Africa/Nairobi", "Africa/Kampala", "Africa/Dar_es_Salaam", "Africa/Kigali", "Africa/Lagos", "Africa/Accra", "Africa/Johannesburg", "Africa/Cairo", "UTC"];
const DAYS = [["mon", "Monday"], ["tue", "Tuesday"], ["wed", "Wednesday"], ["thu", "Thursday"], ["fri", "Friday"], ["sat", "Saturday"], ["sun", "Sunday"]] as const;

export function OrganizationSettings() {
    const { org, can, organizations, orgId } = useOrg();
    const roleName = organizations.find((o) => o.id === orgId)?.role_name ?? org.role;
    return (
        <>
            <PageHeader title="Organization" description={`${org.name} · ${org.slug}. Your role: ${roleName}.`} />
            {can("organization.manage") ? <div className="space-y-6"><GeneralForm /><BusinessHours /></div> : <NoAccess what="organization settings" />}
        </>
    );
}

function GeneralForm() {
    const { org, orgId, path } = useOrg();
    const queryClient = useQueryClient();
    const [error, setError] = useState<string>();
    const form = useForm({ values: { name: org.name, legal_name: org.legal_name ?? "", industry: org.industry ?? "general", country_code: org.country_code, currency: org.currency, timezone: org.timezone, language: org.language } });
    const err = form.formState.errors;
    const save = form.handleSubmit(async (v) => {
        setError(undefined);
        try {
            await unwrap(api.PATCH("/v1/organizations/{organization_id}", { params: { path }, body: { ...v, legal_name: v.legal_name, expected_version: org.version } }));
            toast.success("Organization saved.");
        } catch (e) {
            if (e instanceof ApiError && e.code === "VERSION_CONFLICT") setError("Someone else saved these settings. The latest values are loaded; check them and save again.");
            else applyApiError(e, form.setError, ["name", "legal_name", "industry", "country_code", "currency", "timezone", "language"]);
        } finally {
            await queryClient.invalidateQueries({ queryKey: ["org", orgId], exact: true });
            await queryClient.invalidateQueries({ queryKey: ["me", "organizations"] });
        }
    });
    return (
        <Card>
            <CardHeader title="General" />
            <form onSubmit={save} noValidate className="grid gap-4 p-4 sm:grid-cols-2">
                <div className="sm:col-span-2 empty:hidden"><FormError message={error} /></div>
                <Field label="Name" required error={err.name?.message}>{(p) => <Input {...p} {...form.register("name", { required: "Enter a name." })} />}</Field>
                <Field label="Legal name" hint="Used on quotations and invoices later.">{(p) => <Input {...p} {...form.register("legal_name")} />}</Field>
                <Field label="Industry" error={err.industry?.message}>{(p) => <Select {...p} {...form.register("industry")}>{INDUSTRIES.map(([v, label]) => <option key={v} value={v}>{label}</option>)}</Select>}</Field>
                <Field label="Country code" hint="Two letters, e.g. KE. Used to read local phone numbers." error={err.country_code?.message}>{(p) => <Input {...p} maxLength={2} {...form.register("country_code", { required: "Enter a country code.", pattern: { value: /^[A-Za-z]{2}$/, message: "Use two letters, e.g. KE." } })} />}</Field>
                <Field label="Default currency">{(p) => <Select {...p} {...form.register("currency")}>{CURRENCIES.map((c) => <option key={c} value={c}>{c}</option>)}</Select>}</Field>
                <Field label="Time zone">{(p) => <Select {...p} {...form.register("timezone")}>{[...new Set([org.timezone, ...TIMEZONES])].map((t) => <option key={t} value={t}>{t}</option>)}</Select>}</Field>
                <Field label="Language">{(p) => <Select {...p} {...form.register("language")}><option value="en">English</option><option value="sw">Kiswahili</option></Select>}</Field>
                <div className="flex justify-end sm:col-span-2"><Button type="submit" variant="blue" disabled={form.formState.isSubmitting || !form.formState.isDirty}>Save changes</Button></div>
            </form>
        </Card>
    );
}

type Hours = Record<string, { open: string; close: string } | null>;

function BusinessHours() {
    const { orgId, path } = useOrg();
    const queryClient = useQueryClient();
    const settings = useQuery({ queryKey: ["org", orgId, "settings"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/settings", { params: { path } })) });
    const [draft, setDraft] = useState<{ hours: Hours; holidays: string[] } | null>(null);
    const [newHoliday, setNewHoliday] = useState("");
    const [saving, setSaving] = useState(false);
    if (settings.isPending) return <ListSkeleton rows={3} />;
    if (settings.isError) return <QueryError error={settings.error} retry={() => settings.refetch()} />;
    const hours = draft?.hours ?? (settings.data.business_hours as Hours);
    const holidays = draft?.holidays ?? settings.data.holidays;
    const edit = (next: Partial<{ hours: Hours; holidays: string[] }>) => setDraft({ hours, holidays, ...next });
    const save = async () => {
        setSaving(true);
        try {
            await unwrap(api.PATCH("/v1/organizations/{organization_id}/settings", { params: { path }, body: { business_hours: hours, holidays, expected_version: settings.data.version } }));
            toast.success("Business hours saved.");
            setDraft(null);
        } catch (e) {
            toast.error(e instanceof ApiError && e.code === "VERSION_CONFLICT" ? "Someone else changed these. Reloaded; edit again." : errorMessage(e));
            if (e instanceof ApiError && e.code === "VERSION_CONFLICT") setDraft(null);
        } finally {
            setSaving(false);
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "settings"] });
        }
    };
    return (
        <Card>
            <CardHeader title="Business hours" />
            <div className="space-y-4 p-4">
                <p className="text-sm text-muted-foreground">Used for response-time targets and follow-up reminders.</p>
                <ul className="space-y-2">
                    {DAYS.map(([key, label]) => {
                        const h = hours[key];
                        return (
                            <li key={key} className="flex flex-wrap items-center gap-3 text-sm">
                                <label className="flex w-36 items-center gap-2">
                                    <input type="checkbox" checked={Boolean(h)} onChange={(e) => edit({ hours: { ...hours, [key]: e.target.checked ? { open: "08:00", close: "17:00" } : null } })} /> {label}
                                </label>
                                {h ? (
                                    <>
                                        <Input aria-label={`${label} opens`} type="time" className="w-32" value={h.open} onChange={(e) => edit({ hours: { ...hours, [key]: { ...h, open: e.target.value } } })} />
                                        <span className="text-muted-foreground">to</span>
                                        <Input aria-label={`${label} closes`} type="time" className="w-32" value={h.close} onChange={(e) => edit({ hours: { ...hours, [key]: { ...h, close: e.target.value } } })} />
                                    </>
                                ) : <span className="text-muted-foreground">Closed</span>}
                            </li>
                        );
                    })}
                </ul>
                <div>
                    <h3 className="mb-2 text-sm font-medium">Public holidays</h3>
                    <ul className="mb-2 flex flex-wrap gap-2">
                        {holidays.map((d) => (
                            <li key={d} className="flex items-center gap-1 rounded-full border border-border px-2.5 py-1 text-xs">
                                {d}<button type="button" aria-label={`Remove ${d}`} className="ml-1 text-muted-foreground hover:text-foreground" onClick={() => edit({ holidays: holidays.filter((x) => x !== d) })}>×</button>
                            </li>
                        ))}
                        {holidays.length === 0 && <li className="text-sm text-muted-foreground">None added.</li>}
                    </ul>
                    <div className="flex gap-2">
                        <Input aria-label="Holiday date" type="date" className="w-44" value={newHoliday} onChange={(e) => setNewHoliday(e.target.value)} />
                        <Button type="button" variant="outline" className="h-10" disabled={!newHoliday || holidays.includes(newHoliday)} onClick={() => { edit({ holidays: [...holidays, newHoliday].sort() }); setNewHoliday(""); }}>Add</Button>
                    </div>
                </div>
                <div className="flex justify-end"><Button variant="blue" disabled={!draft || saving} onClick={save}>Save hours</Button></div>
            </div>
        </Card>
    );
}
