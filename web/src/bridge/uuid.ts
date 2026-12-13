const UUIDV7_REGEX = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

let lastTimestamp = 0;
let sequence = 0;

function fillRandomBytes(bytes: Uint8Array<ArrayBuffer>): void {
  if (typeof globalThis.crypto !== "undefined" && typeof globalThis.crypto.getRandomValues === "function") {
    globalThis.crypto.getRandomValues(bytes);
    return;
  }
  for (let i = 0; i < bytes.length; i++) {
    bytes[i] = Math.floor(Math.random() * 256);
  }
}

export function generateUUIDv7(nowMs: number = Date.now()): string {
  const bytes = new Uint8Array(new ArrayBuffer(16));
  fillRandomBytes(bytes);

  let ts = Math.max(0, Math.floor(nowMs));
  if (ts > lastTimestamp) {
    lastTimestamp = ts;
    sequence = ((bytes[6]! & 0x0f) << 8) | bytes[7]!;
  } else {
    ts = lastTimestamp;
    sequence = (sequence + 1) & 0x0fff;
    if (sequence === 0) {
      ts += 1;
      lastTimestamp = ts;
    }
  }

  bytes[0] = Math.floor(ts / 0x10000000000) & 0xff;
  bytes[1] = Math.floor(ts / 0x100000000) & 0xff;
  bytes[2] = (ts >>> 24) & 0xff;
  bytes[3] = (ts >>> 16) & 0xff;
  bytes[4] = (ts >>> 8) & 0xff;
  bytes[5] = ts & 0xff;

  bytes[6] = 0x70 | ((sequence >>> 8) & 0x0f);
  bytes[7] = sequence & 0xff;

  bytes[8] = (bytes[8]! & 0x3f) | 0x80;

  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

export function isUUIDv7(value: string): boolean {
  return UUIDV7_REGEX.test(value);
}
