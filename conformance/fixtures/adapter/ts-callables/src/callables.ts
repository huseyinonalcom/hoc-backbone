export function dbQuery(): void {}

export function captureAndReturn(): () => void {
  let n = 0;
  const handle = dbQuery;
  return () => {
    n += 1;
    handle();
    dbQuery();
  };
}

export function mutateCaptured(): void {
  let n = 0;
  const inc = () => {
    n += 1;
  };
  inc();
  void n;
}

export function higherOrder(items: number[]): void {
  items.map((x) => {
    void x;
    dbQuery();
  });
  void Promise.resolve().then(() => {
    dbQuery();
  });
}

export function withTx(fn: () => void): void {
  fn();
}

export function inlineCallback(): void {
  withTx(() => {
    dbQuery();
  });
}

export function makeQueryFn(): () => void {
  return () => {
    dbQuery();
  };
}

export function invokeReturned(): void {
  makeQueryFn()();
}

export function overloaded(x: string): void;
export function overloaded(x: number): void;
export function overloaded(x: unknown): void {
  void x;
}

export const arrowFn = (x: number): number => x;

export class Box {
  method(): void {
    dbQuery();
  }
  get value(): number {
    return 1;
  }
  set value(v: number) {
    void v;
  }
}

export type Handler = () => void;
export interface Runnable {
  (): void;
}
export type GenericFn<T> = (x: T) => T;

export const handle: Handler = dbQuery;

export function shapes(): void {
  handle();
  const box = new Box();
  box.method();
  void box.value;
  box.value = 2;
  overloaded("x");
  arrowFn(1);
  const tear = dbQuery;
  tear();
  void dbQuery;
}
