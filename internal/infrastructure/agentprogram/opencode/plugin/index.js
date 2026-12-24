// Cajex's part of one OpenCode agent: it tells Cajex which conversation the agent has and when its turns begin and end,
// gives the agent what arrived in its inbox, and keeps a command waiting that ends when the idle agent is to be woken.
import { spawn } from "node:child_process";

// OpenCode may load the plugin once per folder it works in; only the first one speaks for the agent.
const loaded = Symbol.for("cajex.plugin");
const waitAgainAfter = 1000;

const turnEvents = new Set([
  "session.execution.started",
  "session.execution.succeeded",
  "session.execution.failed",
  "session.execution.interrupted",
]);

export default {
  id: "cajex",
  setup(ctx) {
    if (globalThis[loaded]) {
      return;
    }
    globalThis[loaded] = true;
    const { cajex, session, wake } = ctx.options;
    const unloading = new AbortController();
    const subagents = new Set();
    const running = new Set();
    let current = session;
    let reported = "";
    // What Cajex is told goes one after the other, in the order it happened.
    let telling = Promise.resolve();

    // run gives what the command printed; a command that cannot run printed nothing.
    const run = (args, input) =>
      new Promise((resolve) => {
        try {
          const child = spawn(cajex, args, { stdio: ["pipe", "pipe", "ignore"] });
          const printed = [];
          running.add(child);
          child.stdout.on("data", (data) => printed.push(data));
          child.on("error", () => resolve(""));
          child.on("close", () => {
            running.delete(child);
            resolve(Buffer.concat(printed).toString("utf8").trim());
          });
          child.stdin.on("error", () => {});
          child.stdin.end(JSON.stringify(input));
        } catch {
          resolve("");
        }
      });

    // give hands a text to the conversation, one after the other, and tells whether the conversation took it.
    let giving = Promise.resolve();
    const give = (sessionID, text) => {
      giving = giving.then(async () => {
        try {
          await ctx.session.synthetic({ sessionID, text });
          return true;
        } catch {
          try {
            // OpenCode opens a conversation only with its first message, and so far there was none.
            await ctx.session.create({ id: sessionID });
            await ctx.session.synthetic({ sessionID, text });
            return true;
          } catch {
            return false;
          }
        }
      });
      return giving;
    };

    const tell = (type, sessionID) => {
      telling = telling.then(async () => {
        if (sessionID !== reported) {
          reported = sessionID;
          await run(["agent", "report-session", "--hook", "opencode"], { sessionID });
        }
        const text = await run(["inbox", "--hook", "opencode"], { type, sessionID });
        if (text && !(await give(sessionID, text))) {
          // Cajex counts what it handed out as read; now it is unread again, and Cajex decides when to try again.
          await run(["inbox", "--hook", "opencode"], { type: "cajex.handout.refused", sessionID });
        }
      });
    };

    const follow = async () => {
      for await (const { type, data } of ctx.event.subscribe({ signal: unloading.signal })) {
        const sessionID = data?.sessionID;
        if (typeof sessionID !== "string" || subagents.has(sessionID)) {
          continue;
        }
        if (type === "session.created") {
          if (data.parentID) {
            subagents.add(sessionID);
            continue;
          }
          current = sessionID;
        } else if (turnEvents.has(type)) {
          current = sessionID;
          tell(type, sessionID);
        }
      }
    };

    const wait = async () => {
      while (!unloading.signal.aborted) {
        const text = await run(["inbox", "--wait", "--hook", "opencode"], {});
        if (text) {
          // Nothing was marked read for a nudge: when it is refused no turn begins, and Cajex tries again.
          await give(current, text);
        } else {
          await new Promise((resolve) => setTimeout(resolve, waitAgainAfter));
        }
      }
    };

    tell("session.created", session);
    follow().catch(() => {});
    if (wake) {
      wait();
    }
    return () => {
      unloading.abort();
      running.forEach((child) => child.kill());
      delete globalThis[loaded];
    };
  },
};
