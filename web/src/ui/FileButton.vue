<script setup lang="ts">
import { useTemplateRef } from 'vue'
import AppButton from './AppButton.vue'

// A button that lets people choose files. The browser's own control can't be
// styled or translated.
// single: one file at a time. accept: the kinds of file the browser offers first.
defineProps<{ single?: boolean; accept?: string }>()
const emit = defineEmits<{ choose: [files: File[]] }>()
const input = useTemplateRef('input')
function choose() {
  const field = input.value!
  const files = [...field.files ?? []]
  field.value = '' // so that the same file can be chosen again
  if (files.length) emit('choose', files)
}
</script>

<template>
  <input ref="input" type="file" :multiple="!single" :accept="accept" hidden @change="choose" />
  <AppButton v-bind="$attrs" @click="input?.click()"><slot /></AppButton>
</template>
