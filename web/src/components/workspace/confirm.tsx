"use client";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { useState } from "react";

/** Confirmation that states the consequence before a destructive or external action. */
export function ConfirmButton({ title, description, confirmLabel, onConfirm, children, variant = "outline", size = "sm", destructive = true, disabled }: {
    title: string;
    description: string;
    confirmLabel: string;
    onConfirm: () => Promise<unknown> | void;
    children: React.ReactNode;
    variant?: "outline" | "ghost" | "destructive" | "default";
    size?: "sm" | "default" | "icon" | "xs";
    destructive?: boolean;
    disabled?: boolean;
}) {
    const [open, setOpen] = useState(false);
    const [busy, setBusy] = useState(false);
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <Button variant={variant} size={size} onClick={() => setOpen(true)} disabled={disabled}>{children}</Button>
            <DialogContent title={title} description={description}>
                <div className="flex justify-end gap-2">
                    <Button variant="outline" onClick={() => setOpen(false)} disabled={busy}>Cancel</Button>
                    <Button
                        variant={destructive ? "destructive" : "blue"}
                        disabled={busy}
                        onClick={async () => {
                            setBusy(true);
                            try {
                                await onConfirm();
                                setOpen(false);
                            } finally {
                                setBusy(false);
                            }
                        }}
                    >
                        {busy ? "Working…" : confirmLabel}
                    </Button>
                </div>
            </DialogContent>
        </Dialog>
    );
}
