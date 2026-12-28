<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from '../ui/AppIcon.vue'
import { useNames } from './names'
import { contrastInk, isPriorityColour, neutralColour } from './priorityColours'
import { priorityIcons } from './priorityIcons'
import { uploadedPicture } from './uploads'

// A priority with its colour behind its name, and its drawing (or uploaded picture)
// where there is room.
// The name is always written out: colour is never the only difference.
const props = withDefaults(defineProps<{
  priority?: { name?: string; statusColor?: string; avatarId?: number }
  showIcon?: boolean
}>(), { showIcon: true })
const name = useNames()
const colour = computed(() => isPriorityColour(props.priority?.statusColor ?? '') ? props.priority!.statusColor! : neutralColour)
const ink = computed(() => contrastInk(colour.value))
const drawing = computed(() => (priorityIcons[(props.priority?.avatarId ?? 1) - 1] ?? priorityIcons[0]!).icon)
const picture = computed(() => uploadedPicture('priority', props.priority?.avatarId))
</script>

<template>
  <span class="inline-flex min-w-0 max-w-full items-center gap-1 align-bottom">
    <template v-if="showIcon"><img v-if="picture" :src="picture" alt="" width="20" height="20" class="size-5 shrink-0 rounded object-cover" /><AppIcon v-else :name="drawing" /></template>
    <span class="min-w-0 rounded px-1.5 wrap-anywhere" :style="{ backgroundColor: colour, color: ink }"><bdi>{{ name('priority', priority?.name) }}</bdi></span>
  </span>
</template>
