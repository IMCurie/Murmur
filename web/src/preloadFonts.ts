// KaTeX declares its faces with font-display: block, so math lays out with fallback metrics and
// reflows its line when the real font lands. Preload the faces nearly every formula uses
// (letters, digits and operators, normal-size delimiters) so they are ready before the first reply.
import mainRegular from "katex/dist/fonts/KaTeX_Main-Regular.woff2?url";
import mathItalic from "katex/dist/fonts/KaTeX_Math-Italic.woff2?url";
import size1 from "katex/dist/fonts/KaTeX_Size1-Regular.woff2?url";

for (const href of [mainRegular, mathItalic, size1]) {
  const link = document.createElement("link");
  link.rel = "preload";
  link.as = "font";
  link.type = "font/woff2";
  link.crossOrigin = "anonymous";
  link.href = href;
  document.head.appendChild(link);
}
