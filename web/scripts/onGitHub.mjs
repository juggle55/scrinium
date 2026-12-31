// A reporter for tests of Node that shows each failure at the run on GitHub, whose logs can only be read with a login. It does
// so at once, because a job that takes too long is stopped before the end. GitHub shows ten of them.

const escaped = (text) => text.replaceAll("%", "%25").replaceAll("\r", "").replaceAll("\n", "%0A");

export default async function* onGitHub(source) {
  for await (const { type, data } of source) {
    if (type === "test:fail" && data.details.type !== "suite") {
      const { cause } = data.details.error;
      const why = String(cause?.stack ?? cause ?? data.details.error).split("\n").filter((line) => !line.includes("node:internal")).slice(0, 25);
      yield `\n::error title=${escaped(data.name).replaceAll(":", "%3A").replaceAll(",", "%2C")}::${escaped(why.map((line) => line.slice(0, 300)).join("\n"))}\n`;
    }
  }
}
