<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import SettingsPage from '@/components/templates/SettingsPage.vue'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import { errorText } from '@/lib/errors'

const { t } = useI18n()
const client = useQueryClient()
const route = useRoute()
const router = useRouter()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const name = ref('')
const phone = ref('')
const jobTitle = ref('')
const emailNotify = ref(true)
const oldPassword = ref('')
const nextPassword = ref('')
const confirmPassword = ref('')
const notice = ref('')
const formError = ref('')

const profile = useQuery({
  queryKey: ['profile'],
  queryFn: () => call(api.GET('/api/me')),
  retry: false,
})

const mustChange = computed(
  () =>
    route.hash === '#password' ||
    profile.data.value?.mustChangePassword === true ||
    (profile.error.value instanceof ApiError &&
      profile.error.value.code === 'PASSWORD_CHANGE_REQUIRED'),
)

watch(
  () => profile.data.value,
  (value) => {
    if (!value) return
    name.value = value.name
    phone.value = value.phone ?? ''
    jobTitle.value = value.jobTitle ?? ''
    emailNotify.value = value.emailNotify
  },
  { immediate: true },
)

async function save() {
  formError.value = ''
  notice.value = ''
  try {
    const saved = await call(
      api.PATCH('/api/me', {
        body: {
          name: name.value,
          phone: phone.value,
          jobTitle: jobTitle.value,
          emailNotify: emailNotify.value,
        },
      }),
    )
    client.setQueryData(['profile'], saved)
    notice.value = translate('profile.saved')
  } catch (err) {
    formError.value = errorText(translate, err)
  }
}

async function changePassword() {
  formError.value = ''
  notice.value = ''
  const required =
    profile.data.value?.mustChangePassword === true ||
    (profile.error.value instanceof ApiError &&
      profile.error.value.code === 'PASSWORD_CHANGE_REQUIRED')
  if (nextPassword.value !== confirmPassword.value) {
    formError.value = translate('profile.mismatch')
    return
  }
  try {
    await call(
      api.POST('/api/me/password', {
        body: { oldPassword: oldPassword.value, password: nextPassword.value },
      }),
    )
    oldPassword.value = ''
    nextPassword.value = ''
    confirmPassword.value = ''
    await client.invalidateQueries({ queryKey: ['me'] })
    await client.invalidateQueries({ queryKey: ['profile'] })
    notice.value = translate('profile.changed')
    if (required) await router.replace('/my')
    else if (route.hash === '#password') await router.replace({ name: 'profile' })
  } catch (err) {
    formError.value = errorText(translate, err)
  }
}
</script>

<template>
  <h1 class="mb-4 text-xl font-semibold">{{ t('profile.title') }}</h1>
  <SettingsPage>
    <template #nav>
      <a v-if="!mustChange" class="side-link" href="#profile">{{ t('profile.title') }}</a>
      <a class="side-link" href="#password">{{ t('profile.change') }}</a>
    </template>
    <p v-if="mustChange" role="status">{{ t('profile.must') }}</p>
    <AsyncState
      v-if="!mustChange"
      :pending="profile.isPending.value"
      :error="profile.error.value"
      @retry="profile.refetch()"
    >
      <form
        id="profile"
        class="space-y-4 rounded-lg border border-line bg-white p-5"
        @submit.prevent="save"
      >
        <Label>{{ t('profile.name') }}</Label>
        <Input v-model="name" name="name" required />
        <Label>{{ t('profile.email') }}</Label>
        <Input :model-value="profile.data.value?.email ?? ''" name="email" disabled />
        <Label>{{ t('profile.department') }}</Label>
        <Input :model-value="profile.data.value?.departmentName ?? ''" name="department" disabled />
        <Label>{{ t('profile.job') }}</Label>
        <Input v-model="jobTitle" name="job" />
        <Label>{{ t('profile.phone') }}</Label>
        <Input v-model="phone" name="phone" />
        <label class="flex items-center gap-2 text-sm">
          <input v-model="emailNotify" type="checkbox" />
          {{ t('profile.mail') }}
        </label>
        <Button type="submit">{{ t('profile.save') }}</Button>
      </form>
    </AsyncState>
    <form
      id="password"
      class="space-y-4 rounded-lg border border-line bg-white p-5"
      @submit.prevent="changePassword"
    >
      <h2 class="text-lg font-medium">{{ t('profile.change') }}</h2>
      <Label>{{ t('profile.old') }}</Label>
      <Input v-model="oldPassword" name="old-password" type="password" required />
      <Label>{{ t('profile.next') }}</Label>
      <Input v-model="nextPassword" name="new-password" type="password" required />
      <Label>{{ t('profile.confirm') }}</Label>
      <Input v-model="confirmPassword" name="confirm-password" type="password" required />
      <Button type="submit">{{ t('profile.change') }}</Button>
    </form>
    <p v-if="notice" role="status">{{ notice }}</p>
    <p v-if="formError" role="alert">{{ formError }}</p>
  </SettingsPage>
</template>
