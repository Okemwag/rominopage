"use client";

import { TemplateFields, templateInput } from "@/components/inbox/composer";
import { inboxKeys } from "@/components/inbox/data";
import { Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Select } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { api, shouldRotateKey, unwrap, unwrapList, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { MessageCircle } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";
import { toast } from "sonner";

/**
 * The contact page's WhatsApp action: open the existing conversation, or
 * start one with a template. Without a connected number it falls back to
 * the member's own WhatsApp (wa.me).
 */
export function WhatsAppAction({ contactId, contactName, phone }: { contactId: string; contactName: string; phone?: string | null }) {
    const { orgId, path, can, href } = useOrg();
    const [open, setOpen] = useState(false);
    const existing = useQuery({
        queryKey: inboxKeys.list(orgId, { contact_id: contactId, view: "all", limit: 1 }),
        queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/conversations", { params: { path, query: { contact_id: contactId, view: "all", limit: 1 } } })),
        enabled: can("conversation.read"),
    });
    const options = useQuery({
        queryKey: ["org", orgId, "conversations", "start-options"],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/conversations/templates", { params: { path } })),
        enabled: can("conversation.reply"),
        staleTime: 60_000,
    });
    const conv = existing.data?.items[0];
    // Until we know whether a thread exists, don't offer to start another.
    if ((can("conversation.read") && existing.isPending) || (can("conversation.reply") && options.isPending)) {
        return <Button variant="outline" size="sm" disabled aria-busy="true"><MessageCircle /> WhatsApp</Button>;
    }
    if (existing.isError) {
        return <Button asChild variant="outline" size="sm"><Link href={href("/inbox")}><MessageCircle /> WhatsApp</Link></Button>;
    }
    if (conv) {
        return <Button asChild variant="outline" size="sm"><Link href={href(`/inbox/${conv.id}`)}><MessageCircle /> WhatsApp</Link></Button>;
    }
    if (options.data && options.data.length > 0 && phone) {
        return (
            <>
                <Button variant="outline" size="sm" onClick={() => setOpen(true)}><MessageCircle /> WhatsApp</Button>
                {open && <StartDialog contactId={contactId} contactName={contactName} numbers={options.data} onClose={() => setOpen(false)} />}
            </>
        );
    }
    if (!phone) return null;
    return <Button asChild variant="outline" size="sm"><a href={`https://wa.me/${phone.replace("+", "")}`} target="_blank" rel="noreferrer"><MessageCircle /> WhatsApp</a></Button>;
}

type Numbers = Schemas["NumberTemplates"][];

function StartDialog({ contactId, contactName, numbers, onClose }: { contactId: string; contactName: string; numbers: Numbers; onClose: () => void }) {
    const { path, href, orgId } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const [numberId, setNumberId] = useState(numbers[0]!.number_id);
    const [value, setValue] = useState({ key: "", params: [] as string[] });
    const clientId = useRef(crypto.randomUUID());
    const templates = numbers.find((n) => n.number_id === numberId)?.templates ?? [];
    const template = templateInput(templates, value);
    const ready = template && template.params.every((p) => p !== "");
    const start = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/organizations/{organization_id}/conversations", {
            params: { path }, body: { contact_id: contactId, number_id: numberId, template: template!, client_message_id: clientId.current },
        })),
        onSuccess: (r) => {
            void queryClient.invalidateQueries({ queryKey: ["org", orgId, "conversations"] });
            toast.success("Message sent. Replies arrive in the inbox."); router.push(href(`/inbox/${r.conversation.id}`));
        },
        onError: (e) => { if (shouldRotateKey(e)) clientId.current = crypto.randomUUID(); toast.error(errorMessage(e)); },
    });
    return (
        <Dialog open onOpenChange={(o) => !o && onClose()}>
            <DialogContent title={`Message ${contactName} on WhatsApp`} description="Businesses start WhatsApp conversations with an approved template. Once the customer replies, you can write freely for 24 hours.">
                <div className="space-y-4">
                    {numbers.length > 1 && (
                        <Field label="Send from">
                            {(p) => <Select {...p} value={numberId} onChange={(e) => { setNumberId(e.target.value); setValue({ key: "", params: [] }); }}>
                                {numbers.map((n) => <option key={n.number_id} value={n.number_id}>{n.business_number} · {n.verified_name}</option>)}
                            </Select>}
                        </Field>
                    )}
                    <TemplateFields templates={templates} value={value} onChange={setValue} />
                </div>
                <div className="mt-6 flex justify-end gap-2">
                    <Button variant="outline" onClick={onClose}>Cancel</Button>
                    <Button variant="blue" disabled={!ready || start.isPending} onClick={() => start.mutate()}>{start.isPending ? "Sending…" : "Send"}</Button>
                </div>
            </DialogContent>
        </Dialog>
    );
}
