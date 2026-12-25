/** State that lives above the pages. Read it with useStore. */
export class Store<State extends object> {
  private listeners = new Set<() => void>();

  constructor(public state: State) {}

  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => void this.listeners.delete(listener);
  };

  protected set(change: Partial<State>) {
    this.state = { ...this.state, ...change };
    this.listeners.forEach((listener) => listener());
  }
}
