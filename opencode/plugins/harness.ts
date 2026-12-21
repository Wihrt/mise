// OpenCode plugin: hands every tool call to `harness guard --agent opencode` and applies its verdict.
// It holds no rule of its own: the rules live in the harness. Any failure to get an answer blocks the call.
import { spawnSync } from "node:child_process"

const TIMEOUT_MS = 120_000 // a guard (tooling-guard) can run a repository audit
const asks = new Map<string, string>()

const judge = (tool: string, input: unknown, cwd: string): { decision: string; reason?: string } => {
  const r = spawnSync("harness", ["guard", "--agent", "opencode"], {
    input: JSON.stringify({ tool, input, cwd }),
    encoding: "utf8",
    timeout: TIMEOUT_MS,
  })
  if (r.status !== 0) throw new Error(`the harness did not answer (${r.error?.message ?? `exit ${r.status}`})`)
  try {
    return JSON.parse(r.stdout)
  } catch {
    throw new Error("the harness did not answer (unreadable output)")
  }
}

export default {
  id: "harness",
  setup: async (ctx: any) => {
    ctx.tool.hook("execute.before", async (ev: any) => {
      const v = judge(ev.tool, ev.input, ctx.location.directory)
      if (v.decision === "allow") return
      if (v.decision === "deny") throw new Error(v.reason)
      if (v.decision === "ask") {
        // Inside Code Mode the permission event carries the outer execute call's id, so the ask cannot be matched: block.
        if (ev.codemode) throw new Error(`${v.reason} (a command needing confirmation must be requested as a direct tool call)`)
        asks.set(`${ev.sessionID}/${ev.id}`, v.reason ?? "")
        return
      }
      throw new Error("the harness did not answer (unknown decision)")
    })
    ctx.permission.hook("evaluate", async (ev: any) => {
      const key = `${ev.sessionID}/${ev.source?.id}`
      if (!asks.has(key)) return
      ev.effect = "ask"
      ev.message = asks.get(key)
      asks.delete(key)
    })
  },
}
