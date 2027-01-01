package web

import (
	"fmt"
	"html"
	"net/http"
	"sort"
	"strings"
)

// libVersion is the web library version shown on /docs. Keep it
// in step with libs/web/tricks.info.
const libVersion = "1.2.0"

// serveDocs answers GET /docs: a self-contained HTML page (no
// external assets, no CDN, inline CSS and JS only). The layout
// follows FastAPI's Swagger UI — title with version and OAS3
// badges, route rows with solid method blocks, Parameters with
// a Try it out button, Request body, Responses — dressed in
// the Tricks site design: pure black, white bold headings,
// gray secondary text, monospace accents, thin dark borders,
// sharp corners, no gradients and no animations.
func (a *App) serveDocs(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	title := html.EscapeString(a.title)
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&b, "<title>%s — API docs</title>\n", title)
	b.WriteString(docsCSS)
	b.WriteString("</head>\n<body>\n")
	// Top bar, like the Tricks site: wordmark left, links right.
	b.WriteString("<div class=\"topbar\"><div class=\"topbar-inner\">")
	b.WriteString("<span class=\"brand\">Tricks <span class=\"brand-version\">web " + libVersion + "</span></span>")
	b.WriteString("<nav><a href=\"/docs\">Docs</a><a href=\"/openapi.json\">/openapi.json</a></nav>")
	b.WriteString("</div></div>\n")
	b.WriteString("<main>\n<header>\n")
	fmt.Fprintf(&b, "<h1>%s <span class=\"badge badge-version\">%s</span> <span class=\"badge badge-oas\">OAS3</span></h1>\n",
		title, libVersion)
	b.WriteString("<p class=\"openapi-link\"><a href=\"/openapi.json\">/openapi.json</a></p>\n")
	b.WriteString("</header>\n")
	b.WriteString("<div class=\"group-head\"><span>default</span><span class=\"group-count\">" +
		fmt.Sprintf("%d routes", len(a.routes)) + "</span></div>\n")
	if len(a.routes) == 0 {
		b.WriteString("<p class=\"empty\">No routes yet. Add one in your .trx file:</p>\n")
		b.WriteString("<pre class=\"code\">get \"/\"\n    give \"Hello!\"</pre>\n")
	}
	routes := append([]RouteInfo(nil), a.routes...)
	sort.SliceStable(routes, func(i, j int) bool {
		if routes[i].Path != routes[j].Path {
			return routes[i].Path < routes[j].Path
		}
		return routes[i].Method < routes[j].Method
	})
	for _, route := range routes {
		writeRouteDocs(&b, route)
	}
	b.WriteString("<footer>Built with <strong>Tricks</strong> — write it like you say it. " +
		"Install the framework with <code>tiki install web</code>.</footer>\n")
	b.WriteString("</main>\n")
	b.WriteString(docsJS)
	b.WriteString("</body>\n</html>\n")
	HTML(w, 200, b.String())
}

// routeSummary derives a short Swagger-style summary from the
// method and path: GET /todos/[id] -> "Read todos by id".
func routeSummary(route RouteInfo) string {
	verb := map[string]string{
		http.MethodGet: "Read", http.MethodPost: "Create",
		http.MethodPut: "Replace", http.MethodPatch: "Update",
		http.MethodDelete: "Delete",
	}[route.Method]
	if verb == "" {
		verb = route.Method
	}
	var words []string
	for _, segment := range strings.Split(route.Path, "/") {
		if segment == "" {
			continue
		}
		if strings.HasPrefix(segment, "[") && strings.HasSuffix(segment, "]") {
			words = append(words, "by "+segment[1:len(segment)-1])
		} else {
			words = append(words, strings.ReplaceAll(segment, "-", " "))
		}
	}
	if len(words) == 0 {
		return verb + " root"
	}
	return verb + " " + strings.Join(words, " ")
}

