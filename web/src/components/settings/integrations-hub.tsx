"use client";

import { useIntegrations } from "@/components/settings/integrations";
import { Badge } from "@/components/ui/badge";
import { useOrg } from "@/components/workspace/org-context";
import { PageHeader } from "@/components/workspace/states";
import { cn } from "@/lib";
import { CreditCard, Facebook, FileText, Mail, MessageCircle, MessageSquareText, type LucideIcon } from "lucide-react";
import Link from "next/link";

type Source = { icon: LucideIcon; tint: string; name: string; body: string; to?: string; status?: React.ReactNode; phase?: number };

/** Lead sources and channels: what's connected and what's coming (SPEC §13–17). */
export function IntegrationsHub() {
    const { href, can } = useOrg();
    const integrations = useIntegrations();
    const meta = integrations.data?.items.find((i) => i.provider === "meta_lead_ads" && i.status !== "disconnected");
    const whatsapp = integrations.data?.items.filter((i) => i.provider === "whatsapp" && i.status !== "disconnected") ?? [];
    const status = (connected: boolean, healthy: boolean) => !manage ? undefined
        : integrations.isPending ? <span className="inline-block h-6 w-24 animate-pulse rounded-full bg-muted" aria-label="Loading status" />
        : integrations.isError ? <Badge>Status unavailable</Badge>
        : connected ? <Badge tone={healthy ? "success" : "danger"}>{healthy ? "Connected" : "Needs attention"}</Badge>
        : <Badge>Not connected</Badge>;
    const manage = can("integration.manage");
    const forms = manage || can("campaign.manage");
    const sources: Source[] = [
        {
            icon: Facebook, tint: "bg-info/15 text-info", name: "Facebook and Instagram lead ads",
            body: "Leads from your ad forms arrive in seconds, with the campaign and ad they came from.",
            to: manage ? "/settings/integrations" : undefined,
            // No badge for people who can't manage integrations: their query is off.
            status: !manage ? undefined
                : integrations.isPending ? <span className="inline-block h-6 w-24 animate-pulse rounded-full bg-muted" aria-label="Loading status" />
                : integrations.isError ? <Badge>Status unavailable</Badge>
                : meta ? <Badge tone={meta.status === "connected" ? "success" : "danger"}>{meta.status === "connected" ? "Connected" : "Needs attention"}</Badge>
                : <Badge>Not connected</Badge>,
        },
        { icon: FileText, tint: "bg-brand/15 text-brand", name: "Website forms", body: "A contact form for your site or a shareable link for WhatsApp status and Instagram bio.", to: forms ? "/settings/web-forms" : undefined },
        {
            icon: MessageCircle, tint: "bg-success/15 text-success", name: "WhatsApp Business",
            body: "A shared WhatsApp inbox: every customer message becomes a lead, assigned and answered on time.",
            to: manage ? "/settings/whatsapp" : undefined,
            status: status(whatsapp.length > 0, whatsapp.every((w) => w.status === "connected")),
        },
        { icon: MessageSquareText, tint: "bg-info/15 text-info", name: "SMS", body: "Reminders and follow-ups by SMS through local providers.", phase: 3 },
        { icon: Mail, tint: "bg-warning/15 text-warning", name: "Email", body: "Send and receive email from each lead's timeline.", phase: 3 },
        { icon: CreditCard, tint: "bg-danger/15 text-danger", name: "M-Pesa", body: "Payment requests and automatic reconciliation against invoices.", phase: 6 },
    ];
    return (
        <>
            <PageHeader title="Integrations" description="Bring every enquiry into one place, so nothing waits unanswered." />
            <ul className="grid gap-5 md:grid-cols-2 xl:grid-cols-3">
                {sources.map((s) => {
                    const body = (
                        <>
                            <div className="flex items-start justify-between gap-3">
                                <span className={cn("flex size-14 items-center justify-center rounded-2xl", s.tint)} aria-hidden="true"><s.icon className="size-7" strokeWidth={1.75} /></span>
                                {s.phase ? <Badge>Coming soon</Badge> : s.status}
                            </div>
                            <div>
                                <h2 className="text-lg font-semibold">{s.name}</h2>
                                <p className="mt-1 text-sm text-muted-foreground">{s.body}</p>
                            </div>
                        </>
                    );
                    const cls = "flex h-full flex-col gap-5 rounded-2xl border border-border bg-card p-6";
                    return (
                        <li key={s.name}>
                            {s.to ? (
                                <Link href={href(s.to)} className={cn(cls, "transition-colors hover:border-brand/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand")}>{body}</Link>
                            ) : <div className={cn(cls, s.phase && "opacity-70")}>{body}</div>}
                        </li>
                    );
                })}
            </ul>
        </>
    );
}
