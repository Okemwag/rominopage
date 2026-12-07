"use client";

import { Button } from "@/components/ui/button";

export default function WorkspaceError({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
    return (
        <div role="alert" className="mx-auto max-w-md rounded-xl border border-danger/40 bg-danger/5 p-6 text-center">
            <h2 className="font-semibold">Something went wrong</h2>
            <p className="mt-2 text-sm text-muted-foreground">This page failed to load. Try again; if it keeps happening, check that the API is running.</p>
            <Button className="mt-4" variant="outline" onClick={reset}>Try again</Button>
        </div>
    );
}
