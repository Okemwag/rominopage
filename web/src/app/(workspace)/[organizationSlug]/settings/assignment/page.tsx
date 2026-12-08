import { AssignmentSettings } from "@/components/settings/assignment";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Assignment · Settings" };

export default function AssignmentPage() {
    return <AssignmentSettings />;
}
