import { transform } from "sucrase";
import type { ArtifactKind } from "../../bridge/mygo";

export const ARTIFACT_SANDBOX_ATTR = "allow-scripts";

export const ARTIFACT_CSP =
  "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; font-src data:; connect-src 'none'; form-action 'none'; base-uri 'none';";

/** What a preview reports about itself to the panel, over postMessage. */
export type PreviewIssueKind =
  /** An uncaught exception or rejected promise. */
  | "error"
  /** A script or stylesheet the sandbox refused to load. */
  | "blocked"
  /** The page finished loading and shows nothing. */
  | "blank"
  /** console.error output: context for a fix, not a failure by itself. */
  | "console";

export type PreviewMessage =
  | { source: "chatbot-artifact"; type: "preview-issue"; kind: PreviewIssueKind; message: string }
  /** Sent once the checks after load have run. */
  | { source: "chatbot-artifact"; type: "preview-checked" };

export function isPreviewMessage(data: unknown): data is PreviewMessage {
  return Boolean(data) && typeof data === "object" && (data as { source?: unknown }).source === "chatbot-artifact";
}

/** Issues that mean the preview is broken, as opposed to console noise. */
export function isBreakingIssue(kind: PreviewIssueKind): boolean {
  return kind !== "console";
}

/** How long after load the preview is checked for a blank page. */
export const PREVIEW_SETTLE_MS = 1200;

const ERROR_BRIDGE_SCRIPT = `<script>
(function(){
  function post(msg) {
    try { window.parent.postMessage(Object.assign({ source: "chatbot-artifact" }, msg), "*"); } catch (_) {}
  }
  function issue(kind, message) {
    post({ type: "preview-issue", kind: kind, message: String(message || "Unknown error").slice(0, 2000) });
  }
  window.addEventListener("error", function(ev) {
    if (ev.target && ev.target !== window) return;
    var e = ev.error;
    var where = ev.lineno ? " (line " + ev.lineno + (ev.colno ? ":" + ev.colno : "") + ")" : "";
    issue("error", (ev.message || (e && e.message) || "Script error") + where);
  });
  window.addEventListener("unhandledrejection", function(ev) {
    var r = ev.reason;
    issue("error", "Unhandled promise rejection: " + (r && r.message ? r.message : String(r)));
  });
  document.addEventListener("securitypolicyviolation", function(ev) {
    var d = ev.effectiveDirective || ev.violatedDirective || "";
    var what = /^script/.test(d) ? "script" : /^style/.test(d) ? "stylesheet" : /^font/.test(d) ? "font" : /^img/.test(d) ? "image" : /^connect/.test(d) ? "network request" : d;
    var msg = "The sandbox blocked a " + what + (ev.blockedURI ? " from " + ev.blockedURI : "") + ": previews run offline, so it must be inline.";
    issue(what === "script" || what === "stylesheet" || what === "network request" ? "blocked" : "console", msg);
  });
  var origError = console.error;
  console.error = function() {
    try {
      issue("console", Array.prototype.slice.call(arguments).map(function(a) {
        if (a && a.message) return a.message;
        try { return typeof a === "object" ? JSON.stringify(a) : String(a); } catch (_) { return String(a); }
      }).join(" "));
    } catch (_) {}
    if (origError) origError.apply(console, arguments);
  };
  window.addEventListener("load", function() {
    setTimeout(function() {
      var b = document.body;
      var empty = !b || (
        !(b.innerText || "").trim() &&
        !b.querySelector("img,svg,canvas,video,iframe,input,button,textarea,select") &&
        b.querySelectorAll("*").length < 4
      );
      if (empty) issue("blank", "The page rendered nothing visible.");
      post({ type: "preview-checked" });
    }, ${PREVIEW_SETTLE_MS});
  });
})();
</script>`;

const BASE_STYLES = `<style>
:root { color-scheme: light dark; font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", system-ui, sans-serif; }
body { margin: 0; padding: 16px; color: #0d0d0d; background: #ffffff; line-height: 1.55; }
@media (prefers-color-scheme: dark) { body { color: #ececec; background: #212121; } }
pre, code { font-family: "SF Mono", ui-monospace, monospace; }
</style>`;

