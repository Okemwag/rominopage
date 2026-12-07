"use client";

import { NoAccess } from "@/components/settings/nav";
import { Field, FormError } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input, Select } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { useRoles } from "@/lib/api/roles";
import { humanize } from "@/lib/format";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

const SCOPES = [["", "No access"], ["own", "Own records"], ["team", "Team's records"], ["all", "All records"]] as const;

export function RolesSettings() {
    const { can, path, orgId } = useOrg();
    const roles = useRoles();
    const queryClient = useQueryClient();
    if (!can("role.manage")) return <NoAccess what="roles" />;
    return (
        <>
            <PageHeader title="Roles" description="System roles are fixed. Custom roles pick each permission and how far it reaches: own, team or all records." actions={<RoleDialog />} />
            {roles.isPending ? <ListSkeleton /> : roles.isError ? <QueryError error={roles.error} retry={() => roles.refetch()} /> : (
                <div className="grid gap-4 md:grid-cols-2">
                    {roles.data.map((r) => (
                        <Card key={r.id}>
                            <CardHeader title={r.name} action={r.is_system ? <Badge>System</Badge> : (
                                <div className="flex gap-1">
                                    <RoleDialog role={r} />
                                    <ConfirmButton title={`Delete ${r.name}?`} description="Only roles with no members can be deleted." confirmLabel="Delete role" variant="ghost" size="xs"
                                        onConfirm={async () => { try { await unwrap(api.DELETE("/v1/organizations/{organization_id}/roles/{role_id}", { params: { path: { ...path, role_id: r.id } } })); } catch (e) { toast.error(errorMessage(e)); } finally { await queryClient.invalidateQueries({ queryKey: ["org", orgId, "roles"] }); } }}>Delete</ConfirmButton>
                                </div>
                            )} />
                            <div className="p-4 text-sm">
                                {r.description && <p className="mb-2 text-muted-foreground">{r.description}</p>}
                                <p className="text-xs text-muted-foreground">{Object.keys(r.grants).length} permissions</p>
                                <details className="mt-2">
                                    <summary className="cursor-pointer text-xs">Show permissions</summary>
                                    <ul className="mt-2 grid grid-cols-1 gap-1 text-xs sm:grid-cols-2">
                                        {Object.entries(r.grants).sort().map(([code, scope]) => <li key={code}><code>{code}</code> <span className="text-muted-foreground">· {scope}</span></li>)}
                                    </ul>
                                </details>
                            </div>
                        </Card>
                    ))}
                </div>
            )}
        </>
    );
}

function RoleDialog({ role }: { role?: Schemas["Role"] }) {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const perms = useQuery({ queryKey: ["org", orgId, "permissions"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/permissions", { params: { path } })), staleTime: Infinity });
    const [open, setOpen] = useState(false);
    const [name, setName] = useState(role?.name ?? "");
    const [key, setKey] = useState(role?.key ?? "");
    const [description, setDescription] = useState(role?.description ?? "");
    const [grants, setGrants] = useState<Record<string, string>>(role?.grants ?? {});
    const [error, setError] = useState<string>();
    const groups = new Map<string, Schemas["Permission"][]>();
    for (const p of perms.data ?? []) {
        const g = p.code.split(".")[0];
        groups.set(g, [...(groups.get(g) ?? []), p]);
    }
    const save = async () => {
        setError(undefined);
        const body = { name: name.trim(), key: key || name.trim().toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_|_$/g, ""), description, grants: grants as Record<string, "own" | "team" | "all"> };
        try {
            if (role) await unwrap(api.PATCH("/v1/organizations/{organization_id}/roles/{role_id}", { params: { path: { ...path, role_id: role.id } }, body }));
            else await unwrap(api.POST("/v1/organizations/{organization_id}/roles", { params: { path }, body }));
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "roles"] });
            setOpen(false);
        } catch (e) { setError(errorMessage(e)); }
    };
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>{role ? <Button size="xs" variant="ghost">Edit</Button> : <Button variant="blue"><Plus /> New role</Button>}</DialogTrigger>
            <DialogContent title={role ? `Edit ${role.name}` : "New role"} description="You can only grant permissions you hold yourself." wide>
                <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void save(); }}>
                    <FormError message={error} />
                    <div className="grid gap-4 sm:grid-cols-2">
                        <Field label="Name" required>{(p) => <Input {...p} value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Branch supervisor" />}</Field>
                        <Field label="Key" hint="Lowercase, used in the API. Leave empty to derive from the name.">{(p) => <Input {...p} value={key} disabled={Boolean(role)} onChange={(e) => setKey(e.target.value)} />}</Field>
                        <Field label="Description" className="sm:col-span-2">{(p) => <Input {...p} value={description} onChange={(e) => setDescription(e.target.value)} />}</Field>
                    </div>
                    <div className="max-h-[50vh] space-y-4 overflow-y-auto rounded-lg border border-border p-3">
                        {[...groups].map(([group, list]) => (
                            <fieldset key={group}>
                                <legend className="mb-1 text-sm font-semibold">{humanize(group)}</legend>
                                <ul className="space-y-1">
                                    {list.map((p) => (
                                        <li key={p.code} className="flex items-center gap-2 text-sm">
                                            <span className="min-w-0 flex-1"><code className="text-xs">{p.code}</code><span className="block text-xs text-muted-foreground">{p.description}</span></span>
                                            <Select aria-label={`Scope for ${p.code}`} className="h-8 w-36 text-xs" value={grants[p.code] ?? ""}
                                                onChange={(e) => setGrants((g) => { const n = { ...g }; if (e.target.value) n[p.code] = e.target.value; else delete n[p.code]; return n; })}>
                                                {SCOPES.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
                                            </Select>
                                        </li>
                                    ))}
                                </ul>
                            </fieldset>
                        ))}
                    </div>
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={!name.trim() || Object.keys(grants).length === 0}>Save role</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
