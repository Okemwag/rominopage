"use client";

import { Logo, LogoMark } from "@/components/global/logo";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { MODULE_GROUPS, WORKSPACE_MODULES, type WorkspaceModule } from "@/constants/workspace";
import { cn } from "@/lib";
import { useInboxCounts } from "@/components/inbox/data";
import { useUIStore } from "@/stores/ui-store";
import { ChevronDown, MenuIcon, PanelLeftClose, PanelLeftOpen, Sparkles } from "lucide-react";
import { useId, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";

/** Unread conversations waiting for the member (theirs, plus unassigned for assigners). */
function InboxBadge({ collapsed }: { collapsed?: boolean }) {
    const counts = useInboxCounts();
    const n = (counts.data?.unread_mine ?? 0) + (counts.data?.unread_unassigned ?? 0);
    if (!n) return null;
    return (
        <span className={cn("rounded-full bg-success px-1.5 text-center text-[11px] font-semibold leading-5 text-background tabular-nums", collapsed ? "absolute right-1 top-1 min-w-4 text-[10px] leading-4" : "ml-auto min-w-5")}>
            {n > 99 ? "99+" : n}<span className="sr-only"> unread conversations</span>
        </span>
    );
}

function NavItem({ module: m, organizationSlug, collapsed, onNavigate }: { module: WorkspaceModule; organizationSlug: string; collapsed?: boolean; onNavigate?: () => void }) {
    const pathname = usePathname();
    const href = `/${organizationSlug}/${m.slug}`;
    const active = pathname === href || pathname.startsWith(`${href}/`);
    const planned = m.status === "planned";
    return (
        <li>
            <Link
                href={href}
                onClick={onNavigate}
                aria-current={active ? "page" : undefined}
                title={collapsed ? m.label : undefined}
                className={cn(
                    "group flex min-h-11 items-center gap-3.5 rounded-lg px-3 py-2.5 text-[15px] text-sidebar-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-accent-foreground",
                    active && "bg-sidebar-accent font-medium text-sidebar-accent-foreground",
                    planned && !active && "text-muted-foreground",
                    collapsed && "relative justify-center px-0",
                )}
            >
                <m.icon className={cn("size-5 shrink-0", active ? "text-sidebar-primary" : "text-muted-foreground group-hover:text-sidebar-accent-foreground")} aria-hidden="true" />
                <span className={cn("truncate", collapsed && "sr-only")}>{m.label}</span>
                {!collapsed && planned && <span className="ml-auto text-[10px] font-medium uppercase tracking-wide text-muted-foreground">P{m.phase}</span>}
                {m.slug === "inbox" && !planned && <InboxBadge collapsed={collapsed} />}
            </Link>
        </li>
    );
}

/**
 * Available modules grouped (Sell, Grow, Money, Workspace); modules still to
 * come sit in one collapsed "Coming soon" section so the working ones fit.
 */
function NavList({ organizationSlug, collapsed, onNavigate }: { organizationSlug: string; collapsed?: boolean; onNavigate?: () => void }) {
    const pathname = usePathname();
    const planned = WORKSPACE_MODULES.filter((m) => m.status === "planned");
    const onPlanned = planned.some((m) => pathname.startsWith(`/${organizationSlug}/${m.slug}`));
    const [expanded, setExpanded] = useState(false);
    // Always open while you're on a planned module's page.
    const showPlanned = expanded || onPlanned;
    // Desktop and mobile navs can both be mounted: ids must be unique.
    const uid = useId();
    const item = (m: WorkspaceModule) => <NavItem key={m.slug} module={m} organizationSlug={organizationSlug} collapsed={collapsed} onNavigate={onNavigate} />;
    return (
        <div className="space-y-6">
            {MODULE_GROUPS.map((g) => {
                const modules = WORKSPACE_MODULES.filter((m) => m.group === g.key && m.status === "available");
                if (modules.length === 0) return null;
                return (
                    <section key={g.key} aria-labelledby={collapsed ? undefined : `${uid}-${g.key}`} aria-label={collapsed ? g.label : undefined}>
                        {collapsed ? <div className="mx-3 mb-2 border-t border-sidebar-border" aria-hidden="true" /> : (
                            <p id={`${uid}-${g.key}`} className="mb-2 px-3 text-[11px] font-semibold uppercase tracking-[0.08em] text-muted-foreground">{g.label}</p>
                        )}
                        <ul className="space-y-1">{modules.map(item)}</ul>
                    </section>
                );
            })}
            {planned.length > 0 && (
                <section>
                    <button type="button" aria-expanded={showPlanned} aria-controls={`${uid}-planned`} onClick={() => setExpanded(!showPlanned)}
                        title={collapsed ? "Coming soon" : undefined}
                        className={cn("flex min-h-11 w-full items-center gap-3.5 rounded-lg px-3 text-[11px] font-semibold uppercase tracking-[0.08em] text-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground", collapsed && "justify-center px-0")}>
                        <Sparkles className="size-5 shrink-0" aria-hidden="true" />
                        <span className={cn(collapsed && "sr-only")}>Coming soon</span>
                        {!collapsed && <span className="rounded-full bg-muted px-2 py-0.5 text-[10px] tabular-nums">{planned.length}</span>}
                        <ChevronDown className={cn("ml-auto size-4 transition-transform", showPlanned && "rotate-180", collapsed && "hidden")} aria-hidden="true" />
                    </button>
                    {showPlanned && <ul id={`${uid}-planned`} className="mt-1 space-y-1">{planned.map(item)}</ul>}
                </section>
            )}
        </div>
    );
}

export function Sidebar({ organizationSlug }: { organizationSlug: string }) {
    const { sidebarCollapsed: collapsed, toggleSidebar } = useUIStore();
    return (
        <aside className={cn("sticky top-0 hidden h-dvh shrink-0 flex-col border-r border-sidebar-border bg-sidebar md:flex", collapsed ? "w-20" : "w-72")}>
            <div className={cn("flex h-16 items-center border-b border-sidebar-border px-5", collapsed ? "justify-center px-0" : "justify-between")}>
                {collapsed ? <LogoMark /> : <Logo />}
            </div>
            <nav aria-label="Workspace" className="flex-1 overflow-y-auto px-3 py-5">
                <NavList organizationSlug={organizationSlug} collapsed={collapsed} />
            </nav>
            <div className="border-t border-sidebar-border p-3">
                <Button variant="ghost" className="h-11 w-full" onClick={toggleSidebar} aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}>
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
            <SheetContent side="left" className="w-80 overflow-y-auto bg-sidebar px-4 py-5">
                <SheetTitle className="mb-6 px-1"><Logo /></SheetTitle>
                <nav aria-label="Workspace">
                    <NavList organizationSlug={organizationSlug} />
                </nav>
            </SheetContent>
        </Sheet>
    );
}
