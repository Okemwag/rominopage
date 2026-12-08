"use client";

import { useEffect, useState } from "react";

/** The current time, refreshed every `intervalMs` so reply timers and
 * "overdue" badges change while a page stays open. */
export function useNow(intervalMs = 30_000): number {
    const [now, setNow] = useState(() => Date.now());
    useEffect(() => {
        const id = setInterval(() => setNow(Date.now()), intervalMs);
        return () => clearInterval(id);
    }, [intervalMs]);
    return now;
}
