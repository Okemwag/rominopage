"use client";

import { createContext, useContext, ReactNode, useEffect, useMemo, useState } from "react";
import { AuthUser } from "@/lib/romino-state";

interface AuthContextType {
    isLoading: boolean;
    isAuthenticated: boolean;
    user: AuthUser | null;
    login: (email: string, password: string) => Promise<void>;
    signup: (name: string, email: string, password: string) => Promise<void>;
    logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

async function requestJson<T>(input: RequestInfo, init?: RequestInit) {
    const response = await fetch(input, {
        ...init,
        headers: {
            "Content-Type": "application/json",
            ...(init?.headers ?? {}),
        },
        credentials: "include",
        cache: "no-store",
    });

    const payload = await response.json();

    if (!response.ok) {
        throw new Error(payload.error ?? "Request failed.");
    }

    return payload as T;
}

export function AuthProvider({ children }: { children: ReactNode }) {
    const [isLoading, setIsLoading] = useState(true);
    const [user, setUser] = useState<AuthUser | null>(null);

    useEffect(() => {
        requestJson<{ user: AuthUser | null }>("/api/auth/session", {
            method: "GET",
        })
            .then((payload) => {
                setUser(payload.user);
            })
            .catch(() => {
                setUser(null);
            })
            .finally(() => {
                setIsLoading(false);
            });
    }, []);

    const login = async (email: string, password: string) => {
        const payload = await requestJson<{ user: AuthUser }>("/api/auth/login", {
            method: "POST",
            body: JSON.stringify({ email, password }),
        });

        setUser(payload.user);
    };

    const signup = async (name: string, email: string, password: string) => {
        const payload = await requestJson<{ user: AuthUser }>("/api/auth/signup", {
            method: "POST",
            body: JSON.stringify({ name, email, password }),
        });

        setUser(payload.user);
    };

    const logout = async () => {
        await requestJson<{ success: boolean }>("/api/auth/logout", {
            method: "POST",
            body: JSON.stringify({}),
        });
        setUser(null);
    };

    const value = useMemo(
        () => ({
            isLoading,
            isAuthenticated: !!user,
            user,
            login,
            signup,
            logout,
        }),
        [isLoading, user],
    );

    return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
    const context = useContext(AuthContext);
    if (context === undefined) {
        throw new Error("useAuth must be used within an AuthProvider");
    }
    return context;
}
