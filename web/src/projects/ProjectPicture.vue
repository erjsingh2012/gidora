<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { typeIcons } from '../issues/typeIcons'
import PictureChoice from '../ui/PictureChoice.vue'

// Chooses a project's picture: the first letter of the name (drawing 1), another
// drawing, or the upload the project shows already. With a project, a new
// picture can be uploaded too.
const props = defineProps<{ name: string; upload?: { id: number; url?: string }; project?: string }>()
const model = defineModel<number>({ required: true })
const uploading = defineModel<boolean>('uploading', { default: false })
const { t } = useI18n()
const options = computed(() => [
  { value: 1, label: t('project.pictureLetter'), text: [...props.name.trim()][0]?.toLocaleUpperCase() ?? '?' },
  ...typeIcons.slice(1).map((x, i) => ({ value: i + 2, label: t(x.label), icon: x.icon })),
])
// The picture goes as it is, not in a form: the generated type knows nothing of files.
const send = computed(() => props.project === undefined ? undefined : (file: File) =>
  api.POST('/rest/api/3/project/{projectIdOrKey}/avatar2', {
    params: { path: { projectIdOrKey: props.project! } }, body: file as never, bodySerializer: (b) => b as unknown as Blob,
    headers: { 'Content-Type': file.type || 'application/octet-stream' },
  }))
</script>

<template>
  <PictureChoice v-model="model" v-model:uploading="uploading" :label="t('project.picture')" :options="options" :upload="upload" :send="send" :owner="project" />
</template>
