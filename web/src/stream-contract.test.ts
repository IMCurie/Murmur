import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { readUIMessageStream, uiMessageChunkSchema } from "ai";
import type { UIMessage, UIMessageChunk } from "ai";
import { describe, expect, it } from "vitest";

type ContractScenario = {
  name: string;
  messageId: string;
  chunks: UIMessageChunk[];
  expectedParts: unknown[];
};

type ContractFixture = {
  scenarios: ContractScenario[];
};

function stripUndefined(value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.map(stripUndefined);
  }
  if (value !== null && typeof value === "object") {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(value as Record<string, unknown>)) {
      if (v !== undefined) {
        out[k] = stripUndefined(v);
      }
    }
    return out;
  }
  return value;
}

describe("Go internal/stream <-> ai@7.1.5 contract", () => {
  const fixturePath = resolve(import.meta.dirname, "../../testdata/stream-contract.json");
  const fixture = JSON.parse(readFileSync(fixturePath, "utf8")) as ContractFixture;

  for (const scenario of fixture.scenarios) {
    describe(scenario.name, () => {
      it("validates every chunk against ai@7.1.5 uiMessageChunkSchema", async () => {
        const schema = uiMessageChunkSchema();
        for (const [i, chunk] of scenario.chunks.entries()) {
          const result = await schema.validate?.(chunk);
          expect(result?.success, `chunk[${i}] (${chunk.type}) failed schema validation`).toBe(true);
        }
      });

      it("produces the exact same UIMessage.parts in readUIMessageStream as Go stream.Assembler", async () => {
        const stream = new ReadableStream<UIMessageChunk>({
          start(controller) {
            for (const chunk of scenario.chunks) {
              controller.enqueue(chunk);
            }
            controller.close();
          },
        });

        let lastMessage: UIMessage | undefined;
        for await (const msg of readUIMessageStream({ stream })) {
          lastMessage = msg;
        }

        expect(lastMessage).toBeDefined();
        expect(lastMessage?.id).toBe(scenario.messageId);
        expect(stripUndefined(lastMessage?.parts)).toEqual(scenario.expectedParts);
      });
    });
  }
});
