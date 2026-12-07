"use client";

import { NoAccess } from "@/components/settings/nav";
import { OwnerSelect } from "@/components/crm/pickers";
import { Field, FormError } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input, Select, Textarea } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { useMembers, useTeams } from "@/lib/api/hooks";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Users } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

export function TeamsSettings() {
    const { can } = useOrg();
    const teams = useTeams();
    if (!can("member.read")) return <NoAccess what="teams" />;
    return (
        <>
            <PageHeader title="Teams" description="Group reps under a manager. Team-scoped roles see their team's records." actions={can("team.manage") && <TeamDialog />} />
            {teams.isPending ? <ListSkeleton /> : teams.isError ? <QueryError error={teams.error} retry={() => teams.refetch()} /> : teams.data.length === 0 ? (
                <EmptyState icon={Users} title="No teams yet" description="Create a team for each branch or sales group." />
            ) : <div className="grid gap-4 md:grid-cols-2">{teams.data.map((t) => <TeamCard key={t.id} team={t} />)}</div>}
        </>
    );
}

function TeamCard({ team: t }: { team: Schemas["Team"] }) {
    const { path, orgId, can } = useOrg();
    const queryClient = useQueryClient();
    const members = useMembers();
    const detail = useQuery({ queryKey: ["org", orgId, "teams", t.id], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/teams/{team_id}", { params: { path: { ...path, team_id: t.id } } })) });
    const [adding, setAdding] = useState("");
    const manage = can("team.manage");
    const refresh = () => queryClient.invalidateQueries({ queryKey: ["org", orgId, "teams"] });
    const act = async (fn: () => Promise<unknown>) => { try { await fn(); } catch (e) { toast.error(errorMessage(e)); } finally { await refresh(); } };
    const inTeam = new Set(detail.data?.members?.map((m) => m.membership_id));
    const manager = members.data?.find((m) => m.id === t.manager_membership_id);
    return (
        <Card>
            <CardHeader title={t.name} action={manage && <div className="flex gap-1"><TeamDialog team={t} /><ConfirmButton title={`Delete ${t.name}?`} description="Members stay in the organization; only the grouping is removed." confirmLabel="Delete team" variant="ghost" size="xs"
                onConfirm={() => act(() => unwrap(api.DELETE("/v1/organizations/{organization_id}/teams/{team_id}", { params: { path: { ...path, team_id: t.id } } })))}>Delete</ConfirmButton></div>} />
            <div className="space-y-3 p-4 text-sm">
                {t.description && <p className="text-muted-foreground">{t.description}</p>}
                <p>Manager: {manager?.full_name ?? <span className="text-muted-foreground">none</span>}</p>
                <ul className="space-y-1">
                    {detail.data?.members?.map((m) => (
                        <li key={m.membership_id} className="flex items-center gap-2">
                            <span className="min-w-0 flex-1 truncate">{m.full_name} <span className="text-muted-foreground">· {m.email}</span></span>
                            {manage && <Button size="xs" variant="ghost" aria-label={`Remove ${m.full_name} from ${t.name}`} onClick={() => act(() => unwrap(api.DELETE("/v1/organizations/{organization_id}/teams/{team_id}/members/{member_id}", { params: { path: { ...path, team_id: t.id, member_id: m.membership_id } } })))}>Remove</Button>}
                        </li>
                    ))}
                    {detail.isSuccess && (detail.data.members?.length ?? 0) === 0 && <li className="text-muted-foreground">No members yet.</li>}
                </ul>
                {manage && (
                    <form className="flex gap-2" onSubmit={(e) => { e.preventDefault(); if (adding) void act(async () => { await unwrap(api.POST("/v1/organizations/{organization_id}/teams/{team_id}/members", { params: { path: { ...path, team_id: t.id } }, body: { membership_id: adding } })); setAdding(""); }); }}>
                        <Select aria-label={`Add member to ${t.name}`} className="h-9" value={adding} onChange={(e) => setAdding(e.target.value)}>
                            <option value="">Add a member…</option>
                            {members.data?.filter((m) => !inTeam.has(m.id) && m.status === "active").map((m) => <option key={m.id} value={m.id}>{m.full_name}</option>)}
                        </Select>
                        <Button type="submit" size="sm" variant="outline" disabled={!adding}>Add</Button>
                    </form>
                )}
            </div>
        </Card>
    );
}

function TeamDialog({ team }: { team?: Schemas["Team"] }) {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const [name, setName] = useState(team?.name ?? "");
    const [description, setDescription] = useState(team?.description ?? "");
    const [manager, setManager] = useState(team?.manager_membership_id ?? "");
    const [error, setError] = useState<string>();
    const save = async () => {
        setError(undefined);
        try {
            if (team) {
                await unwrap(api.PATCH("/v1/organizations/{organization_id}/teams/{team_id}", { params: { path: { ...path, team_id: team.id } }, body: { name, description, manager_membership_id: manager || undefined, clear_manager: !manager && Boolean(team.manager_membership_id), expected_version: team.version } }));
            } else {
                await unwrap(api.POST("/v1/organizations/{organization_id}/teams", { params: { path }, body: { name, description: description || undefined, manager_membership_id: manager || undefined } }));
            }
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "teams"] });
            setOpen(false);
            if (!team) { setName(""); setDescription(""); setManager(""); }
        } catch (e) { setError(errorMessage(e)); }
    };
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>{team ? <Button size="xs" variant="ghost">Edit</Button> : <Button variant="blue"><Users /> New team</Button>}</DialogTrigger>
            <DialogContent title={team ? "Edit team" : "New team"}>
                <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void save(); }}>
                    <FormError message={error} />
                    <Field label="Name" required>{(p) => <Input {...p} value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Westlands branch" />}</Field>
                    <Field label="Description">{(p) => <Textarea {...p} value={description} onChange={(e) => setDescription(e.target.value)} />}</Field>
                    <Field label="Manager">{(p) => <OwnerSelect {...p} emptyLabel="No manager" value={manager} onChange={(e) => setManager(e.target.value)} />}</Field>
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={!name.trim()}>Save</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
