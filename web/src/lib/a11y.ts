/**
 * Workspace-only accessibility overrides; the shared buttons keep the marketing
 * look. Applied to the workspace <main>, the auth layout, dialogs and menus
 * (which render in portals). Phones get 44px tap targets (WCAG 2.5.5 target size), and the primary blue is darkened
 * to bg-blue-600 so white text meets 4.5:1.
 */
export const WORKSPACE_A11Y = "max-md:[&_button]:min-h-11 max-md:[&_button]:min-w-11 max-md:[&_select]:min-h-11 [&_.bg-blue-500]:bg-blue-600 [&_.bg-blue-500:hover]:bg-blue-700";
