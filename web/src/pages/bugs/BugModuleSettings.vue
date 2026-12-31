<script setup lang="ts">
import { Pencil, Trash2 } from '@lucide/vue'
import { useQueryClient } from '@tanstack/vue-query'
import { nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call, ApiError } from '@/api/client'
import type { components } from '@/api/schema'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import { plainError } from '@/lib/errors'

type Module = components['schemas']['BugModule']
const { project, items } = defineProps<{ project: string; items: Module[] }>()
const emit = defineEmits<{ close: []; removed: [id: string] }>()
const { t } = useI18n()
const client = useQueryClient()
const editing = ref<Module>()
const deleting = ref<Module>()
const name = ref('')
const error = ref<unknown>()
const busy = ref(false)
const form = ref<HTMLFormElement>()

function edit(item?: Module) {
  editing.value = item
  deleting.value = undefined
  error.value = null
  name.value = item?.name ?? ''
  void nextTick(() => form.value?.querySelector('input')?.select())
}

function askDelete(item: Module) {
  editing.value = undefined
  deleting.value = item
  error.value = null
}

async function save() {
  if (busy.value) return
  const current = editing.value
  const remove = deleting.value
  const trimmed = name.value.trim()
  if (!remove && (!trimmed || trimmed === current?.name)) return
  busy.value = true
  error.value = null
  try {
    if (remove) {
      await call(
        api.DELETE('/api/projects/{project}/bug-modules/{module}', {
          params: {
            path: { project, module: remove.id },
            query: { rowVersion: remove.rowVersion },
          },
        }),
      )
      emit('removed', remove.id)
    } else if (current) {
      await call(
        api.PATCH('/api/projects/{project}/bug-modules/{module}', {
          params: { path: { project, module: current.id } },
          body: { name: trimmed, rowVersion: current.rowVersion },
        }),
      )
    } else {
      await call(
        api.POST('/api/projects/{project}/bug-modules', {
          params: { path: { project } },
          body: { name: trimmed },
        }),
      )
    }
    await client.invalidateQueries({
      queryKey: ['projects', project],
      predicate: (q) =>
        ['bug-modules', 'activity'].includes(String(q.queryKey[2])) ||
        (!!current &&
          ['bugs', 'bug', 'requirement', 'requirements', 'backlog'].includes(
            String(q.queryKey[2]),
          )),
    })
    edit()
  } catch (err) {
    error.value = err
    if (err instanceof ApiError && err.code === 'CONFLICT') {
      editing.value = deleting.value = undefined
      name.value = ''
      await client.invalidateQueries({ queryKey: ['projects', project, 'bug-modules'] })
    }
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <Dialog open :title="t('bugs.moduleSettings')" @close="!busy && emit('close')">
    <div class="space-y-4">
      <p class="text-sm text-muted">{{ t('bugs.modulesHint') }}</p>
      <form ref="form" class="flex items-center gap-2" @submit.prevent="save">
        <template v-if="deleting">
          <span class="min-w-0 flex-1 text-sm [overflow-wrap:anywhere]">{{
            t('bugs.confirmRemoveModule', { name: deleting.name })
          }}</span>
          <Button type="submit" variant="danger" :pending="busy">{{
            t('bugs.removeModule')
          }}</Button>
        </template>
        <template v-else>
          <Input
            v-model="name"
            class="min-w-0 flex-1"
            :aria-label="t('bugs.moduleName')"
            :placeholder="t('bugs.moduleName')"
            maxlength="40"
            :disabled="busy"
          />
          <Button
            type="submit"
            :pending="busy"
            :disabled="!name.trim() || name.trim() === editing?.name"
            >{{ editing ? t('actions.save') : t('actions.add') }}</Button
          >
        </template>
        <Button v-if="editing || deleting" variant="ghost" :disabled="busy" @click="edit()">{{
          t('actions.cancel')
        }}</Button>
      </form>
      <Alert v-if="error">{{
        error instanceof ApiError && error.code === 'ALREADY_EXISTS'
          ? t('bugs.duplicateModule')
          : plainError(t, error)
      }}</Alert>
      <ul
        v-if="items.length"
        class="max-h-[45vh] divide-y divide-line overflow-y-auto rounded-lg border border-line"
      >
        <li
          v-for="item in items"
          :key="item.id"
          class="flex items-center gap-1 px-3 py-1.5 text-sm"
          :class="{ 'bg-primary-soft': editing?.id === item.id || deleting?.id === item.id }"
        >
          <span class="min-w-0 flex-1 [overflow-wrap:anywhere]">{{ item.name }}</span>
          <button
            type="button"
            class="rounded p-2 text-muted hover:bg-canvas hover:text-primary"
            :disabled="busy"
            :title="t('bugs.renameModule', { name: item.name })"
            @click="edit(item)"
          >
            <Pencil :size="15" />
          </button>
          <button
            type="button"
            class="rounded p-2 text-muted hover:bg-red-50 hover:text-danger"
            :disabled="busy"
            :title="t('bugs.deleteModule', { name: item.name })"
            @click="askDelete(item)"
          >
            <Trash2 :size="15" />
          </button>
        </li>
      </ul>
    </div>
  </Dialog>
</template>
