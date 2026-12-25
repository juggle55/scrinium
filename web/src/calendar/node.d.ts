// The part of Node that the tests use. The package with all types would be
// another dependency.
declare module "node:test" {
  function test(name: string, run: () => void | Promise<void>): void;
  namespace test {
    function afterEach(run: () => void): void;
  }
  export default test;
  export const mock: { timers: { enable(options: { apis: string[] }): void; tick(ms: number): void; reset(): void } };
}
declare module "node:assert/strict" {
  const assert: {
    equal(actual: unknown, expected: unknown, message?: string): void;
    deepEqual(actual: unknown, expected: unknown, message?: string): void;
    ok(value: unknown, message?: string): void;
    throws(run: () => unknown, message?: string): void;
    rejects(promise: Promise<unknown>): Promise<void>;
    fail(message: string): never;
    match(actual: string, expected: RegExp, message?: string): void;
    doesNotMatch(actual: string, expected: RegExp, message?: string): void;
  };
  export default assert;
}
declare module "node:fs" {
  export function existsSync(path: URL | string): boolean;
  export function readdirSync(path: URL | string, options?: { recursive: boolean }): string[];
  export function readFileSync(path: URL | string): { readUInt32BE(offset: number): number };
  export function readFileSync(path: URL | string, encoding: "utf8"): string;
}
declare module "node:vm" {
  const vm: { runInNewContext(code: string, globals: object): unknown };
  export default vm;
}
declare module "node:process" {
  const process: { env: Record<string, string> };
  export default process;
}
