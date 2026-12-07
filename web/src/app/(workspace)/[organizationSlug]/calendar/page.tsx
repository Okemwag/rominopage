import { CalendarPage } from "@/components/crm/tasks/calendar";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Calendar" };

export default function Page() {
    return <CalendarPage />;
}
