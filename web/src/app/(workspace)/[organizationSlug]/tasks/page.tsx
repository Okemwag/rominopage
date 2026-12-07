import { TasksPage } from "@/components/crm/tasks/tasks-page";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Tasks" };

export default function Page() {
    return <TasksPage />;
}
