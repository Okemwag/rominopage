import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";

/**
 * Client-only UI preferences (spec §55.2). CRM records never live here; they
 * belong to TanStack Query.
 */
type UIState = {
    sidebarCollapsed: boolean;
    toggleSidebar: () => void;
};

export const useUIStore = create<UIState>()(
    persist(
        (set) => ({
            sidebarCollapsed: false,
            toggleSidebar: () => set((s) => ({ sidebarCollapsed: !s.sidebarCollapsed })),
        }),
        { name: "salesflow-ui", storage: createJSONStorage(() => localStorage) },
    ),
);

/** The organization slug opened last, so /app returns there. A preference, not a credential. */
export const useLastOrganization = create<{ last?: string; setLast: (slug: string) => void }>()(
    persist((set) => ({ last: undefined, setLast: (slug) => set({ last: slug }) }), { name: "salesflow-last-org", storage: createJSONStorage(() => localStorage) }),
);

/** Organizations whose dashboard setup checklist was hidden on this device. */
export const useChecklistStore = create<{ hidden: string[]; hide: (orgId: string) => void }>()(
    persist((set) => ({ hidden: [], hide: (orgId) => set((s) => ({ hidden: [...new Set([...s.hidden, orgId])] })) }), { name: "salesflow-checklist", storage: createJSONStorage(() => localStorage), skipHydration: true }),
);
