"use client";

import { cn } from "@/lib";
import { 
    LayoutDashboardIcon, 
    ActivityIcon, 
    UsersIcon, 
    SettingsIcon, 
    BellIcon,
    TrendingUpIcon,
    ZapIcon,
    FileTextIcon,
    PlugIcon,
    WorkflowIcon,
    SendIcon,
    XIcon
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import Icons from "../global/icons";
import { useState } from "react";
import { Button } from "../ui/button";

const navigation = [
    { name: "Dashboard", href: "/dashboard", icon: LayoutDashboardIcon },
    { name: "Behavioral Signals", href: "/dashboard/signals", icon: ActivityIcon },
    { name: "Users", href: "/dashboard/users", icon: UsersIcon },
    { name: "Resolutions", href: "/dashboard/resolutions", icon: ZapIcon },
    { name: "Analytics", href: "/dashboard/analytics", icon: TrendingUpIcon },
    { name: "Reports", href: "/dashboard/reports", icon: FileTextIcon },
    { name: "Notifications", href: "/dashboard/notifications", icon: BellIcon },
    { name: "Integrations", href: "/dashboard/integrations", icon: PlugIcon },
    { name: "Playbooks", href: "/dashboard/playbooks", icon: WorkflowIcon },
    { name: "Connectors", href: "/dashboard/connectors", icon: SendIcon },
    { name: "Settings", href: "/dashboard/settings", icon: SettingsIcon },
];

const DashboardSidebar = () => {
    const pathname = usePathname();
    const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

    return (
        <>
            {/* Mobile Sidebar */}
            {mobileMenuOpen && (
                <div className="fixed inset-0 z-50 lg:hidden">
                    <div className="fixed inset-0 bg-background/80 backdrop-blur-sm" onClick={() => setMobileMenuOpen(false)} />
                    <div className="fixed inset-y-0 left-0 w-64 bg-background border-r border-border">
                        <div className="flex items-center justify-between h-16 px-6 border-b border-border">
                            <div className="flex items-center gap-2">
                                <Icons.icon className="w-8" />
                                <span className="text-xl font-semibold">Romino</span>
                            </div>
                            <Button variant="ghost" size="icon" onClick={() => setMobileMenuOpen(false)}>
                                <XIcon className="h-5 w-5" />
                            </Button>
                        </div>
                        <nav className="p-4">
                            <ul className="space-y-1">
                                {navigation.map((item) => {
                                    const isActive = pathname === item.href;
                                    return (
                                        <li key={item.name}>
                                            <Link
                                                href={item.href}
                                                onClick={() => setMobileMenuOpen(false)}
                                                className={cn(
                                                    "group flex gap-x-3 rounded-lg p-2 text-sm leading-6 font-medium transition-all",
                                                    isActive
                                                        ? "bg-blue-500/10 text-blue-500"
                                                        : "text-muted-foreground hover:text-foreground hover:bg-accent"
                                                )}
                                            >
                                                <item.icon
                                                    className={cn(
                                                        "h-5 w-5 shrink-0",
                                                        isActive ? "text-blue-500" : "text-muted-foreground group-hover:text-foreground"
                                                    )}
                                                />
                                                {item.name}
                                            </Link>
                                        </li>
                                    );
                                })}
                            </ul>
                        </nav>
                    </div>
                </div>
            )}

            {/* Desktop Sidebar */}
            <div className="hidden lg:fixed lg:inset-y-0 lg:z-50 lg:flex lg:w-64 lg:flex-col">
                <div className="flex grow flex-col gap-y-5 overflow-y-auto border-r border-border bg-background/95 backdrop-blur-sm px-6 pb-4">
                    <div className="flex h-16 shrink-0 items-center gap-2">
                        <Icons.icon className="w-8" />
                        <span className="text-xl font-semibold">Romino</span>
                    </div>
                    <nav className="flex flex-1 flex-col">
                        <ul role="list" className="flex flex-1 flex-col gap-y-7">
                            <li>
                                <ul role="list" className="-mx-2 space-y-1">
                                    {navigation.map((item) => {
                                        const isActive = pathname === item.href;
                                        return (
                                            <li key={item.name}>
                                                <Link
                                                    href={item.href}
                                                    className={cn(
                                                        "group flex gap-x-3 rounded-lg p-2 text-sm leading-6 font-medium transition-all",
                                                        isActive
                                                            ? "bg-blue-500/10 text-blue-500"
                                                            : "text-muted-foreground hover:text-foreground hover:bg-accent"
                                                    )}
                                                >
                                                    <item.icon
                                                        className={cn(
                                                            "h-5 w-5 shrink-0",
                                                            isActive ? "text-blue-500" : "text-muted-foreground group-hover:text-foreground"
                                                        )}
                                                    />
                                                    {item.name}
                                                </Link>
                                            </li>
                                        );
                                    })}
                                </ul>
                            </li>
                        </ul>
                    </nav>
                </div>
            </div>
        </>
    );
};

export default DashboardSidebar;
