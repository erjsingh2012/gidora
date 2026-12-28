import { ref } from 'vue'
import { api, type Schemas } from '../api/client'

export type Category = Schemas['ProjectCategory']

/** The project categories, sorted by name; undefined until they load or when they couldn't. */
export function useCategories() {
  const categories = ref<Category[]>()
  const failed = ref(false)
  async function loadCategories() {
    failed.value = false
    try {
      const found = (await api.GET('/rest/api/3/projectCategory')).data
      categories.value = found ? [...found].sort((a, b) => (a.name ?? '').localeCompare(b.name ?? '')) : undefined
      failed.value = !found
    } catch {
      failed.value = true
    }
  }
  return { categories, failed, loadCategories }
}

/** Puts projects under their category's name, in the order of categories; those without one come last. */
export function groupByCategory<P extends { projectCategory?: Category }>(projects: P[], categories: Category[] = []) {
  const order = new Map(categories.map((c, i) => [c.id, i]))
  const groups = new Map<string, { category?: Category; projects: P[] }>()
  for (const p of projects) {
    const id = p.projectCategory?.id ?? ''
    if (!groups.has(id)) groups.set(id, { category: p.projectCategory, projects: [] })
    groups.get(id)!.projects.push(p)
  }
  const rank = (g: { category?: Category }) => g.category ? order.get(g.category.id) ?? categories.length : categories.length + 1
  return [...groups.values()].sort((a, b) => rank(a) - rank(b) || (a.category?.name ?? '').localeCompare(b.category?.name ?? ''))
}
