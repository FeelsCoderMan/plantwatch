// Store is the console's external store (the observer pattern): it holds one
// value and tells its listeners when it changes; React reads it through
// useSyncExternalStore (subscribe, getState).
export class Store<T> {
  private state: T;
  private readonly listeners = new Set<() => void>();

  constructor(initial: T) {
    this.state = initial;
  }

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  readonly getState = (): T => this.state;

  // set replaces the state with change(state) and tells every listener.
  set(change: (state: T) => T): void {
    this.state = change(this.state);
    for (const listener of this.listeners) {
      listener();
    }
  }
}
