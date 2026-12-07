"use client";

import { applyApiError, Field, FormError } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { PageHeader } from "@/components/workspace/states";
import { api, unwrap } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { formatDateTime, relativeTime } from "@/lib/format";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

export function ProfileSettings() {
    return (
        <>
            <PageHeader title="Profile and security" description="Your own account. These settings apply in every organization you belong to." />
            <div className="space-y-6">
                <ProfileForm />
                <PasswordForm />
                <MfaCard />
                <SessionsCard />
            </div>
        </>
    );
}

function ProfileForm() {
    const { me } = useOrg();
    const queryClient = useQueryClient();
    const form = useForm({ values: { full_name: me.full_name } });
    const save = form.handleSubmit(async (v) => {
        try {
            await unwrap(api.PATCH("/v1/me", { body: { full_name: v.full_name.trim() } }));
            await queryClient.invalidateQueries({ queryKey: ["me"] });
            toast.success("Profile saved.");
        } catch (e) {
            applyApiError(e, form.setError, ["full_name"]);
        }
    });
    const resend = async () => {
        try { await unwrap(api.POST("/v1/auth/resend-verification")); toast.success(`Verification link sent to ${me.email}.`); }
        catch (e) { toast.error(errorMessage(e)); }
    };
    return (
        <Card>
            <CardHeader title="Profile" />
            <form onSubmit={save} noValidate className="grid gap-4 p-4 sm:grid-cols-2">
                <Field label="Full name" required error={form.formState.errors.full_name?.message}>{(p) => <Input {...p} autoComplete="name" {...form.register("full_name", { required: "Enter your name." })} />}</Field>
                <div className="space-y-1.5 text-sm">
                    <p className="font-medium">Email</p>
                    <p className="flex flex-wrap items-center gap-2 pt-2">
                        {me.email}
                        {me.email_verified_at ? <Badge tone="success">Verified</Badge> : <><Badge tone="warning">Not verified</Badge><Button type="button" size="xs" variant="ghost" onClick={resend}>Resend link</Button></>}
                    </p>
                </div>
                <div className="flex justify-end sm:col-span-2"><Button type="submit" variant="blue" disabled={!form.formState.isDirty || form.formState.isSubmitting}>Save</Button></div>
            </form>
        </Card>
    );
}

function PasswordForm() {
    const form = useForm({ defaultValues: { current_password: "", new_password: "", confirm: "" } });
    const err = form.formState.errors;
    const save = form.handleSubmit(async (v) => {
        try {
            await unwrap(api.POST("/v1/auth/change-password", { body: { current_password: v.current_password, new_password: v.new_password } }));
            form.reset();
            toast.success("Password changed. Your other sessions were signed out.");
        } catch (e) {
            applyApiError(e, form.setError, ["current_password", "new_password"]);
        }
    });
    return (
        <Card>
            <CardHeader title="Password" />
            <form onSubmit={save} noValidate className="grid gap-4 p-4 sm:grid-cols-3">
                <Field label="Current password" error={err.current_password?.message}>{(p) => <Input {...p} type="password" autoComplete="current-password" {...form.register("current_password", { required: "Enter your current password." })} />}</Field>
                <Field label="New password" hint="At least 10 characters." error={err.new_password?.message}>{(p) => <Input {...p} type="password" autoComplete="new-password" {...form.register("new_password", { required: "Enter a new password.", minLength: { value: 10, message: "Use at least 10 characters." } })} />}</Field>
                <Field label="Confirm new password" error={err.confirm?.message}>{(p) => <Input {...p} type="password" autoComplete="new-password" {...form.register("confirm", { validate: (c, all) => c === all.new_password || "The passwords don't match." })} />}</Field>
                <div className="flex justify-end sm:col-span-3"><Button type="submit" variant="outline" disabled={form.formState.isSubmitting}>Change password</Button></div>
            </form>
        </Card>
    );
}

