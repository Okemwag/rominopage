import { WORKSPACE_MODULES } from "@/constants/workspace";
import { NextResponse, type NextRequest } from "next/server";

/** Pages anyone can open. Everything else (the workspace, onboarding) needs a session. */
const PUBLIC_PATHS = new Set(["/", "/login", "/signup", "/verify-email", "/forgot-password", "/reset-password", "/invitations/accept"]);

export const SESSION_COOKIE = "sf_session";

/** Top-level routes that are not organization slugs. */
const APP_ROUTES = new Set(["app", "onboarding", "login", "signup", "verify-email", "forgot-password", "reset-password", "invitations", "f"]);

/** Hosted website lead forms are public: /f/<public key>. */
const isPublicForm = (pathname: string) => /^\/f\/[A-Za-z0-9_-]{16,64}$/.test(pathname);
/** Second path segments that exist under /<organization>/. */
const WORKSPACE_SECTIONS = new Set([...WORKSPACE_MODULES.map((m) => m.slug), "notifications"]);

/**
 * Unknown workspace sections must 404 before streaming starts; notFound()
 * inside a streamed segment would answer 200. Rewriting to a path no route
 * matches renders the not-found page with a real 404 status.
 */
export function isUnknownWorkspacePath(pathname: string): boolean {
    const [org, section] = pathname.split("/").filter(Boolean);
    return Boolean(org && section && !APP_ROUTES.has(org) && !WORKSPACE_SECTIONS.has(section));
}

/**
 * Sends visitors without a session cookie to sign-in before rendering starts,
 * so the response is a real redirect. The cookie's validity is checked by the
 * API on every call; an expired session surfaces as a 401 and the client
 * returns to /login.
 */
export function proxy(request: NextRequest) {
    const { pathname, search } = request.nextUrl;
    if (isUnknownWorkspacePath(pathname)) return NextResponse.rewrite(new URL("/_/not/found/here", request.url));
    // A malformed form link is a 404 for the visitor, not a sign-in page.
    if ((pathname === "/f" || pathname.startsWith("/f/")) && !isPublicForm(pathname)) {
        return NextResponse.rewrite(new URL("/_/not/found/here", request.url));
    }
    if (PUBLIC_PATHS.has(pathname) || isPublicForm(pathname) || request.cookies.has(SESSION_COOKIE)) return NextResponse.next();
    const login = new URL("/login", request.url);
    login.searchParams.set("next", pathname + search);
    return NextResponse.redirect(login);
}

export const config = {
    // Everything except the API proxy, Next internals and static files.
    matcher: ["/((?!api/|_next/|icons/|images/|fonts/|_not-found)(?!.*\\.[a-z0-9]+$).+)"],
};
