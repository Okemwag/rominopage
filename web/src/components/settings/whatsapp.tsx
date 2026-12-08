"use client";

import { Field, applyApiError } from "@/components/forms/field";
import { NoAccess } from "@/components/settings/nav";
import { useIntegrations } from "@/components/settings/integrations";
import { Badge, type BadgeTone } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Table, TBody, TD, TH, THead, TR } from "@/components/ui/table";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { humanize } from "@/lib/format";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleAlert, Copy, KeyRound, MessageCircle, RefreshCw } from "lucide-react";
import { useState, useSyncExternalStore } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

const TEMPLATE_TONE: Record<string, BadgeTone> = { approved: "success", pending: "warning", rejected: "danger", paused: "warning", disabled: "neutral", draft: "neutral" };
const QUALITY_TONE: Record<string, BadgeTone> = { green: "success", yellow: "warning", red: "danger" };

/** Settings → WhatsApp (E15): connect a number, see templates, disconnect. */
export function WhatsAppSettings() {
    const { path, orgId, can } = useOrg();
    const queryClient = useQueryClient();
    const integrations = useIntegrations();
    const overview = useQuery({
        queryKey: ["org", orgId, "integrations", "whatsapp"],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/integrations/whatsapp", { params: { path } })),
        enabled: can("integration.manage"),
    });
    const sync = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/organizations/{organization_id}/integrations/whatsapp/templates/sync", { params: { path } })),
        onSuccess: (data) => { queryClient.setQueryData(["org", orgId, "integrations", "whatsapp"], data); toast.success("Templates refreshed."); },
        onError: (e) => toast.error(errorMessage(e)),
    });
    if (!can("integration.manage")) return <NoAccess what="integrations" />;
    if (integrations.isPending || overview.isPending) return <ListSkeleton rows={3} />;
    if (integrations.isError) return <QueryError error={integrations.error} retry={() => integrations.refetch()} />;
    if (overview.isError) return <QueryError error={overview.error} retry={() => overview.refetch()} />;

    const accounts = integrations.data.items.filter((i) => i.provider === "whatsapp" && i.status !== "disconnected");
    const numbers = overview.data.numbers.filter((n) => n.active);
    const attention = accounts.find((a) => a.status !== "connected");
    const saved = (data: Schemas["WhatsappOverview"]) => {
        queryClient.setQueryData(["org", orgId, "integrations", "whatsapp"], data);
        void queryClient.invalidateQueries({ queryKey: ["org", orgId, "integrations"] });
    };

    return (
        <>
            <PageHeader title="WhatsApp" description="Connect your WhatsApp Business number so the whole team answers customers from the SalesFlow inbox." />
            <Card className="p-6">
                <div className="flex flex-wrap items-center gap-5">
                    <span className="flex size-14 shrink-0 items-center justify-center rounded-2xl bg-success/15 text-success" aria-hidden="true"><MessageCircle className="size-7" /></span>
                    <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                            <h2 className="text-lg font-semibold">WhatsApp Business Platform</h2>
                            {numbers.length > 0 ? <Badge tone={attention ? "danger" : "success"}>{attention ? "Needs attention" : "Connected"}</Badge> : <Badge>Not connected</Badge>}
                        </div>
                        <p className="mt-1 text-sm text-muted-foreground">Uses Meta’s official Cloud API. Customers keep messaging the number they already know.</p>
                    </div>
                    <div className="flex flex-wrap gap-2">
                        {overview.data.signup && <EmbeddedSignup signup={overview.data.signup} onDone={saved} />}
                        <ManualConnect onDone={saved} primary={!overview.data.signup} reconnect={numbers.length > 0} />
                    </div>
                </div>
                {attention && (
                    <p role="alert" className="mt-5 flex gap-2 rounded-xl border border-danger/40 bg-danger/10 p-4 text-sm">
                        <CircleAlert className="mt-0.5 size-4 shrink-0 text-danger" aria-hidden="true" />
                        WhatsApp stopped accepting SalesFlow’s access{attention.last_error ? ` (${attention.last_error})` : ""}. Messages can’t be sent until you reconnect with a new token.
                    </p>
                )}
            </Card>

            {numbers.length > 0 && (
                <Card className="mt-6">
                    <CardHeader className="px-6 py-4" title="Numbers" />
                    <ul className="divide-y divide-border">
                        {overview.data.numbers.map((n) => {
                            const account = integrations.data.items.find((i) => i.id === n.integration_id);
                            return (
                                <li key={n.id} className="flex flex-wrap items-center gap-3 px-6 py-4">
                                    <div className="min-w-0 flex-1">
                                        <p className="font-medium">{n.display_phone_number}</p>
                                        <p className="text-sm text-muted-foreground">{n.verified_name}</p>
                                    </div>
                                    {n.quality_rating && <Badge tone={QUALITY_TONE[n.quality_rating] ?? "neutral"}>Quality: {humanize(n.quality_rating)}</Badge>}
                                    <Badge tone={n.active ? "success" : "neutral"}>{n.active ? "Receiving messages" : "Disconnected"}</Badge>
                                    {n.active && account && (
                                        <ConfirmButton title={`Disconnect ${n.display_phone_number}?`} description="SalesFlow stops receiving and sending messages on this number and deletes the stored token. Conversations and history stay." confirmLabel="Disconnect"
                                            onConfirm={async () => {
                                                try {
                                                    await unwrap(api.POST("/v1/organizations/{organization_id}/integrations/{integration_id}/disconnect", { params: { path: { ...path, integration_id: account.id } } }));
                                                    toast.success("WhatsApp disconnected.");
                                                } catch (e) { toast.error(errorMessage(e)); }
                                                await queryClient.invalidateQueries({ queryKey: ["org", orgId, "integrations"] });
                                            }}>Disconnect</ConfirmButton>
                                    )}
                                </li>
                            );
                        })}
                    </ul>
                </Card>
            )}

            {numbers.length > 0 && (
                <Card className="mt-6">
                    <CardHeader className="px-6 py-4" title="Message templates"
                        action={<Button variant="outline" size="sm" disabled={sync.isPending} onClick={() => sync.mutate()}><RefreshCw className={sync.isPending ? "animate-spin" : ""} /> Refresh</Button>} />
                    <p className="px-6 pb-4 text-sm text-muted-foreground">Templates start conversations and reply after the 24-hour window. Create and edit them in Meta’s WhatsApp Manager; only approved ones can be sent.</p>
                    {overview.data.templates.length === 0 ? <p className="px-6 pb-6 text-sm text-muted-foreground">No templates yet.</p> : (
                        <Table label="Message templates">
                            <THead><tr><TH>Name</TH><TH>Language</TH><TH className="hidden md:table-cell">Category</TH><TH>Status</TH><TH className="hidden lg:table-cell">Text</TH></tr></THead>
                            <TBody>
                                {overview.data.templates.map((t) => (
                                    <TR key={`${t.name}|${t.language}`}>
                                        <TD className="font-medium">{t.name.replace(/_/g, " ")}</TD>
                                        <TD>{t.language}</TD>
                                        <TD className="hidden md:table-cell">{humanize(t.category)}</TD>
                                        <TD><Badge tone={TEMPLATE_TONE[t.status] ?? "neutral"}>{humanize(t.status)}</Badge></TD>
                                        <TD className="hidden max-w-md truncate text-muted-foreground lg:table-cell">{t.body}</TD>
                                    </TR>
                                ))}
                            </TBody>
                        </Table>
                    )}
                </Card>
            )}

            <WebhookInfo path={overview.data.webhook_path} />
        </>
    );
}

