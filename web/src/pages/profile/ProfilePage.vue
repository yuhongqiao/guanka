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
import { succeeded } from '@/lib/toast'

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
const profileError = ref('')
const passwordError = ref('')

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
  profileError.value = ''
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
    succeeded(translate('profile.saved'))
  } catch (err) {
    profileError.value = errorText(translate, err)
  }
}

async function changePassword() {
  passwordError.value = ''
  const required =
    profile.data.value?.mustChangePassword === true ||
    (profile.error.value instanceof ApiError &&
      profile.error.value.code === 'PASSWORD_CHANGE_REQUIRED')
  if (nextPassword.value !== confirmPassword.value) {
    passwordError.value = translate('profile.mismatch')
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
    succeeded(translate('profile.changed'))
    if (required) await router.replace('/my')
    else if (route.hash === '#password') await router.replace({ name: 'profile' })
  } catch (err) {
    passwordError.value = errorText(translate, err)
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
        <Label for="profile-name">{{ t('profile.name') }}</Label>
        <Input id="profile-name" v-model="name" name="name" required />
        <Label for="profile-email">{{ t('profile.email') }}</Label>
        <Input
          id="profile-email"
          :model-value="profile.data.value?.email ?? ''"
          name="email"
          disabled
        />
        <Label for="profile-department">{{ t('profile.department') }}</Label>
        <Input
          id="profile-department"
          :model-value="profile.data.value?.departmentName ?? ''"
          name="department"
          disabled
        />
        <Label for="profile-job">{{ t('profile.job') }}</Label>
        <Input id="profile-job" v-model="jobTitle" name="job" />
        <Label for="profile-phone">{{ t('profile.phone') }}</Label>
        <Input id="profile-phone" v-model="phone" name="phone" />
        <label class="flex items-center gap-2 text-sm">
          <input v-model="emailNotify" type="checkbox" />
          {{ t('profile.mail') }}
        </label>
        <p v-if="profileError" role="alert">{{ profileError }}</p>
        <Button type="submit">{{ t('profile.save') }}</Button>
      </form>
    </AsyncState>
    <form
      id="password"
      class="space-y-4 rounded-lg border border-line bg-white p-5"
      @submit.prevent="changePassword"
    >
      <h2 class="text-lg font-medium">{{ t('profile.change') }}</h2>
      <Label for="old-password">{{ t('profile.old') }}</Label>
      <Input
        id="old-password"
        v-model="oldPassword"
        name="old-password"
        type="password"
        autocomplete="current-password"
        required
      />
      <Label for="new-password">{{ t('profile.next') }}</Label>
      <Input
        id="new-password"
        v-model="nextPassword"
        name="new-password"
        type="password"
        autocomplete="new-password"
        required
      />
      <Label for="confirm-password">{{ t('profile.confirm') }}</Label>
      <Input
        id="confirm-password"
        v-model="confirmPassword"
        name="confirm-password"
        type="password"
        autocomplete="new-password"
        required
      />
      <p v-if="passwordError" role="alert">{{ passwordError }}</p>
      <Button type="submit">{{ t('profile.change') }}</Button>
    </form>
  </SettingsPage>
</template>
