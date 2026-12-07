"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback, useMemo } from "react";

/** List filters kept in the URL so views are shareable and survive reloads. */
export function useFilters<K extends string>(keys: readonly K[]) {
    const params = useSearchParams();
    const router = useRouter();
    const pathname = usePathname();
    const values = useMemo(() => Object.fromEntries(keys.map((k) => [k, params.get(k) ?? ""])) as Record<K, string>, [params, keys]);
    const set = useCallback(
        (patch: Partial<Record<K, string>>) => {
            const next = new URLSearchParams(params.toString());
            for (const [k, v] of Object.entries(patch) as [K, string | undefined][]) {
                if (v) next.set(k, v);
                else next.delete(k);
            }
            const qs = next.toString();
            router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
        },
        [params, pathname, router],
    );
    /** Only the non-empty values, ready for an API query. */
    const query = useMemo(() => Object.fromEntries(Object.entries(values).filter(([, v]) => v !== "")) as Partial<Record<K, string>>, [values]);
    return { values, set, query };
}
