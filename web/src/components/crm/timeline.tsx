"use client";

import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Textarea } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, LoadMore, QueryError } from "@/components/workspace/states";
import { api, unwrap, unwrapList } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { usePagedList } from "@/lib/api/hooks";
import { formatDateTime, relativeTime } from "@/lib/format";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Activity, StickyNote } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

export type EntityType = "contact" | "company" | "lead" | "deal";

/** Activity timeline with notes for one record (spec §18). */
export function Timeline({ entityType, entityId }: { entityType: EntityType; entityId: string }) {
    const { path, orgId, org } = useOrg();
    const queryClient = useQueryClient();
    const key = ["timeline", entityType, entityId];
    const list = usePagedList(key, (cursor) =>
        unwrapList(api.GET("/v1/organizations/{organization_id}/timeline", { params: { path, query: { entity_type: entityType, entity_id: entityId, cursor, limit: 30 } } })),
    );
    const [body, setBody] = useState("");
    const refresh = () => queryClient.invalidateQueries({ queryKey: ["org", orgId, ...key] });
    const add = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/organizations/{organization_id}/notes", { params: { path }, body: { entity_type: entityType, entity_id: entityId, body: body.trim() } })),
        onSuccess: () => {
            setBody("");
            refresh();
        },
        onError: (e) => toast.error(errorMessage(e)),
    });

    return (
        <Card>
            <CardHeader title="Activity" />
            <div className="p-4">
                {(
                    <form
                        className="mb-5 space-y-2"
                        onSubmit={(e) => {
                            e.preventDefault();
                            if (body.trim()) add.mutate();
                        }}
                    >
                        <label htmlFor={`note-${entityId}`} className="sr-only">Add a note</label>
                        <Textarea id={`note-${entityId}`} value={body} onChange={(e) => setBody(e.target.value)} placeholder="Add a note: what was discussed, what's next…" maxLength={10000} />
                        <div className="flex justify-end">
                            <Button type="submit" size="sm" variant="blue" disabled={add.isPending || !body.trim()}>{add.isPending ? "Saving…" : "Add note"}</Button>
                        </div>
                    </form>
                )}
                {list.isPending ? (
                    <ListSkeleton rows={3} />
                ) : list.isError ? (
                    <QueryError error={list.error} retry={() => list.refetch()} />
                ) : list.items.length === 0 ? (
                    <p className="text-sm text-muted-foreground">No activity yet.</p>
                ) : (
                    <ol className="space-y-4">
                        {list.items.map((item) => {
                            const isNote = item.kind === "note";
                            return (
                                <li key={item.id} className="flex gap-3">
                                    <span className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full bg-muted">
                                        {isNote ? <StickyNote className="size-3.5 text-warning" aria-hidden="true" /> : <Activity className="size-3.5 text-brand" aria-hidden="true" />}
                                    </span>
                                    <div className="min-w-0 flex-1">
                                        <p className="text-xs text-muted-foreground">
                                            <span className="font-medium text-foreground">{item.actor_name ?? "System"}</span> · <time dateTime={item.occurred_at} title={formatDateTime(item.occurred_at, org.timezone)}>{relativeTime(item.occurred_at)}</time>
                                        </p>
                                        <p className={isNote ? "mt-1 whitespace-pre-wrap break-words rounded-md bg-muted/40 p-2 text-sm" : "mt-0.5 text-sm"}>{item.body}</p>
                                        {isNote && item.actor_membership_id === org.membership_id && (
                                            <ConfirmButton
                                                title="Delete this note?"
                                                description="The note is removed from the timeline. This can't be undone."
                                                confirmLabel="Delete note"
                                                variant="ghost"
                                                size="xs"
                                                onConfirm={async () => {
                                                    try {
                                                        await unwrap(api.DELETE("/v1/organizations/{organization_id}/notes/{note_id}", { params: { path: { ...path, note_id: item.id } } }));
                                                        refresh();
                                                    } catch (e) {
                                                        toast.error(errorMessage(e));
                                                    }
                                                }}
                                            >
                                                Delete
                                            </ConfirmButton>
                                        )}
                                    </div>
                                </li>
                            );
                        })}
                    </ol>
                )}
                <LoadMore hasMore={Boolean(list.hasNextPage)} loading={list.isFetchingNextPage} onClick={() => list.fetchNextPage()} />
            </div>
        </Card>
    );
}
