import { useCallback, useEffect, useRef, useState } from "react";
import { streamChat } from "../api/chat";
import { unlessAborted } from "../shared/abortable";
import { applyEvent, failed, finish, idleState, startState, stopped, type ChatState } from "./chatState";

/** Turns a state into the next one. */
type Update = (state: ChatState) => ChatState;

/** What the chat page can do. */
export interface Chat {
  state: ChatState;
  send: (text: string) => void;
  stop: () => void;
  retry: () => void;
}

/**
 * Runs one question at a time and keeps what it shows.
 * @returns the state and the three actions; a new question cancels the one running
 */
export function useChat(): Chat {
  const [state, setState] = useState<ChatState>(idleState);
  // A ref, not state: changing it must not re-render, and the cleanup needs the latest one.
  const running = useRef<AbortController | null>(null);

  // Leaving the page closes the connection, so the server stops asking the model.
  useEffect(() => () => running.current?.abort(), []);

  const send = useCallback((text: string) => {
    running.current?.abort();
    const controller = new AbortController();
    running.current = controller;
    setState(startState(text));
    // After abort, a late event or error must not overwrite newer state.
    const update = unlessAborted<Update>(controller.signal, (change) => setState(change));
    streamChat(text, controller.signal, (event) => update((s) => applyEvent(s, event)))
      .then(() => update(finish))
      .catch((error: unknown) => update((s) => failed(s, error)));
  }, []);

  const stop = useCallback(() => {
    running.current?.abort();
    setState(stopped);
  }, []);

  const question = state.question;
  const retry = useCallback(() => send(question), [send, question]);

  return { state, send, stop, retry };
}
