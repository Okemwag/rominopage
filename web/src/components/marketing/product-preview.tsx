import { CheckCheckIcon, ClockIcon, MessageCircleIcon, PhoneIcon } from "lucide-react";

const CONVERSATIONS = [
    { name: "Wanjiku M.", channel: "WhatsApp", text: "Is the 2-bedroom in Kilimani still available?", time: "09:41", unread: true },
    { name: "Otieno Motors", channel: "Lead ad", text: "Fleet insurance quote for 12 vehicles", time: "09:38", unread: true },
    { name: "Amina H.", channel: "Call", text: "Callback requested about solar installation", time: "09:20", unread: false },
    { name: "Brian K.", channel: "WhatsApp", text: "Sent M-Pesa for the deposit, thank you", time: "08:57", unread: false },
];

const STAGES = [
    { name: "Qualified", count: 14, value: "KSh 4.2M", cards: ["Kilimani 2BR", "Westlands office", "Karen villa"] },
    { name: "Quotation sent", count: 8, value: "KSh 2.9M", cards: ["Fleet cover", "Solar 5kW"] },
    { name: "Negotiation", count: 5, value: "KSh 1.6M", cards: ["Ruaka plots"] },
];

/**
 * Sample product view shown in the hero frame (replaces the previous
 * product's dashboard screenshot). Names and figures are illustrative.
 */
const ProductPreview = () => {
    return (
        <div className="grid text-left md:grid-cols-[1fr_1.5fr] rounded-lg lg:rounded-[20px] overflow-hidden" role="img" aria-label="SalesFlow inbox and pipeline with sample data">
            <div className="border-b md:border-b-0 md:border-r border-border p-4 lg:p-6">
                <div className="flex items-center justify-between mb-4">
                    <span className="text-sm font-medium">Inbox · Unassigned</span>
                    <span className="text-[10px] font-medium px-2 py-0.5 rounded-full bg-gradient-to-r from-sky-400 to-blue-600 text-white">2 NEW</span>
                </div>
                <ul className="space-y-2">
                    {CONVERSATIONS.map((c) => (
                        <li key={c.name} className={c.unread ? "rounded-lg p-3 bg-foreground/5 border border-border" : "rounded-lg p-3 border border-transparent"}>
                            <div className="flex items-center justify-between gap-2">
                                <span className="text-sm font-medium truncate">{c.name}</span>
                                <span className="text-xs text-muted-foreground">{c.time}</span>
                            </div>
                            <div className="flex items-center gap-1.5 text-xs text-muted-foreground mt-1">
                                {c.channel === "Call" ? <PhoneIcon className="size-3" /> : <MessageCircleIcon className="size-3" />}
                                {c.channel}
                            </div>
                            <p className="text-sm text-muted-foreground truncate mt-1">{c.text}</p>
                        </li>
                    ))}
                </ul>
            </div>
            <div className="p-4 lg:p-6">
                <div className="flex items-center justify-between mb-4">
                    <span className="text-sm font-medium">Property sales pipeline</span>
                    <span className="text-xs text-muted-foreground">Weighted: KSh 4.8M</span>
                </div>
                <div className="grid grid-cols-3 gap-3">
                    {STAGES.map((s) => (
                        <div key={s.name} className="rounded-lg bg-foreground/5 p-2 lg:p-3">
                            <p className="text-xs font-medium truncate">{s.name}</p>
                            <p className="text-[11px] text-muted-foreground">{s.count} deals · {s.value}</p>
                            <div className="mt-3 space-y-2">
                                {s.cards.map((card) => (
                                    <div key={card} className="rounded-md border border-border bg-background px-2 py-2 text-xs truncate">{card}</div>
                                ))}
                            </div>
                        </div>
                    ))}
                </div>
                <div className="flex flex-wrap gap-2 mt-5 text-xs">
                    <span className="inline-flex items-center gap-1 rounded-full border border-border px-2 py-1">
                        <ClockIcon className="size-3 text-amber-400" /> First reply due in 4 min
                    </span>
                    <span className="inline-flex items-center gap-1 rounded-full border border-border px-2 py-1">
                        <CheckCheckIcon className="size-3 text-green-500" /> M-Pesa payment confirmed
                    </span>
                </div>
            </div>
        </div>
    );
};

export default ProductPreview;
