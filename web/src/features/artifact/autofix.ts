/** Fix requests the app sends on its own for one artifact, before leaving it to the user. */
export const MAX_AUTO_FIX_ATTEMPTS = 2;

/** A saved artifact version whose preview broke, as the panel saw it. */
export interface PreviewFailure {
  conversationId: string;
  artifactId: string;
  version: number;
  title: string;
  /** What broke: errors, blocked resources, a blank page. */
  issues: string[];
  /** console.error output, sent along as context. */
  console: string[];
}

const PROMPT_HEAD = "The preview of the artifact";
const MAX_LISTED = 6;

export function failureKey(f: Pick<PreviewFailure, "artifactId" | "version">): string {
  return `${f.artifactId}@${f.version}`;
}

/** The message that hands a broken preview back to the model. */
export function buildFixPrompt(f: PreviewFailure): string {
  const list = (items: string[]) =>
    items
      .slice(0, MAX_LISTED)
      .map((i) => `- ${i}`)
      .join("\n") + (items.length > MAX_LISTED ? `\n- …and ${items.length - MAX_LISTED} more` : "");

  let text = `${PROMPT_HEAD} “${f.title}” (artifactId "${f.artifactId}", version ${f.version}) failed:\n\n${list(f.issues)}`;
  if (f.console.length > 0) text += `\n\nConsole errors:\n\n${list(f.console)}`;
  text += `\n\nFix these problems with update_artifact on artifactId "${f.artifactId}", and keep the rest of the artifact as it is.`;
  return text;
}

export function isFixPrompt(text: string): boolean {
  return text.startsWith(PROMPT_HEAD);
}
