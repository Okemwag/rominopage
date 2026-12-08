"use client";

import { useOrg } from "@/components/workspace/org-context";
import { cn } from "@/lib";
import Link from "next/link";
import { usePathname } from "next/navigation";

const SECTIONS = [
    { path: "", label: "Organization" },
    { path: "/profile", label: "Profile and security" },
    { path: "/members", label: "Members", perm: "member.read" },
    { path: "/teams", label: "Teams", perm: "member.read" },
    { path: "/roles", label: "Roles", perm: "role.manage" },
    { path: "/pipelines", label: "Pipelines", perm: "deal.read" },
    { path: "/leads", label: "Lead scoring and sources", perm: "lead.read" },
    { path: "/assignment", label: "Assignment and reply time", perm: "lead.assign" },
    { path: "/whatsapp", label: "WhatsApp", perm: "integration.manage" },
    { path: "/integrations", label: "Facebook and Instagram", perm: "integration.manage" },
    { path: "/web-forms", label: "Website forms", perm: ["integration.manage", "campaign.manage"] },
    { path: "/custom-fields", label: "Custom fields" },
    { path: "/data", label: "Import and export" },
    { path: "/audit", label: "Audit log", perm: "audit.read" },
] as const;

export function SettingsNav() {
    const { href, can } = useOrg();
    const pathname = usePathname();
    return (
        <nav aria-label="Settings" className="-mx-4 overflow-x-auto px-4 lg:sticky lg:top-20 lg:mx-0 lg:self-start lg:overflow-visible lg:px-0">
            <ul className="flex gap-1 lg:flex-col">
                {SECTIONS.filter((s) => !("perm" in s) || (Array.isArray(s.perm) ? s.perm.some((p) => can(p)) : can(s.perm as string))).map((s) => {
                    const target = href(`/settings${s.path}`);
                    const active = s.path === "" ? pathname === target : pathname === target || pathname.startsWith(`${target}/`);
                    return (
                        <li key={s.path}>
                            <Link href={target} aria-current={active ? "page" : undefined}
                                className={cn("block whitespace-nowrap rounded-md px-3 py-2 text-sm", active ? "bg-muted font-medium text-foreground" : "text-muted-foreground hover:bg-muted/60 hover:text-foreground")}>
                                {s.label}
                            </Link>
                        </li>
                    );
                })}
            </ul>
        </nav>
    );
}

/** Shown when a section needs a permission the member lacks; the API enforces it regardless. */
export function NoAccess({ what }: { what: string }) {
    return <p className="rounded-xl border border-border p-6 text-sm text-muted-foreground">You don’t have permission to manage {what}. Ask an owner or admin.</p>;
}
