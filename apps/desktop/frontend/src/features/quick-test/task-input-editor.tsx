import { useState, type ChangeEvent } from "react"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import type { CatalogPlanParameterValue, SuiteInput } from "@/features/catalog/data"

export function TaskInputEditor({ id, type, value, fallback, invalid, onChange }: {
  id: string
  type: Exclude<SuiteInput["type"], "file">
  value: string | boolean | undefined
  fallback: CatalogPlanParameterValue | undefined
  invalid: boolean
  onChange: (value: string | boolean) => void
}) {
  const [cleared, setCleared] = useState(false)
  const control = { id, "aria-invalid": invalid || undefined, "aria-describedby": invalid ? `${id}-error` : undefined }
  if (type === "boolean") {
    return <Checkbox {...control} checked={(typeof value === "boolean" ? value : fallback) === true}
      onCheckedChange={checked => onChange(checked === true)} />
  }

  // Keep an actively cleared field blank so replacement typing does not append to the default.
  const display = value !== undefined && value !== "" ? String(value)
    : cleared || fallback === undefined ? "" : typeof fallback === "string" ? fallback : JSON.stringify(fallback)
  const textControl = {
    ...control, value: display,
    onChange: (event: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      const next = event.target.value
      setCleared(next === "")
      onChange(next)
    },
    onBlur: () => setCleared(false),
  }
  return type === "number" || type === "integer"
    ? <Input {...textControl} type="number" step="any" />
    : <Textarea {...textControl} className="min-h-24 max-h-48 [overflow-wrap:anywhere]" wrap="soft" />
}