// writeRouteDocs renders one route the Swagger way: a row with
// a solid method block, monospace path and summary; expanded,
// it shows Parameters (with Try it out), Request body on write
// methods, the Execute/Clear bar and server response in try
// mode, then Responses.
func writeRouteDocs(b *strings.Builder, route RouteInfo) {
	method := html.EscapeString(route.Method)
	path := html.EscapeString(route.Path)
	lower := strings.ToLower(method)
	fmt.Fprintf(b, "<details class=\"route route-%s\" data-method=\"%s\" data-path=\"%s\">\n",
		lower, method, path)
	fmt.Fprintf(b, "<summary><span class=\"method m-%s\">%s</span><code class=\"path\">%s</code>"+
		"<span class=\"summary\">%s</span><span class=\"chevron\">▾</span></summary>\n",
		lower, method, path, html.EscapeString(routeSummary(route)))
	b.WriteString("<div class=\"route-body\">\n")

	// Parameters header with Try it out, like Swagger.
	b.WriteString("<div class=\"section-head\"><span class=\"section-tab\">Parameters</span>" +
		"<button type=\"button\" class=\"try-btn\">Try it out</button></div>\n")
	params := pathParams(route.Path)
	if len(params) == 0 && len(route.Needs) == 0 {
		b.WriteString("<div class=\"no-params\">No parameters</div>\n")
	} else {
		b.WriteString("<table class=\"params\">\n<tr><th class=\"col-name\">Name</th><th>Description</th></tr>\n")
		for _, param := range params {
			writeParamRow(b, param, "text", "path")
		}
		for _, need := range route.Needs {
			writeParamRow(b, need.Name, need.Type, "query")
		}
		b.WriteString("</table>\n")
	}

	// Request body on write methods: example block that becomes
	// an editable textarea in try mode.
	if route.Method == http.MethodPost || route.Method == http.MethodPut ||
		route.Method == http.MethodPatch {
		b.WriteString("<div class=\"section-head body-head\"><span>Request body " +
			"<span class=\"required\">required</span></span>" +
			"<span class=\"content-type\">application/json</span></div>\n")
		b.WriteString("<div class=\"body-box\"><p class=\"example-label\">Example Value</p>")
		b.WriteString("<pre class=\"code example\">{\n  \"key\": \"value\"\n}</pre>")
		b.WriteString("<textarea class=\"body-input\" data-kind=\"body\" rows=\"6\" " +
			"spellcheck=\"false\">{\n  \"key\": \"value\"\n}</textarea></div>\n")
	}

	// Execute / Clear bar and the server response area, shown
	// in try mode, in Swagger's positions.
	b.WriteString("<div class=\"execute-bar\">" +
		"<button type=\"button\" class=\"execute-btn\">Execute</button>" +
		"<button type=\"button\" class=\"clear-btn\">Clear</button></div>\n")
	b.WriteString("<p class=\"error\" hidden></p>\n")
	b.WriteString("<div class=\"result\" hidden>\n")
	b.WriteString("<h3>Request URL</h3>\n<pre class=\"code request-url\"></pre>\n")
	b.WriteString("<h3>Server response</h3>\n")
	b.WriteString("<table class=\"responses\"><tr><th class=\"col-code\">Code</th><th>Details</th></tr>\n")
	b.WriteString("<tr><td class=\"response-code\"></td><td>" +
		"<p class=\"detail-label\">Response body</p><pre class=\"code response-body\"></pre>" +
		"<p class=\"detail-label\">Response headers</p><pre class=\"code response-headers\"></pre>" +
		"</td></tr></table>\n")
	b.WriteString("</div>\n")

	// Responses table.
	b.WriteString("<div class=\"section-head responses-head\"><span>Responses</span></div>\n")
	b.WriteString("<table class=\"responses\">\n<tr><th class=\"col-code\">Code</th>" +
		"<th>Description</th><th class=\"col-links\">Links</th></tr>\n")
	b.WriteString("<tr><td>200</td><td><span class=\"response-desc\">Successful Response</span></td>" +
		"<td class=\"links\">No links</td></tr>\n")
	if len(route.Needs) > 0 {
		b.WriteString("<tr><td>400</td><td><span class=\"response-desc\">Validation Error</span>" +
			"<p class=\"response-note\">A required needs input is missing or the wrong type.</p></td>" +
			"<td class=\"links\">No links</td></tr>\n")
	}
	b.WriteString("<tr><td>default</td><td><span class=\"response-desc\">Error Response</span></td>" +
		"<td class=\"links\">No links</td></tr>\n")
	b.WriteString("</table>\n")
	b.WriteString("</div>\n</details>\n")
}

