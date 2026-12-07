import { zonedParts, zonedToUtc } from "@/lib/format";

const DAY = 86_400_000;
const utcKey = (ms: number) => new Date(ms).toISOString().slice(0, 10);

/**
 * The week (Monday first) as calendar dates in the organization's time zone.
 * Dates are handled as UTC midnights so browser time zones never shift them.
 */
export function weekOf(week: string | undefined, timeZone: string, now = new Date()) {
    let base: number;
    const m = week ? /^(\d{4})-(\d{2})-(\d{2})$/.exec(week) : null;
    if (m) base = Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
    else {
        const t = zonedParts(now, timeZone);
        base = Date.UTC(t.year, t.month - 1, t.day);
    }
    const monday = base - ((new Date(base).getUTCDay() + 6) % 7) * DAY;
    const days = Array.from({ length: 7 }, (_, i) => utcKey(monday + i * DAY));
    const at = (ms: number) => { const d = new Date(ms); return zonedToUtc(d.getUTCFullYear(), d.getUTCMonth() + 1, d.getUTCDate(), 0, 0, timeZone); };
    return { days, from: at(monday), to: at(monday + 7 * DAY), prev: utcKey(monday - 7 * DAY), next: utcKey(monday + 7 * DAY) };
}
