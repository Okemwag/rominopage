import { Badge } from "@/components/ui/badge";
import { humanize, relativeTime } from "@/lib/format";
import { AlarmClock, Facebook, Globe, Instagram, Timer } from "lucide-react";

const SOURCE_LABELS: Record<string, { label: string; icon?: typeof Globe }> = {
    meta_lead_ads: { label: "Facebook ad", icon: Facebook },
    instagram_lead_ads: { label: "Instagram ad", icon: Instagram },
    website: { label: "Website form", icon: Globe },
};

/** Where a lead came from; channels with their own intake get an icon. */
export function SourceBadge({ type, name }: { type?: string | null; name?: string | null }) {
    if (!type) return null;
    const known = SOURCE_LABELS[type];
    const Icon = known?.icon;
    return (
        <Badge tone={known ? "info" : "neutral"} title={name ?? undefined}>
            {Icon && <Icon className="size-3" aria-hidden="true" />}
            {known?.label ?? sourceLabel(type)}
        </Badge>
    );
}

type SlaLead = { sla_due_at?: string | null; sla_breached_at?: string | null; first_response_at?: string | null };

/**
 * First-response SLA (E12). Shown only while the lead is waiting: overdue in
 * red, otherwise the time left. Paired with an icon and words, never color alone.
 */
export function SlaBadge({ lead, now }: { lead: SlaLead; now: number }) {
    if (lead.first_response_at || !lead.sla_due_at) return null;
    const due = new Date(lead.sla_due_at).getTime();
    if (lead.sla_breached_at || due <= now) {
        return <Badge tone="danger"><AlarmClock className="size-3" aria-hidden="true" />Reply overdue</Badge>;
    }
    return <Badge tone="warning"><Timer className="size-3" aria-hidden="true" />Reply {relativeTime(lead.sla_due_at, now)}</Badge>;
}

const SOURCE_NAMES: Record<string, string> = {
    whatsapp: "WhatsApp", sms: "SMS", api: "API", qr_code: "QR code", instagram_dm: "Instagram DM",
    meta_lead_ads: "Facebook lead ads", instagram_lead_ads: "Instagram lead ads", walk_in: "Walk-in",
};

/** Human name of a lead source type. */
export function sourceLabel(type: string): string {
    return SOURCE_NAMES[type] ?? humanize(type);
}

/** Assignment reasons written by the system ("rule:<name>", "sla_escalation"), in words. */
export function assignmentReason(reason: string): string {
    if (reason.startsWith("rule:")) return `by rule “${reason.slice(5)}”`;
    if (reason === "sla_escalation") return "reply time ran out";
    return reason;
}
