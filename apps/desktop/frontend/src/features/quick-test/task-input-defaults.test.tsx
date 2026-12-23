import { fireEvent, render, screen } from "@testing-library/react"
import { useState } from "react"
import { describe, expect, it } from "vitest"
import { caseInputDefaults, type CatalogSuite, type CatalogTestCase } from "@/features/catalog/data"
import { FIXTURE_CATALOG } from "@/test/workspace-fixtures"
import { createTaskDraft, decodeTaskDraft, encodeTaskDraft, quickTaskCommand } from "./task-draft"
import { taskInputDefaults as inputDefaults } from "./task-input-defaults"
import { TaskInputEditor } from "./task-input-editor"

const [first, second] = FIXTURE_CATALOG.test_cases
const bindings = [first, second].map(testCase => ({ case_id: testCase.id, input: "bound" }))
const input = { key: "value", label: "Value", type: "object" as const, bindings }
const suite: CatalogSuite = {
  ...FIXTURE_CATALOG.suites[0], protocol: "openai-chat", case_count: bindings.length, cases: bindings.map(({ case_id }) => ({ case_id })),
  inputs: [input],
}

const taskInputDefaults = (task: CatalogSuite, cases: ReadonlyMap<string, CatalogTestCase>) =>
  inputDefaults(task, caseInputDefaults([...cases.values()]))

describe("quick task input defaults", () => {
  it("uses the bound member and selected protocol, treats reordered JSON object keys as equal, and prefers an explicit Suite default", () => {
    const cases = new Map([
      [first.id, withDefaults(first, { a: [0, false], b: 1 })],
      [second.id, withDefaults(second, { b: 1, a: [0, false] })],
    ])
    expect(taskInputDefaults(suite, cases).get("value")).toEqual({ a: [0, false], b: 1 })
    const explicit: CatalogSuite = { ...suite, inputs: [{ ...input, type: "integer", default: 0 }] }
    expect(taskInputDefaults(explicit, new Map()).get("value")).toBe(0)
  })

  it("does not infer a default from disagreement, a missing definition or default, or a non-member", () => {
    const cases = new Map([
      [first.id, withDefaults(first, { a: [0, false] })],
      [second.id, withDefaults(second, { a: [false, 0] })],
    ])
    expect(taskInputDefaults(suite, cases).has("value")).toBe(false)
    cases.set(second.id, withDefaults(second, undefined))
    expect(taskInputDefaults(suite, cases).has("value")).toBe(false)
    cases.delete(second.id)
    expect(taskInputDefaults(suite, cases).has("value")).toBe(false)
    cases.set(second.id, withDefaults(second, { a: [0, false] }))
    expect(taskInputDefaults({ ...suite, cases: [{ case_id: first.id }] }, cases).has("value")).toBe(false)
    expect(taskInputDefaults({ ...suite, protocol: "openai-responses" }, cases).get("value")).toBe("other protocol")
  })

  it.each([
    { required: false, suiteDefault: undefined, initial: "" },
    { required: false, suiteDefault: false, initial: true },
    { required: true, suiteDefault: undefined, initial: "" },
  ] as const)("preserves explicit boolean choices (required=$required, default=$suiteDefault, draft=$initial)", ({ required, suiteDefault, initial }) => {
    const booleanSuite: CatalogSuite = { ...suite, inputs: [{ ...input, type: "boolean", required, default: suiteDefault }] }
    const cases = new Map([[first.id, withDefaults(first, false)], [second.id, withDefaults(second, false)]])
    const fallback = taskInputDefaults(booleanSuite, cases).get("value")
    expect(fallback).toBe(required ? undefined : false)
    const draft = { ...createTaskDraft(booleanSuite), model: "test-model", base_url: "https://api.example.test", api_key: "fixture-key" }
    function Form() {
      const [value, setValue] = useState<string | boolean>(initial)
      const { command } = quickTaskCommand({ ...draft, inputs: { value } })
      return <>
        <TaskInputEditor id="value" type="boolean" value={value} fallback={fallback} invalid={false} onChange={setValue} />
        <output>{command ? JSON.stringify(command.inputs) : "invalid"}</output>
      </>
    }
    render(<Form />)
    const checkbox = screen.getByRole("checkbox")
    if (initial === "") {
      expect(checkbox).not.toBeChecked()
      expect(screen.getByRole("status")).toHaveTextContent(required ? "invalid" : "{}")
      fireEvent.click(checkbox)
      expect(checkbox).toBeChecked()
      expect(screen.getByRole("status")).toHaveTextContent('{"value":true}')
    }
    fireEvent.click(checkbox)
    expect(checkbox).not.toBeChecked()
    expect(screen.getByRole("status")).toHaveTextContent('{"value":false}')
  })

  it("keeps the draft shape strict and serializes absent values as empty without losing false", () => {
    const booleanSuite: CatalogSuite = { ...suite, inputs: [{ ...input, type: "boolean" }] }
    const draft = createTaskDraft(booleanSuite)
    expect(decodeTaskDraft(encodeTaskDraft({ ...draft, inputs: {} }))?.inputs).toEqual({ value: "" })
    expect(decodeTaskDraft(encodeTaskDraft({ ...draft, inputs: { value: false } }))?.inputs).toEqual({ value: false })
    const encoded = JSON.parse(encodeTaskDraft(draft))
    expect(decodeTaskDraft(JSON.stringify({ ...encoded, inputs: {} }))).toBeNull()
    expect(decodeTaskDraft(JSON.stringify({ ...encoded, inputs: { unexpected: false } }))).toBeNull()
  })
})

function withDefaults(testCase: CatalogTestCase, value: unknown): CatalogTestCase {
  return { ...testCase, definitions: {
    "openai-chat": { inputs: { bound: { default: value } } },
    "openai-responses": { inputs: { bound: { default: "other protocol" } } },
  } }
}
