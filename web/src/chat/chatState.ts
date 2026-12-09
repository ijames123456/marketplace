// What the chat page shows, as plain data. The functions are pure, so a test can
// call them without rendering anything (Vue: the same idea as a Pinia reducer).
import type { StreamEvent } from "../api/chat";
import { ChatEventError } from "../api/chat";

/** One tool call the assistant made. Only the outcome: the input holds the shopper's words. */
export interface ToolNote {
  name: string;
  ok: boolean;
}

/** The whole chat view. One question at a time; there is no history. */
export interface ChatState {
  status: "idle" | "streaming" | "done" | "stopped" | "error";
  question: string;
  answer: string;
  tools: ToolNote[];
  /** What went wrong; only set when status is "error". */
  error: unknown;
}

/** Nothing asked yet. */
export const idleState: ChatState = { status: "idle", question: "", answer: "", tools: [], error: null };

/**
 * @param question - what the shopper asked
 * @returns the state right after sending it
 */
export function startState(question: string): ChatState {
  return { ...idleState, status: "streaming", question };
}

/**
 * Applies one event of the stream.
 * @param state - the current state
 * @param event - text appends, reset clears the answer, tool adds a note
 * @returns the next state
 */
export function applyEvent(state: ChatState, event: StreamEvent): ChatState {
  switch (event.type) {
    case "text":
      return { ...state, answer: state.answer + event.text };
    case "reset":
      // Another model took over: what the first one wrote is not the answer.
      return { ...state, answer: "" };
    case "tool":
      return { ...state, tools: [...state.tools, { name: event.name, ok: event.ok }] };
  }
}

/**
 * @param state - the state while streaming
 * @returns the same answer, marked finished; other states stay as they are
 */
export function finish(state: ChatState): ChatState {
  return state.status === "streaming" ? { ...state, status: "done" } : state;
}

/**
 * @param state - the state while streaming
 * @returns the same answer, marked stopped by the shopper
 */
export function stopped(state: ChatState): ChatState {
  return state.status === "streaming" ? { ...state, status: "stopped" } : state;
}

/**
 * @param state - the state while streaming
 * @param error - what went wrong
 * @returns an error state that keeps the question and the partial answer
 */
export function failed(state: ChatState, error: unknown): ChatState {
  // The model refused: the text before it is not something to leave on the screen.
  const refused = error instanceof ChatEventError && error.code === "refused";
  return { ...state, status: "error", error, answer: refused ? "" : state.answer };
}
