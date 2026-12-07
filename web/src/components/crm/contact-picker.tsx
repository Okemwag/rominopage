"use client";

import { Input } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { api, unwrap, unwrapList } from "@/lib/api/client";
import { cn } from "@/lib";
import { useQuery } from "@tanstack/react-query";
import { X } from "lucide-react";
import { useEffect, useId, useState } from "react";

export type PickedContact = { id: string; display_name: string };

/** Searchable contact combobox (ARIA 1.2 pattern): type to search, arrows to move, Enter to choose. */
export function ContactPicker({ value, onChange, id, invalid }: { value: PickedContact | null; onChange: (c: PickedContact | null) => void; id?: string; invalid?: boolean }) {
    const { path, orgId } = useOrg();
    const listId = useId();
    const [text, setText] = useState("");
    const [q, setQ] = useState("");
    const [open, setOpen] = useState(false);
    const [active, setActive] = useState(0);
    useEffect(() => {
        const t = window.setTimeout(() => setQ(text.trim()), 250);
        return () => window.clearTimeout(t);
    }, [text]);
    const results = useQuery({
        queryKey: ["org", orgId, "contacts", "picker", q],
        queryFn: async () => (await unwrapList(api.GET("/v1/organizations/{organization_id}/contacts", { params: { path, query: { q, limit: 8 } } }))).items,
        enabled: open && q.length >= 2,
    });
    const items = results.data ?? [];

    if (value) {
        return (
            <div className="flex h-10 items-center justify-between rounded-md border border-input px-3 text-sm">
                <span className="truncate">{value.display_name}</span>
                <button type="button" aria-label={`Clear ${value.display_name}`} onClick={() => onChange(null)} className="rounded p-1 hover:bg-muted"><X className="size-4" /></button>
            </div>
        );
    }
    return (
        <div className="relative">
            <Input
                id={id}
                role="combobox"
                aria-expanded={open && items.length > 0}
                aria-controls={listId}
                aria-autocomplete="list"
                aria-invalid={invalid}
                aria-activedescendant={open && items[active] ? `${listId}-${active}` : undefined}
                placeholder="Search by name, phone or email"
                value={text}
                onChange={(e) => { setText(e.target.value); setOpen(true); setActive(0); }}
                onFocus={() => setOpen(true)}
                onBlur={() => window.setTimeout(() => setOpen(false), 150)}
                onKeyDown={(e) => {
                    if (e.key === "ArrowDown") { e.preventDefault(); setActive((a) => Math.min(a + 1, items.length - 1)); }
                    if (e.key === "ArrowUp") { e.preventDefault(); setActive((a) => Math.max(a - 1, 0)); }
                    if (e.key === "Enter" && items[active]) { e.preventDefault(); onChange(items[active]); setOpen(false); }
                    if (e.key === "Escape") setOpen(false);
                }}
            />
            {open && q.length >= 2 && (
                <ul id={listId} role="listbox" className="absolute z-50 mt-1 max-h-64 w-full overflow-y-auto rounded-md border border-border bg-popover p-1 shadow-lg">
                    {items.length === 0 && <li className="px-2 py-2 text-sm text-muted-foreground">{results.isFetching ? "Searching…" : "No matching contacts."}</li>}
                    {items.map((c, i) => (
                        <li
                            key={c.id}
                            id={`${listId}-${i}`}
                            role="option"
                            aria-selected={i === active}
                            onMouseDown={(e) => { e.preventDefault(); onChange(c); setOpen(false); }}
                            className={cn("cursor-pointer rounded px-2 py-2 text-sm", i === active && "bg-accent")}
                        >
                            <span className="font-medium">{c.display_name}</span> <span className="text-muted-foreground">{c.primary_phone || c.primary_email}</span>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}

/** Loads a contact by id (for links like ?contact_id=). */
export function useContactById(contactId: string | null | undefined) {
    const { path, orgId } = useOrg();
    return useQuery({
        queryKey: ["org", orgId, "contacts", "detail", contactId],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/contacts/{contact_id}", { params: { path: { ...path, contact_id: contactId! } } })),
        enabled: Boolean(contactId),
    });
}
