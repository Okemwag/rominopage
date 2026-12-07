"use client";

import { Logo, LogoMark } from "@/components/global/logo";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { WORKSPACE_MODULES } from "@/constants/workspace";
import { cn } from "@/lib";
import { useUIStore } from "@/stores/ui-store";
import { MenuIcon, PanelLeftClose, PanelLeftOpen } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";

function NavList({ organizationSlug, collapsed, onNavigate }: { organizationSlug: string; collapsed?: boolean; onNavigate?: () => void }) {
    const pathname = usePathname();
    return (
        <ul className="space-y-0.5">
            {WORKSPACE_MODULES.map((m) => {
                const href = `/${organizationSlug}/${m.slug}`;
                const active = pathname === href || pathname.startsWith(`${href}/`);
                return (
                    <li key={m.slug}>
                        <Link
                            href={href}
                            onClick={onNavigate}
                            aria-current={active ? "page" : undefined}
                            title={collapsed ? m.label : undefined}
                            className={cn(
                                "flex items-center gap-3 rounded-md px-2.5 py-2 text-sm text-sidebar-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-accent-foreground",
                                active && "bg-sidebar-accent font-medium text-sidebar-accent-foreground",
                                collapsed && "justify-center px-0",
                            )}
                        >
                            <m.icon className={cn("size-4 shrink-0", active && "text-sidebar-primary")} aria-hidden="true" />
                            <span className={cn(collapsed && "sr-only")}>{m.label}</span>
                            {!collapsed && m.status === "planned" && (
                                <span className="ml-auto text-[10px] uppercase tracking-wide text-muted-foreground">P{m.phase}</span>
                            )}
                        </Link>
                    </li>
                );
            })}
        </ul>
    );
}

export function Sidebar({ organizationSlug }: { organizationSlug: string }) {
    const { sidebarCollapsed: collapsed, toggleSidebar } = useUIStore();
    return (
        <aside className={cn("sticky top-0 hidden h-dvh shrink-0 flex-col border-r border-sidebar-border bg-sidebar md:flex", collapsed ? "w-16" : "w-60")}>
            <div className={cn("flex h-14 items-center border-b border-sidebar-border px-3", collapsed ? "justify-center" : "justify-between")}>
                {collapsed ? <LogoMark /> : <Logo />}
            </div>
            <nav aria-label="Workspace" className="flex-1 overflow-y-auto p-2">
                <NavList organizationSlug={organizationSlug} collapsed={collapsed} />
            </nav>
            <div className="border-t border-sidebar-border p-2">
                <Button variant="ghost" size="sm" className="w-full" onClick={toggleSidebar} aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}>
                    {collapsed ? <PanelLeftOpen /> : <><PanelLeftClose /> Collapse</>}
                </Button>
            </div>
        </aside>
    );
}

export function MobileNav({ organizationSlug }: { organizationSlug: string }) {
    return (
        <Sheet>
            <SheetTrigger asChild>
                <Button variant="ghost" size="icon" className="md:hidden" aria-label="Open navigation">
                    <MenuIcon />
                </Button>
            </SheetTrigger>
            <SheetContent side="left" className="w-72 bg-sidebar p-3">
                <SheetTitle className="mb-4"><Logo /></SheetTitle>
                <nav aria-label="Workspace">
                    <NavList organizationSlug={organizationSlug} />
                </nav>
            </SheetContent>
        </Sheet>
    );
}
