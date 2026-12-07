import { Badge, type BadgeTone } from "@/components/ui/badge";
import { humanize } from "@/lib/format";

const TONES: Record<string, BadgeTone> = {
    // leads
    new: "info", assigned: "brand", contacted: "brand", follow_up: "warning", interested: "brand", qualified: "success",
    unqualified: "neutral", converted: "success", archived: "neutral",
    // temperature / priority
    hot: "danger", warm: "warning", cold: "info", urgent: "danger", high: "warning", normal: "neutral", low: "neutral",
    // deals
    open: "brand", won: "success", lost: "danger",
    // tasks
    pending: "neutral", in_progress: "brand", completed: "success", cancelled: "neutral", overdue: "danger",
    // contacts
    prospect: "neutral", engaged: "brand", customer: "success", inactive: "neutral", do_not_contact: "danger",
    // jobs / members
    queued: "neutral", processing: "brand", failed: "danger", active: "success", suspended: "warning", invited: "info",
    scheduled: "brand", confirmed: "success", no_show: "danger", rescheduled: "warning",
};

/** Status chip; text always accompanies color (WCAG 1.4.1). */
export function StatusBadge({ value, className }: { value: string | null | undefined; className?: string }) {
    if (!value) return null;
    return <Badge tone={TONES[value] ?? "neutral"} className={className}>{humanize(value)}</Badge>;
}
