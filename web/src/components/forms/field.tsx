"use client";

import { Label } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { cn } from "@/lib";
import { useId } from "react";
import type { FieldValues, Path, UseFormSetError } from "react-hook-form";
import { toast } from "sonner";

/** Label + control + hint/error, wired for screen readers. The child receives id and aria props. */
export function Field({ label, error, hint, required, className, children }: {
    label: string;
    error?: string;
    hint?: string;
    required?: boolean;
    className?: string;
    children: (props: { id: string; "aria-invalid": boolean; "aria-describedby"?: string; required?: boolean }) => React.ReactNode;
}) {
    const id = useId();
    const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined;
    return (
        <div className={cn("space-y-1.5", className)}>
            <Label htmlFor={id}>
                {label}
                {required && <span aria-hidden="true" className="text-danger"> *</span>}
            </Label>
            {children({ id, "aria-invalid": Boolean(error), "aria-describedby": describedBy, required })}
            {error ? (
                <p id={`${id}-error`} className="text-xs text-danger">{error}</p>
            ) : hint ? (
                <p id={`${id}-hint`} className="text-xs text-muted-foreground">{hint}</p>
            ) : null}
        </div>
    );
}

/** Maps VALIDATION_ERROR field errors onto the form; anything else becomes a toast. Returns true when handled inline. */
export function applyApiError<T extends FieldValues>(error: unknown, setError?: UseFormSetError<T>, fields?: readonly string[]): boolean {
    if (error instanceof ApiError && setError && error.fieldErrors.length > 0) {
        let placed = false;
        for (const fe of error.fieldErrors) {
            const name = fe.field.split(".")[0]!;
            if (!fields || fields.includes(name)) {
                setError(name as Path<T>, { type: "server", message: fe.message });
                placed = true;
            }
        }
        if (placed) return true;
    }
    toast.error(errorMessage(error));
    return false;
}

export function FormError({ message }: { message?: string }) {
    if (!message) return null;
    return <p role="alert" className="rounded-md border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger">{message}</p>;
}
