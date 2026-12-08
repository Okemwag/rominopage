// End-to-end smoke test through the web proxy (the path a browser uses).
// Usage: node scripts/smoke.mjs [web-origin]   (default http://localhost:3000)
const WEB = process.argv[2] ?? process.env.WEB ?? "http://localhost:3000";
let cookie = "", fails = 0;
const ok = (c, m) => { console.log(`${c ? "ok  " : "FAIL"} ${m}`); if (!c) fails++; };
async function call(method, path, body, extra = {}) {
  const res = await fetch(`${WEB}/api/v1${path}`, {
    method, redirect: "manual",
    headers: { "content-type": "application/json", origin: WEB, cookie, ...extra },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  for (const c of res.headers.getSetCookie()) cookie = c.split(";")[0];
  const text = await res.text();
  let json; try { json = JSON.parse(text); } catch { json = null; }
  return { status: res.status, json };
}
const email = `smoke-${Date.now()}@example.com`;
let r = await call("POST", "/auth/register", { email, full_name: "Smoke Test", password: "correct horse battery staple 42" });
ok(r.status === 201, `register ${r.status}`);
ok(cookie.startsWith("sf_session="), "session cookie set through the proxy");
r = await call("POST", "/organizations", { name: "Smoke Org" });
ok(r.status === 201, `create organization ${r.status}`);
const org = r.json?.data?.id;
r = await call("POST", `/organizations/${org}/contacts`, { first_name: "Amina", phones: ["0712 345 678"] });
ok(r.status === 201, `create contact ${r.status}`);
r = await call("GET", `/organizations/${org}/contacts?limit=10`);
ok(r.status === 200 && r.json?.data?.length === 1 && r.json?.meta !== undefined, "list contacts with meta");
r = await call("GET", `/organizations/${org}/conversations?limit=10`);
ok(r.status === 200, `inbox list ${r.status}`);
r = await call("POST", `/organizations/${org}/contacts`, { first_name: "x" }, { origin: "https://evil.example" });
ok(r.status === 403, `cross-origin write refused (${r.status})`);
r = await call("GET", `/organizations/00000000-0000-0000-0000-000000000000/contacts`);
ok(r.status === 404, `unknown organization hidden (${r.status})`);
const ctl = new AbortController();
const sse = await fetch(`${WEB}/api/v1/organizations/${org}/events`, { headers: { cookie, accept: "text/event-stream" }, signal: ctl.signal });
ok(sse.status === 200 && (sse.headers.get("content-type") ?? "").includes("text/event-stream"), "event stream opens");
ctl.abort();
r = await call("POST", "/auth/logout");
ok(r.status === 204 || r.status === 200, `logout ${r.status}`);
console.log(fails ? `\n${fails} problem(s)` : "\nno problems");
process.exit(fails ? 1 : 0);
