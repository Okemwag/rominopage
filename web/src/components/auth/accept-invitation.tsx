"use client";

import { AuthCard } from "@/components/auth/auth-card";
import { Button } from "@/components/ui/button";
import { api, unwrap } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { formatDate } from "@/lib/format";
import { useMutation, useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

export function AcceptInvitation({ token }: { token?: string }) {
    const router = useRouter();
    const preview = useQuery({
        queryKey: ["invitation", token],
        queryFn: () => unwrap(api.GET("/v1/invitations/{token}", { params: { path: { token: token! } } })),
        enabled: Boolean(token),
        retry: false,
    });
    const me = useQuery({ queryKey: ["me"], queryFn: () => unwrap(api.GET("/v1/me")), retry: false });
    const accept = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/invitations/{token}/accept", { params: { path: { token: token! } } })),
        onSuccess: (org) => router.replace(`/${org.slug}/dashboard`),
        onError: (e) => toast.error(errorMessage(e)),
    });
    const logout = useMutation({ mutationFn: () => unwrap(api.POST("/v1/auth/logout")), onSuccess: () => me.refetch() });

    if (!token) return <AuthCard title="Invitation link incomplete" description="Open the link from your invitation email again." />;
    if (preview.isPending) return <AuthCard title="Loading invitation…"><p role="status" className="text-sm text-muted-foreground">One moment.</p></AuthCard>;
    if (preview.isError) {
        return (
            <AuthCard title="This invitation can't be used" description={errorMessage(preview.error)}>
                <p className="text-sm text-muted-foreground">Invitations expire after 7 days and work once. Ask whoever invited you to send a new one.</p>
            </AuthCard>
        );
    }
    const inv = preview.data;
    const here = `/invitations/accept?token=${encodeURIComponent(token)}`;
    const signedIn = me.isSuccess;
    const sameEmail = signedIn && me.data.email.toLowerCase() === inv.email.toLowerCase();

    return (
        <AuthCard title={`Join ${inv.organization_name}`} description={`${inv.inviter_name} invited ${inv.email} to join as ${inv.role_name}. The invitation expires ${formatDate(inv.expires_at)}.`}>
            {me.isPending ? null : sameEmail ? (
                <Button variant="blue" className="h-11 w-full" disabled={accept.isPending} onClick={() => accept.mutate()}>
                    {accept.isPending ? "Joining…" : `Join ${inv.organization_name}`}
                </Button>
            ) : signedIn ? (
                <div className="space-y-3">
                    <p role="alert" className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
                        You’re signed in as {me.data.email}. This invitation is for {inv.email}.
                    </p>
                    <Button variant="outline" className="w-full" disabled={logout.isPending} onClick={() => logout.mutate()}>Sign out and switch account</Button>
                </div>
            ) : (
                <div className="space-y-3">
                    <Button asChild variant="blue" className="h-11 w-full">
                        <Link href={`/signup?email=${encodeURIComponent(inv.email)}&next=${encodeURIComponent(here)}`}>Create an account as {inv.email}</Link>
                    </Button>
                    <Button asChild variant="outline" className="w-full">
                        <Link href={`/login?email=${encodeURIComponent(inv.email)}&next=${encodeURIComponent(here)}`}>I already have an account</Link>
                    </Button>
                </div>
            )}
            {me.isError && !(me.error instanceof ApiError && me.error.status === 401) && <p className="mt-3 text-sm text-danger">{errorMessage(me.error)}</p>}
        </AuthCard>
    );
}
