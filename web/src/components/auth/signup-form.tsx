"use client";

import { AuthCard, safeNext } from "@/components/auth/auth-card";
import { applyApiError, Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api, unwrap } from "@/lib/api/client";
import { zodResolver } from "@hookform/resolvers/zod";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { z } from "zod";

const schema = z.object({
    full_name: z.string().trim().min(1, "Enter your name.").max(200),
    email: z.string().trim().email("Enter a valid email address.").max(254),
    password: z.string().min(10, "Use at least 10 characters.").max(128),
});

export function SignupForm({ next, email }: { next?: string; email?: string }) {
    const router = useRouter();
    const form = useForm<z.infer<typeof schema>>({ resolver: zodResolver(schema), defaultValues: { full_name: "", email: email ?? "", password: "" } });
    const { errors, isSubmitting } = form.formState;

    const onSubmit = form.handleSubmit(async (values) => {
        try {
            await unwrap(api.POST("/v1/auth/register", { body: values }));
            router.replace(safeNext(next, "/onboarding"));
            router.refresh();
        } catch (error) {
            applyApiError(error, form.setError, ["full_name", "email", "password"]);
        }
    });

    return (
        <AuthCard
            title="Create your account"
            description="Set up SalesFlow for your team in a few minutes. We'll email you a link to confirm your address."
            footer={<>Already have an account? <Link className="text-foreground underline-offset-4 hover:underline" href={next ? `/login?next=${encodeURIComponent(next)}` : "/login"}>Sign in</Link></>}
        >
            <form onSubmit={onSubmit} noValidate className="space-y-4">
                <Field label="Full name" error={errors.full_name?.message}>
                    {(p) => <Input {...p} autoComplete="name" {...form.register("full_name")} />}
                </Field>
                <Field label="Work email" error={errors.email?.message}>
                    {(p) => <Input {...p} type="email" autoComplete="email" {...form.register("email")} />}
                </Field>
                <Field label="Password" error={errors.password?.message} hint="At least 10 characters. A short phrase is easy to remember.">
                    {(p) => <Input {...p} type="password" autoComplete="new-password" {...form.register("password")} />}
                </Field>
                <Button type="submit" variant="blue" className="h-11 w-full" disabled={isSubmitting}>
                    {isSubmitting ? "Creating account…" : "Create account"}
                </Button>
            </form>
        </AuthCard>
    );
}
