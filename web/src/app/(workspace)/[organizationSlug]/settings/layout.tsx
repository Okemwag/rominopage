import { SettingsNav } from "@/components/settings/nav";

export default function SettingsLayout({ children }: { children: React.ReactNode }) {
    return (
        <div className="grid gap-6 lg:grid-cols-[13rem_minmax(0,1fr)]">
            <SettingsNav />
            <div className="min-w-0">{children}</div>
        </div>
    );
}
