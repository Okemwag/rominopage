"use client";

import { AuthCard } from "@/components/auth/auth-card";
import { applyApiError, Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input, Select } from "@/components/ui/input";
import { CURRENCIES, INDUSTRIES } from "@/constants/crm";
import { api, unwrap } from "@/lib/api/client";
import { useLastOrganization } from "@/stores/ui-store";
import { zodResolver } from "@hookform/resolvers/zod";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { z } from "zod";

const schema = z.object({
    name: z.string().trim().min(2, "Enter your business name.").max(200),
    industry: z.string().min(1, "Choose the closest industry."),
    currency: z.string().length(3),
});

export function Onboarding() {
    const router = useRouter();
    const remember = useLastOrganization((s) => s.setLast);
    const form = useForm<z.infer<typeof schema>>({ resolver: zodResolver(schema), defaultValues: { name: "", industry: "", currency: "KES" } });
    const { errors, isSubmitting } = form.formState;

    const onSubmit = form.handleSubmit(async (values) => {
        try {
            const org = await unwrap(api.POST("/v1/organizations", { body: { ...values, country_code: "KE", timezone: "Africa/Nairobi" } }));
            const slug = org.slug;
            remember(slug);
            router.replace(`/${slug}/dashboard`);
        } catch (error) {
            applyApiError(error, form.setError, ["name", "industry", "currency"]);
        }
    });

    return (
        <AuthCard title="Set up your workspace" description="We'll prepare a sales pipeline and lead qualification questions for your industry. You can change them later.">
            <form onSubmit={onSubmit} noValidate className="space-y-4">
                <Field label="Business name" error={errors.name?.message}>
                    {(p) => <Input {...p} autoComplete="organization" placeholder="e.g. Kilimani Realty" {...form.register("name")} />}
                </Field>
                <Field label="Industry" error={errors.industry?.message}>
                    {(p) => (
                        <Select {...p} {...form.register("industry")}>
                            <option value="" disabled>Choose an industry</option>
                            {INDUSTRIES.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                        </Select>
                    )}
                </Field>
                <Field label="Main currency" error={errors.currency?.message}>
                    {(p) => <Select {...p} {...form.register("currency")}>{CURRENCIES.map((c) => <option key={c} value={c}>{c}</option>)}</Select>}
                </Field>
                <Button type="submit" variant="blue" className="h-11 w-full" disabled={isSubmitting}>{isSubmitting ? "Setting up…" : "Create workspace"}</Button>
            </form>
        </AuthCard>
    );
}
