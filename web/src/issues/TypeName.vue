<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from '../ui/AppIcon.vue'
import { useNames } from './names'
import { typeIcons } from './typeIcons'
import { uploadedPicture } from './uploads'

// An issue type with its icon: a drawing, or a picture that was uploaded for it.
const props = defineProps<{ type?: { name?: string; avatarId?: number } }>()
const name = useNames()
const icon = computed(() => (typeIcons[(props.type?.avatarId ?? 1) - 1] ?? typeIcons[0]!).icon)
const picture = computed(() => uploadedPicture('issuetype', props.type?.avatarId))
</script>

<template>
  <span class="inline-flex min-w-0 max-w-full items-center gap-1 align-bottom"><img v-if="picture" :src="picture" alt="" width="20" height="20" class="size-5 shrink-0 rounded object-cover" /><AppIcon v-else :name="icon" /><bdi class="min-w-0 wrap-anywhere">{{ name('type', type?.name) }}</bdi></span>
</template>
