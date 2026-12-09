// Helpers shared by the test files.
import { render } from "@testing-library/react";
import { StrictMode } from "react";
import { MemoryRouter } from "react-router";
import { vi } from "vitest";
import { App } from "../src/App";

/**
 * Builds an API product for a test reply.
 * @param id - the product ID
 * @param name - the product name
 * @returns a product in stock with a fixed price
 */
export const product = (id: string, name: string) => ({
  id,
  name,
  description: "",
  price_satang: 189000,
  stock: 1,
  in_stock: true,
});

/**
 * Builds a fake fetch response.
 * @param body - the value sent as the JSON body
 * @param status - the HTTP status; 200 by default
 * @returns a Response
 */
export const reply = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });

/**
 * Builds a 204 response, which is not allowed to have a body.
 * @returns a Response
 */
export const noContent = () => new Response(null, { status: 204 });

/**
 * The default answer of GET /me.
 * @returns a 401 Problem: nobody is logged in
 */
const nobody = () => reply({ detail: "log in first" }, 401);

/** Builds the response to one request other than GET /me. */
type Handler = (params: URLSearchParams, path: string, init?: RequestInit) => Response | Promise<Response>;

/**
 * Replaces the global fetch with a mock for the current test.
 * GET /me is answered separately and is not recorded in the mock: every page
 * sends it, and it would get in the way of "the last request" assertions.
 * @param handler - builds the response from the query, path and request options
 * @param me - answers GET /me; called on each request, so a test can change it
 * @returns the mock, so a test can inspect the requests
 */
export function stubFetch(handler: Handler, me: () => Response = nobody) {
  const mock = vi.fn(async (url: string, init?: RequestInit) => {
    const { searchParams, pathname } = new URL(url, "https://x");
    return handler(searchParams, pathname, init);
  });
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => (url === "/api/me" ? me() : mock(url, init)));
  return mock;
}

/**
 * Builds a streaming response like the assistant's.
 * @param frames - the data lines, each sent as one frame
 * @param opts.hold - when given, the stream stays open after the frames until it resolves
 * @param opts.after - frames sent after the hold; the stream closes after them
 * @returns a Response whose body is a stream
 */
export function streamReply(frames: string[], opts: { hold?: Promise<void>; after?: string[] } = {}) {
  const encoder = new TextEncoder();
  const send = (controller: ReadableStreamDefaultController<Uint8Array>, list: string[]) => {
    for (const frame of list) controller.enqueue(encoder.encode(`${frame}\n\n`));
  };
  const body = new ReadableStream<Uint8Array>({
    async start(controller) {
      send(controller, frames);
      await opts.hold;
      send(controller, opts.after ?? []);
      controller.close();
    },
  });
  return new Response(body, { status: 200, headers: { "Content-Type": "text/event-stream" } });
}

/**
 * Renders App inside StrictMode and a MemoryRouter.
 * MemoryRouter keeps the URL in memory, so each test picks its own start page.
 * @param path - the URL to start at; "/" by default
 * @returns the render result of Testing Library
 */
export const renderApp = (path = "/") =>
  render(
    <StrictMode>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </StrictMode>,
  );
