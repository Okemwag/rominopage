/** Escapes text for an HTML attribute in the snippet customers paste. */
const attr = (v: string) => v.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

/** The embed snippet: the script passes the page's full address (with its
 * UTM tags) to the form, which browsers otherwise hide from iframes. */
export function embedSnippet(hostedURL: string, title: string, key: string) {
    const src = new URL(hostedURL);
    src.searchParams.set("embed", "1");
    const id = `salesflow-form-${key}`;
    return `<iframe id="${attr(id)}" src="${attr(src.toString())}" title="${attr(title)}" style="width:100%;max-width:560px;height:640px;border:0" loading="lazy"></iframe>
<script>(function(){var f=document.getElementById(${JSON.stringify(id)}),u=new URL(f.src);u.searchParams.set("page",location.href);f.src=u.toString();})();</script>`;
}
