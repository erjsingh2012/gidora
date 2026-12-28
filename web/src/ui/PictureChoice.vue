<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { IconName } from './AppIcon.vue'
import FileButton from './FileButton.vue'
import IconChoice from './IconChoice.vue'

type Option = { value: number; label: string; icon?: IconName; text?: string }
type Sent = { data?: { id?: string; urls?: Record<string, string> }; response: Response }

// Chooses a picture: one of the fixed options, or an upload the owner shows
// already. With send, a new picture can be uploaded too; it becomes the choice,
// and saving shows it. The uploads come after the first option.
// owner: when it changes, the pictures uploaded meanwhile are forgotten.
// uploading: true while a picture is on its way, so that the form can wait for it.
const props = defineProps<{ label: string; options: Option[]; upload?: { id: number; url?: string }; send?: (file: File) => Promise<Sent>; owner?: string }>()
const model = defineModel<number>({ required: true })
const { t } = useI18n()
/** The server takes 2 MB at most; a larger file is refused here at once. */
const largest = 2 * 1024 * 1024
const added = ref<{ id: number; url?: string }[]>([])
const busy = defineModel<boolean>('uploading', { default: false })
onBeforeUnmount(() => { busy.value = false })
const problem = ref('')
watch(() => props.owner, () => {
  added.value = []
  problem.value = ''
})
const uploads = computed(() => [...(props.upload ? [props.upload] : []), ...added.value.filter((a) => a.id !== props.upload?.id)])
const choices = computed(() => [
  ...props.options.slice(0, 1),
  ...uploads.value.map((u, i) => ({ value: u.id, label: uploads.value.length > 1 ? t('project.pictureUploadedNumber', { number: i + 1 }) : t('project.pictureUploaded'), image: u.url })),
  ...props.options.slice(1),
])

async function choose([file]: File[]) {
  if (!file || busy.value || !props.send) return
  problem.value = ''
  if (file.size > largest) {
    problem.value = t('project.pictureTooLarge')
    return
  }
  busy.value = true
  try {
    const { data, response } = await props.send(file)
    const id = Number(data?.id)
    if (data && Number.isInteger(id)) {
      added.value = [...added.value, { id, url: data.urls?.['48x48'] }]
      model.value = id
    } else problem.value = t(response.status === 413 ? 'project.pictureTooLarge' : response.status === 400 ? 'project.pictureWrong' : 'project.pictureFailed')
  } catch {
    problem.value = t('project.pictureFailed')
  }
  busy.value = false
}
</script>

<template>
  <IconChoice v-model="model" :label="label" :options="choices" />
  <div v-if="send" class="grid justify-items-start gap-1 pb-4">
    <FileButton single accept="image/png,image/jpeg,image/gif" :aria-busy="busy" @choose="choose">{{ t('project.pictureUpload') }}</FileButton>
    <p class="text-muted">{{ t('project.pictureUploadHint') }}</p>
    <p role="alert" class="font-bold text-accent">{{ problem }}</p>
  </div>
</template>
