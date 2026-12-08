// What each link or navigate() puts in the history entry. Vue Router calls it
// history.state too. One type for sender and reader: a misspelled key on the
// sending side no longer compiles.
//
// The reading side is NOT checked: useLocation().state is any, and an old history
// entry can hold anything. Treat it as untrusted input.

/** The state of /login. */
export interface LoginState {
  email?: string;
  registered?: boolean;
  /** Where to go after login. unknown on purpose: safeFrom has to check it. */
  from?: unknown;
}

/** The state of /products/:id. */
export interface ProductState {
  /** The list's query string, for the back link. */
  search?: string;
}
