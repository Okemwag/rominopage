import { cn } from "@/lib";

export function Card({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
    return <div className={cn("rounded-xl border border-border bg-card text-card-foreground", className)} {...props} />;
}

export function CardHeader({ title, action, className, id }: { title: React.ReactNode; action?: React.ReactNode; className?: string; id?: string }) {
    return (
        <div className={cn("flex items-center justify-between gap-2 border-b border-border px-4 py-3", className)}>
            <h2 id={id} className="text-sm font-semibold">{title}</h2>
            {action}
        </div>
    );
}

export function Skeleton({ className }: { className?: string }) {
    return <div aria-hidden="true" className={cn("animate-pulse rounded-md bg-muted/60", className)} />;
}
