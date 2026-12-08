import { WhatsAppSettings } from "@/components/settings/whatsapp";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "WhatsApp · Settings" };

export default function WhatsAppSettingsPage() {
    return <WhatsAppSettings />;
}
