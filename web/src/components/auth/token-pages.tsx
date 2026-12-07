"use client";

import { AuthCard } from "@/components/auth/auth-card";
import { Field, FormError } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api, unwrap } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { CheckCircle2, MailCheck, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";

type State = { status: "working" } | { status: "done" } | { status: "error"; message: string };

export function VerifyEmail({ token }: { token?: string }) {
    const [state, setState] = useState<State>(token ? { status: "working" } : { status: "error", message: "This link is missing its token. Open the link from your email again." });
    const sent = useRef(false);
    useEffect(() => {
        if (!token || sent.current) return;
        sent.current = true; // the token is single-use; don't send it twice in StrictMode
        unwrap(api.POST("/v1/auth/verify-email", { body: { token } }))
            .then(() => setState({ status: "done" }))
            .catch((e) => setState({ status: "error", message: errorMessage(e) }));
    }, [token]);

    if (state.status === "working") return <AuthCard title="Verifying your email…"><p role="status" className="text-sm text-muted-foreground">One moment.</p></AuthCard>;
    if (state.status === "done") {
        return (
            <AuthCard title="Email verified" description="Thanks. Your address is confirmed.">
                <CheckCircle2 className="mb-4 size-8 text-success" aria-hidden="true" />
                <Button asChild variant="blue" className="h-11 w-full"><Link href="/app">Continue to SalesFlow</Link></Button>
            </AuthCard>
        );
    }
    return (
        <AuthCard title="We couldn't verify this link" description={state.message}>
            <TriangleAlert className="mb-4 size-8 text-warning" aria-hidden="true" />
            <p className="text-sm text-muted-foreground">Links expire after 24 hours and work once. Sign in and request a new link from your account settings.</p>
            <Button asChild variant="outline" className="mt-4 w-full"><Link href="/login">Sign in</Link></Button>
        </AuthCard>
    );
}

export function ForgotPassword() {
    const [email, setEmail] = useState("");
    const [sent, setSent] = useState(false);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string>();

    if (sent) {
        return (
            <AuthCard title="Check your email" description={`If an account exists for ${email}, we've sent a link to reset your password. It expires in an hour.`}>
                <MailCheck className="mb-4 size-8 text-brand" aria-hidden="true" />
                <Button asChild variant="outline" className="w-full"><Link href="/login">Back to sign in</Link></Button>
            </AuthCard>
        );
    }
    return (
        <AuthCard title="Reset your password" description="Enter the email you sign in with and we'll send you a reset link." footer={<Link className="underline-offset-4 hover:underline" href="/login">Back to sign in</Link>}>
            <form
                noValidate
                className="space-y-4"
                onSubmit={async (e) => {
                    e.preventDefault();
                    setBusy(true);
                    setError(undefined);
                    try {
                        await unwrap(api.POST("/v1/auth/forgot-password", { body: { email: email.trim() } }));
                        setSent(true);
                    } catch (err) {
                        setError(errorMessage(err));
                    } finally {
                        setBusy(false);
                    }
                }}
            >
                <FormError message={error} />
                <Field label="Email">{(p) => <Input {...p} type="email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} />}</Field>
                <Button type="submit" variant="blue" className="h-11 w-full" disabled={busy || !email.includes("@")}>{busy ? "Sending…" : "Send reset link"}</Button>
            </form>
        </AuthCard>
    );
}

export function ResetPassword({ token }: { token?: string }) {
    const [password, setPassword] = useState("");
    const [confirm, setConfirm] = useState("");
    const [done, setDone] = useState(false);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | undefined>(token ? undefined : "This link is missing its token. Open the link from your email again.");

    if (done) {
        return (
            <AuthCard title="Password changed" description="You've been signed out everywhere. Sign in with your new password.">
                <Button asChild variant="blue" className="h-11 w-full"><Link href="/login">Sign in</Link></Button>
            </AuthCard>
        );
    }
    const mismatch = confirm.length > 0 && confirm !== password;
    return (
        <AuthCard title="Choose a new password">
            <form
                noValidate
                className="space-y-4"
                onSubmit={async (e) => {
                    e.preventDefault();
                    if (!token) return;
                    setBusy(true);
                    setError(undefined);
                    try {
                        await unwrap(api.POST("/v1/auth/reset-password", { body: { token, password } }));
                        setDone(true);
                    } catch (err) {
                        setError(errorMessage(err));
                    } finally {
                        setBusy(false);
                    }
                }}
            >
                <FormError message={error} />
                <Field label="New password" hint="At least 10 characters.">{(p) => <Input {...p} type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} />}</Field>
                <Field label="Confirm new password" error={mismatch ? "The passwords don't match." : undefined}>{(p) => <Input {...p} type="password" autoComplete="new-password" value={confirm} onChange={(e) => setConfirm(e.target.value)} />}</Field>
                <Button type="submit" variant="blue" className="h-11 w-full" disabled={busy || !token || password.length < 10 || password !== confirm}>{busy ? "Saving…" : "Save password"}</Button>
            </form>
        </AuthCard>
    );
}
