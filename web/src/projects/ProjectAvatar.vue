<script setup lang="ts">
import { computed } from 'vue'
import { typeIcons } from '../issues/typeIcons'
import AppIcon from '../ui/AppIcon.vue'
import { avatarOf } from './avatars'

// A project's picture: one of the drawings, an upload, or the first letter of the
// name while the project still shows drawing 1. Decorative: the name is beside it.
const props = defineProps<{ name?: string; avatarUrls?: Record<string, string | undefined> }>()
const id = computed(() => avatarOf(props.avatarUrls))
const drawing = computed(() => (id.value > 1 && id.value <= typeIcons.length ? typeIcons[id.value - 1]!.icon : undefined))
const letter = computed(() => [...(props.name ?? '').trim()][0]?.toLocaleUpperCase() ?? '?')
</script>

<template>
  <img v-if="id > typeIcons.length" :src="avatarUrls?.['48x48']" alt="" width="40" height="40" class="size-10 shrink-0 rounded object-cover" />
  <span v-else aria-hidden="true" class="flex size-10 shrink-0 items-center justify-center rounded bg-tag text-lg font-bold">
    <AppIcon v-if="drawing" :name="drawing" />
    <template v-else>{{ letter }}</template>
  </span>
</template>
