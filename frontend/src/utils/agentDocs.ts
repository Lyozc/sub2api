export const families = {
  claude: { name: 'Claude', group: 'Anthropic', model: 'claude-sonnet-4-6' },
  gpt: { name: 'GPT', group: 'OpenAI', model: 'gpt-5.4' },
  gemini: { name: 'Gemini', group: 'Gemini', model: 'gemini-2.5-pro' }
} as const

export type Family = keyof typeof families
export const agents = [
  {
    id: 'claude-code', name: 'Claude Code', families: ['claude'],
    install: 'https://code.claude.com/docs/en/quickstart', docs: 'https://code.claude.com/docs/en/llm-gateway'
  },
  {
    id: 'codex', name: 'Codex CLI', families: ['gpt'],
    install: 'https://developers.openai.com/codex/cli/', docs: 'https://developers.openai.com/codex/config-advanced/'
  },
  {
    id: 'gemini', name: 'Gemini CLI', families: ['gemini'],
    install: 'https://geminicli.com/docs/get-started/installation/', docs: 'https://geminicli.com/docs/get-started/authentication/'
  },
  {
    id: 'opencode', name: 'OpenCode', families: ['gpt', 'claude', 'gemini'],
    install: 'https://opencode.ai/docs/', docs: 'https://opencode.ai/docs/providers/'
  },
  {
    id: 'openclaw', name: 'OpenClaw', families: ['gpt', 'claude', 'gemini'],
    install: 'https://docs.openclaw.ai/start/getting-started', docs: 'https://docs.openclaw.ai/concepts/model-providers'
  },
  {
    id: 'cline', name: 'Cline', families: ['gpt', 'claude', 'gemini'],
    install: 'https://docs.cline.bot/getting-started/installing-cline', docs: 'https://docs.cline.bot/provider-config/openai-compatible'
  }
] as const

export type Agent = typeof agents[number]['id']
export type Shell = 'bash' | 'powershell'

// Only interpolate plain HTTP(S) endpoints into shell, JSON and TOML samples.
export function agentRoot(base: string, origin: string) {
  if (!/^(?:https?:\/\/|\/(?!\/))/i.test(base.trim())) return origin
  try {
    const url = new URL(base.trim(), origin)
    if (!/^https?:$/.test(url.protocol) || url.username || url.password || url.search || url.hash ||
        !/^[\w.:[\]-]+$/.test(url.hostname) || !/^[/\w.-]*$/.test(url.pathname)) return origin
    return url.origin + url.pathname.replace(/\/+$/, '').replace(/\/v1(?:beta)?$/, '')
  } catch {
    return origin
  }
}

export function agentExample(agent: Agent, root: string, model: string, shell: Shell, legacy = false) {
  const windows = shell === 'powershell'
  const base = root + '/v1'
  const key = windows ? '$env:SUB2API_KEY' : '$SUB2API_KEY'
  const env = (name: string, value: string) =>
    (windows ? '$env:' : 'export ') + name + '="' + value + '"'
  const home = windows ? '%USERPROFILE%\\' : '~/'
  const path = (file: string) => home + (windows ? file.replace(/\//g, '\\') : file)
  const json = (data: unknown) => JSON.stringify(data, null, 2)
  const id = 'sub2api/' + model
  switch (agent) {
    case 'claude-code':
      return {
        address: root,
        command: [
          env('ANTHROPIC_BASE_URL', root), env('ANTHROPIC_AUTH_TOKEN', key),
          'claude --model ' + model
        ].join('\n')
      }
    case 'gemini':
      return {
        address: root,
        command: [
          env('GOOGLE_GEMINI_BASE_URL', root), env('GEMINI_API_KEY', key),
          'gemini -m ' + model
        ].join('\n')
      }
    case 'codex':
      return {
        address: base, path: path('.codex/config.toml'),
        config: [
          'model_provider = "sub2api"', 'model = "' + model + '"', '',
          '[model_providers.sub2api]', 'name = "Sub2API"', 'base_url = "' + base + '"',
          'wire_api = "responses"', 'env_key = "SUB2API_KEY"'
        ].join('\n'),
        command: 'codex'
      }
    case 'opencode':
      return {
        address: base, path: path('.config/opencode/opencode.json'),
        config: json(legacy ? {
          provider: { sub2api: {
            npm: '@ai-sdk/openai-compatible', name: 'Sub2API',
            options: { baseURL: base, apiKey: '{env:SUB2API_KEY}' },
            models: { [model]: { name: model } }
          } }, model: id
        } : {
          providers: { sub2api: {
            type: 'openai-compatible', url: base, key: '{env:SUB2API_KEY}', models: { [model]: {} }
          } }, model: id
        }),
        command: 'opencode'
      }
    case 'openclaw':
      return {
        address: base, path: path('.openclaw/openclaw.json'),
        config: json({
          models: { mode: 'merge', providers: { sub2api: {
            baseUrl: base, api: 'openai-completions', apiKey: '${SUB2API_KEY}',
            models: [{ id: model, name: model }]
          } } }
        }),
        command: 'openclaw models set ' + id + '\nopenclaw models status'
      }
    case 'cline':
      return { address: base }
  }
}

export const keyCommands = {
  bash: 'printf "SUB2API_KEY: "; read -rs SUB2API_KEY; printf "\\n"; export SUB2API_KEY',
  powershell: '$env:SUB2API_KEY = [System.Net.NetworkCredential]::new("", (Read-Host "SUB2API_KEY" -AsSecureString)).Password'
}
