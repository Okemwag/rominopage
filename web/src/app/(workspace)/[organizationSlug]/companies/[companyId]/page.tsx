import { CompanyDetail } from "@/components/crm/companies/companies";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Company" };

export default async function CompanyPage({ params }: { params: Promise<{ companyId: string }> }) {
    const { companyId } = await params;
    return <CompanyDetail id={companyId} />;
}
