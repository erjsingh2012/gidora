<script setup lang="ts" generic="T extends string | number">
import { useId } from 'vue'
import AppIcon, { type IconName } from './AppIcon.vue'

// One icon out of a few: a drawing, a letter or a small picture. The labels are
// for screen readers.
defineProps<{ label: string; options: readonly { value: T; label: string; icon?: IconName; text?: string; image?: string }[] }>()
const model = defineModel<T>({ required: true })
const name = useId()
</script>

<template>
  <fieldset class="pb-4">
    <legend class="pb-1 font-bold">{{ label }}</legend>
    <div class="flex flex-wrap gap-1">
      <label v-for="o in options" :key="o.value" class="flex min-h-11 cursor-pointer items-center gap-2 rounded border px-2 hover:bg-tag" :class="o.value === model ? 'border-accent' : 'border-hair'">
        <input v-model="model" type="radio" :name="name" :value="o.value" :aria-label="o.label" class="size-5 shrink-0 accent-accent" />
        <AppIcon v-if="o.icon" :name="o.icon" />
        <img v-else-if="o.image" :src="o.image" alt="" width="20" height="20" class="size-5 rounded object-cover" />
        <span v-else aria-hidden="true" class="flex size-5 items-center justify-center font-bold">{{ o.text }}</span>
      </label>
    </div>
  </fieldset>
</template>