const OFFLINE_REACT_RUNTIME = `<script>
(function(){
  var hooks = [];
  var hookIdx = 0;
  var rootEl = null;
  var rootComponent = null;
  var pendingEffects = [];

  function rerender() {
    if (!rootEl || !rootComponent) return;
    hookIdx = 0;
    pendingEffects = [];
    var vnode = createElement(rootComponent, null);
    rootEl.innerHTML = "";
    rootEl.appendChild(renderNode(vnode));
    for (var i = 0; i < pendingEffects.length; i++) {
      try { pendingEffects[i](); } catch (e) { setTimeout(function() { throw e; }); }
    }
  }

  function createElement(type, props) {
    var children = [];
    for (var i = 2; i < arguments.length; i++) {
      var child = arguments[i];
      if (Array.isArray(child)) {
        for (var j = 0; j < child.length; j++) children.push(child[j]);
      } else if (child !== null && child !== undefined && child !== false && child !== true) {
        children.push(child);
      }
    }
    var finalProps = Object.assign({}, props || {}, { children: children.length === 1 ? children[0] : children });
    return { type: type, props: finalProps, children: children };
  }

  var Fragment = Symbol("Fragment");

  function renderNode(node) {
    if (node === null || node === undefined || node === false || node === true) {
      return document.createTextNode("");
    }
    if (typeof node === "string" || typeof node === "number") {
      return document.createTextNode(String(node));
    }
    if (Array.isArray(node)) {
      var frag = document.createDocumentFragment();
      node.forEach(function(n) { frag.appendChild(renderNode(n)); });
      return frag;
    }
    if (node.type === Fragment) {
      var f = document.createDocumentFragment();
      (node.children || []).forEach(function(c) { f.appendChild(renderNode(c)); });
      return f;
    }
    if (typeof node.type === "function") {
      return renderNode(node.type(node.props || {}));
    }
    var isSvg = ["svg","path","rect","circle","line","polyline","polygon","text","g"].indexOf(node.type) !== -1;
    var el = isSvg ? document.createElementNS("http://www.w3.org/2000/svg", node.type) : document.createElement(node.type);
    var props = node.props || {};
    Object.keys(props).forEach(function(k) {
      if (k === "children" || k === "key") return;
      var v = props[k];
      if (k === "className") {
        el.setAttribute("class", String(v));
      } else if (k === "style" && typeof v === "object" && v) {
        Object.keys(v).forEach(function(sk) { el.style[sk] = v[sk]; });
      } else if (k.startsWith("on") && typeof v === "function") {
        el.addEventListener(k.slice(2).toLowerCase(), v);
      } else if (v !== undefined && v !== null && v !== false) {
        if (k === "value" && "value" in el) el.value = v;
        else el.setAttribute(k, v === true ? "" : String(v));
      }
    });
    (node.children || []).forEach(function(c) { el.appendChild(renderNode(c)); });
    return el;
  }

  function useState(init) {
    var idx = hookIdx++;
    if (!(idx in hooks)) hooks[idx] = typeof init === "function" ? init() : init;
    var setState = function(next) {
      hooks[idx] = typeof next === "function" ? next(hooks[idx]) : next;
      rerender();
    };
    return [hooks[idx], setState];
  }

  function useReducer(reducer, init) {
    var pair = useState(init);
    return [pair[0], function(action) { pair[1](function(prev) { return reducer(prev, action); }); }];
  }

  function useMemo(fn, deps) {
    var idx = hookIdx++;
    var prev = hooks[idx];
    if (!prev || !deps || deps.some(function(d, i) { return d !== prev.deps[i]; })) {
      hooks[idx] = { val: fn(), deps: deps || [] };
    }
    return hooks[idx].val;
  }

  function useCallback(fn, deps) { return useMemo(function() { return fn; }, deps); }
  function useRef(init) {
    var idx = hookIdx++;
    if (!(idx in hooks)) hooks[idx] = { current: init };
    return hooks[idx];
  }
  function useEffect(fn, deps) {
    var idx = hookIdx++;
    var prev = hooks[idx];
    if (!prev || !deps || deps.some(function(d, i) { return d !== prev.deps[i]; })) {
      hooks[idx] = { deps: deps || [] };
      pendingEffects.push(fn);
    }
  }

  var React = {
    createElement: createElement,
    Fragment: Fragment,
    useState: useState,
    useEffect: useEffect,
    useMemo: useMemo,
    useCallback: useCallback,
    useRef: useRef,
    useReducer: useReducer
  };

  function SimpleChart(kind) {
    return function Chart(props) {
      var data = Array.isArray(props.data) ? props.data : [];
      var width = Number(props.width) || 460;
      var height = Number(props.height) || 240;
      var pad = 32;
      var keys = [];
      (Array.isArray(props.children) ? props.children : [props.children]).forEach(function(c) {
        if (c && c.props && c.props.dataKey && (c.type === Recharts.Bar || c.type === Recharts.Line)) {
          keys.push({ key: c.props.dataKey, color: c.props.fill || c.props.stroke || "#007aff" });
        }
      });
      if (keys.length === 0 && data[0]) {
        var k = Object.keys(data[0]).find(function(x) { return typeof data[0][x] === "number"; });
        if (k) keys.push({ key: k, color: "#007aff" });
      }
      var maxVal = 1;
      data.forEach(function(d) {
        keys.forEach(function(k) { var n = Number(d[k.key]) || 0; if (n > maxVal) maxVal = n; });
      });
      var elements = [];
      var innerW = width - pad * 2;
      var innerH = height - pad * 2;
      var step = data.length > 0 ? innerW / data.length : innerW;
      if (kind === "bar") {
        data.forEach(function(d, i) {
          keys.forEach(function(k, ki) {
            var val = Number(d[k.key]) || 0;
            var h = (val / maxVal) * innerH;
            var bw = Math.max(8, (step * 0.7) / Math.max(1, keys.length));
            var x = pad + i * step + ki * bw + 4;
            var y = pad + (innerH - h);
            elements.push(createElement("rect", { key: i + "-" + ki, x: x, y: y, width: bw, height: h, fill: k.color, rx: 3 }));
          });
        });
      } else {
        keys.forEach(function(k, ki) {
          var pts = data.map(function(d, i) {
            var val = Number(d[k.key]) || 0;
            var x = pad + i * step + step / 2;
            var y = pad + (innerH - (val / maxVal) * innerH);
            return x + "," + y;
          }).join(" ");
          elements.push(createElement("polyline", { key: ki, fill: "none", stroke: k.color, "stroke-width": 2.5, points: pts }));
        });
      }
      return createElement("svg", { width: width, height: height, viewBox: "0 0 " + width + " " + height }, elements);
    };
  }

  var Recharts = {
    ResponsiveContainer: function(p) { return createElement("div", { style: { width: "100%" } }, p.children); },
    BarChart: SimpleChart("bar"),
    LineChart: SimpleChart("line"),
    XAxis: function() { return null; },
    YAxis: function() { return null; },
    CartesianGrid: function() { return null; },
    Tooltip: function() { return null; },
    Legend: function() { return null; },
    Bar: function() { return null; },
    Line: function() { return null; }
  };

  React.default = React;
  React.__esModule = true;
  Recharts.default = Recharts;
  Recharts.__esModule = true;
  window.React = React;
  window.__MODULES__ = { react: React, recharts: Recharts };
  window.require = function(name) {
    if (window.__MODULES__[name]) return window.__MODULES__[name];
    throw new Error("Offline module not available in sandbox: " + name);
  };
  window.__MOUNT_REACT__ = function(Comp) {
    rootEl = document.getElementById("root");
    rootComponent = Comp;
    rerender();
  };
})();
</script>`;

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function simpleMarkdownToHtml(md: string): string {
  const escaped = escapeHtml(md);
  return escaped
    .replace(/^### (.+)$/gm, "<h3>$1</h3>")
    .replace(/^## (.+)$/gm, "<h2>$1</h2>")
    .replace(/^# (.+)$/gm, "<h1>$1</h1>")
    .replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>")
    .replace(/\*(.+?)\*/g, "<em>$1</em>")
    .replace(/`([^`]+)`/g, "<code>$1</code>")
    .replace(/\n\n+/g, "</p><p>")
    .replace(/^/, "<p>")
    .replace(/$/, "</p>");
}

export function compileReactArtifact(source: string): string {
  const result = transform(source, {
    transforms: ["jsx", "typescript", "imports"],
    jsxRuntime: "classic",
    production: true,
  });
  return result.code;
}

function injectHeadPrelude(html: string, prelude: string): string {
  const stripped = html.replace(/^\s*(?:<!doctype\b[^>]*>\s*)?/i, "");
  return `<!doctype html>\n${prelude}\n${stripped}`;
}

/** `extraPrelude` is markup of the app's own, placed after the sandbox's guards. */
export function buildArtifactSrcDoc(kind: ArtifactKind, content: string, extraPrelude = ""): string {
  const cspMeta = `<meta http-equiv="Content-Security-Policy" content="${ARTIFACT_CSP}">`;
  const prelude = `${cspMeta}\n${ERROR_BRIDGE_SCRIPT}${extraPrelude}`;

  if (kind === "html") {
    return injectHeadPrelude(content, prelude);
  }

  if (kind === "svg") {
    return `<!doctype html><html><head>${prelude}${BASE_STYLES}</head><body style="display:flex;align-items:center;justify-content:center;min-height:calc(100vh - 32px);">${content}</body></html>`;
  }

  if (kind === "markdown") {
    return `<!doctype html><html><head>${prelude}${BASE_STYLES}</head><body>${simpleMarkdownToHtml(content)}</body></html>`;
  }

  if (kind === "mermaid") {
    if (content.trim().startsWith("<svg")) {
      return `<!doctype html><html><head>${prelude}${BASE_STYLES}</head><body style="display:flex;align-items:center;justify-content:center;min-height:calc(100vh - 32px);">${content}</body></html>`;
    }
    return `<!doctype html><html><head>${prelude}${BASE_STYLES}</head><body><pre>${escapeHtml(content)}</pre></body></html>`;
  }

  let compiled = "";
  try {
    compiled = compileReactArtifact(content);
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    return `<!doctype html><html><head>${prelude}${BASE_STYLES}</head><body><script>throw new Error(${JSON.stringify("JSX compile error: " + msg).replace(/<\//g, "<\\/")});</script><pre style="color:#dc2626">${escapeHtml(msg)}</pre></body></html>`;
  }

  const safeCompiled = compiled.replace(/<\/script/gi, "<\\/script");
  return `<!doctype html><html><head>${prelude}${BASE_STYLES}${OFFLINE_REACT_RUNTIME}</head><body><div id="root"></div><script>
(function(){
  try {
    var exports = {};
    var module = { exports: exports };
    ${safeCompiled}
    var Comp = module.exports.default || exports.default || module.exports;
    if (typeof Comp !== "function") {
      throw new Error("React Artifact must export a default component function.");
    }
    window.__MOUNT_REACT__(Comp);
  } catch (err) {
    setTimeout(function() { throw err; });
  }
})();
</script></body></html>`;
}

export function buildMCPAppSrcDoc(html: string): string {
  const cspMeta = `<meta http-equiv="Content-Security-Policy" content="${ARTIFACT_CSP}">`;
  const mcpBridgeScript = `<script>
(function(){
  var nextId = 1;
  var pending = {};
  window.addEventListener("message", function(ev) {
    var d = ev.data;
    if (!d || d.jsonrpc !== "2.0" || !d.id || !pending[d.id]) return;
    var p = pending[d.id];
    delete pending[d.id];
    if (d.error) p.reject(new Error(d.error.message || "MCP host error"));
    else p.resolve(d.result);
  });
  window.mcpApp = {
    request: function(method, params) {
      var id = nextId++;
      return new Promise(function(resolve, reject) {
        pending[id] = { resolve: resolve, reject: reject };
        window.parent.postMessage({ jsonrpc: "2.0", id: id, method: method, params: params || {} }, "*");
      });
    },
    callTool: function(name, args) {
      return window.mcpApp.request("tools/call", { name: name, arguments: args || {} });
    },
    readResource: function(uri) {
      return window.mcpApp.request("resources/read", { uri: uri });
    }
  };
})();
</script>`;
  return injectHeadPrelude(html, `${cspMeta}\n${ERROR_BRIDGE_SCRIPT}\n${mcpBridgeScript}`);
}

export function artifactFileExtension(kind: ArtifactKind): string {
  const map: Record<ArtifactKind, string> = {
    html: "html",
    react: "tsx",
    svg: "svg",
    mermaid: "mmd",
    markdown: "md",
  };
  return map[kind] ?? "txt";
}