// writeParamRow renders one Swagger parameter row: bold name
// with red required marker, type, italic (path)/(query), and
// the input that appears in try mode.
func writeParamRow(b *strings.Builder, name, tricksType, where string) {
	escName := html.EscapeString(name)
	escType := html.EscapeString(tricksType)
	fmt.Fprintf(b, "<tr><td class=\"param-name\"><strong>%s</strong> "+
		"<span class=\"required\">* required</span><br>"+
		"<span class=\"param-type\">%s</span><br>"+
		"<span class=\"param-where\">(%s)</span></td>"+
		"<td class=\"param-input-cell\">"+
		"<input type=\"%s\" data-kind=\"%s\" data-name=\"%s\" data-type=\"%s\" "+
		"placeholder=\"%s\" required></td></tr>\n",
		escName, escType, where,
		inputType(tricksType), where, escName, escType, escName)
}

// inputType picks the plain HTML input type for a needs type.
func inputType(tricksType string) string {
	switch tricksType {
	case "number", "decimal":
		return "number"
	default:
		return "text"
	}
}

// docsCSS is the whole /docs stylesheet, inline so the page
// works offline and inside a single binary. Swagger layout,
// Tricks site design: pure black, white headings, gray text,
// monospace accents, thin dark borders, sharp corners, solid
// method colors, no gradients, no animations, no shadows.
const docsCSS = `<style>
*{box-sizing:border-box}
body{margin:0;background:#000;color:#d4d4d4;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;font-size:14px;line-height:1.55}
code,pre,input,textarea,.method,.path,.badge,.brand-version,.group-head,.section-tab,.content-type{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
a{color:#7ab8ff;text-decoration:none}
a:hover{text-decoration:underline}
.topbar{border-bottom:1px solid #262626}
.topbar-inner{max-width:1100px;margin:0 auto;padding:14px 24px;display:flex;align-items:center;justify-content:space-between}
.brand{color:#fff;font-weight:700;font-size:17px;letter-spacing:-.01em}
.brand-version{font-size:11px;font-weight:400;color:#a3a3a3;border:1px solid #333;padding:2px 7px;margin-left:8px;vertical-align:2px}
.topbar nav a{color:#a3a3a3;font-size:13px;margin-left:26px}
.topbar nav a:first-child{color:#fff;font-weight:600}
main{max-width:1100px;margin:0 auto;padding:44px 24px 64px}
header{margin-bottom:36px}
h1{color:#fff;font-size:40px;font-weight:800;letter-spacing:-.02em;margin:0;line-height:1.15}
.badge{font-size:11px;font-weight:700;padding:3px 8px;vertical-align:super;letter-spacing:.02em}
.badge-version{background:#333;color:#e5e5e5}
.badge-oas{background:#89bf04;color:#000}
.openapi-link{margin:8px 0 0;font-size:13px}
.group-head{display:flex;justify-content:space-between;align-items:baseline;border-bottom:1px solid #262626;padding-bottom:10px;margin-bottom:16px;color:#fff;font-size:20px;font-weight:700;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif}
.group-count{color:#737373;font-size:12px;font-weight:400}
.empty{color:#a3a3a3}
.route{border:1px solid #262626;margin:0 0 10px;background:#0a0a0a}
.route-get{border-color:#1d3a52}.route-post{border-color:#173d27}
.route-put{border-color:#4a3205}.route-patch{border-color:#2e2150}
.route-delete{border-color:#4a1518}
summary{cursor:pointer;padding:8px;display:flex;align-items:center;gap:14px;list-style:none}
summary::-webkit-details-marker{display:none}
.method{font-weight:700;font-size:13px;letter-spacing:.04em;color:#fff;padding:7px 0;min-width:84px;text-align:center;flex:none}
.m-get{background:#2f81c4}.m-post{background:#2e9e5b}.m-put{background:#d97c06}
.m-patch{background:#7c5cd6}.m-delete{background:#d33a3a}
.path{color:#fff;font-size:15px;font-weight:700;word-break:break-all}
.summary{color:#a3a3a3;font-size:13px}
.chevron{margin-left:auto;color:#737373;padding-right:8px}
details[open] .chevron{transform:rotate(180deg)}
.route-body{border-top:1px solid #262626}
.section-head{display:flex;align-items:center;justify-content:space-between;padding:14px 18px;border-bottom:1px solid #1f1f1f;color:#fff;font-weight:700;font-size:15px}
.section-tab{border-bottom:2px solid #fff;padding-bottom:12px;margin-bottom:-15px;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif}
.try-btn,.clear-btn{font:inherit;font-size:13px;font-weight:600;background:#000;color:#fff;border:1px solid #525252;border-radius:0;padding:7px 20px;cursor:pointer}
.try-btn:hover,.clear-btn:hover{border-color:#fff}
.no-params{padding:16px 18px;color:#737373}
table{border-collapse:collapse;width:100%}
th{text-align:left;color:#fff;font-size:13px;padding:12px 18px;border-bottom:1px solid #262626}
td{padding:14px 18px;vertical-align:top;border-bottom:1px solid #171717}
.col-name{width:32%}.col-code{width:14%}.col-links{width:14%}
.param-name strong{color:#fff;font-size:14px}
.required{color:#f87171;font-size:11px;font-weight:600}
.param-type{color:#d4d4d4;font-size:13px}
.param-where{color:#737373;font-style:italic;font-size:12px}
.param-input-cell input{display:none;width:100%;max-width:340px;padding:8px 10px;background:#000;color:#fff;border:1px solid #404040;border-radius:0;font-size:13px}
details.trying .param-input-cell input{display:block}
input:focus,textarea:focus{outline:1px solid #fff;outline-offset:0}
.body-head .content-type{font-size:12px;font-weight:400;color:#a3a3a3;border:1px solid #333;padding:5px 10px}
.body-box{padding:16px 18px}
.example-label,.detail-label{color:#a3a3a3;font-size:12px;margin:0 0 8px}
.code{background:#171717;border:1px solid #262626;color:#e5e5e5;padding:14px 16px;overflow-x:auto;margin:0;white-space:pre-wrap;word-break:break-word;font-size:13px;line-height:1.6}
.body-input{display:none;width:100%;background:#171717;border:1px solid #404040;color:#fff;border-radius:0;padding:14px 16px;font-size:13px;line-height:1.6;resize:vertical}
details.trying .body-input{display:block}
details.trying .example{display:none}
.execute-bar{display:none;gap:12px;padding:16px 18px}
details.trying .execute-bar{display:flex}
.execute-btn{flex:1;font:inherit;font-size:14px;font-weight:700;background:#fff;color:#000;border:1px solid #fff;border-radius:0;padding:11px;cursor:pointer}
.execute-btn:disabled{background:#525252;border-color:#525252;color:#d4d4d4;cursor:default}
.clear-btn{padding:11px 28px}
.error{color:#f87171;font-weight:600;margin:0;padding:0 18px 16px}
.result{padding:4px 18px 18px}
.result h3{color:#fff;font-size:15px;margin:18px 0 10px}
.response-code{color:#fff;font-weight:700}
.response-desc{display:block;background:#262626;color:#fff;font-style:italic;font-size:13px;padding:8px 12px}
.response-note{color:#737373;font-size:12px;margin:8px 0 0}
.links{color:#737373;font-style:italic}
footer{color:#737373;font-size:13px;margin-top:40px;border-top:1px solid #262626;padding-top:18px}
footer strong{color:#fff}
footer code{color:#d4d4d4}
@media(max-width:640px){h1{font-size:30px}.summary{display:none}.method{min-width:68px}main{padding:28px 14px 48px}.topbar-inner{padding:12px 14px}}
</style>
`

