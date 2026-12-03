<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { components } from '@/api/schema'

type Node = components['schemas']['ReqNode']

defineProps<{ nodes: Node[] }>()
const { t } = useI18n()
</script>

<template>
  <ul class="space-y-1 text-sm">
    <li v-for="node in nodes" :key="node.code">
      <details v-if="(node.children ?? []).length > 0">
        <summary class="cursor-pointer">
          <span v-if="node.relation">{{ t(`requirement.${node.relation}`) }} </span>
          {{ node.code }}
          <span class="cell-clip" :title="node.name">{{ node.name }}</span>
          <span class="text-muted">
            · {{ t(`phase.${node.phase}`) }} · {{ t(`status.${node.status}`) }}
          </span>
        </summary>
        <ReqTree class="mt-1 ml-4" :nodes="node.children" />
      </details>
      <p v-else>
        <span v-if="node.relation">{{ t(`requirement.${node.relation}`) }} </span>
        {{ node.code }}
        <span class="cell-clip" :title="node.name">{{ node.name }}</span>
        <span class="text-muted">
          · {{ t(`phase.${node.phase}`) }} · {{ t(`status.${node.status}`) }}
        </span>
      </p>
    </li>
  </ul>
</template>
