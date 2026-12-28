import type { components } from '../src/api/schema'
import { flowOf } from './workflows.ts'
import { categoryOf, canWatch, typesOf, seesIssue, visibleTypes, type MockIssue, type MockTypeScheme, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { forgetProperties } from './properties.ts'
import { levelOf } from './parents.ts'
import { mayShow } from './projectDetails.ts'

type S = components['schemas']
type RecordChange = (state: State, issue: MockIssue, before: MockIssue) => void
type Page = <T>(query: URLSearchParams, all: T[]) => { values: T[]; startAt: number; maxResults: number; total: number; isLast: boolean }
type Operations = 'createIssueType' | 'getIssueTypesForProject' | 'getIssueType' | 'updateIssueType' | 'deleteIssueType' | 'getAlternativeIssueTypes'
  | 'getAllIssueTypeSchemes' | 'createIssueTypeScheme' | 'updateIssueTypeScheme' | 'deleteIssueTypeScheme' | 'getIssueTypeSchemesMapping' | 'getIssueTypeSchemeForProjects'
  | 'assignIssueTypeSchemeToProject' | 'addIssueTypesToIssueTypeScheme' | 'reorderIssueTypesInIssueTypeScheme' | 'removeIssueTypeFromIssueTypeScheme' | 'getIssueTypeCatalogue'

const usual = '1'
const bad = (key: string, message: string, status = 400) => new ApiError(status, '', { [key]: message })

/** What a type or scheme is saved with. Texts that were not sent stay out. */
function texts(body: { name?: unknown; description?: unknown }, long: [name: number, description: number]) {
  const errors: Record<string, string> = {}
  const { name, description } = body
  if (name !== undefined && (typeof name !== 'string' || !name.trim() || [...name.trim()].length > long[0] || /[\r\n]/.test(name.trim()))) errors.name = 'Choose another name.'
  if (description !== undefined && (typeof description !== 'string' || [...description.trim()].length > long[1])) errors.description = 'Use a shorter description.'
  if (long[0] === 60 && typeof name === 'string' && /^\d+$/.test(name.trim())) errors.name = 'A name can’t be only a number.'
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
  return { ...(name !== undefined && { name: String(name).trim() }), ...(description !== undefined && { description: String(description).trim() }) }
}
function unique(all: { id: string; name: string }[], name: string | undefined, status: number, id?: string) {
  if (name !== undefined && all.some((x) => x.id !== id && x.name.toLowerCase() === name.toLowerCase())) throw bad('name', 'Another one has this name.', status)
}

export function issueTypeHandlers(admin: (state: State) => void, page: Page, record: RecordChange): Pick<Handlers, Operations> {
  function find(state: State, id: unknown) {
    const found = visibleTypes(state).find((t) => t.id === id)
    if (!found) throw notFound('The issue type')
    return found
  }
  function scheme(state: State, id: unknown) {
    admin(state)
    const found = state.typeSchemes.find((s) => s.id === id)
    if (!found) throw notFound('The issue type scheme')
    return found
  }
  const schemeOf = (state: State, project: string) => state.projectTypeSchemes.get(project) ?? usual
  const projectsOf = (state: State, s: MockTypeScheme) => state.projects.filter((p) => schemeOf(state, p.id) === s.id).sort((a, b) => a.key.localeCompare(b.key))
  const present = (s: MockTypeScheme): S['IssueTypeScheme'] => ({ id: s.id, name: s.name, description: s.description, isDefault: s.id === usual, ...(s.default && { defaultIssueTypeId: s.default }) })
  const scopes = (state: State) => [...state.fields.flatMap(f => f.contexts), ...state.fieldLists.lists.flatMap(l => [...l.items.values()])]
  const usedAlone = (state: State, id: string) => scopes(state).some((c) => c.types.length === 1 && c.types[0] === id)
  function blocked(state: State, uses: (x: State['trash'][number]) => boolean) {
    const trash = state.trash.filter(uses)
    if (trash.length) throw bad('trash', trash.map((x) => x.project.key).sort().join(', '), 409)
  }
  function inTheWay(n: number) {
    if (n) throw new ApiError(400, `Issues with a type that would no longer be offered: ${n}.`, { issues: String(n) })
  }
  function list(state: State, ids: unknown, unknown: () => ApiError) {
    if (!Array.isArray(ids) || !ids.length || new Set(ids).size !== ids.length) throw bad('issueTypeIds', 'Name each issue type once.')
    if (ids.some((id) => !state.types.some((t) => t.id === id))) throw unknown()
    return ids as string[]
  }
  /** The types that need no parent. A scheme has to have one. */
  const standalone = (state: State, ids: string[]) => ids.filter((id) => levelOf(state, id) > -1)
  const alternatives = (state: State, id: string) => {
    const projects = state.projects.filter((p) => state.issues.some((i) => i.projectId === p.id && i.typeId === id && seesIssue(state, i)))
    return visibleTypes(state).filter((t) => t.id !== id && t.level === levelOf(state, id) && projects.every((p) => typesOf(state, p.id).includes(t)))
  }

  return {
    createIssueType: ({ state, view, body }) => {
      admin(state)
      const input = texts({ ...body, name: body.name ?? '' }, [60, 255])
      const level = body.hierarchyLevel ?? (body.type === 'subtask' ? -1 : 0)
      if (![-1, 0, 1].includes(level)) throw bad('hierarchyLevel', 'Use -1 for a sub-task, 0, or 1 for an epic.')
      if (body.type !== undefined && (!['standard', 'subtask'].includes(body.type) || (body.type === 'subtask') !== (level === -1))) throw bad('type', 'The type and the hierarchyLevel don’t fit together.')
      unique(state.types, input.name, 409)
      const created = { id: String(state.nextId++), name: '', description: '', icon: 1, level, ...input }
      state.types.push(created)
      return view.issueType(created.id)
    },
    getIssueType: ({ state, view, params }) => view.issueType(find(state, params.id).id),
    getIssueTypesForProject: ({ state, view, query }) => {
      const id = query.get('projectId') ?? ''
      if (!state.projects.some((p) => p.id === id && canWatch(state, id, state.me))) throw notFound('The project')
      return typesOf(state, id).filter((t) => !query.has('level') || query.get('level') === String(t.level)).map((t) => view.issueType(t.id))
    },
    updateIssueType: ({ state, view, params, body }) => {
      admin(state)
      const found = find(state, params.id)
      const input = texts(body, [60, 255])
      const { avatarId } = body
      if (avatarId !== undefined && (!Number.isInteger(avatarId) || !mayShow(state, 'issuetype', found.id, avatarId))) throw bad('avatarId', 'Choose one of the icons, or a picture uploaded for this type.')
      unique(state.types, input.name, 409, found.id)
      Object.assign(found, input, avatarId && { icon: avatarId })
      return view.issueType(found.id)
    },
    getAlternativeIssueTypes: ({ state, view, params }) => alternatives(state, find(state, params.id).id).map((t) => view.issueType(t.id)),
    deleteIssueType: ({ state, params, query }) => {
      admin(state)
      const old = find(state, params.id)
      if (state.workflowSchemes.some(x => old.id in x.types)) throw bad('schemes', 'Used by a workflow scheme.', 409)
      const key = 'alternativeIssueTypeId'
      const wanted = query.get(key)
      const next = wanted ? state.types.find((t) => t.id === wanted) : undefined
      if (wanted && !next) throw bad(key, 'The other issue type was not found.', 404)
      if (next === old) throw bad(key, 'Choose another issue type.', 409)
      const alone = state.typeSchemes.filter((s) => s.types.includes(old.id) && old.level > -1 && !standalone(state, s.types).some((id) => id !== old.id)).map((s) => s.name).sort().join(', ')
      if (alone) throw bad('schemes', alone)
      if (next && next.level !== old.level) throw bad(key, 'Choose an issue type of the same level.')
      blocked(state, (x) => x.issues.some((i) => i.typeId === old.id))
      const issues = state.issues.filter((i) => i.typeId === old.id)
      if (!next && (issues.length || usedAlone(state, old.id))) throw bad(key, 'Choose another issue type for them.', 404)
      if (next && issues.length && !alternatives(state, old.id).includes(next)) throw bad(key, 'A project with such issues doesn’t offer the other issue type.')
      for (const issue of next ? issues : []) {
        const before = { ...issue }
        issue.typeId = next!.id
        const f = flowOf(state, issue.projectId, issue.typeId)
        if (!f.statuses.some(x => x.statusReference === issue.statusId)) {
          issue.statusId = f.statuses.find(x => categoryOf(state, x.statusReference).key === categoryOf(state, issue.statusId).key)?.statusReference ?? f.transitions.find(t => t.type === 'INITIAL')!.toStatusReference
          if (categoryOf(state, issue.statusId).key !== 'new') issue.inBacklog = false
        }
        issue.updated = new Date().toISOString()
        record(state, issue, before)
      }
      for (const l of state.fieldLists.lists) for (const values of l.settings.values()) values.delete(Number(old.id))
      for (const c of scopes(state)) {
        if (c.types.includes(old.id)) c.types = [...new Set(c.types.flatMap((id) => id !== old.id ? [id] : next ? [next.id] : []))].sort()
      }
      for (const s of state.typeSchemes) {
        s.types = s.types.filter((id) => id !== old.id)
        if (s.default === old.id) s.default = next && s.types.includes(next.id) ? next.id : undefined
      }
      for (const group of state.screens.groups) group.issueTypeMappings = group.issueTypeMappings.filter(m => m.issueTypeId !== old.id)
      forgetProperties(state, `issuetype:${old.id}`)
      state.types = state.types.filter((t) => t !== old)
      return undefined
    },

    getIssueTypeCatalogue: ({ state }) => {
      admin(state)
      return {
        types: state.types.map((t) => {
          const issues = state.issues.filter((i) => i.typeId === t.id).length
          return { id: t.id, name: t.name, description: t.description, avatarId: t.icon, hierarchyLevel: t.level, issues, inUse: issues > 0 || usedAlone(state, t.id) }
        }),
        schemes: state.typeSchemes.map((s) => ({
          id: s.id, name: s.name, description: s.description, isDefault: s.id === usual, ...(s.default && { defaultIssueTypeId: s.default }), issueTypeIds: [...s.types],
          projects: projectsOf(state, s).map(({ id, key, name }) => ({ id, key, name })),
        })),
      }
    },
    getAllIssueTypeSchemes: ({ state, query }) => {
      admin(state)
      const found = state.typeSchemes.filter((s) => (!query.has('id') || query.getAll('id').includes(s.id)) && s.name.toLowerCase().includes((query.get('queryString') ?? '').toLowerCase()))
      const order = query.get('orderBy') ?? ''
      if (order.endsWith('name')) found.sort((a, b) => a.name.localeCompare(b.name))
      if (order.startsWith('-')) found.reverse()
      return page(query, found.map(present))
    },
    getIssueTypeSchemesMapping: ({ state, query }) => {
      admin(state)
      return page(query, state.typeSchemes.filter((s) => !query.has('issueTypeSchemeId') || query.getAll('issueTypeSchemeId').includes(s.id))
        .flatMap((s) => s.types.map((issueTypeId) => ({ issueTypeSchemeId: s.id, issueTypeId }))))
    },
    getIssueTypeSchemeForProjects: ({ state, query }) => {
      admin(state)
      const ids = query.getAll('projectId')
      if (!ids.length) throw new ApiError(400, 'Name at least one projectId.')
      return page(query, state.typeSchemes.flatMap((s) => {
        const projectIds = projectsOf(state, s).map((p) => p.id).filter((id) => ids.includes(id))
        return projectIds.length ? [{ issueTypeScheme: present(s), projectIds }] : []
      }))
    },
    createIssueTypeScheme: ({ state, body }) => {
      admin(state)
      const input = texts({ ...body, name: body.name ?? '' }, [255, 4000])
      const types = list(state, body.issueTypeIds, () => bad('issueTypeIds', 'An issue type was not found.'))
      if (!standalone(state, types).length) throw bad('issueTypeIds', 'Add at least one issue type that isn’t for sub-tasks.')
      if (body.defaultIssueTypeId !== undefined && !standalone(state, types).includes(body.defaultIssueTypeId)) throw bad('defaultIssueTypeId', 'Choose one of the scheme.')
      unique(state.typeSchemes, input.name, 409)
      const created: MockTypeScheme = { id: String(state.nextId++), name: '', description: '', ...input, types: [...types], default: body.defaultIssueTypeId }
      state.typeSchemes.push(created)
      return { issueTypeSchemeId: created.id }
    },
    updateIssueTypeScheme: ({ state, params, body }) => {
      const s = scheme(state, params.issueTypeSchemeId)
      const input = texts(body, [255, 4000])
      const { defaultIssueTypeId } = body
      if (defaultIssueTypeId && !standalone(state, s.types).includes(defaultIssueTypeId)) throw bad('defaultIssueTypeId', 'Choose one of the scheme.')
      unique(state.typeSchemes, input.name, 400, s.id)
      Object.assign(s, input, defaultIssueTypeId !== undefined && { default: defaultIssueTypeId || undefined })
      return undefined
    },
    deleteIssueTypeScheme: ({ state, params }) => {
      const s = scheme(state, params.issueTypeSchemeId)
      if (s.id === usual) throw new ApiError(400, 'The default issue type scheme can’t be deleted.')
      if (projectsOf(state, s).length) throw new ApiError(400, 'Projects use this scheme.')
      blocked(state, (x) => schemeOf(state, x.project.id) === s.id)
      state.typeSchemes = state.typeSchemes.filter((x) => x !== s)
      return undefined
    },
    addIssueTypesToIssueTypeScheme: ({ state, params, body }) => {
      const s = scheme(state, params.issueTypeSchemeId)
      const ids = list(state, body.issueTypeIds, () => notFound('The issue type'))
      if (ids.some((id) => s.types.includes(id))) throw bad('issueTypeIds', 'An issue type is in this scheme already.')
      s.types.push(...ids)
      return undefined
    },
    reorderIssueTypesInIssueTypeScheme: ({ state, params, body }) => {
      const s = scheme(state, params.issueTypeSchemeId)
      const { issueTypeIds: ids, after, position } = body
      if (!ids?.length || (after === undefined) === (position === undefined)) throw new ApiError(400, 'Send issueTypeIds, and either after or position.')
      if (new Set(ids).size !== ids.length || ids.some((id) => !s.types.includes(id))) throw bad('issueTypeIds', 'Name issue types of this scheme, each once.')
      const rest = s.types.filter((id) => !ids.includes(id))
      const at = after !== undefined ? rest.indexOf(after) + 1 : position === 'First' ? 0 : rest.length
      if (after !== undefined && !at) throw bad('after', 'Name another issue type of this scheme.')
      rest.splice(at, 0, ...ids)
      s.types = rest
      return undefined
    },
    removeIssueTypeFromIssueTypeScheme: ({ state, params }) => {
      const s = scheme(state, params.issueTypeSchemeId)
      const id = params.issueTypeId!
      if (!s.types.includes(id)) throw notFound('The issue type')
      if (!standalone(state, s.types).some((x) => x !== id)) throw new ApiError(400, 'This is the only issue type of the scheme.')
      inTheWay(state.issues.filter((i) => i.typeId === id && schemeOf(state, i.projectId) === s.id).length)
      blocked(state, (x) => schemeOf(state, x.project.id) === s.id && x.issues.some((i) => i.typeId === id))
      s.types = s.types.filter((x) => x !== id)
      if (s.default === id) s.default = undefined
      return undefined
    },
    assignIssueTypeSchemeToProject: ({ state, body }) => {
      admin(state)
      if (!state.projects.some((p) => p.id === body.projectId)) throw notFound('The project')
      const s = scheme(state, body.issueTypeSchemeId)
      inTheWay(state.issues.filter((i) => i.projectId === body.projectId && !s.types.includes(i.typeId)).length)
      state.projectTypeSchemes.set(body.projectId, s.id)
      return undefined
    },
  }
}
