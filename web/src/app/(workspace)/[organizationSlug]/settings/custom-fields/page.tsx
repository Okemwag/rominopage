import { CustomFieldsSettings } from "@/components/settings/custom-fields";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Custom fields · Settings" };

export default function Page() {
    return <CustomFieldsSettings />;
}
