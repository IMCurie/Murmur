import { isToolUIPart, type UIMessage } from "ai";

/**
 * Whether to send the reply on once the user has decided on a tool call:
 * when the last step has a decision and no call still waiting for one.
 *
 * The SDK's own test also wants every other call of the step answered, but a
 * reply saved by an older app paused with calls that need no leave left
 * unrun beside the one that does; the app runs those when the reply goes on,
 * so they must not hold it.
 */
export function continueAfterApproval({ messages }: { messages: UIMessage[] }): boolean {
  const message = messages.at(-1);
  if (message?.role !== "assistant") return false;
  const stepStart = message.parts.map((p) => p.type).lastIndexOf("step-start");
  const calls = message.parts.slice(stepStart + 1).filter(isToolUIPart);
  return calls.some((c) => c.state === "approval-responded") && calls.every((c) => c.state !== "approval-requested");
}
