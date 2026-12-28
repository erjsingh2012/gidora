import type { components } from '../src/api/schema'
import { canWatch, orderPriorities, prioritiesOf, priorityScheme, serverDefault, visiblePriorities, type MockIssue, type MockPriority, type MockPriorityScheme, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { firstUpload, mayShow } from './projectDetails.ts'

type S = components['schemas']
type RecordChange = (state: State, issue: MockIssue, before: MockIssue) => void
type Page = <T>(query: URLSearchParams, all: T[]) => { values: T[]; startAt: number; maxResults: number; total: number; isLast: boolean }
type Operations = 'createPriority' | 'updatePriority' | 'getPriority' | 'deletePriority' | 'movePriorities' | 'setDefaultPriority'
  | 'getPrioritySchemes' | 'createPriorityScheme' | 'updatePriorityScheme' | 'deletePriorityScheme'
  | 'getPrioritiesByPriorityScheme' | 'getProjectsByPriorityScheme' | 'getAvailablePrioritiesByPriorityScheme' | 'searchPriorities' | 'getPriorityCatalogue'

const icons = 6
const usual = '1'
const bad = (key: string, message: string, status = 400) => new ApiError(status, '', { [key]: message })
const bool = (query: URLSearchParams, name: string) => ['true', '1'].includes(query.get(name) ?? '')
const numbers = (query: URLSearchParams, name: string) => query.getAll(name).flatMap((v) => v.split(',')).filter(Boolean).map((text) => {
  if (!/^-?\d+$/.test(text)) throw new ApiError(400, `${name} must be whole numbers.`)
  return Number(text)
})

/** What a priority is saved with. Texts that were not sent stay out. */
function priorityTexts(body: Record<string, unknown>, create: boolean) {
  const allowed = ['name', 'description', 'statusColor', 'avatarId', 'iconUrl']
  if (Object.keys(body).some((key) => !allowed.includes(key))) {
    throw new ApiError(400, 'The request has a field that isn’t supported here, or a value of the wrong type.')
  }
  const errors: Record<string, string> = {}
  if (body.iconUrl !== undefined) errors.iconUrl = 'Choose an icon with avatarId; iconUrl isn’t supported.'
  let name: string | undefined
  if (body.name != null) {
    if (typeof body.name !== 'string' || !body.name.trim() || [...body.name.trim()].length > 60 || /[\r\n\0]/.test(body.name.trim()) || /^\d+$/.test(body.name.trim())) {
      errors.name = 'Choose another name.'
    } else name = body.name.trim()
  } else if (create) errors.name = 'Choose another name.'
  let description: string | undefined
  if (body.description != null) {
    if (typeof body.description !== 'string' || [...body.description.trim()].length > 255) errors.description = 'Use a shorter description.'
    else description = body.description.trim()
  }
  let statusColor: string | undefined
  if (body.statusColor != null) {
    if (typeof body.statusColor !== 'string' || !/^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/.test(body.statusColor.trim())) errors.statusColor = 'Use a colour of 3 or 6 hex digits after #.'
    else statusColor = body.statusColor.trim()
  } else if (create) errors.statusColor = 'Use a colour of 3 or 6 hex digits after #.'
  let avatarId: number | undefined
  if (body.avatarId != null) {
    // A picture uploaded for the priority is checked by updatePriority, which knows which one it is.
    const id = body.avatarId as number
    if (!Number.isInteger(id) || id < 1 || (id > icons && (create || id < firstUpload))) errors.avatarId = 'Choose one of the icons.'
    else avatarId = body.avatarId as number
  }
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
  return { ...(name !== undefined && { name }), ...(description !== undefined && { description }), ...(statusColor !== undefined && { statusColor }), ...(avatarId !== undefined && { avatarId }) }
}

/** The name and description of a scheme. */
function schemeTexts(body: { name?: unknown; description?: unknown }, create: boolean) {
  const errors: Record<string, string> = {}
  const keys = Object.keys(body ?? {})
  if (keys.some((key) => !['name', 'description', 'defaultPriorityId', 'priorityIds', 'projectIds', 'mappings', 'priorities', 'projects'].includes(key))) {
    throw new ApiError(400, 'The request has a field that isn’t supported here, or a value of the wrong type.')
  }
  let name: string | undefined
  if (body.name != null) {
    if (typeof body.name !== 'string' || !body.name.trim() || [...body.name.trim()].length > 255 || /[\r\n\0]/.test(body.name.trim())) errors.name = 'Choose another name.'
    else name = body.name.trim()
  } else if (create) errors.name = 'Choose another name.'
  let description: string | undefined
  if (body.description != null) {
    if (typeof body.description !== 'string' || [...body.description.trim()].length > 4000) errors.description = 'Use a shorter description.'
    else description = body.description.trim()
  }
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
  return { ...(name !== undefined && { name }), ...(description !== undefined && { description }) }
}

function unique(all: { id: string; name: string }[], name: string | undefined, status: number, id?: string) {
  if (name !== undefined && all.some((x) => x.id !== id && x.name.toLowerCase() === name.toLowerCase())) throw bad('name', 'Another one has this name.', status)
}

const projectDetails = (p: State['projects'][number], api: string): S['ProjectDetails'] =>
  ({ id: p.id, key: p.key, name: p.name, projectTypeKey: 'software', simplified: false, self: `${api}/project/${p.id}` })

const priorityWithSequence = (p: MockPriority, isDefault: boolean, sequence: number, api: string): S['PriorityWithSequence'] =>
  ({ id: p.id, name: p.name, description: p.description, statusColor: p.colour, isDefault, sequence: String(sequence), self: `${api}/priority/${p.id}` })

const nested = <T>(values: T[], self: string) =>
  ({ values, total: values.length, startAt: 0, maxResults: values.length, isLast: true, self })

function projectsOf(state: State, scheme: MockPriorityScheme) {
  return state.projects.filter((p) => state.projectPrioritySchemes.get(p.id) === scheme.id).sort((a, b) => a.key.localeCompare(b.key))
}

function schemeAPI(state: State, s: MockPriorityScheme, api: string): S['PrioritySchemeWithPaginatedPrioritiesAndProjects'] {
  const list = orderPriorities(s.priorities.map((id) => state.priorities.find((p) => p.id === id)!))
  const priorities = list.map((p, n) => priorityWithSequence(p, s.default === p.id, n + 1, api))
  const self = `${api}/priorityscheme/${s.id}`
  return {
    id: s.id, name: s.name, description: s.description, ...(s.default && { defaultPriorityId: s.default }),
    isDefault: s.id === usual, default: s.id === usual, self,
    priorities: nested(priorities, `${self}/priorities`), projects: nested(projectsOf(state, s).map((p) => projectDetails(p, api)), `${self}/projects`),
  }
}

export function priorityHandlers(admin: (state: State) => void, page: Page, record: RecordChange): Pick<Handlers, Operations> {
  function find(state: State, id: unknown) {
    const found = visiblePriorities(state).find((p) => p.id === id)
    if (!found) throw notFound('The priority')
    return found
  }
  function scheme(state: State, id: unknown) {
    admin(state)
    const found = state.prioritySchemes.find((s) => s.id === String(id))
    if (!found) throw notFound('The priority scheme')
    return found
  }
  function blocked(state: State, uses: (x: State['trash'][number]) => boolean) {
    const trash = state.trash.filter(uses)
    if (trash.length) throw bad('trash', trash.map((x) => x.project.key).sort().join(', '), 409)
  }
  function inTheWay(n: number) {
    if (n) throw new ApiError(400, `Issues with a priority that would no longer be offered: ${n}. First give them another priority.`, { issues: String(n) })
  }
  return {
    createPriority: ({ state, body }) => {
      admin(state)
      const input = priorityTexts(body as Record<string, unknown>, true)
      unique(state.priorities, input.name, 409)
      const created: MockPriority = {
        id: String(state.nextPriority++), name: input.name!, description: input.description ?? '', colour: input.statusColor!,
        icon: input.avatarId ?? 1, position: Math.max(0, ...state.priorities.map((p) => p.position)) + 1,
      }
      state.priorities.push(created)
      return { id: created.id }
    },
    getPriority: ({ state, view, params }) => view.priority(find(state, params.id).id),
    updatePriority: ({ state, params, body }) => {
      admin(state)
      const found = find(state, params.id)
      const { statusColor, avatarId, ...input } = priorityTexts(body as Record<string, unknown>, false)
      if (avatarId !== undefined && !mayShow(state, 'priority', found.id, avatarId)) throw bad('avatarId', 'Choose one of the icons, or a picture uploaded for this priority.')
      unique(state.priorities, input.name, 409, found.id)
      Object.assign(found, input, statusColor !== undefined && { colour: statusColor }, avatarId !== undefined && { icon: avatarId })
      return undefined
    },
    deletePriority: ({ state, view, params, query }) => {
      admin(state)
      const old = find(state, params.id)
      const alone = state.prioritySchemes.filter((s) => s.priorities.includes(old.id) && s.priorities.length === 1).map((s) => s.name).sort((a, b) => a.localeCompare(b))
      if (alone.length) {
        const n = state.issues.filter((i) => i.priorityId === old.id && priorityScheme(state, i.projectId).priorities.includes(old.id)).length
        throw new ApiError(400, `Without this priority, these schemes would be empty. First add another one: ${alone.join(', ')}.`, { schemes: alone.join(', '), issues: String(n) })
      }
      blocked(state, (x) => x.issues.some((i) => i.priorityId === old.id))
      const issues = state.issues.filter((i) => i.priorityId === old.id)
      const wanted = query.get('replaceWith') ?? ''
      let next: MockPriority | undefined
      if (issues.length && !wanted) {
        throw new ApiError(400, 'The newPriority has to be provided.', { replaceWith: 'The newPriority has to be provided.', newPriority: 'The newPriority has to be provided.' })
      }
      if (wanted) {
        next = state.priorities.find((p) => p.id === wanted)
        if (!next) throw bad('replaceWith', 'Choose another priority for the issues that have this one.')
        if (next.id === old.id) throw bad('replaceWith', 'The newPriority must differ from the priority to delete.')
      }
      if (next) {
        const lacking = new Map<string, number>()
        for (const issue of issues) {
          if (!priorityScheme(state, issue.projectId).priorities.includes(next.id)) {
            const key = state.projects.find((p) => p.id === issue.projectId)?.key ?? ''
            lacking.set(key, (lacking.get(key) ?? 0) + 1)
          }
        }
        if (lacking.size) {
          const list = [...lacking].sort(([a], [b]) => a.localeCompare(b)).map(([key, count]) => `${key} (${count})`).join(', ')
          const total = [...lacking.values()].reduce((a, b) => a + b, 0)
          throw new ApiError(400, `These projects have issues with this priority but don't offer the new one: ${list}.`, { replaceWith: list, projects: list, issues: String(total) })
        }
        for (const issue of issues) {
          const before = { ...issue }
          issue.priorityId = next.id
          issue.updated = new Date().toISOString()
          record(state, issue, before)
        }
      }
      for (const s of state.prioritySchemes) {
        if (s.default === old.id) s.default = next && s.priorities.includes(next.id) ? next.id : undefined
      }
      for (const s of state.prioritySchemes) s.priorities = s.priorities.filter((id) => id !== old.id)
      state.priorities = state.priorities.filter((p) => p !== old)
      const time = Date.now()
      return {
        id: old.id, self: `${view.api}/priority/${old.id}`, status: 'COMPLETE' as const, progress: 100,
        submitted: time, lastUpdate: time, finished: time, elapsedRuntime: 0, submittedBy: 0,
      }
    },
    movePriorities: ({ state, body }) => {
      admin(state)
      const { ids, after, position } = body ?? {}
      if (!Array.isArray(ids) || !ids.length || new Set(ids).size !== ids.length || (after === undefined) === (position === undefined)
        || (after !== undefined && ids.includes(after)) || (position !== undefined && !['First', 'Last'].includes(position))) {
        throw new ApiError(400, 'Send ids, and either after or position.')
      }
      const order = orderPriorities(state.priorities).map((p) => p.id)
      for (const id of ids) if (!order.includes(id)) throw bad('ids', 'A priority was not found.')
      if (after !== undefined && !order.includes(after)) throw bad('after', 'Name another priority.')
      const rest = order.filter((id) => !ids.includes(id))
      const at = after !== undefined ? rest.indexOf(after) + 1 : position === 'First' ? 0 : rest.length
      if (after !== undefined && at === 0) throw bad('after', 'Name another priority.')
      const next = [...rest.slice(0, at), ...ids, ...rest.slice(at)]
      next.forEach((id, n) => { state.priorities.find((p) => p.id === id)!.position = n + 1 })
      return undefined
    },
    setDefaultPriority: ({ state, body }) => {
      admin(state)
      const raw = (body as { id?: string | null })?.id
      const s = state.prioritySchemes.find((x) => x.id === usual)!
      if (raw === null) {
        s.default = undefined
        return undefined
      }
      if (typeof raw !== 'string' || !raw) throw bad('id', 'Send a priority ID, or null to clear the default.')
      const found = state.priorities.find((p) => p.id === raw)
      if (!found) throw bad('id', 'A priority was not found.')
      if (!s.priorities.includes(found.id)) throw bad('id', 'Choose a priority that the default scheme offers.')
      s.default = found.id
      return undefined
    },
    searchPriorities: ({ state, view, query }) => {
      let all: MockPriority[]
      let defaultIds = new Set<string>()
      const projectIds = numbers(query, 'projectId')
      if (query.has('projectId')) {
        const found: MockPriority[] = []
        for (const id of projectIds) {
          if (!state.projects.some((p) => p.id === String(id) && canWatch(state, p.id, state.me))) continue
          const scheme = priorityScheme(state, String(id))
          if (scheme.default) defaultIds.add(scheme.default)
          for (const p of prioritiesOf(state, String(id))) if (!found.some((x) => x.id === p.id)) found.push(p)
        }
        all = orderPriorities(found)
      } else {
        all = visiblePriorities(state)
        const fallback = serverDefault(state)
        if (fallback) defaultIds.add(fallback)
      }
      const name = (query.get('priorityName') ?? '').toLowerCase()
      const ids = numbers(query, 'id').map(String)
      const onlyDefault = bool(query, 'onlyDefault')
      const found = all.filter((p) => (!ids.length || ids.includes(p.id)) && p.name.toLowerCase().includes(name) && (!onlyDefault || defaultIds.has(p.id)))
      return page(query, found.map((p) => view.priority(p.id, defaultIds.has(p.id))))
    },
    getPriorityCatalogue: ({ state }) => {
      admin(state)
      return {
        priorities: orderPriorities(state.priorities).map((p) => {
          const issues = state.issues.filter((i) => i.priorityId === p.id).length
          return { id: p.id, name: p.name, description: p.description, statusColor: p.colour, avatarId: p.icon, position: p.position, issues, inUse: issues > 0, isDefault: serverDefault(state) === p.id }
        }),
        schemes: state.prioritySchemes.map((s) => ({
          id: s.id, name: s.name, description: s.description, isDefault: s.id === usual, ...(s.default && { defaultPriorityId: s.default }),
          priorityIds: orderPriorities(s.priorities.map((id) => state.priorities.find((p) => p.id === id)!)).map((p) => p.id),
          projects: projectsOf(state, s).map(({ id, key, name }) => ({ id, key, name })),
        })),
      }
    },
    getPrioritySchemes: ({ state, view, query }) => {
      admin(state)
      const priorityIds = numbers(query, 'priorityId')
      const schemeIds = numbers(query, 'schemeId')
      const name = (query.get('schemeName') ?? '').toLowerCase()
      const onlyDefault = bool(query, 'onlyDefault')
      const found = state.prioritySchemes.filter((s) => {
        if (schemeIds.length && !schemeIds.includes(Number(s.id))) return false
        if (priorityIds.length && !s.priorities.some((id) => priorityIds.includes(Number(id)))) return false
        if (!s.name.toLowerCase().includes(name) || onlyDefault && s.id !== usual) return false
        return true
      }).sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || Number(a.id) - Number(b.id))
      return page(query, found.map((s) => schemeAPI(state, s, view.api)))
    },
    createPriorityScheme: ({ state, body }) => {
      admin(state)
      const input = schemeTexts(body as Record<string, unknown>, true)
      const errors: Record<string, string> = {}
      if ((body as { mappings?: unknown }).mappings !== undefined) errors.mappings = "Gidora doesn't change issues during a scheme edit."
      const priorityIds = Array.isArray(body.priorityIds) ? body.priorityIds : []
      if (!priorityIds.length) errors.priorityIds = 'Name at least one priority.'
      else if (new Set(priorityIds).size !== priorityIds.length) errors.priorityIds = 'Name each priority once.'
      else if (priorityIds.some((id) => !state.priorities.some((p) => p.id === String(id)))) errors.priorityIds = 'A priority was not found.'
      if (body.defaultPriorityId != null && !priorityIds.includes(body.defaultPriorityId)) errors.defaultPriorityId = 'Choose one of the priorities in the scheme.'
      const projectIds = Array.isArray(body.projectIds) ? body.projectIds : []
      if (new Set(projectIds).size !== projectIds.length) errors.projectIds = 'Name each project once.'
      if (Object.keys(errors).length) throw new ApiError(400, '', errors)
      unique(state.prioritySchemes, input.name, 409)
      const trashed = state.trash.filter((x) => projectIds.some((id) => String(id) === x.project.id))
      if (trashed.length) throw bad('trash', trashed.map((x) => x.project.key).sort().join(', '), 409)
      const projects = projectIds.map((id) => state.projects.find((p) => p.id === String(id)))
      if (projects.some((p) => !p)) throw bad('projectIds', 'A project was not found.')
      const outside = state.issues.filter((i) => projectIds.some((id) => String(id) === i.projectId) && !priorityIds.map(String).includes(i.priorityId)).length
      inTheWay(outside)
      const created: MockPriorityScheme = {
        id: String(state.nextPriorityScheme++), name: input.name!, description: input.description ?? '',
        priorities: priorityIds.map(String), default: body.defaultPriorityId != null ? String(body.defaultPriorityId) : undefined,
      }
      state.prioritySchemes.push(created)
      for (const id of projectIds) state.projectPrioritySchemes.set(String(id), created.id)
      return { id: created.id }
    },
    updatePriorityScheme: ({ state, params, body }) => {
      const s = scheme(state, params.schemeId)
      const input = schemeTexts(body as Record<string, unknown>, false)
      if ((body as { mappings?: unknown }).mappings !== undefined) throw bad('mappings', "Gidora doesn't change issues during a scheme edit.")
      const existing = s.priorities.map(Number)
      const addP = body.priorities?.add?.ids ?? []
      const removeP = body.priorities?.remove?.ids ?? []
      for (const id of [...addP, ...removeP]) if (!state.priorities.some((p) => p.id === String(id))) throw bad('priorities', 'A priority was not found.')
      if (new Set(addP).size !== addP.length || addP.some((id) => existing.includes(id))) throw bad('priorities', 'Name priorities that aren’t in this scheme, each once.')
      if (new Set(removeP).size !== removeP.length || removeP.some((id) => !existing.includes(id))) throw bad('priorities', 'Name priorities of this scheme, each once.')
      if (addP.some((id) => removeP.includes(id))) throw bad('priorities', 'A priority can’t be added and removed at once.')
      const final = [...existing.filter((id) => !removeP.includes(id)), ...addP]
      if (removeP.length) {
        blocked(state, (x) => state.projectPrioritySchemes.get(x.project.id) === s.id && x.issues.some((i) => removeP.includes(Number(i.priorityId))))
      }
      if (!final.length) {
        const n = state.issues.filter((i) => priorityScheme(state, i.projectId).id === s.id).length
        throw new ApiError(400, 'The scheme needs at least one priority. First add another one.', { issues: String(n), schemes: s.name })
      }
      if (removeP.length) inTheWay(state.issues.filter((i) => priorityScheme(state, i.projectId).id === s.id && removeP.includes(Number(i.priorityId))).length)
      const addProjects = body.projects?.add?.ids ?? []
      const removeProjects = body.projects?.remove?.ids ?? []
      const requested = [...addProjects, ...removeProjects]
      if (new Set(addProjects).size !== addProjects.length || addProjects.some((id) => removeProjects.includes(id)) || new Set(removeProjects).size !== removeProjects.length) {
        throw bad('projects', 'Name each project once.')
      }
      const trashed = state.trash.filter((x) => requested.some((id) => String(id) === x.project.id))
      if (trashed.length) throw bad('trash', trashed.map((x) => x.project.key).sort().join(', '), 409)
      for (const id of requested) {
        const found = state.projects.find((p) => p.id === String(id))
        if (!found) throw bad('projects', 'A project was not found.')
        if (addProjects.includes(id) && state.projectPrioritySchemes.get(found.id) === s.id) throw bad('projects', 'A project is in this scheme already.')
        if (removeProjects.includes(id)) {
          if (s.id === usual) throw bad('projects', "Projects of the default scheme can't be removed.")
          if (state.projectPrioritySchemes.get(found.id) !== s.id) throw bad('projects', "A project isn't in this scheme.")
        }
      }
      if (addProjects.length) inTheWay(state.issues.filter((i) => addProjects.some((id) => String(id) === i.projectId) && !final.map(String).includes(i.priorityId)).length)
      if (removeProjects.length) {
        const usualIds = state.prioritySchemes.find((x) => x.id === usual)!.priorities.map(Number)
        inTheWay(state.issues.filter((i) => removeProjects.some((id) => String(id) === i.projectId) && !usualIds.includes(Number(i.priorityId))).length)
      }
      let defaultID = s.default ? Number(s.default) : 0
      if (body.defaultPriorityId != null) {
        if (!final.includes(body.defaultPriorityId)) throw bad('defaultPriorityId', 'Choose one of the priorities in the scheme.')
        defaultID = body.defaultPriorityId
      } else if (!final.includes(defaultID)) defaultID = 0
      Object.assign(s, input, { default: defaultID ? String(defaultID) : undefined })
      s.priorities = orderPriorities(final.map((id) => state.priorities.find((p) => p.id === String(id))!)).map((p) => p.id)
      for (const id of removeProjects) state.projectPrioritySchemes.set(String(id), usual)
      for (const id of addProjects) state.projectPrioritySchemes.set(String(id), s.id)
      return {}
    },
    deletePriorityScheme: ({ state, params }) => {
      const s = scheme(state, params.schemeId)
      if (s.id === usual) throw new ApiError(400, 'The default priority scheme can’t be deleted.')
      if (projectsOf(state, s).length) throw new ApiError(400, 'Projects use this scheme. First choose another one for them.')
      blocked(state, (x) => state.projectPrioritySchemes.get(x.project.id) === s.id)
      state.prioritySchemes = state.prioritySchemes.filter((x) => x !== s)
      return undefined
    },
    getPrioritiesByPriorityScheme: ({ state, view, params, query }) => {
      const s = scheme(state, params.schemeId)
      const list = orderPriorities(s.priorities.map((id) => state.priorities.find((p) => p.id === id)!))
      return page(query, list.map((p, n) => priorityWithSequence(p, s.default === p.id, n + 1, view.api)))
    },
    getProjectsByPriorityScheme: ({ state, view, params, query }) => {
      const s = scheme(state, params.schemeId)
      const ids = numbers(query, 'projectId')
      const text = (query.get('query') ?? '').toLowerCase()
      const found = projectsOf(state, s).filter((p) => (!ids.length || ids.includes(Number(p.id))) && (!text || `${p.key} ${p.name}`.toLowerCase().includes(text)))
      return page(query, found.map((p) => view.project(p)))
    },
    getAvailablePrioritiesByPriorityScheme: ({ state, view, query }) => {
      admin(state)
      const raw = query.get('schemeId')
      if (!raw || !/^-?\d+$/.test(raw)) throw new ApiError(400, 'schemeId must be a whole number.')
      const s = scheme(state, raw)
      const exclude = numbers(query, 'exclude')
      const text = (query.get('query') ?? '').toLowerCase()
      const found = visiblePriorities(state).filter((p) => !s.priorities.includes(p.id) && !exclude.includes(Number(p.id)) && p.name.toLowerCase().includes(text))
      return page(query, found.map((p, n) => priorityWithSequence(p, false, n + 1, view.api)))
    },
  }
}
