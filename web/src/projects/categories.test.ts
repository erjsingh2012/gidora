import { expect, it } from 'vitest'
import { groupByCategory } from './categories'

it('groups projects by category, in the order of the categories, with the rest last', () => {
  const web = { id: '10001', name: 'Web' }, apps = { id: '10000', name: 'Apps' }
  const projects = [{ key: 'A' }, { key: 'B', projectCategory: web }, { key: 'C', projectCategory: apps }, { key: 'D', projectCategory: web }]
  const groups = groupByCategory(projects, [apps, web])
  expect(groups.map((g) => g.category?.name)).toEqual(['Apps', 'Web', undefined])
  expect(groups.map((g) => g.projects.map((p) => p.key))).toEqual([['C'], ['B', 'D'], ['A']])
})

it('keeps a category it doesn’t know, before the projects without one', () => {
  const groups = groupByCategory([{ key: 'A' }, { key: 'B', projectCategory: { id: '10009', name: 'New' } }])
  expect(groups.map((g) => g.category?.name)).toEqual(['New', undefined])
})
