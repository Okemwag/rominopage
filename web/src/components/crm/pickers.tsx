"use client";

import { Select } from "@/components/ui/input";
import { useMembers, usePipelines } from "@/lib/api/hooks";
import { humanize } from "@/lib/format";
import { forwardRef, useEffect, useRef } from "react";

type SelectProps = React.SelectHTMLAttributes<HTMLSelectElement>;

/** Active members as owner options; value is the membership id. */
/** AUTO_ASSIGN is an OwnerSelect value meaning "let the assignment rules pick". */
export const AUTO_ASSIGN = "auto";

export const OwnerSelect = forwardRef<HTMLSelectElement, SelectProps & { emptyLabel?: string; allowAuto?: boolean }>(({ emptyLabel = "Unassigned", allowAuto, ...props }, ref) => {
    const members = useMembers();
    return (
        <Select ref={ref} {...props}>
            <option value="">{members.isPending ? "Loading…" : emptyLabel}</option>
            {allowAuto && <option value={AUTO_ASSIGN}>Use assignment rules</option>}
            {members.data?.filter((m) => m.status === "active").map((m) => <option key={m.id} value={m.id}>{m.full_name}</option>)}
        </Select>
    );
});
OwnerSelect.displayName = "OwnerSelect";

export const EnumSelect = forwardRef<HTMLSelectElement, SelectProps & { values: readonly string[]; emptyLabel?: string }>(({ values, emptyLabel, ...props }, ref) => (
    <Select ref={ref} {...props}>
        {emptyLabel !== undefined && <option value="">{emptyLabel}</option>}
        {values.map((v) => <option key={v} value={v}>{humanize(v)}</option>)}
    </Select>
));
EnumSelect.displayName = "EnumSelect";

export const PipelineSelect = forwardRef<HTMLSelectElement, SelectProps>((props, ref) => {
    const pipelines = usePipelines();
    return (
        <Select ref={ref} {...props}>
            {pipelines.data?.filter((p) => p.is_active).map((p) => <option key={p.id} value={p.id}>{p.name}{p.is_default ? " (default)" : ""}</option>)}
        </Select>
    );
});
PipelineSelect.displayName = "PipelineSelect";

/** Search box that reports its value after typing pauses. */
export function SearchInput({ value, onChange, label, placeholder }: { value: string; onChange: (v: string) => void; label: string; placeholder?: string }) {
    const timer = useRef<number | undefined>(undefined);
    useEffect(() => () => window.clearTimeout(timer.current), []);
    return (
        <input
            type="search"
            aria-label={label}
            placeholder={placeholder ?? label}
            defaultValue={value}
            onChange={(e) => {
                const v = e.target.value;
                window.clearTimeout(timer.current);
                timer.current = window.setTimeout(() => onChange(v), 300);
            }}
            className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand sm:w-72"
        />
    );
}
