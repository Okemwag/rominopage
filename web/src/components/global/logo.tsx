import { cn } from "@/lib";
import Icons from "./icons";

export function LogoMark({ className }: { className?: string }) {
    return <Icons.icon aria-hidden="true" className={cn("w-6 h-6", className)} />;
}

export function Logo({ className }: { className?: string }) {
    return (
        <span className={cn("inline-flex items-center gap-2 font-semibold", className)}>
            <LogoMark />
            <span className="text-xl">SalesFlow</span>
        </span>
    );
}
