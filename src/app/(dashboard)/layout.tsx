"use client";

import { ReactNode } from "react";
import DashboardSidebar from "@/components/dashboard/sidebar";
import DashboardHeader from "@/components/dashboard/header";
import { AuthProvider } from "@/contexts/auth-context";
import { ProtectedRoute } from "@/components/auth/protected-route";

export default function DashboardLayout({ children }: { children: ReactNode }) {
    return (
        <AuthProvider>
            <ProtectedRoute>
                <div className="min-h-screen bg-background">
                    <DashboardSidebar />
                    <div className="lg:pl-64">
                        <DashboardHeader />
                        <main className="py-6 px-4 lg:px-8">
                            {children}
                        </main>
                    </div>
                </div>
            </ProtectedRoute>
        </AuthProvider>
    );
}
