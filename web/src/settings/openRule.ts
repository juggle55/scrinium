import type { Rule } from "../api";
import { navigate } from "../router";
import { rulesPath } from "./areas.ts";

/** A rule that the form for a new one begins with, such as that for a message. */
export type RuleState = { rule?: Rule };

export const openRule = (account: number, rule: Rule) => navigate(rulesPath(account), { state: { rule } satisfies RuleState });