// docsJS wires the Swagger try-it flow: Try it out reveals the
// inputs and Execute bar (button becomes Cancel), Execute
// validates required fields, fetches the real route, and shows
// the request URL and server response; Clear resets. Plain
// JS, no libraries, careful with quotes.
const docsJS = `<script>
document.querySelectorAll("details.route").forEach(function (route) {
  var tryBtn = route.querySelector(".try-btn");
  var executeBtn = route.querySelector(".execute-btn");
  var clearBtn = route.querySelector(".clear-btn");
  var errorBox = route.querySelector(".error");
  var result = route.querySelector(".result");
  var urlPre = route.querySelector(".request-url");
  var codeCell = route.querySelector(".response-code");
  var bodyPre = route.querySelector(".response-body");
  var headersPre = route.querySelector(".response-headers");
  tryBtn.addEventListener("click", function () {
    var trying = route.classList.toggle("trying");
    tryBtn.textContent = trying ? "Cancel" : "Try it out";
    if (!trying) { errorBox.hidden = true; }
  });
  clearBtn.addEventListener("click", function () {
    route.querySelectorAll("input").forEach(function (input) { input.value = ""; });
    result.hidden = true;
    errorBox.hidden = true;
  });
  executeBtn.addEventListener("click", function () {
    errorBox.hidden = true;
    var method = route.getAttribute("data-method");
    var path = route.getAttribute("data-path");
    var missing = [];
    route.querySelectorAll("input[data-kind=path]").forEach(function (input) {
      var value = input.value.trim();
      if (!value) { missing.push(input.getAttribute("data-name")); return; }
      path = path.split("[" + input.getAttribute("data-name") + "]")
        .join(encodeURIComponent(value));
    });
    var query = [];
    route.querySelectorAll("input[data-kind=query]").forEach(function (input) {
      var value = input.value.trim();
      if (!value) { missing.push(input.getAttribute("data-name")); return; }
      query.push(encodeURIComponent(input.getAttribute("data-name")) +
        "=" + encodeURIComponent(value));
    });
    if (missing.length) {
      errorBox.textContent = "Fill the required field(s) first: " + missing.join(", ");
      errorBox.hidden = false;
      return;
    }
    var url = path + (query.length ? "?" + query.join("&") : "");
    var bodyBox = route.querySelector("textarea[data-kind=body]");
    var body = bodyBox ? bodyBox.value.trim() : "";
    var options = { method: method, headers: {} };
    if (body) {
      options.body = body;
      options.headers["Content-Type"] = "application/json";
    }
    result.hidden = false;
    urlPre.textContent = window.location.origin + url;
    codeCell.textContent = "";
    bodyPre.textContent = "Sending...";
    headersPre.textContent = "";
    executeBtn.disabled = true;
    fetch(url, options).then(function (response) {
      return response.text().then(function (text) {
        var shown = text;
        try { shown = JSON.stringify(JSON.parse(text), null, 2); } catch (e) {}
        var headers = [];
        response.headers.forEach(function (value, name) {
          headers.push(name + ": " + value);
        });
        codeCell.textContent = response.status;
        bodyPre.textContent = shown;
        headersPre.textContent = headers.join("\n");
      });
    }).catch(function (err) {
      codeCell.textContent = "";
      bodyPre.textContent = "Request failed: " + err.message;
    }).finally(function () {
      executeBtn.disabled = false;
    });
  });
});
</script>
`
