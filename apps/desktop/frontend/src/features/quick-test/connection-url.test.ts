import { describe, expect, it } from "vitest"
import { connectionURLHint, resolveConnectionURL, taskConnectionURLs } from "./connection-url"
import { selectCatalog } from "@/features/catalog/data"
import { FIXTURE_CATALOG } from "@/test/workspace-fixtures"

describe("connectionURLHint", () => {
  it("accepts remote HTTP base and full URLs", () => {
    expect(connectionURLHint("http://api.example.test/v1", "base_url")).toBeUndefined()
    expect(
      connectionURLHint(
        "http://api.example.test/v1/chat/completions",
        "full_url",
      ),
    ).toBeUndefined()
  })

  it("continues to reject unsupported URL schemes", () => {
    expect(connectionURLHint("ftp://api.example.test/v1", "base_url")).toBeDefined()
  })
})

describe("connection path completion", () => {
  it.each([
    ["", "/v1/chat/completions"],
    ["/", "v1/chat/completions"],
    ["/v1", "/chat/completions"],
    ["/v1/", "chat/completions"],
    ["/v1/ch", "at/completions"],
    ["/v1/chat/completions", ""],
    ["/v1/chat/completions/", ""],
  ])("completes %s without duplicating the entered route", (path, suffix) => {
    const resolved = resolveConnectionURL(`https://example.test${path}`, "/v1/chat/completions")
    expect(resolved).toEqual({ endpoint: "https://example.test/v1/chat/completions", suffix })
  })

  it("preserves a gateway prefix and a complete versionless endpoint", () => {
    expect(resolveConnectionURL("https://example.test/proxy/v1/", "/v1/chat/completions"))
      .toEqual({ endpoint: "https://example.test/proxy/v1/chat/completions", suffix: "chat/completions" })
    expect(resolveConnectionURL("https://example.test/proxy/chat/completions", "/v1/chat/completions"))
      .toEqual({ endpoint: "https://example.test/proxy/chat/completions", suffix: "" })
  })

  it("previews each distinct operation of the selected Suite", () => {
    const cases = ["", "models.list", "responses.create"].map((operation, index) => ({
      ...FIXTURE_CATALOG.test_cases[index],
      definitions: { "openai-chat": { ...FIXTURE_CATALOG.test_cases[0].definitions["openai-chat"], operation } },
    }))
    const catalog = selectCatalog({ ...FIXTURE_CATALOG, test_cases: cases }, "quick_options")
    const task = { ...catalog.suites[0], protocol: "openai-chat" as const, cases: cases.map(({ id }) => ({ case_id: id })) }
    for (const address of ["/proxy/v1", "/proxy/v1/chat/completions", "/proxy/chat/completions"]) {
      const paths = taskConnectionURLs(`https://example.test${address}`, task, catalog).map(({ endpoint }) => endpoint)
      const prefix = address === "/proxy/chat/completions" ? "/proxy" : "/proxy/v1"
      expect(paths).toEqual([`${prefix}/chat/completions`, "/proxy/v1/models", `${prefix}/responses`].map((path) => `https://example.test${path}`))
    }
    const oldTask = { ...task, cases: task.cases.slice(0, 2) }
    for (const gateway of ["https://example.test/proxy/responses", "https://example.test/proxy/v1/responses"]) {
      expect(taskConnectionURLs(gateway, oldTask, catalog).map(({ endpoint }) => endpoint))
        .toEqual([`${gateway}/v1/chat/completions`, `${gateway}/v1/models`])
      expect(taskConnectionURLs(gateway, task, catalog).map(({ endpoint }) => endpoint))
        .toEqual([`${gateway}/v1/chat/completions`, `${gateway}/v1/models`, `${gateway}/v1/responses`])
    }
  })

  it("keeps a complete versionless endpoint for a native Responses connection", () => {
    const endpoint = "https://example.test/proxy/responses"
    expect(resolveConnectionURL(endpoint, "/v1/responses", [{ operation: "", path: "/v1/responses" }]))
      .toEqual({ endpoint, suffix: "" })
  })

  it("does not display a completion for unsafe addresses", () => {
    for (const address of ["", "ftp://example.test", "https://user:key@example.test", "https://example.test?", "https://example.test#"]) {
      expect(resolveConnectionURL(address, "/v1/chat/completions")).toBeUndefined()
    }
  })
})
