import { ContactDetail } from "@/components/crm/contacts/contact-detail";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Contact" };

export default async function ContactPage({ params }: { params: Promise<{ contactId: string }> }) {
    const { contactId } = await params;
    return <ContactDetail id={contactId} />;
}
