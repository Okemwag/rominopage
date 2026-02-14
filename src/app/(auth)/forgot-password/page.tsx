"use client";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import Link from "next/link";
import { useState } from "react";
import { ArrowLeftIcon } from "lucide-react";

export default function ForgotPasswordPage() {
    const [email, setEmail] = useState("");
    const [submitted, setSubmitted] = useState(false);

    const handleSubmit = (e: React.FormEvent) => {
        e.preventDefault();
        // Handle password reset logic here
        console.log("Password reset for:", email);
        setSubmitted(true);
    };

    if (submitted) {
        return (
            <div className="w-full space-y-6 text-center">
                <div className="space-y-2">
                    <h1 className="text-3xl font-bold">Check your email</h1>
                    <p className="text-muted-foreground">
                        We&apos;ve sent a password reset link to
                    </p>
                    <p className="font-medium">{email}</p>
                </div>

                <div className="space-y-4">
                    <p className="text-sm text-muted-foreground">
                        Didn&apos;t receive the email? Check your spam folder or
                    </p>
                    <Button
                        variant="outline"
                        onClick={() => setSubmitted(false)}
                        className="w-full"
                    >
                        Try another email
                    </Button>
                </div>

                <Link
                    href="/login"
                    className="inline-flex items-center gap-2 text-sm text-muted-foreground hover:text-foreground transition-colors"
                >
                    <ArrowLeftIcon className="w-4 h-4" />
                    Back to login
                </Link>
            </div>
        );
    }

    return (
        <div className="w-full space-y-6">
            <div className="space-y-2 text-center">
                <h1 className="text-3xl font-bold">Reset your password</h1>
                <p className="text-muted-foreground">
                    Enter your email and we&apos;ll send you a reset link
                </p>
            </div>

            <form onSubmit={handleSubmit} className="space-y-4">
                <div className="space-y-2">
                    <Label htmlFor="email">Email</Label>
                    <Input
                        id="email"
                        type="email"
                        placeholder="name@example.com"
                        value={email}
                        onChange={(e) => setEmail(e.target.value)}
                        required
                    />
                </div>

                <Button type="submit" className="w-full" size="lg">
                    Send reset link
                </Button>
            </form>

            <Link
                href="/login"
                className="inline-flex items-center gap-2 text-sm text-muted-foreground hover:text-foreground transition-colors w-full justify-center"
            >
                <ArrowLeftIcon className="w-4 h-4" />
                Back to login
            </Link>
        </div>
    );
}
