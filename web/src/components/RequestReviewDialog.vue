<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ApiError, api, call } from '@/api/client'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Label from '@/components/ui/label.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showMonthDay } from '@/lib/date'
import { plainError, noApproverView, reviewFailure } from '@/lib/errors'

export type ReviewRequestRow = {
  code: string
  name: string
  noAcceptance?: boolean
  rejection?: { reviewId: string; phase: string; date: string; comments?: string[] }
}

const props = defineProps<{
  open: boolean
  project: string
  version: string
  phase: string
  rows: ReviewRequestRow[]
  /** The board already knows this gate has no approver. */
  noApprover?: boolean
  canManage?: boolean
}>()
const emit = defineEmits<{ close: []; created: [id: string] }>()

const { t, locale } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const selfCheck = ref('')
const shared = ref('')
const extra = ref<Record<string, string>>({})
const picked = ref<Record<string, boolean>>({})
const reminders = ref<{ code: string; bugs: string[] }[]>([])
const gaps = ref<{ requirement: string; kind: string; count?: number }[]>([])
const error = ref<unknown>(null)
let ticket = 0
let gapTicket = 0

const selected = computed(() => props.rows.filter((row) => picked.value[row.code]))
const warnAcceptance = computed(() => props.phase === 'requirement' || props.phase === 'testing')
const pastRejections = computed(() => {
  const seen = new Set<string>()
  const out: NonNullable<ReviewRequestRow['rejection']>[] = []
  for (const row of selected.value) {
    const rejection = row.rejection
    if (!rejection || seen.has(rejection.reviewId)) continue
    seen.add(rejection.reviewId)
    out.push(rejection)
  }
  return out
})
const shownReminders = computed(() =>
  reminders.value.filter((item) => picked.value[item.code] && item.bugs.length > 0),
)
const shownGaps = computed(() => gaps.value.filter((item) => picked.value[item.requirement]))
const ahead = computed(() =>
  props.noApprover
    ? noApproverView(translate, {
        phase: props.phase,
        canManage: props.canManage === true,
        project: props.project,
      })
    : null,
)
const failure = computed(() =>
  reviewFailure(translate, error.value, {
    phase: props.phase,
    canManage: props.canManage === true,
    project: props.project,
    locale: locale.value,
  }),
)
const blocked = computed(() => ahead.value !== null)
const prototypeMark = '原型预览地址会过期'

const prototypeOn = computed(() => {
  const sharedHit = { shared: false, extra: {} as Record<string, boolean> }
  const err = error.value
  if (!(err instanceof ApiError)) return sharedHit
  for (const detail of err.details) {
    if (!detail.message?.includes(prototypeMark) || !detail.location) continue
    const match = /^body\.items\[(\d+)\]\.links\[(\d+)\]$/.exec(detail.location)
    if (!match) continue
    const row = selected.value[Number(match[1])]
    if (!row) continue
    const link = linksFor(row.code)[Number(match[2])]
    if (!link) continue
    if (linesOf(shared.value).includes(link)) sharedHit.shared = true
    else sharedHit.extra[row.code] = true
  }
  return sharedHit
})

watch(
  [shared, extra],
  () => {
    error.value = null
  },
  { deep: true },
)

const title = computed(() => {
  const phase = props.phase ? translate(`phase.${props.phase}`) : ''
  return props.version
    ? translate('review.requestTitle', { phase, version: props.version })
    : translate('review.requestTitlePlain', { phase })
})

watch(
  () => props.open,
  (open) => {
    if (!open) return
    selfCheck.value = ''
    shared.value = ''
    extra.value = {}
    picked.value = Object.fromEntries(props.rows.map((row) => [row.code, true]))
    reminders.value = []
    gaps.value = []
    error.value = null
    if (props.phase === 'testing' || props.phase === 'release') void loadReminders()
    if (props.phase === 'testing') void loadGaps()
  },
)

function linesOf(text: string) {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
}

function linksFor(code: string) {
  const seen = new Set<string>()
  const out: string[] = []
  for (const line of [...linesOf(shared.value), ...linesOf(extra.value[code] ?? '')]) {
    if (seen.has(line)) continue
    seen.add(line)
    out.push(line)
  }
  return out
}

async function loadGaps() {
  const mine = ++gapTicket
  try {
    const page = await call(
      api.GET('/api/projects/{project}/test-gaps', {
        params: {
          path: { project: props.project },
          query: {
            ...(props.version ? { version: props.version } : {}),
            requirement: props.rows.map((row) => row.code).join(','),
          },
        },
      }),
    )
    if (mine !== gapTicket || !props.open) return
    gaps.value = page.items
  } catch {
    return
  }
}

