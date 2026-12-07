import { ProfileSettings } from "@/components/settings/profile";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Profile and security · Settings" };

export default function Page() {
    return <ProfileSettings />;
}
