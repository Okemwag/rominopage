import { ContactsList } from "@/components/crm/contacts/contacts-list";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Contacts" };

export default function ContactsPage() {
    return <ContactsList />;
}
