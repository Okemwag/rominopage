"use client";

import { ReactNode } from "react";
import DashboardSidebar from "@/components/dashboard/sidebar";
import DashboardHeader from "@/components/dashboard/header";
import { ProtectedRoute } from "@/components/auth/protected-route";
import { RominoWorkspaceProvider } from "@/hooks/use-romino-workspace";

export default function DashboardLayout({ children }: { children: ReactNode }) {
    return (
        <ProtectedRoute>
            <RominoWorkspaceProvider>
                <div className="min-h-screen bg-background">
                    <DashboardSidebar />
                    <div className="lg:pl-64">
                        <DashboardHeader />
                        <main className="py-6 px-4 lg:px-8">
                            {children}
                        </main>
                    </div>
                </div>
            </RominoWorkspaceProvider>
        </ProtectedRoute>
    );
}
