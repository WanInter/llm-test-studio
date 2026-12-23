import { isJSONValue, type CaseInputDefaults, type CatalogPlanParameterValue, type CatalogSuite } from "@/features/catalog/data"

export function taskInputDefaults(task: CatalogSuite, caseDefaults: CaseInputDefaults): ReadonlyMap<string, CatalogPlanParameterValue> {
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
      const declared = members.has(binding.case_id) ? caseDefaults[binding.case_id]?.[task.protocol] : undefined
      return declared && Object.hasOwn(declared, binding.input) ? declared[binding.input] : undefined
    })
    const [first, ...rest] = values
    if (isJSONValue(first) && rest.every(value => isJSONValue(value) && equalJSON(first, value))) {
      defaults.set(input.key, first)
    }
  }
  return defaults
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
