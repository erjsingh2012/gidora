<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import type { Category } from './categories'
import ProjectPicture from './ProjectPicture.vue'
import { isKey, isName, suggestKey } from './rules'

const open = defineModel<boolean>('open', { required: true })
const props = defineProps<{ categories?: Category[] }>()
const { t } = useI18n()
const router = useRouter()
const name = ref('')
const key = ref('')
const avatar = ref(1)
const category = ref('')
const choices = computed(() => [{ value: '', label: t('category.none') }, ...(props.categories ?? []).map((c) => ({ value: c.id ?? '', label: c.name ?? '' }))])
const errors = ref<{ name?: string; key?: string; category?: string }>({})
const failed = ref(false)
const busy = ref(false)

watch(open, () => {
  name.value = key.value = category.value = ''
  avatar.value = 1
  errors.value = {}
  failed.value = busy.value = false
})
// The key follows the name until the person changes the key.
watch(name, (now, before) => {
  if (key.value === suggestKey(before)) key.value = suggestKey(now)
})
const dirty = computed(() => name.value !== '' || key.value !== '' || avatar.value !== 1 || category.value !== '')

async function show(found: typeof errors.value) {
  errors.value = found
  await nextTick()
  document.querySelector<HTMLElement>('#create-project [aria-invalid=true]')?.focus()
}
async function create() {
  if (busy.value) return
  failed.value = false
  const wanted = { name: name.value.trim(), key: key.value.trim().toUpperCase() }
  const wrong = { ...(!isName(wanted.name) && { name: t('project.nameWrong') }), ...(!isKey(wanted.key) && { key: t('project.keyWrong') }) }
  await show(wrong)
  if (Object.keys(wrong).length > 0) return
  busy.value = true
  try {
    const body = { ...wanted, ...(avatar.value !== 1 && { avatarId: avatar.value }), ...(category.value && { categoryId: Number(category.value) }) }
    const { data, error } = await api.POST('/rest/api/3/project', { body })
    if (data) {
      open.value = false
      await nextTick()
      await router.push(`/projects/${wanted.key}`)
    } else if ((error as { errors?: Record<string, string> } | undefined)?.errors?.projectKey) await show({ key: t('project.keyTaken') })
    else if ((error as { errors?: Record<string, string> } | undefined)?.errors?.categoryId) await show({ category: t('category.gone') })
    else failed.value = true
  } catch {
    failed.value = true
  }
  busy.value = false
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t('project.create')" :dirty="dirty">
    <form id="create-project" novalidate @submit.prevent="create">
      <FormField :label="t('project.name')" :error="errors.name"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
      <FormField :label="t('project.key')" :hint="t('project.keyHint')" :error="errors.key"><TextInput v-model="key" dir="ltr" autocomplete="off" autocapitalize="characters" /></FormField>
      <FormField v-if="categories?.length" :label="t('category.label')" :error="errors.category"><SelectInput v-model="category" :options="choices" /></FormField>
      <ProjectPicture v-model="avatar" :name="name" />
    </form>
    <template #footer="{ close }">
      <p role="alert" class="grow font-bold text-accent">{{ failed ? t('issue.saveFailed') : '' }}</p>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="create-project" variant="primary">{{ t('action.create') }}</AppButton>
    </template>
  </AppDialog>
</template>
