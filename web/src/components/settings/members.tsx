"use client";

import { NoAccess } from "@/components/settings/nav";
import { Field, FormError } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input, Select } from "@/components/ui/input";
import { Table, TBody, TD, TH, THead, TR } from "@/components/ui/table";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, LoadMore, PageHeader, QueryError } from "@/components/workspace/states";
import { api, unwrap, unwrapList, type Schemas } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { usePagedList, useTeams } from "@/lib/api/hooks";
import { useRoles } from "@/lib/api/roles";
import { formatDate, relativeTime } from "@/lib/format";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { UserPlus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

export function MembersSettings() {
    const { can } = useOrg();
    if (!can("member.read")) return <NoAccess what="members" />;
    return (
        <>
            <PageHeader title="Members" description="Who can sign in to this organization and what they can do." actions={can("member.manage") && <InviteDialog />} />
            <div className="space-y-6">
                <MembersTable />
                {can("member.manage") && <Invitations />}
            </div>
        </>
    );
}

function MembersTable() {
    const { path, orgId, can, me } = useOrg();
    const queryClient = useQueryClient();
    const roles = useRoles();
    const list = usePagedList(["members", "settings"], (cursor) => unwrapList(api.GET("/v1/organizations/{organization_id}/members", { params: { path, query: { cursor, limit: 50 } } })));
    const manage = can("member.manage");
    const refresh = () => queryClient.invalidateQueries({ queryKey: ["org", orgId, "members"] });
    const patch = async (m: Schemas["Member"], body: { role_key?: string; status?: "active" | "suspended" }) => {
        try {
            await unwrap(api.PATCH("/v1/organizations/{organization_id}/members/{member_id}", { params: { path: { ...path, member_id: m.id } }, body: { ...body, expected_version: m.version } }));
            toast.success("Member updated.");
        } catch (e) {
            toast.error(e instanceof ApiError && e.code === "VERSION_CONFLICT" ? "This member changed meanwhile. Reloaded; try again." : errorMessage(e));
        } finally { await refresh(); }
    };
    if (list.isPending) return <ListSkeleton />;
    if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
    return (
        <div>
            <Table label="Members">
                <THead><tr><TH>Name</TH><TH>Role</TH><TH>Status</TH><TH className="hidden md:table-cell">Joined</TH>{manage && <TH><span className="sr-only">Actions</span></TH>}</tr></THead>
                <TBody>
                    {list.items.map((m) => {
                        const self = m.user_id === me.id;
                        return (
                            <TR key={m.id}>
                                <TD><p className="font-medium">{m.full_name}{self && <span className="text-muted-foreground"> (you)</span>}</p><p className="text-xs text-muted-foreground">{m.email}</p></TD>
                                <TD>
                                    {manage && !self ? (
                                        <Select aria-label={`Role for ${m.full_name}`} className="h-9 w-auto" value={m.role_key} onChange={(e) => patch(m, { role_key: e.target.value })}>
                                            {(roles.data ?? [{ key: m.role_key, name: m.role_name, id: m.role_key }]).map((r) => <option key={r.id} value={r.key}>{r.name}</option>)}
                                        </Select>
                                    ) : m.role_name}
                                </TD>
                                <TD>{m.status === "active" ? <Badge tone="success">Active</Badge> : <Badge tone="warning">Suspended</Badge>}</TD>
                                <TD className="hidden text-muted-foreground md:table-cell">{m.joined_at ? formatDate(m.joined_at) : "—"}</TD>
                                {manage && (
                                    <TD className="whitespace-nowrap text-right">
                                        {!self && (m.status === "active"
                                            ? <ConfirmButton title={`Suspend ${m.full_name}?`} description="They're signed out and can't sign in to this organization until reactivated. Their records keep their owner." confirmLabel="Suspend" variant="ghost" onConfirm={() => patch(m, { status: "suspended" })}>Suspend</ConfirmButton>
                                            : <Button size="sm" variant="ghost" onClick={() => patch(m, { status: "active" })}>Reactivate</Button>)}
                                        {!self && (
                                            <ConfirmButton title={`Remove ${m.full_name}?`} description="They lose access to this organization. Reassign their leads and deals first; records they own stay but show as unassigned." confirmLabel="Remove" variant="ghost"
                                                onConfirm={async () => { try { await unwrap(api.DELETE("/v1/organizations/{organization_id}/members/{member_id}", { params: { path: { ...path, member_id: m.id } }, body: { expected_version: m.version } })); toast.success("Member removed."); } catch (e) { toast.error(errorMessage(e)); } finally { await refresh(); } }}>Remove</ConfirmButton>
                                        )}
                                    </TD>
                                )}
                            </TR>
                        );
                    })}
                </TBody>
            </Table>
            <LoadMore hasMore={Boolean(list.hasNextPage)} loading={list.isFetchingNextPage} onClick={() => list.fetchNextPage()} />
        </div>
    );
}

function Invitations() {
    const { path, orgId } = useOrg();
    const invites = useQuery({ queryKey: ["org", orgId, "invitations"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/invitations", { params: { path } })) });
    const queryClient = useQueryClient();
    const act = async (fn: () => Promise<unknown>, ok: string) => {
        try { await fn(); toast.success(ok); } catch (e) { toast.error(errorMessage(e)); } finally { await queryClient.invalidateQueries({ queryKey: ["org", orgId, "invitations"] }); }
    };
    return (
        <Card>
            <CardHeader title="Pending invitations" />
            {invites.isError ? <QueryError className="m-4" error={invites.error} /> : (
                <ul className="divide-y divide-border">
                    {(invites.data ?? []).map((i) => {
                        const ip = { params: { path: { ...path, invitation_id: i.id } } };
                        const expired = new Date(i.expires_at) < new Date();
                        return (
                            <li key={i.id} className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
                                <div className="min-w-0 flex-1">
                                    <p className="font-medium">{i.email}</p>
                                    <p className="text-xs text-muted-foreground">{i.role_name} · sent {relativeTime(i.created_at)} · {expired ? <span className="text-danger">expired</span> : `expires ${relativeTime(i.expires_at)}`}</p>
                                </div>
                                <Button size="sm" variant="ghost" onClick={() => act(() => unwrap(api.POST("/v1/organizations/{organization_id}/invitations/{invitation_id}/resend", ip)), `Invitation re-sent to ${i.email}.`)}>Resend</Button>
                                <ConfirmButton title="Revoke this invitation?" description={`The link sent to ${i.email} stops working.`} confirmLabel="Revoke" variant="ghost"
                                    onConfirm={() => act(() => unwrap(api.DELETE("/v1/organizations/{organization_id}/invitations/{invitation_id}", ip)), "Invitation revoked.")}>Revoke</ConfirmButton>
                            </li>
                        );
                    })}
                    {invites.isSuccess && invites.data.length === 0 && <li className="px-4 py-6 text-center text-sm text-muted-foreground">No pending invitations.</li>}
                </ul>
            )}
        </Card>
    );
}

function InviteDialog() {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const roles = useRoles();
    const teams = useTeams();
    const [open, setOpen] = useState(false);
    const [email, setEmail] = useState("");
    const [role, setRole] = useState("sales_rep");
    const [team, setTeam] = useState("");
    const [error, setError] = useState<string>();
    const [busy, setBusy] = useState(false);
    const submit = async () => {
        setBusy(true); setError(undefined);
        try {
            await unwrap(api.POST("/v1/organizations/{organization_id}/invitations", { params: { path }, body: { email: email.trim(), role_key: role, team_id: team || undefined } }));
            toast.success(`Invitation emailed to ${email.trim()}.`);
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "invitations"] });
            setOpen(false); setEmail("");
        } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
    };
    return (
        <Dialog open={open} onOpenChange={(o) => { setOpen(o); setError(undefined); }}>
            <DialogTrigger asChild><Button variant="blue"><UserPlus /> Invite</Button></DialogTrigger>
            <DialogContent title="Invite a teammate" description="They get an email with a link that works for 7 days.">
                <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void submit(); }}>
                    <FormError message={error} />
                    <Field label="Email" required>{(p) => <Input {...p} type="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} />}</Field>
                    <Field label="Role">{(p) => <Select {...p} value={role} onChange={(e) => setRole(e.target.value)}>{roles.data?.filter((r) => r.key !== "owner").map((r) => <option key={r.id} value={r.key}>{r.name}</option>)}</Select>}</Field>
                    <Field label="Team (optional)">{(p) => <Select {...p} value={team} onChange={(e) => setTeam(e.target.value)}><option value="">No team</option>{teams.data?.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}</Select>}</Field>
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={busy || !email.includes("@")}>Send invitation</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
