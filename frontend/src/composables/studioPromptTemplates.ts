import { ref } from 'vue'

const TEMPLATE_VAR_RE = /\{\{\s*([^{}\n]{1,48}?)\s*\}\}/g

export function extractTemplateVariables(template: string): string[] {
  const vars: string[] = []
  const seen = new Set<string>()
  for (const match of template.matchAll(TEMPLATE_VAR_RE)) {
    const name = match[1].trim()
    if (name && !seen.has(name)) {
      seen.add(name)
      vars.push(name)
    }
  }
  return vars
}

export function hasTemplateVariables(template: string): boolean {
  return extractTemplateVariables(template).length > 0
}

export function renderPromptTemplate(template: string, values: Record<string, string>): string {
  return template.replace(TEMPLATE_VAR_RE, (full, rawName: string) => {
    const key = rawName.trim()
    const replacement = values[key]
    return typeof replacement === 'string' && replacement.trim() ? replacement.trim() : full
  })
}

export interface PendingTemplateFill {
  template: string
  variables: string[]
  title?: string
  resolve: (result: string | null) => void
}

export const activeTemplateFill = ref<PendingTemplateFill | null>(null)

/**
 * If `template` contains `{{var}}` placeholders, opens StudioTemplateFillDialog
 * and resolves to the rendered string (or `null` if cancelled).
 * Otherwise returns `template` immediately.
 */
export function requestPromptTemplateFill(template: string, title?: string): Promise<string | null> {
  const variables = extractTemplateVariables(template)
  if (!variables.length) return Promise.resolve(template)
  if (activeTemplateFill.value) {
    activeTemplateFill.value.resolve(null)
  }
  return new Promise<string | null>((resolve) => {
    activeTemplateFill.value = { template, variables, title, resolve }
  })
}

export function submitPromptTemplateFill(values: Record<string, string>) {
  const pending = activeTemplateFill.value
  if (!pending) return
  activeTemplateFill.value = null
  pending.resolve(renderPromptTemplate(pending.template, values))
}

export function cancelPromptTemplateFill() {
  const pending = activeTemplateFill.value
  if (!pending) return
  activeTemplateFill.value = null
  pending.resolve(null)
}
