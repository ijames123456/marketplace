import { useState, type SubmitEvent } from "react";
import { Link } from "react-router";
import { ApiError } from "../api/client";
import { useAuth } from "../auth/AuthProvider";
import { useMessages } from "../shared/preferences";
import type { LoginState } from "../shared/routerState";
import { alertBox, button, input, link, Loading, LoadError, Notice, outlineButton, surface } from "../shared/ui";
import type { ChatState } from "./chatState";
import { chatErrorMessage, toolNote } from "./chatText";
import { useChat } from "./useChat";
import { useCountdown } from "./useCountdown";

/** The most the server accepts; the same number as MAX_INPUT_CHARS in agent/. */
const maxQuestionChars = 500;

/**
 * The /chat page. What it shows depends on who is logged in.
 * @returns the heading and the loading, logged-out, error or chat view
 */
export function ChatPage() {
  const t = useMessages();
  return (
    <>
      <h2 className="mb-4 text-2xl/relaxed font-bold">{t.chatTitle}</h2>
      <ChatForUser />
    </>
  );
}

/**
 * @returns the view that matches the auth state
 */
function ChatForUser() {
  const t = useMessages();
  const { state, retry } = useAuth();
  switch (state.status) {
    case "loading":
      return <Loading />;
    case "error":
      return <LoadError error={t.authFailed} onRetry={retry} />;
    case "anonymous":
      return (
        <Notice>
          <Link to="/login" state={{ from: "/chat" } satisfies LoginState} className={link}>
            {t.logInToChat}
          </Link>
        </Notice>
      );
    case "user":
      // The key throws the old answer away when another user logs in.
      return <ChatView key={state.user.id} />;
  }
}

/**
 * The question box and the answer of the logged-in user.
 * @returns the form, the tool notes, the answer and any error
 */
function ChatView() {
  const t = useMessages();
  const { state, send, stop, retry } = useChat();
  const streaming = state.status === "streaming";
  // Seconds the server asked us to wait (429 + Retry-After); 0 when there is no wait.
  const retryAfter = state.error instanceof ApiError ? state.error.retryAfter : null;
  const waitSeconds = useCountdown(retryAfter, state.error);

  return (
    <div className="flex flex-col gap-4">
      <QuestionForm streaming={streaming} waiting={waitSeconds > 0} onSend={send} onStop={stop} />
      {state.status !== "idle" && <Reply state={state} waitSeconds={waitSeconds} onRetry={retry} />}
      <p className="text-stone-600 dark:text-stone-400">{t.chatHint}</p>
    </div>
  );
}

interface FormProps {
  streaming: boolean;
  /** The server asked us to wait before asking again. */
  waiting: boolean;
  onSend: (text: string) => void;
  onStop: () => void;
}

/**
 * @param props - whether an answer is coming, whether a rate-limit wait is on, and the two callbacks
 * @returns the textarea with the ask button, or the stop button while streaming
 */
function QuestionForm({ streaming, waiting, onSend, onStop }: Readonly<FormProps>) {
  const t = useMessages();
  const [text, setText] = useState("");

  /**
   * Sends the question unless it is blank.
   * @param event - the submit event; the page must not reload
   */
  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (text.trim() !== "") onSend(text.trim());
  }

  return (
    <form onSubmit={handleSubmit} className={`${surface} flex flex-col gap-3 p-4`}>
      <label htmlFor="chat-question" className="font-medium">
        {t.chatQuestion}
      </label>
      <textarea
        id="chat-question"
        rows={3}
        maxLength={maxQuestionChars}
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder={t.chatPlaceholder}
        className={input}
      />
      <div className="flex gap-3">
        <button type="submit" disabled={streaming || waiting || text.trim() === ""} className={button}>
          {t.ask}
        </button>
        {streaming && (
          <button type="button" onClick={onStop} className={outlineButton}>
            {t.stop}
          </button>
        )}
      </div>
    </form>
  );
}

/**
 * @param props.state - a state that is not idle
 * @param props.waitSeconds - seconds left of a Retry-After wait; the retry button waits too
 * @param props.onRetry - sends the same question again
 * @returns the tool notes, the answer and, after a failure, the error with a retry button
 */
function Reply({
  state,
  waitSeconds,
  onRetry,
}: Readonly<{ state: ChatState; waitSeconds: number; onRetry: () => void }>) {
  const t = useMessages();
  return (
    <div className={`${surface} flex flex-col gap-3 p-4`}>
      <ToolNotes state={state} />
      {/* Plain text: whatever the model writes cannot become markup. aria-busy holds back the
          screen reader until the answer is whole. */}
      <output className="block whitespace-pre-wrap" aria-busy={state.status === "streaming"}>
        {state.answer}
      </output>
      {state.status === "streaming" && state.answer === "" && <Loading />}
      {state.status === "stopped" && <p className="text-stone-600 dark:text-stone-400">{t.stopped}</p>}
      {state.status === "error" && (
        <div role="alert" className={`${alertBox} flex flex-wrap items-center justify-between gap-3`}>
          <p>{chatErrorMessage(state.error, t, waitSeconds)}</p>
          <button type="button" onClick={onRetry} disabled={waitSeconds > 0} className={outlineButton}>
            {t.retry}
          </button>
        </div>
      )}
    </div>
  );
}

/**
 * @param props.state - the chat state
 * @returns one line per tool call, or nothing
 */
function ToolNotes({ state }: Readonly<{ state: ChatState }>) {
  const t = useMessages();
  if (state.tools.length === 0) return null;
  return (
    <div className="text-sm text-stone-600 dark:text-stone-400">
      {state.tools.map((tool, index) => (
        // The list only grows and is never reordered, so the index is a stable key.
        <p key={`${index}-${tool.name}`} className={tool.ok ? "" : "text-amber-800 dark:text-amber-300"}>
          {toolNote(tool.name, tool.ok, t)}
        </p>
      ))}
    </div>
  );
}
