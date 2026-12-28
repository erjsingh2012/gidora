import { expect, it } from 'vitest'
import { avatarOf } from './avatars'

it('reads the avatar a project shows from its links', () => {
  const at = (id: string) => ({ '48x48': `https://example.test/rest/api/3/universal_avatar/view/type/project/avatar/${id}?size=large` })
  expect(avatarOf(at('7'))).toBe(7)
  expect(avatarOf(at('10004'))).toBe(10004)
  expect(avatarOf(undefined)).toBe(1)
  expect(avatarOf({})).toBe(1)
  expect(avatarOf({ '48x48': 'https://example.test/rest/api/3/universal_avatar/view/type/user/owner/abc?size=large' })).toBe(1)
})
