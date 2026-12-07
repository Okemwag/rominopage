import { NotificationsPage } from "@/components/crm/notifications";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Notifications" };

export default function Page() {
    return <NotificationsPage />;
}
