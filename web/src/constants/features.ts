import {
    InboxIcon,
    KanbanSquareIcon,
    MegaphoneIcon,
    ShuffleIcon,
    WorkflowIcon
} from "lucide-react";

export const FEATURES = [
    {
        title: "One WhatsApp-first Inbox",
        description: "WhatsApp, Messenger, Instagram, email and SMS conversations in one shared team inbox",
        icon: InboxIcon,
        image: "/images/feature-two.svg",
    },
    {
        title: "Instant Lead Capture",
        description: "Facebook and Instagram lead ads become CRM leads in seconds, with campaign attribution kept",
        icon: MegaphoneIcon,
        image: "/images/feature-one.svg",
    },
    {
        title: "Automatic Lead Routing",
        description: "Round robin, workload and territory rules assign every lead, with response-time SLAs that escalate",
        icon: ShuffleIcon,
        image: "/images/feature-three.svg",
    },
    {
        title: "Pipelines You Can Forecast",
        description: "Drag deals through your stages and see weighted forecasts, booked revenue and cash collected separately",
        icon: KanbanSquareIcon,
        image: "/images/feature-four.svg",
    },
    {
        title: "Follow-ups on Autopilot",
        description: "No-code workflows create tasks, send approved templates and alert managers when a lead goes quiet",
        icon: WorkflowIcon,
        image: "/images/feature-five.svg",
    }
]
