"use client";

import { cn } from "@/lib";
import { WORKSPACE_A11Y } from "@/lib/a11y";

import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { LiveUpdates } from "@/components/workspace/live-updates";
import { MobileNav, Sidebar } from "@/components/workspace/sidebar";
import { EmptyState, QueryError } from "@/components/workspace/states";
import { OrgProvider, useOrg, useWorkspaceLoad } from "@/components/workspace/org-context";
import { api, unwrap } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { initials } from "@/lib/format";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, Building, Check, ChevronsUpDown, LogOut, Plus, ShieldCheck, UserRound } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

export function WorkspaceShell({ slug, children }: { slug: string; children: React.ReactNode }) {
    const load = useWorkspaceLoad(slug);
    if (load.state === "loading") {
        return (
            <div role="status" aria-live="polite" className="flex min-h-dvh items-center justify-center">
                <div className="size-8 animate-spin rounded-full border-2 border-border border-t-brand" />
                <span className="sr-only">Loading workspace</span>
            </div>
        );
    }
    if (load.state === "not-found") {
        return (
            <main id="main" className="mx-auto flex min-h-dvh max-w-md items-center p-6">
                <EmptyState
                    icon={Building}
                    title="Workspace not found"
                    description={`You aren't a member of “${slug}”, or it no longer exists.`}
                    action={<Button asChild variant="outline"><Link href="/app">Go to my workspace</Link></Button>}
                />
            </main>
        );
    }
    if (load.state === "error") {
        return <main id="main" className="mx-auto flex min-h-dvh max-w-md items-center p-6"><QueryError error={load.error} retry={load.retry} className="w-full" /></main>;
    }
    return (
        <OrgProvider value={load.value}>
            <LiveUpdates />
            <div className="flex min-h-dvh">
                <Sidebar organizationSlug={slug} />
                <div className="flex min-w-0 flex-1 flex-col">
                    <header className="sticky top-0 z-30 flex h-16 items-center gap-2 border-b border-border bg-background/90 px-3 backdrop-blur md:px-6">
                        <MobileNav organizationSlug={slug} />
                        <OrganizationSwitcher />
                        <div className="ml-auto flex items-center gap-1">
                            <NotificationBell />
                            <AccountMenu />
                        </div>
                    </header>
                    <VerifyEmailBanner />
                    <main id="main" className={cn("flex-1 px-4 py-6 md:px-8 md:py-8 xl:px-10", WORKSPACE_A11Y)}><div className="mx-auto w-full max-w-[90rem]">{children}</div></main>
                </div>
            </div>
        </OrgProvider>
    );
}

function OrganizationSwitcher() {
    const { org, organizations } = useOrg();
    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="sm" className="min-w-0 max-w-[60vw] justify-start hover:translate-y-0" aria-label={`Organization: ${org.name}. Switch organization`}>
                    <span className="truncate font-medium">{org.name}</span>
                    <ChevronsUpDown className="text-muted-foreground" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-64">
                <DropdownMenuLabel>Your organizations</DropdownMenuLabel>
                {organizations.filter((o) => o.status === "active").map((o) => (
                    <DropdownMenuItem key={o.id} asChild>
                        <Link href={`/${o.slug}/dashboard`}>
                            <span className="min-w-0 flex-1 truncate">{o.name}</span>
                            <span className="text-xs text-muted-foreground">{o.role_name}</span>
                            {o.id === org.id && <Check aria-label="Current" />}
                        </Link>
                    </DropdownMenuItem>
                ))}
                <DropdownMenuSeparator />
                <DropdownMenuItem asChild>
                    <Link href="/onboarding"><Plus /> New organization</Link>
                </DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

function NotificationBell() {
    const { path, href } = useOrg();
    const { data } = useQuery({
        queryKey: ["org", path.organization_id, "notifications", "unread"],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/notifications", { params: { path, query: { unread: "true" } } })),
        refetchInterval: 60_000,
    });
    const unread = data?.unread_count ?? 0;
    return (
        <Button asChild variant="ghost" size="iconlg" className="relative hover:translate-y-0">
            <Link href={href("/notifications")} aria-label={unread ? `Notifications, ${unread} unread` : "Notifications"}>
                <Bell />
                {unread > 0 && (
                    <span aria-hidden="true" className="absolute right-1.5 top-1.5 min-w-4 rounded-full bg-danger px-1 text-center text-[10px] font-semibold leading-4 text-white">
                        {unread > 99 ? "99+" : unread}
                    </span>
                )}
            </Link>
        </Button>
    );
}

function AccountMenu() {
    const { me, org, href } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const logout = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/auth/logout")),
        onSuccess: () => {
            queryClient.clear();
            router.replace("/login");
        },
        onError: (e) => toast.error(errorMessage(e)),
    });
    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <button className="flex size-10 items-center justify-center rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand" aria-label={`Account menu for ${me.full_name}`}>
                    <span className="flex size-8 items-center justify-center rounded-full bg-brand/20 text-xs font-semibold text-brand">{initials(me.full_name)}</span>
                </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent>
                <div className="px-2 py-1.5">
                    <p className="truncate text-sm font-medium">{me.full_name}</p>
                    <p className="truncate text-xs text-muted-foreground">{me.email} · {org.role}</p>
                </div>
                <DropdownMenuSeparator />
                <DropdownMenuItem asChild><Link href={href("/settings/profile")}><UserRound /> Profile</Link></DropdownMenuItem>
                <DropdownMenuItem asChild><Link href={href("/settings/profile")}><ShieldCheck /> Security and sessions</Link></DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem onSelect={() => logout.mutate()}><LogOut /> Sign out</DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

function VerifyEmailBanner() {
    const { me } = useOrg();
    const resend = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/auth/resend-verification")),
        onSuccess: () => toast.success(`We sent a new link to ${me.email}.`),
        onError: (e) => toast.error(errorMessage(e)),
    });
    if (me.email_verified_at) return null;
    return (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-warning/30 bg-warning/10 px-4 py-2 text-sm">
            <span>Confirm your email address ({me.email}) to turn on two-step sign-in and keep your account recoverable.</span>
            <button type="button" className="font-medium underline underline-offset-4" disabled={resend.isPending} onClick={() => resend.mutate()}>
                {resend.isPending ? "Sending…" : "Resend link"}
            </button>
        </div>
    );
}