async function loadReminders() {
  const mine = ++ticket
  const wanted = new Set(props.rows.map((row) => row.code))
  const found = new Map<string, string[]>()
  let offset = 0
  try {
    for (let pageNo = 0; pageNo < 50; pageNo++) {
      const page = await call(
        api.GET('/api/projects/{project}/bugs', {
          params: {
            path: { project: props.project },
            query: { status: 'resolved', limit: '200', offset: String(offset) },
          },
        }),
      )
      for (const bug of page.items) {
        if (!bug.requirement || !bug.code || !wanted.has(bug.requirement)) continue
        const list = found.get(bug.requirement) ?? []
        list.push(bug.code)
        found.set(bug.requirement, list)
      }
      offset += page.items.length
      if (page.items.length === 0 || offset >= page.total) break
    }
  } catch {
    return
  }
  if (mine !== ticket || !props.open) return
  reminders.value = props.rows.map((row) => ({ code: row.code, bugs: found.get(row.code) ?? [] }))
}

async function submit() {
  if (blocked.value || selected.value.length === 0) return
  error.value = null
  try {
    const review = await call(
      api.POST('/api/projects/{project}/reviews', {
        params: { path: { project: props.project } },
        body: {
          ...(props.version ? { version: props.version } : {}),
          phase: props.phase,
          ...(selfCheck.value.trim() ? { selfCheck: selfCheck.value.trim() } : {}),
          items: selected.value.map((row) => {
            const links = linksFor(row.code)
            return links.length ? { requirement: row.code, links } : { requirement: row.code }
          }),
        },
      }),
    )
    emit('created', review.id)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <Dialog :open="open" :title="title" @close="emit('close')">
    <form
      id="request-review"
      class="space-y-3"
      data-testid="request-review"
      @submit.prevent="submit"
    >
      <slot />
      <div v-if="pastRejections.length" class="space-y-2 text-sm" data-testid="past-rejections">
        <div v-for="item in pastRejections" :key="item.reviewId">
          <p>{{ t('review.lastRejected', { date: showMonthDay(item.date) }) }}</p>
          <p v-for="(line, index) in item.comments ?? []" :key="index" class="whitespace-pre-wrap">
            {{ line }}
          </p>
          <RouterLink class="text-primary" :to="`/projects/${project}/reviews/${item.reviewId}`">
            {{ t('review.seeReview') }}
          </RouterLink>
        </div>
      </div>
      <label v-for="row in rows" :key="row.code" class="flex items-center gap-2 text-sm">
        <input
          v-model="picked[row.code]"
          type="checkbox"
          :data-testid="`request-req-${row.code}`"
        />
        <span>{{ row.code }} {{ row.name }}</span>
        <span
          v-if="warnAcceptance && row.noAcceptance"
          class="text-warning"
          data-testid="no-acceptance"
        >
          {{ t('review.noAcceptance') }}
        </span>
      </label>
      <ul v-if="shownGaps.length" class="space-y-1 text-sm text-danger" data-testid="test-gaps">
        <li v-for="item in shownGaps" :key="item.requirement">
          {{
            item.kind === 'none'
              ? t('review.gapNone', { code: item.requirement })
              : t('review.gapNotRun', { code: item.requirement, count: item.count ?? 0 })
          }}
        </li>
      </ul>
      <ul
        v-if="shownReminders.length"
        class="space-y-1 text-sm text-danger"
        data-testid="resolved-bugs"
      >
        <li v-for="item in shownReminders" :key="item.code">
          {{
            t('review.resolvedBugs', {
              code: item.code,
              count: item.bugs.length,
              bugs: item.bugs.join(locale === 'en' ? ', ' : '、'),
            })
          }}
        </li>
      </ul>
      <Label for="shared-links">{{ t('review.sharedLinks') }}</Label>
      <Textarea id="shared-links" v-model="shared" rows="3" />
      <p v-if="prototypeOn.shared" class="text-sm text-danger" data-testid="preview-link-error">
        {{ t('review.previewLink') }}
      </p>
      <details data-testid="per-links">
        <summary>{{ t('review.perRequirement') }}</summary>
        <div v-for="row in selected" :key="row.code" class="mt-2">
          <Label :for="`links-${row.code}`">{{ row.code }}</Label>
          <Textarea :id="`links-${row.code}`" v-model="extra[row.code]" rows="2" />
          <p
            v-if="prototypeOn.extra[row.code]"
            class="text-sm text-danger"
            data-testid="preview-link-error"
          >
            {{ t('review.previewLink') }}
          </p>
        </div>
      </details>
      <Label for="self-check">{{ t('board.selfCheck') }}</Label>
      <Textarea id="self-check" v-model="selfCheck" rows="3" />
      <Alert v-if="ahead">
        {{ ahead.text }}
        <RouterLink v-if="ahead.linkTo" :to="ahead.linkTo">{{ ahead.linkLabel }}</RouterLink>
      </Alert>
      <Alert v-else-if="failure">
        {{ failure.text }}
        <RouterLink v-if="failure.linkTo" :to="failure.linkTo">{{ failure.linkLabel }}</RouterLink>
      </Alert>
      <Alert v-else-if="error">{{ plainError(translate, error) }}</Alert>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="emit('close')">{{
        t('actions.cancel')
      }}</Button>
      <Button
        type="submit"
        form="request-review"
        data-testid="request-review-submit"
        :disabled="blocked || selected.length === 0"
      >
        {{ t('review.requestSubmit', { count: selected.length }) }}
      </Button>
    </template>
  </Dialog>
</template>