function WebhookInfo({ path }: { path: string }) {
    // The browser's origin, without a hydration mismatch (empty on the server).
    const origin = useSyncExternalStore(() => () => {}, () => window.location.origin, () => "");
    const url = `${origin}/api${path}`;
    return (
        <Card className="mt-6 p-6">
            <h2 className="font-semibold">Webhook</h2>
            <p className="mt-1 text-sm text-muted-foreground">
                Your server administrator sets this callback URL once in the Meta app (WhatsApp → Configuration), with the webhook verify token from the server settings, and subscribes to the <code>messages</code> field.
            </p>
            <div className="mt-3 flex items-center gap-2">
                <code className="min-w-0 flex-1 truncate rounded-md border border-border bg-muted/40 px-3 py-2 text-sm">{url}</code>
                <Button variant="outline" size="iconlg" aria-label="Copy webhook URL" onClick={() => navigator.clipboard.writeText(url).then(() => toast.success("Copied."), () => toast.error("Couldn't copy."))}><Copy /></Button>
            </div>
        </Card>
    );
}

type ManualForm = { access_token: string; waba_id: string; phone_number_id: string };

function ManualConnect({ onDone, primary, reconnect }: { onDone: (d: Schemas["WhatsappOverview"]) => void; primary: boolean; reconnect: boolean }) {
    const { path } = useOrg();
    const [open, setOpen] = useState(false);
    const form = useForm<ManualForm>({ defaultValues: { access_token: "", waba_id: "", phone_number_id: "" } });
    const connect = useMutation({
        mutationFn: (body: ManualForm) => unwrap(api.POST("/v1/organizations/{organization_id}/integrations/whatsapp/connect", { params: { path }, body: { ...body, access_token: body.access_token.trim(), waba_id: body.waba_id.trim(), phone_number_id: body.phone_number_id.trim() } })),
        onSuccess: (d) => { onDone(d); setOpen(false); form.reset(); toast.success("WhatsApp connected. New messages will appear in the inbox."); },
        onError: (e) => applyApiError(e, form.setError, ["access_token", "waba_id", "phone_number_id"]),
    });
    const { errors } = form.formState;
    return (
        <Dialog open={open} onOpenChange={(o) => { setOpen(o); if (!o) form.reset(); }}>
            <DialogTrigger asChild>
                <Button variant={primary ? "blue" : "outline"} className="h-11"><KeyRound /> {reconnect ? "Connect or replace token" : primary ? "Connect WhatsApp" : "Connect with a token"}</Button>
            </DialogTrigger>
            <DialogContent title="Connect with a system-user token" description="From Meta Business Settings: create a system user with the WhatsApp Business Account assigned, and generate a token with whatsapp_business_messaging and whatsapp_business_management.">
                <form className="space-y-4" onSubmit={form.handleSubmit((v) => connect.mutate(v))} noValidate>
                    <Field label="Access token" required error={errors.access_token?.message} hint="Stored encrypted. Never shown again.">
                        {(p) => <Input {...p} type="password" autoComplete="off" {...form.register("access_token", { required: "Paste the token." })} />}
                    </Field>
                    <Field label="WhatsApp Business Account ID" required error={errors.waba_id?.message}>
                        {(p) => <Input {...p} inputMode="numeric" autoComplete="off" {...form.register("waba_id", { required: "Enter the account ID.", pattern: { value: /^\s*\d{5,25}\s*$/, message: "Numbers only." } })} />}
                    </Field>
                    <Field label="Phone number ID" required error={errors.phone_number_id?.message} hint="Shown under API Setup in the Meta app. Not the phone number itself.">
                        {(p) => <Input {...p} inputMode="numeric" autoComplete="off" {...form.register("phone_number_id", { required: "Enter the phone number ID.", pattern: { value: /^\s*\d{5,25}\s*$/, message: "Numbers only." } })} />}
                    </Field>
                    <div className="flex justify-end gap-2 pt-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={connect.isPending}>{connect.isPending ? "Checking with Meta…" : "Connect"}</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}

type FBLoginResponse = { authResponse?: { code?: string } | null };
type FBSDK = { init: (o: Record<string, unknown>) => void; login: (cb: (r: FBLoginResponse) => void, o: Record<string, unknown>) => void };
declare global { interface Window { FB?: FBSDK; fbAsyncInit?: () => void } }

/** Loads Meta's JavaScript SDK once (only on this page). */
function loadSDK(appId: string): Promise<FBSDK> {
    return new Promise((resolve, reject) => {
        if (window.FB) { resolve(window.FB); return; }
        window.fbAsyncInit = () => {
            window.FB!.init({ appId, autoLogAppEvents: false, xfbml: false, version: "v26.0" });
            resolve(window.FB!);
        };
        const s = document.createElement("script");
        s.src = "https://connect.facebook.net/en_US/sdk.js";
        s.async = true;
        s.crossOrigin = "anonymous";
        s.onerror = () => reject(new Error("Couldn't load Facebook. Check your connection or ad blocker."));
        document.body.appendChild(s);
    });
}

/**
 * Embedded Signup: Meta's dialog creates or picks the WhatsApp Business
 * Account and number; it posts their IDs to this window and returns a code
 * the API exchanges for a token.
 */
function EmbeddedSignup({ signup, onDone }: { signup: Schemas["SignupConfig"]; onDone: (d: Schemas["WhatsappOverview"]) => void }) {
    const { path } = useOrg();
    const [busy, setBusy] = useState(false);
    const start = async () => {
        setBusy(true);
        let session: { waba_id?: string; phone_number_id?: string } = {};
        const onMessage = (e: MessageEvent) => {
            if (!/^https:\/\/([a-z0-9-]+\.)?facebook\.com$/.test(e.origin)) return;
            try {
                const data = typeof e.data === "string" ? JSON.parse(e.data) : e.data;
                if (data?.type === "WA_EMBEDDED_SIGNUP" && data.event?.startsWith("FINISH")) session = data.data ?? {};
            } catch { /* other Facebook messages */ }
        };
        window.addEventListener("message", onMessage);
        try {
            const FB = await loadSDK(signup.app_id);
            const code = await new Promise<string | undefined>((resolve) => FB.login((r) => resolve(r.authResponse?.code ?? undefined), {
                config_id: signup.config_id, response_type: "code", override_default_response_type: true, extras: { setup: {}, sessionInfoVersion: 3 },
            }));
            // The session message can arrive just after the login callback.
            for (let i = 0; i < 20 && !session.phone_number_id; i++) await new Promise((r) => setTimeout(r, 150));
            if (!code || !session.waba_id || !session.phone_number_id) {
                toast.error("WhatsApp signup wasn’t finished. Start again when you’re ready.");
                return;
            }
            const data = await unwrap(api.POST("/v1/organizations/{organization_id}/integrations/whatsapp/signup", { params: { path }, body: { code, waba_id: session.waba_id, phone_number_id: session.phone_number_id } }));
            onDone(data);
            toast.success("WhatsApp connected. New messages will appear in the inbox.");
        } catch (e) {
            toast.error(errorMessage(e));
        } finally {
            window.removeEventListener("message", onMessage);
            setBusy(false);
        }
    };
    return <Button variant="blue" className="h-11" disabled={busy} onClick={start}><MessageCircle /> {busy ? "Waiting for Facebook…" : "Connect with Facebook"}</Button>;
}
