import { cn } from "@/lib";

export function Table({ className, label, ...props }: React.TableHTMLAttributes<HTMLTableElement> & { label: string }) {
    return (
        <div className="overflow-x-auto rounded-xl border border-border">
            <table aria-label={label} className={cn("w-full caption-bottom text-sm", className)} {...props} />
        </div>
    );
}

export const THead = (p: React.HTMLAttributes<HTMLTableSectionElement>) => <thead className="sticky top-0 bg-card text-left text-xs uppercase tracking-wide text-muted-foreground" {...p} />;
export const TBody = (p: React.HTMLAttributes<HTMLTableSectionElement>) => <tbody className="divide-y divide-border" {...p} />;
export const TR = ({ className, ...p }: React.HTMLAttributes<HTMLTableRowElement>) => <tr className={cn("transition-colors hover:bg-muted/30", className)} {...p} />;
export const TH = ({ className, ...p }: React.ThHTMLAttributes<HTMLTableCellElement>) => <th scope="col" className={cn("whitespace-nowrap border-b border-border px-4 py-2.5 font-medium", className)} {...p} />;
export const TD = ({ className, ...p }: React.TdHTMLAttributes<HTMLTableCellElement>) => <td className={cn("px-4 py-3 align-middle", className)} {...p} />;
