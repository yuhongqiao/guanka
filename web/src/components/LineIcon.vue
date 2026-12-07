<script setup lang="ts">
import {
  Activity,
  Bell,
  BookOpen,
  Bug,
  Building2,
  CalendarRange,
  ChartGantt,
  ChevronDown,
  Circle,
  CircleHelp,
  ClipboardList,
  Columns3,
  FileText,
  Files,
  FlaskConical,
  FolderInput,
  FolderKanban,
  Globe,
  Layers,
  LayoutDashboard,
  Link2,
  List,
  ListChecks,
  MessageSquare,
  MoreHorizontal,
  Package,
  PanelLeft,
  Search,
  Server,
  Settings,
  TriangleAlert,
  Users,
} from '@lucide/vue'
import { computed, type Component } from 'vue'

const props = withDefaults(defineProps<{ name: string; size?: number }>(), { size: 16 })

const icons: Record<string, Component> = {
  workbench: LayoutDashboard,
  projects: FolderKanban,
  board: Columns3,
  backlog: List,
  onboarding: FolderInput,
  requirements: FileText,
  versions: Layers,
  plan: ChartGantt,
  sprints: CalendarRange,
  tasks: ListChecks,
  bugs: Bug,
  cases: ClipboardList,
  runs: FlaskConical,
  reviews: MessageSquare,
  delivery: Package,
  docs: BookOpen,
  master: Files,
  dependencies: Link2,
  environments: Server,
  blockers: TriangleAlert,
  activity: Activity,
  settings: Settings,
  server: Server,
  users: Users,
  departments: Building2,
  company: Globe,
  bell: Bell,
  search: Search,
  help: CircleHelp,
  chevron: ChevronDown,
  panel: PanelLeft,
  more: MoreHorizontal,
}

const icon = computed(() => icons[props.name] ?? Circle)
</script>

<template>
  <component :is="icon" :size="size" :stroke-width="1.5" aria-hidden="true" />
</template>
