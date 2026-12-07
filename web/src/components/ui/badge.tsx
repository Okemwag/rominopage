import { cn } from "@/lib";
import { cva, type VariantProps } from "class-variance-authority";

const badgeVariants = cva("inline-flex items-center gap-1 whitespace-nowrap rounded-full border px-2 py-0.5 text-xs font-medium", {
    variants: {
        tone: {
            neutral: "border-border bg-muted/40 text-muted-foreground",
            brand: "border-brand/40 bg-brand/10 text-brand",
            success: "border-success/40 bg-success/10 text-success",
            warning: "border-warning/40 bg-warning/10 text-warning",
            danger: "border-danger/40 bg-danger/10 text-danger",
            info: "border-info/40 bg-info/10 text-info",
        },
    },
    defaultVariants: { tone: "neutral" },
});

export type BadgeTone = NonNullable<VariantProps<typeof badgeVariants>["tone"]>;

export function Badge({ className, tone, ...props }: React.HTMLAttributes<HTMLSpanElement> & VariantProps<typeof badgeVariants>) {
    return <span className={cn(badgeVariants({ tone }), className)} {...props} />;
}
