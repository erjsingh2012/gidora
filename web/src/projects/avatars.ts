/** The avatar a project shows, read from its links; 1, the first drawing, when there are none. */
export function avatarOf(urls?: Record<string, string | undefined>) {
  const link = urls?.['48x48'] ?? Object.values(urls ?? {})[0]
  const id = Number(link?.match(/\/avatar\/(\d+)(?:[?#]|$)/)?.[1])
  return Number.isInteger(id) && id > 0 ? id : 1
}
