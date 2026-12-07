import { CompaniesList } from "@/components/crm/companies/companies";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Companies" };

export default function CompaniesPage() {
    return <CompaniesList />;
}