function MfaCard() {
    const { me } = useOrg();
    const queryClient = useQueryClient();
    const [step, setStep] = useState<"idle" | "code" | "disable" | "regen">("idle");
    const [code, setCode] = useState("");
    const [password, setPassword] = useState("");
    const [error, setError] = useState<string>();
    const [codes, setCodes] = useState<string[] | null>(null);
    const [busy, setBusy] = useState(false);
    const reset = () => { setStep("idle"); setCode(""); setPassword(""); setError(undefined); };
    const run = async (fn: () => Promise<void>) => {
        setBusy(true); setError(undefined);
        try { await fn(); } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
    };
    const start = () => run(async () => { await unwrap(api.POST("/v1/auth/mfa/setup")); setStep("code"); });
    const confirm = () => run(async () => {
        const res = await unwrap(api.POST("/v1/auth/mfa/setup/confirm", { body: { code: code.trim() } }));
        setCodes(res.recovery_codes); reset(); await queryClient.invalidateQueries({ queryKey: ["me"] });
    });
    const disable = () => run(async () => {
        await unwrap(api.POST("/v1/auth/mfa/disable", { body: { password } }));
        reset(); toast.success("Two-step sign-in is off."); await queryClient.invalidateQueries({ queryKey: ["me"] });
    });
    const regen = () => run(async () => {
        const res = await unwrap(api.POST("/v1/auth/mfa/recovery-codes", { body: { password } }));
        setCodes(res.recovery_codes); reset();
    });
    return (
        <Card>
            <CardHeader title="Two-step sign-in" action={me.mfa_enabled ? <Badge tone="success">On</Badge> : <Badge>Off</Badge>} />
            <div className="space-y-3 p-4 text-sm">
                <p className="text-muted-foreground">When it’s on, signing in also needs a 6-digit code we email to {me.email}. Keep your recovery codes somewhere safe in case you can’t reach your email.</p>
                {error && <FormError message={error} />}
                {step === "idle" && (me.mfa_enabled ? (
                    <div className="flex flex-wrap gap-2">
                        <Button variant="outline" size="sm" onClick={() => setStep("regen")}>New recovery codes</Button>
                        <Button variant="outline" size="sm" onClick={() => setStep("disable")}>Turn off</Button>
                    </div>
                ) : <Button variant="blue" size="sm" disabled={busy || !me.email_verified_at} onClick={start}>Turn on</Button>)}
                {step === "idle" && !me.mfa_enabled && !me.email_verified_at && <p className="text-warning">Verify your email first.</p>}
                {step === "code" && (
                    <form className="flex flex-wrap items-end gap-2" onSubmit={(e) => { e.preventDefault(); void confirm(); }}>
                        <Field label="Code from your email">{(p) => <Input {...p} inputMode="numeric" autoComplete="one-time-code" className="w-40" value={code} onChange={(e) => setCode(e.target.value)} autoFocus />}</Field>
                        <Button type="submit" variant="blue" className="h-10" disabled={busy || code.trim().length < 6}>Confirm</Button>
                        <Button type="button" variant="ghost" className="h-10" onClick={reset}>Cancel</Button>
                    </form>
                )}
                {(step === "disable" || step === "regen") && (
                    <form className="flex flex-wrap items-end gap-2" onSubmit={(e) => { e.preventDefault(); void (step === "disable" ? disable() : regen()); }}>
                        <Field label="Confirm with your password">{(p) => <Input {...p} type="password" autoComplete="current-password" className="w-60" value={password} onChange={(e) => setPassword(e.target.value)} autoFocus />}</Field>
                        <Button type="submit" variant={step === "disable" ? "destructive" : "blue"} className="h-10" disabled={busy || !password}>{step === "disable" ? "Turn off" : "Generate codes"}</Button>
                        <Button type="button" variant="ghost" className="h-10" onClick={reset}>Cancel</Button>
                    </form>
                )}
            </div>
            {codes && (
                <Dialog open onOpenChange={(o) => !o && setCodes(null)}>
                    <DialogContent title="Save your recovery codes" description="Each code works once. They replace any codes you had before and won't be shown again.">
                        <ul className="grid grid-cols-2 gap-2 rounded-lg border border-border bg-muted/40 p-3 font-mono text-sm">{codes.map((c) => <li key={c}>{c}</li>)}</ul>
                        <div className="flex justify-end gap-2">
                            <Button variant="outline" onClick={() => { void navigator.clipboard?.writeText(codes.join("\n")); toast.success("Copied."); }}>Copy</Button>
                            <Button variant="blue" onClick={() => setCodes(null)}>I&apos;ve saved them</Button>
                        </div>
                    </DialogContent>
                </Dialog>
            )}
        </Card>
    );
}

function describeAgent(ua: string) {
    const browser = /Edg\//.test(ua) ? "Edge" : /Chrome\//.test(ua) ? "Chrome" : /Firefox\//.test(ua) ? "Firefox" : /Safari\//.test(ua) ? "Safari" : "Browser";
    const os = /Android/.test(ua) ? "Android" : /iPhone|iPad/.test(ua) ? "iOS" : /Windows/.test(ua) ? "Windows" : /Mac OS/.test(ua) ? "macOS" : /Linux/.test(ua) ? "Linux" : "";
    return os ? `${browser} on ${os}` : browser;
}

function SessionsCard() {
    const router = useRouter();
    const sessions = useQuery({ queryKey: ["sessions"], queryFn: () => unwrap(api.GET("/v1/auth/sessions")) });
    const refresh = () => sessions.refetch();
    return (
        <Card>
            <CardHeader title="Where you're signed in" action={(sessions.data?.length ?? 0) > 1 && (
                <ConfirmButton title="Sign out other sessions?" description="Every browser and device except this one will need to sign in again." confirmLabel="Sign out others"
                    onConfirm={async () => { try { await unwrap(api.POST("/v1/auth/sessions/revoke-others")); await refresh(); toast.success("Other sessions signed out."); } catch (e) { toast.error(errorMessage(e)); } }}>Sign out others</ConfirmButton>
            )} />
            <ul className="divide-y divide-border">
                {(sessions.data ?? []).map((s) => (
                    <li key={s.id} className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
                        <div className="min-w-0 flex-1">
                            <p className="font-medium">{describeAgent(s.user_agent)} {s.current && <Badge tone="success" className="ml-1">This device</Badge>}</p>
                            <p className="text-xs text-muted-foreground">{s.ip_address || "Unknown IP"} · active {relativeTime(s.last_seen_at)} · signed in {formatDateTime(s.created_at)}</p>
                        </div>
                        <Button size="sm" variant="ghost" onClick={async () => {
                            try {
                                await unwrap(api.DELETE("/v1/auth/sessions/{session_id}", { params: { path: { session_id: s.id } } }));
                                if (s.current) router.push("/login"); else await refresh();
                            } catch (e) { toast.error(errorMessage(e)); }
                        }}>{s.current ? "Sign out" : "Revoke"}</Button>
                    </li>
                ))}
            </ul>
        </Card>
    );
}
