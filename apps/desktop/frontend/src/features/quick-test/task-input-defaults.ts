import { isJSONValue, type CatalogPlanParameterValue, type CatalogSuite, type CatalogTestCase } from "@/features/catalog/data"

export function taskInputDefaults(task: CatalogSuite, cases: ReadonlyMap<string, CatalogTestCase>): ReadonlyMap<string, CatalogPlanParameterValue> {
  const members = new Set(task.cases.map(member => member.case_id))
  const defaults = new Map<string, CatalogPlanParameterValue>()
  for (const input of task.inputs) {
    if (input.type === "file") continue
    if (input.default !== undefined) {
      defaults.set(input.key, input.default)
      continue
    }
    // Go validates required Suite inputs before it applies Case bindings.
    if (input.required) continue
    const values = input.bindings.map(binding => {
      const spec = members.has(binding.case_id) ? cases.get(binding.case_id)?.definitions[task.protocol] : undefined
      const declarations = spec?.inputs
      if (!isRecord(declarations) || !Object.hasOwn(declarations, binding.input)) return undefined
      const declaration = declarations[binding.input]
      return isRecord(declaration) ? declaration.default : undefined
    })
    const [first, ...rest] = values
    if (isJSONValue(first) && rest.every(value => isJSONValue(value) && equalJSON(first, value))) {
      defaults.set(input.key, first)
    }
  }
  return defaults
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value)
}

function equalJSON(left: CatalogPlanParameterValue, right: CatalogPlanParameterValue): boolean {
  if (left === right) return true
  if (Array.isArray(left) && Array.isArray(right)) {
    return left.length === right.length && left.every((value, index) => equalJSON(value, right[index]))
  }
  if (left && right && typeof left === "object" && typeof right === "object" && !Array.isArray(left) && !Array.isArray(right)) {
    const keys = Object.keys(left)
    return keys.length === Object.keys(right).length && keys.every(key => Object.hasOwn(right, key) && equalJSON(left[key], right[key]))
  }
  return false
}
