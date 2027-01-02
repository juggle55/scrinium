// The clock of the demo starts at the time of the made-up data and goes on from there, as in the tests.

import { now } from "./fakeData.ts";

const Real = Date;
const ahead = now - Real.now();

window.Date = class extends Real {
  constructor(...args: unknown[]) {
    super(...((args.length > 0 ? args : [Real.now() + ahead]) as [number]));
  }
  static now() {
    return Real.now() + ahead;
  }
} as DateConstructor;
