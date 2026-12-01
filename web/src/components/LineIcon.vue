<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{ name: string; size?: number }>(), { size: 16 })

const icons: Record<string, string[]> = {
  workbench: ['M4 4h7v7H4z', 'M13 4h7v4h-7z', 'M13 10h7v10h-7z', 'M4 13h7v7H4z'],
  projects: ['M3 7h6l2 2h10v10H3z'],
  board: ['M4 4h5v16H4z', 'M10 4h5v10h-5z', 'M16 4h4v7h-4z'],
  backlog: ['M9 6h11', 'M9 12h11', 'M9 18h11', 'M4 6h.01', 'M4 12h.01', 'M4 18h.01'],
  onboarding: ['M4 4h10v16H4z', 'M14 12h6', 'M17 9l3 3-3 3'],
  requirements: ['M7 3h7l5 5v13H7z', 'M14 3v5h5', 'M9 13h6', 'M9 17h4'],
  versions: ['M12 3 4 7l8 4 8-4z', 'M4 12l8 4 8-4', 'M4 17l8 4 8-4'],
  sprints: ['M5 5h14v14H5z', 'M5 9h14', 'M9 3v4', 'M15 3v4'],
  tasks: ['M8 6h12', 'M8 12h12', 'M8 18h12', 'M4 6l1 1 2-2', 'M4 12l1 1 2-2', 'M4 18l1 1 2-2'],
  bugs: [
    'M12 14a4 4 0 1 0 0-8 4 4 0 0 0 0 8z',
    'M6 10H4',
    'M20 10h-2',
    'M7 7 5.5 5.5',
    'M17 7l1.5-1.5',
    'M7 17l-1.5 1.5',
    'M17 17l1.5 1.5',
  ],
  cases: ['M6 3h9l3 3v15H6z', 'M15 3v3h3', 'M9 11h6', 'M9 15h6'],
  runs: ['M8 4h8v4H8z', 'M6 8h12v12H6z', 'M9 12h6', 'M9 16h4'],
  reviews: ['M5 4h14v12H8l-3 3z'],
  delivery: ['M8 3h8v3H8z', 'M7 5h10v16H7z', 'M10 11h4', 'M10 15h4'],
  docs: ['M6 4h9a3 3 0 0 1 3 3v13H9a3 3 0 0 0-3 3z', 'M6 20a3 3 0 0 1 3-3h9'],
  master: ['M7 3h8l4 4v14H7z', 'M15 3v4h4', 'M10 12h6', 'M10 16h4', 'M4 8h3', 'M4 12h3'],
  dependencies: ['M4 7h8v8H4z', 'M12 11h8v8h-8z', 'M12 9V7', 'M14 11h-2'],
  environments: ['M4 5h16v6H4z', 'M4 13h16v6H4z', 'M7 8h.01', 'M7 16h.01'],
  blockers: ['M12 4 3 19h18z', 'M12 10v4', 'M12 16h.01'],
  activity: ['M3 12h4l2-5 4 10 2-5h6'],
  settings: [
    'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8z',
    'M12 2v2',
    'M12 20v2',
    'M4.9 4.9l1.4 1.4',
    'M17.7 17.7l1.4 1.4',
    'M2 12h2',
    'M20 12h2',
    'M4.9 19.1l1.4-1.4',
    'M17.7 6.3l1.4-1.4',
  ],
  users: [
    'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2',
    'M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8z',
    'M22 21v-2a4 4 0 0 0-3-3.87',
    'M16 3.13a4 4 0 0 1 0 7.75',
  ],
  departments: ['M4 21V8l8-4 8 4v13', 'M9 21v-6h6v6'],
  company: [
    'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z',
    'M3 12h18',
    'M12 3a14 14 0 0 1 0 18',
    'M12 3a14 14 0 0 0 0 18',
  ],
  bell: ['M6 8a6 6 0 0 1 12 0c0 7 3 7 3 9H3c0-2 3-2 3-9', 'M10 21a2 2 0 0 0 4 0'],
  search: ['M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16z', 'M21 21l-4.3-4.3'],
  help: [
    'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z',
    'M9.5 9a2.5 2.5 0 1 1 3.2 2.4c-.8.3-1.2.8-1.2 1.6V14',
    'M12 17h.01',
  ],
  chevron: ['M6 9l6 6 6-6'],
  panel: ['M4 5h16v14H4z', 'M9 5v14'],
  more: ['M6 12h.01', 'M12 12h.01', 'M18 12h.01'],
}

const paths = computed(() => icons[props.name] ?? [])
</script>

<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.75"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path v-for="(d, index) in paths" :key="index" :d="d" />
  </svg>
</template>
