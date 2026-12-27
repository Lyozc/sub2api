import { beforeEach, describe, expect, it, vi } from 'vitest'

const { createKeyMock, getAvailableGroupsMock, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  createKeyMock: vi.fn(),
  getAvailableGroupsMock: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn()
}))

vi.mock('@/api/keys', () => ({
  keysAPI: {
    create: createKeyMock
  }
}))

vi.mock('@/api/groups', () => ({
  userGroupsAPI: {
    getAvailable: getAvailableGroupsMock
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showSuccess: showSuccessMock,
    showError: showErrorMock
  })
}))

import { aiKeyId, aiKeys, createStudioDefaultKey, resetAIPromptSession } from '../useAIPrompt'
import { formatUsdAmount, resolveImageUnitPrice } from '../useChatDrawEngine'
import { formatVideoUsdAmount } from '../useVideoStudioEngine'

describe('Studio one-click key creation & pricing helpers', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    resetAIPromptSession()
  })

  it('does not use a media key for chat when no chat group is available', async () => {
    getAvailableGroupsMock.mockResolvedValue([
      { id: 90, name: 'A', platform: 'media_image', status: 'active' },
      { id: 91, name: 'B', platform: 'media_video', status: 'active' },
      { id: 92, name: 'C', platform: 'flow', media_source_only: true, status: 'active' }
    ])
    expect(await createStudioDefaultKey()).toBeNull()
    expect(createKeyMock).not.toHaveBeenCalled()
  })

  it('creates and selects a studio key bound to a chat-capable group', async () => {
    getAvailableGroupsMock.mockResolvedValue([
      { id: 2, name: 'Gemini 生图', status: 'active' },
      { id: 1, name: 'Claude 官方', status: 'active' }
    ])
    createKeyMock.mockResolvedValue({
      id: 88,
      name: '创作工作台',
      key: 'sk-studio-quick-key',
      group_id: 1,
      status: 'active'
    })
    vi.spyOn(window, 'fetch').mockImplementation(async (input) => {
      const url = String(input)
      if (url.includes('/api/v1/keys')) {
        return new Response(
          JSON.stringify({
            data: {
              total: 1,
              items: [{ id: 88, name: '创作工作台', key: 'sk-studio-quick-key', status: 'active', group_id: 1 }]
            }
          }),
          { status: 200 }
        )
      }
      if (url.includes('/v1/models')) {
        return new Response(JSON.stringify({ data: [{ id: 'claude-sonnet-4-5' }] }), { status: 200 })
      }
      return new Response('{}', { status: 200 })
    })

    const created = await createStudioDefaultKey()
    expect(createKeyMock).toHaveBeenCalledWith(expect.any(String), 1)
    expect(created?.id).toBe(88)
    expect(aiKeyId.value).toBe(88)
    expect(aiKeys.value.some((k) => k.id === 88)).toBe(true)
    expect(showSuccessMock).toHaveBeenCalledTimes(1)
  })

  it('resolves image & video prices strictly from API unit_prices without fabricating numbers', () => {
    expect(resolveImageUnitPrice(undefined, '1k', 'png')).toBeNull()
    expect(resolveImageUnitPrice({ unit_prices: { '1k': 0.04 } }, '1k', 'svg')).toBeNull()
    expect(resolveImageUnitPrice({ unit_prices: { '1k': 0.04 } }, '1k', 'png')).toBe(0.04)
    expect(formatUsdAmount(0.04)).toBe('$0.040')
    expect(formatUsdAmount(0.32)).toBe('$0.32')
    expect(formatVideoUsdAmount(0.0045)).toBe('$0.0045')
  })
})
