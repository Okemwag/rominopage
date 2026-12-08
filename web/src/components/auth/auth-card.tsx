export function AuthCard({ title, description, children, footer }: { title: string; description?: React.ReactNode; children?: React.ReactNode; footer?: React.ReactNode }) {
    return (
        <>
            <div className="rounded-2xl border border-border bg-card/80 p-6 shadow-xl backdrop-blur sm:p-8">
                <h1 tabIndex={-1} className="text-2xl font-semibold">{title}</h1>
                {description && <p className="mt-2 text-sm text-muted-foreground">{description}</p>}
                <div className="mt-6">{children}</div>
            </div>
            {footer && <div className="mt-6 text-center text-sm text-muted-foreground">{footer}</div>}
        </>
    );
}

/** Only same-site relative paths are followed after sign-in (no open redirects). */
export function safeNext(next: string | null | undefined, fallback = "/app"): string {
    // Only same-origin absolute paths. Browsers strip tabs and newlines and treat
    // backslashes as slashes, so "/\t/evil.example" would become "//evil.example".
    if (!next || !next.startsWith("/") || /[\u0000-\u001f\u007f\\]/.test(next)) return fallback;
    try {
        const url = new URL(next, "https://salesflow.invalid");
        if (url.origin !== "https://salesflow.invalid") return fallback;
        return url.pathname + url.search + url.hash;
    } catch {
        return fallback;
    }
}
