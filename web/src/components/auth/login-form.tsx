"use client";

import { AuthCard, safeNext } from "@/components/auth/auth-card";
import { Field, FormError } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api, unwrap } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { zodResolver } from "@hookform/resolvers/zod";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

const credentials = z.object({
    email: z.string().trim().email("Enter a valid email address."),
    password: z.string().min(1, "Enter your password."),
});

export function LoginForm({ next, email }: { next?: string; email?: string }) {
    const router = useRouter();
    const [challenge, setChallenge] = useState<string | null>(null);
    const [formError, setFormError] = useState<string>();
    const form = useForm<z.infer<typeof credentials>>({ resolver: zodResolver(credentials), defaultValues: { email: email ?? "", password: "" } });

    const done = () => {
        router.replace(safeNext(next));
        router.refresh();
    };

    const onSubmit = form.handleSubmit(async (values) => {
        setFormError(undefined);
        try {
            const result = await unwrap(api.POST("/v1/auth/login", { body: values }));
            if (result && "mfa_required" in result && result.mfa_required) {
                setChallenge(result.challenge_token);
                return;
            }
            done();
        } catch (error) {
            setFormError(error instanceof ApiError && error.status === 401 ? "That email and password don't match an account." : errorMessage(error));
        }
    });

    if (challenge) return <MFAStep challenge={challenge} onDone={done} onRestart={() => setChallenge(null)} />;

    return (
        <AuthCard
            title="Sign in to SalesFlow"
            description="Pick up every conversation and follow-up where you left it."
            footer={<>New to SalesFlow? <Link className="text-foreground underline-offset-4 hover:underline" href={next ? `/signup?next=${encodeURIComponent(next)}` : "/signup"}>Create an account</Link></>}
        >
            <form onSubmit={onSubmit} noValidate className="space-y-4">
                <FormError message={formError} />
                <Field label="Email" error={form.formState.errors.email?.message}>
                    {(p) => <Input {...p} type="email" autoComplete="email" {...form.register("email")} />}
                </Field>
                <Field label="Password" error={form.formState.errors.password?.message}>
                    {(p) => <Input {...p} type="password" autoComplete="current-password" {...form.register("password")} />}
                </Field>
                <div className="flex justify-end">
                    <Link href="/forgot-password" className="text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">Forgot password?</Link>
                </div>
                <Button type="submit" variant="blue" className="h-11 w-full" disabled={form.formState.isSubmitting}>
                    {form.formState.isSubmitting ? "Signing in…" : "Sign in"}
                </Button>
            </form>
        </AuthCard>
    );
}

function MFAStep({ challenge, onDone, onRestart }: { challenge: string; onDone: () => void; onRestart: () => void }) {
    const [useRecovery, setUseRecovery] = useState(false);
    const [value, setValue] = useState("");
    const [error, setError] = useState<string>();
    const [busy, setBusy] = useState(false);

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setBusy(true);
        setError(undefined);
        try {
            const body = useRecovery ? { challenge_token: challenge, recovery_code: value.trim() } : { challenge_token: challenge, code: value.trim() };
            await unwrap(api.POST("/v1/auth/mfa/verify", { body }));
            onDone();
        } catch (err) {
            if (err instanceof ApiError && err.status === 401) {
                toast.error("This sign-in expired. Enter your password again.");
                onRestart();
                return;
            }
            setError(errorMessage(err));
        } finally {
            setBusy(false);
        }
    };

    const resend = async () => {
        try {
            await unwrap(api.POST("/v1/auth/mfa/resend", { body: { challenge_token: challenge } }));
            toast.success("We sent a new code to your email.");
        } catch (err) {
            toast.error(errorMessage(err));
        }
    };

    return (
        <AuthCard title="Check your email" description={useRecovery ? "Enter one of the recovery codes you saved when you turned on two-step sign-in." : "We sent a 6-digit code to your email. It expires in 10 minutes."}>
            <form onSubmit={submit} className="space-y-4" noValidate>
                <FormError message={error} />
                <Field label={useRecovery ? "Recovery code" : "Sign-in code"}>
                    {(p) => (
                        <Input
                            {...p}
                            value={value}
                            onChange={(e) => setValue(e.target.value)}
                            autoComplete="one-time-code"
                            inputMode={useRecovery ? "text" : "numeric"}
                            maxLength={useRecovery ? 32 : 6}
                            className="text-center text-lg tracking-[0.3em]"
                            autoFocus
                        />
                    )}
                </Field>
                <Button type="submit" variant="blue" className="h-11 w-full" disabled={busy || value.trim().length < (useRecovery ? 8 : 6)}>
                    {busy ? "Checking…" : "Continue"}
                </Button>
                <div className="flex flex-wrap justify-between gap-2 text-sm">
                    {!useRecovery && <button type="button" onClick={resend} className="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">Send a new code</button>}
                    <button type="button" onClick={() => { setUseRecovery(!useRecovery); setValue(""); }} className="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
                        {useRecovery ? "Use an emailed code" : "Use a recovery code"}
                    </button>
                </div>
            </form>
        </AuthCard>
    );
}
