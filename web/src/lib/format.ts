/** Formatting for the workspace. Money arrives as integer minor units in a string (SPEC §6). */

const DEFAULT_TZ = "Africa/Nairobi";

const ZERO_DECIMAL = new Set(["UGX", "RWF", "BIF", "DJF", "GNF", "KMF", "XAF", "XOF", "JPY", "KRW"]);
const THREE_DECIMAL = new Set(["BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND"]);

/** Decimals in the currency's minor unit (ISO 4217), matching the API's money package. */
export function currencyExponent(currency = "KES"): number {
    return ZERO_DECIMAL.has(currency) ? 0 : THREE_DECIMAL.has(currency) ? 3 : 2;
}

/** Formats minor units (e.g. "2500000" cents) as currency, without floats until display. */
export function formatMoney(minor: string | null | undefined, currency = "KES", opts: { compact?: boolean } = {}): string {
    if (minor == null || minor === "") return "—";
    let value: bigint;
    try {
        value = BigInt(minor);
    } catch {
        return "—";
    }
    const exp = currencyExponent(currency);
    const scale = 10n ** BigInt(exp);
    const negative = value < 0n;
    const abs = negative ? -value : value;
    const fraction = abs % scale;
    const major = Number(abs / scale) + Number(fraction) / Number(scale);
    const formatted = new Intl.NumberFormat("en-KE", {
        style: "currency",
        currency,
        notation: opts.compact ? "compact" : "standard",
        maximumFractionDigits: opts.compact ? Math.min(1, exp) : exp,
        minimumFractionDigits: opts.compact || fraction === 0n ? 0 : exp,
    }).format(major);
    return negative ? `-${formatted}` : formatted;
}

/** Parses a user-typed major amount ("25,000.50") into minor units, or null when invalid. */
export function toMinor(input: string, currency = "KES"): string | null {
    const exp = currencyExponent(currency);
    const cleaned = input.replace(/[,\s]/g, "");
    if (cleaned === "") return null;
    const match = /^(-)?(\d+)(?:\.(\d+))?$/.exec(cleaned);
    if (!match) return null;
    const [, sign, whole, fraction = ""] = match;
    if (fraction.length > exp) return null;
    const minor = BigInt(whole) * 10n ** BigInt(exp) + BigInt(fraction.padEnd(exp, "0") || "0");
    return (sign ? -minor : minor).toString();
}

/** Minor units to an editable major string ("2500000" → "25000"). */
export function fromMinor(minor: string | null | undefined, currency = "KES"): string {
    if (!minor) return "";
    const exp = currencyExponent(currency);
    const scale = 10n ** BigInt(exp);
    const v = BigInt(minor);
    const abs = v < 0n ? -v : v;
    const frac = abs % scale;
    return `${v < 0n ? "-" : ""}${abs / scale}${frac ? `.${frac.toString().padStart(exp, "0").replace(/0+$/, "")}` : ""}`;
}

export function formatDate(iso: string | null | undefined, timeZone = DEFAULT_TZ): string {
    if (!iso) return "—";
    return new Intl.DateTimeFormat("en-KE", { day: "numeric", month: "short", year: "numeric", timeZone: /^\d{4}-\d{2}-\d{2}$/.test(iso) ? "UTC" : timeZone }).format(new Date(iso));
}

export function formatDateTime(iso: string | null | undefined, timeZone = DEFAULT_TZ): string {
    if (!iso) return "—";
    return new Intl.DateTimeFormat("en-KE", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZone }).format(new Date(iso));
}

export function formatTime(iso: string, timeZone = DEFAULT_TZ): string {
    return new Intl.DateTimeFormat("en-KE", { hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZone }).format(new Date(iso));
}

/** "3 min ago", "in 2 days". */
export function relativeTime(iso: string | null | undefined, now = Date.now()): string {
    if (!iso) return "—";
    const diff = new Date(iso).getTime() - now;
    const abs = Math.abs(diff);
    const rtf = new Intl.RelativeTimeFormat("en", { numeric: "auto" });
    const units: [Intl.RelativeTimeFormatUnit, number][] = [["year", 31_536_000_000], ["month", 2_592_000_000], ["week", 604_800_000], ["day", 86_400_000], ["hour", 3_600_000], ["minute", 60_000]];
    for (const [unit, ms] of units) if (abs >= ms) return rtf.format(Math.round(diff / ms), unit);
    return "just now";
}

/** snake_case enum → "Sentence case". */
export function humanize(value: string | null | undefined): string {
    if (!value) return "—";
    const s = value.replace(/[_.]/g, " ");
    return s.charAt(0).toUpperCase() + s.slice(1);
}

export function initials(name: string): string {
    return name.split(/\s+/).filter(Boolean).slice(0, 2).map((p) => p[0]!.toUpperCase()).join("") || "?";
}

export type ZonedParts = { year: number; month: number; day: number; hour: number; minute: number; weekday: number };

/** Wall-clock parts of an instant in a time zone (weekday 0 = Monday). */
export function zonedParts(at: string | Date, timeZone = DEFAULT_TZ): ZonedParts {
    const parts = new Intl.DateTimeFormat("en-US", { timeZone, hourCycle: "h23", year: "numeric", month: "numeric", day: "numeric", hour: "numeric", minute: "numeric", weekday: "short" })
        .formatToParts(new Date(at));
    const get = (t: string) => parts.find((p) => p.type === t)?.value ?? "0";
    return {
        year: Number(get("year")), month: Number(get("month")), day: Number(get("day")), hour: Number(get("hour")) % 24, minute: Number(get("minute")),
        weekday: ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"].indexOf(get("weekday")),
    };
}

/** The instant at which a wall-clock time occurs in a time zone. */
export function zonedToUtc(year: number, month: number, day: number, hour: number, minute: number, timeZone = DEFAULT_TZ): Date {
    const wall = Date.UTC(year, month - 1, day, hour, minute);
    let guess = wall;
    for (let i = 0; i < 3; i++) {
        const p = zonedParts(new Date(guess), timeZone);
        const diff = Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute) - wall;
        if (diff === 0) break;
        guess -= diff;
    }
    return new Date(guess);
}

const pad = (n: number) => n.toString().padStart(2, "0");

/** Calendar date ("2026-12-07") of an instant in a time zone. */
export function zonedDateKey(at: string | Date, timeZone = DEFAULT_TZ): string {
    const p = zonedParts(at, timeZone);
    return `${p.year}-${pad(p.month)}-${pad(p.day)}`;
}

/** <input type="datetime-local"> value ↔ ISO, read and written in the organization's time zone. */
export function toLocalInput(iso: string | null | undefined, timeZone = DEFAULT_TZ): string {
    if (!iso) return "";
    const p = zonedParts(iso, timeZone);
    return `${p.year}-${pad(p.month)}-${pad(p.day)}T${pad(p.hour)}:${pad(p.minute)}`;
}

export function fromLocalInput(value: string, timeZone = DEFAULT_TZ): string | undefined {
    const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec(value);
    if (!m) return undefined;
    const [, y, mo, d, h, mi] = m.map(Number);
    return zonedToUtc(y, mo, d, h, mi, timeZone).toISOString();
}
