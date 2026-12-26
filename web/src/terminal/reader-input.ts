import type { ReaderInputState } from "./reader-availability";
import type { TerminalSessionLike } from "./session";
import type { KeySelection, KeyResult } from "./keys";

interface ReaderInputEvents {
  onFailed(message: string): void;
  onForwarded(count: number): void;
  onLog(event: string, detail?: unknown): void;
  onOccupied(message: string): void;
  onSending(count: number): void;
  onState?(state: ReaderInputState): void;
  onUncertain(message: string): void;
  onKeyResult?(result: KeyResult): void;
}

interface ReaderInputOptions {
  session(): TerminalSessionLike | undefined;
  occupied(): boolean;
  acquire(takeover: boolean): Promise<boolean>;
  // typing says that letters typed into the terminal are still on their way.
  // Herdr TUI gets keys on another way than text, so one could overtake them, and
  // after letters that may be lost, the person looks first. So what is sent then
  // waits for typingArrived or inputUnconfirmed.
  typing?(): boolean;
  // Herdr Core holds a key until about 3 s after the last typing, and the
  // server waits 5 s for its answer, so the page waits a little longer.
  core?: boolean;
}

const inputTimeoutMilliseconds = 2_500;
const coreKeyTimeoutMilliseconds = 6_000;

// Tracks one deliberate action's acknowledgement; the page owns the connection.
export class ReaderInputQueue {
  #events: ReaderInputEvents;
  #options: ReaderInputOptions;
  #state: ReaderInputState = "ready";
  #pending: string[] | undefined;
  #held: { send(): void; key: boolean } | undefined;
  #active: { session: TerminalSessionLike; requestID: number; key?: boolean } | undefined;
  #timer: number | undefined;
  #generation = 0;

  constructor(events: ReaderInputEvents, options: ReaderInputOptions) {
    this.#events = events;
    this.#options = options;
  }

  state(): ReaderInputState { return this.#state; }
  // keyWaits says that a key has no answer yet. Until it has, nothing typed goes out.
  keyWaits(): boolean { return this.#active?.key === true || this.#held?.key === true; }
  enqueue(text: string): boolean { return this.enqueueBatch([text]); }

  sendKey(key: KeySelection): boolean {
    const session = this.#options.session();
    if (this.#state !== "ready" || !session) return false;
    if (this.#options.typing?.()) {
      this.#hold(() => { if (!this.#pressKey(session, key)) this.#keyDone("not_sent"); }, true);
      return true;
    }
    return this.#pressKey(session, key);
  }

  #pressKey(session: TerminalSessionLike, key: KeySelection): boolean {
    const requestID = session.sendKey?.(key);
    if (requestID === undefined) return false;
    this.#active = { session, requestID, key: true };
    this.#setState("forwarding");
    this.#timer = window.setTimeout(() => this.#uncertain(), this.#options.core ? coreKeyTimeoutMilliseconds : inputTimeoutMilliseconds);
    return true;
  }

  keyResult(session: TerminalSessionLike, requestID: number, result: KeyResult): void {
    if (!this.#active?.key || this.#active.session !== session || this.#active.requestID !== requestID) return;
    this.#clearTimer();
    this.#active = undefined;
    this.#keyDone(result);
  }

  #keyDone(result: KeyResult): void {
    this.#setState(result === "unknown" ? "uncertain" : "ready");
    this.#events.onKeyResult?.(result);
  }

  // typingArrived sends what waited for the typed letters.
  typingArrived(): void {
    const held = this.#held;
    this.#held = undefined;
    held?.send();
  }

  #hold(send: () => void, key: boolean): void {
    this.#held = { send, key };
    this.#setState("forwarding");
  }

  enqueueBatch(chunks: string[]): boolean {
    const batch = chunks.filter(Boolean);
    if (this.#state !== "ready" || batch.length === 0) return false;
    if (!this.#options.session() && !this.#options.occupied()) return false;
    this.#pending = batch;
    this.#send();
    return true;
  }

  async retry(takeover: boolean): Promise<void> {
    if (!this.#pending || (takeover ? this.#state !== "occupied" : this.#state !== "failed")) return;
    if (takeover) {
      const generation = this.#generation;
      this.#setState("requesting");
      const acquired = await this.#options.acquire(true);
      if (generation !== this.#generation) return;
      if (!acquired) { this.#failed(); return; }
    }
    this.#send();
  }

  forwarded(session: TerminalSessionLike, requestID: number): void {
    if (this.#active?.session !== session || this.#active.requestID !== requestID || this.#active.key) return;
    this.#clearTimer();
    this.#active = undefined;
    this.#setState("ready");
    this.#events.onForwarded(1);
  }

  disconnected(session: TerminalSessionLike): void {
    if (this.#active?.session === session) this.#uncertain();
  }

  inputUnconfirmed(): void {
    this.#clearTimer();
    this.#held = undefined;
    this.#active = undefined;
    this.#pending = undefined;
    this.#setState("uncertain");
    this.#events.onUncertain("The input was handed to the connection, but delivery could not be confirmed. Check the terminal before sending it again.");
  }

  dismissUncertain(): void {
    if (this.#state === "uncertain") this.#setState("ready");
  }

  clearTarget(): void {
    this.#generation++;
    this.#clearTimer();
    this.#held = undefined;
    this.#pending = undefined;
    this.#active = undefined;
    this.#state = "ready";
  }

  #send(): void {
    const session = this.#options.session();
    if (!session) { this.#failed(); return; }
    const chunks = this.#pending;
    if (!chunks) return;
    if (this.#options.typing?.()) {
      this.#hold(() => this.#send(), false);
      return;
    }
    const requestID = session.inputBatch(chunks);
    if (requestID === undefined) { this.#failed(); return; }
    this.#pending = undefined;
    this.#active = { session, requestID };
    this.#setState("forwarding");
    this.#events.onSending(1);
    this.#timer = window.setTimeout(() => this.#uncertain(), inputTimeoutMilliseconds);
  }

  #failed(): void {
    if (this.#options.occupied()) {
      this.#setState("occupied");
      this.#events.onOccupied("Someone else is controlling this terminal, so your input was not sent.");
    } else {
      this.#setState("failed");
      this.#events.onFailed("The terminal input stream was not available, so your input was not sent.");
    }
  }

  #uncertain(): void {
    if (!this.#active) return;
    if (this.#active.key) {
      this.keyResult(this.#active.session, this.#active.requestID, "unknown");
      return;
    }
    this.inputUnconfirmed();
  }

  #clearTimer(): void {
    if (this.#timer !== undefined) window.clearTimeout(this.#timer);
    this.#timer = undefined;
  }

  #setState(state: ReaderInputState): void {
    this.#state = state;
    this.#events.onState?.(state);
  }
}
