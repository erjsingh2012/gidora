<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { useCategories, type Category } from './categories'

// Server administrators add, rename and delete the categories that group projects.
const { t } = useI18n()
const { categories, failed, loadCategories } = useCategories()
void loadCategories()

const empty = { name: '', description: '' }
type Draft = typeof empty
const open = ref(false)
const removing = ref(false)
const chosen = ref<Category>()
const draft = ref<Draft>({ ...empty })
const before = ref<Draft>({ ...empty })
const errors = ref<Partial<Draft>>({})
const error = ref('')
const title = computed(() => 'category.' + (removing.value ? 'delete' : chosen.value ? 'edit' : 'add'))
const dirty = computed(() => !removing.value && JSON.stringify(draft.value) !== JSON.stringify(before.value))
let busy = false

function start(item?: Category, remove = false) {
  if (busy) return
  chosen.value = item
  removing.value = remove
  draft.value = item ? { name: item.name ?? '', description: item.description ?? '' } : { ...empty }
  before.value = { ...draft.value }
  error.value = ''
  errors.value = {}
  open.value = true
}

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
function check() {
  const name = draft.value.name.trim()
  return {
    ...((!name || [...name].length > 255) && { name: t('category.nameWrong') }),
    ...(categories.value?.some((c) => c.id !== chosen.value?.id && same(c.name ?? '', name)) && { name: t('category.nameTaken') }),
    ...([...draft.value.description].length > 1000 && { description: t('category.descriptionWrong') }),
  }
}

const path = '/rest/api/3/projectCategory/{id}'
function send() {
  const id = chosen.value?.id ?? ''
  if (removing.value) return api.DELETE(path, { params: { path: { id: Number(id) } } })
  const body = { name: draft.value.name.trim(), description: draft.value.description }
  return chosen.value ? api.PUT(path, { params: { path: { id: Number(id) } }, body }) : api.POST('/rest/api/3/projectCategory', { body })
}

async function submit() {
  if (busy) return
  error.value = ''
  errors.value = removing.value ? {} : check()
  if (Object.keys(errors.value).length) return focusError('#category-form')
  busy = true
  try {
    const { data, response } = await send()
    if (response.ok) {
      const id = (data as Category | undefined)?.id ?? chosen.value?.id
      await loadCategories()
      open.value = false
      void catchFocus(() => (!removing.value && document.getElementById('category-' + id)) || document.querySelector('main h1'))
      return
    }
    if (response.status === 409) {
      errors.value.name = t('category.nameTaken')
      return focusError('#category-form')
    }
    error.value = response.status === 404 ? 'category.changed' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}

const describe = (item: Category) => 'category-' + item.id
</script>

<template>
  <PageHeader :title="t('category.title')">
    <RouterLink to="/projects" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('nav.projects') }}</RouterLink>
    <AppButton v-if="categories" @click="start()">{{ t('category.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="loadCategories">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!categories" />
  <EmptyState v-else-if="!categories.length" :title="t('category.noneYet')" :text="t('category.about')" />
  <section v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('category.about') }}</p>
    <ul>
      <li v-for="item in categories" :key="item.id" class="border-t border-hair py-4">
        <h2 :id="describe(item)" tabindex="-1" dir="auto" class="text-lg tracking-normal normal-case">{{ item.name }}</h2>
        <p v-if="item.description" dir="auto" class="whitespace-pre-line">{{ item.description }}</p>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <AppButton :aria-describedby="describe(item)" @click="start(item)">{{ t('category.edit') }}</AppButton>
          <AppButton :aria-describedby="describe(item)" @click="start(item, true)">{{ t('action.delete') }}</AppButton>
        </div>
      </li>
    </ul>
  </section>
  <AppDialog v-model:open="open" :title="t(title)" :dirty="dirty">
    <form v-if="open" id="category-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <template v-if="removing">
        <p class="font-bold"><bdi>{{ chosen?.name }}</bdi></p>
        <p class="mb-4">{{ t('category.deleteText') }}</p>
      </template>
      <template v-else>
        <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="draft.name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="draft.description" dir="auto" /></FormField>
      </template>
      <p role="alert" class="text-accent">{{ error && t(error) }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="category-form" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
