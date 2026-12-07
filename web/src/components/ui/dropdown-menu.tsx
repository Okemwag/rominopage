"use client";

import { cn } from "@/lib";
import * as Menu from "@radix-ui/react-dropdown-menu";
import * as React from "react";

export const DropdownMenu = Menu.Root;
export const DropdownMenuTrigger = Menu.Trigger;
export const DropdownMenuSeparator = ({ className }: { className?: string }) => <Menu.Separator className={cn("my-1 h-px bg-border", className)} />;
export const DropdownMenuLabel = ({ children }: { children: React.ReactNode }) => <Menu.Label className="px-2 py-1.5 text-xs text-muted-foreground">{children}</Menu.Label>;

export function DropdownMenuContent({ className, align = "end", ...props }: React.ComponentPropsWithoutRef<typeof Menu.Content>) {
    return (
        <Menu.Portal>
            <Menu.Content align={align} sideOffset={6} className={cn("z-50 min-w-48 rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-lg data-[state=open]:animate-in data-[state=open]:fade-in-0", className)} {...props} />
        </Menu.Portal>
    );
}

export function DropdownMenuItem({ className, ...props }: React.ComponentPropsWithoutRef<typeof Menu.Item>) {
    return <Menu.Item className={cn("flex min-h-9 max-md:min-h-11 cursor-pointer select-none items-center gap-2 rounded-md px-2 text-sm outline-none data-[highlighted]:bg-accent data-[disabled]:opacity-50 [&_svg]:size-4", className)} {...props} />;
}
