"use client";

import { createContext, useContext, ReactNode } from "react";

interface AuthContextType {
    isAuthenticated: boolean;
    user: null | { id: string; email: string; name: string };
    login: (email: string, password: string) => Promise<void>;
    logout: () => void;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

export function AuthProvider({ children }: { children: ReactNode }) {
    // TODO: Implement actual authentication logic
    const isAuthenticated = false;
    const user = null;

    const login = async (email: string, password: string) => {
        // TODO: Implement login logic
        console.log("Login:", email, password);
    };

    const logout = () => {
        // TODO: Implement logout logic
        console.log("Logout");
    };

    return (
        <AuthContext.Provider value={{ isAuthenticated, user, login, logout }}>
            {children}
        </AuthContext.Provider>
    );
}

export function useAuth() {
    const context = useContext(AuthContext);
    if (context === undefined) {
        throw new Error("useAuth must be used within an AuthProvider");
    }
    return context;
}
