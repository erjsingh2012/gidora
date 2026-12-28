<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { focusError, showMore } from '../app/focus'
import { useNames, type Kind } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import { actors } from '../ui/sources'
import TextInput from '../ui/TextInput.vue'

const { t } = useI18n()
const { formatMoment } = useDates()
const translate = useNames()
const kinds: Record<string, Kind> = { issue_types: 'type', issue_link_types: 'linkType', roles: 'role', statuses: 'status', resolutions: 'resolution' }
function label(item?: Schemas['AssociatedItemBean']) {
  const kind = kinds[item?.typeName ?? '']
  return kind ? translate(kind, item?.name) : item?.name
}
const categories: Record<string, string> = {
  people: 'people.title', projects: 'nav.projects', access: 'audit.access', fields: 'results.fields',
  workflows: 'workflow.title', signIn: 'signIn.settings', settings: 'audit.settings', automation: 'automation.title', webhooks: 'webhook.title',
}
/** Fields are columns of the server. Those without a name here are shown as they are. */
const fields: Record<string, string> = {
  scheme_id: 'audit.scheme', detached: 'fields.detached', required: 'screens.required', context_id: 'fields.settings', type_ids: 'fields.types',
  version: 'audit.version', network: 'audit.network',
  board_id: 'nav.board', filter_id: 'search.jql',
  expires_at: 'audit.expiration', grant_id: 'audit.access', field_ids: 'results.fields', property_keys: 'audit.propertyKeys',
  account_id: 'audit.account', actor: 'audit.account', owner: 'webhook.owner', lead_account_id: 'access.lead', group_id: 'groups.group',
  role_id: 'audit.role', permission: 'audit.permission', project_id: 'issue.project', workflow_id: 'workflow.one', workflow_scheme_id: 'workflow.schemes', status_id: 'issue.status',
  type_id: 'issue.type', field_id: 'actions.field', level_id: 'issue.security', screen_id: 'screens.screen', permission_scheme_id: 'schemes.one',
  issue_type_scheme_id: 'types.scheme', notification_scheme_id: 'told.one', archived_at: 'archive.entry', key: 'project.key', name: 'project.name', description: 'issue.description', active: 'people.active',
  administrator: 'name.administrator', category: 'workflow.category', position: 'board.position', icon: 'types.icon', avatar_id: 'project.picture', category_id: 'category.label', issue_type_id: 'issue.type', events: 'webhook.events',
  event: 'automation.when', jql: 'automation.condition', email: 'signIn.email', password: 'signIn.password', credential: 'webhook.secret', url: 'web.url',
  priority_id: 'issue.priority', priority_scheme_id: 'priorities.scheme', default_priority_id: 'issue.priority', file_limit: 'files.title',
  screens: 'screens.title', tabs: 'screens.tab', mappings: 'screens.assign', type_screen_scheme_id: 'screens.title', scopes: 'audit.permission', redirects: 'oauth.addresses', secret_hash: 'oauth.secret',
}
const fieldName = (name = '') => fields[name] ? t(fields[name]) : name
function auditText(key = '') {
  const message = `audit.${key}`
  return t(message)
}
const options = computed(() => [{ value: '', label: t('progress.categories') }, ...Object.entries(categories).map(([value, key]) => ({ value, label: t(key) }))])
const route = useRoute()
const router = useRouter()
const query = (name: string) => typeof route.query[name] === 'string' ? route.query[name] : ''
const filters = () => ({ filter: query('filter'), actor: query('actor'), category: query('category'), from: query('from'), to: query('to') })
const form = ref(filters())
const reversed = computed(() => !!form.value.to && form.value.from > form.value.to)
const list = ref<HTMLElement>()
const entries = ref<Schemas['AuditRecordBean'][]>([])
const total = ref(0)
const failed = ref(false)
const busy = ref(false)
let request = 0
const names = ref<Record<string, string>>({})
/** Names the person that the address has, once an entry says who it is. */
const actor = computed(() => {
  const value = query('actor')
  return value ? [{ value, label: names.value[value] ?? entries.value.find((e) => e.authorKey === value)?.description ?? value }] : []
})

async function load(offset = 0) {
  const current = ++request
  failed.value = false
  busy.value = true
  try {
    const { data } = await api.GET('/rest/api/3/auditing/record', { params: { query: { ...filters(), offset, limit: 25 } } })
    if (current !== request) return
    if (!data?.records) { failed.value = true; return }
    entries.value = offset ? entries.value.concat(data.records) : data.records
    total.value = data.total ?? 0
  } catch {
    if (current === request) failed.value = true
  } finally {
    if (current === request) busy.value = false
  }
}
watch(() => route.query, () => {
  form.value = filters()
  void load()
}, { immediate: true })

function search() {
  if (reversed.value) return focusError('#audit-search')
  const query = Object.fromEntries(Object.entries(form.value).filter(([, v]) => v))
  if (router.resolve({ query }).fullPath === route.fullPath) void load()
  else void router.push({ query })
}

function more() {
  if (!busy.value) void showMore(() => list.value, () => load(entries.value.length))
}
</script>

<template>
  <PageHeader :title="t('audit.title')">
    <RouterLink to="/people/server" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('audit.settings') }}</RouterLink>
  </PageHeader>
  <form id="audit-search" class="max-w-4xl" @submit.prevent="search">
    <FormRow>
      <FormField :label="t('audit.words')"><TextInput v-model="form.filter" type="search" dir="auto" /></FormField>
      <FormField :label="t('members.person')"><SearchInput v-model="form.actor" people clearable :options="actor" :search="actors" @choose="names[$event.value] = $event.label" /></FormField>
      <FormField :label="t('workflow.category')"><SelectInput v-model="form.category" :options="options" /></FormField>
    </FormRow>
    <FormRow>
      <FormField :label="t('audit.from')"><TextInput v-model="form.from" type="date" /></FormField>
      <FormField :label="t('audit.to')" :error="reversed ? t('audit.order') : ''"><TextInput v-model="form.to" type="date" /></FormField>
      <FormActions><AppButton variant="primary" type="submit">{{ t('nav.search') }}</AppButton></FormActions>
    </FormRow>
  </form>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load()">{{ t('error.retry') }}</AppButton></EmptyState>
  <template v-else>
    <LoadingSpinner v-if="busy" />
    <EmptyState v-if="!busy && !entries.length" :title="t('audit.empty')" :text="t('audit.try')" />
    <ol v-else ref="list" class="max-w-4xl divide-y divide-hair border-t-2 border-rule wrap-anywhere">
      <li v-for="entry in entries" :key="entry.id">
        <details>
          <summary class="min-h-11 cursor-pointer py-3 font-bold">
            <bdi v-if="entry.created">{{ formatMoment(entry.created) }}</bdi> ·
            {{ t(categories[entry.category ?? ''] ?? 'audit.title') }} · {{ auditText(entry.summary) }}
            <bdi>{{ label(entry.objectItem) }}</bdi>
            <span class="block text-muted"><bdi>{{ entry.description }}</bdi> · {{ auditText(entry.eventSource) }}</span>
          </summary>
          <div class="grid gap-2 border-s-4 border-rule ps-3 pb-4">
            <p><bdi>{{ entry.objectItem?.typeName }}</bdi> <bdi>{{ entry.objectItem?.id }}</bdi></p>
            <p v-if="entry.authorKey">{{ t('audit.account') }} <bdi>{{ entry.authorKey }}</bdi></p>
            <p v-if="entry.objectItem?.parentId">{{ t('issue.project') }} <bdi>{{ entry.objectItem.parentId }}</bdi></p>
            <dl v-for="change in entry.changedValues" :key="change.fieldName">
              <dt class="font-bold"><bdi>{{ fieldName(change.fieldName) }}</bdi></dt>
              <dd v-if="change.changedFrom">{{ t('history.before') }} <bdi>{{ change.changedFrom }}</bdi></dd>
              <dd v-if="change.changedTo">{{ t('history.after') }} <bdi>{{ change.changedTo }}</bdi></dd>
              <dd v-if="!change.changedFrom && !change.changedTo">{{ t('audit.hidden') }}</dd>
            </dl>
          </div>
        </details>
      </li>
    </ol>
    <AppButton v-if="entries.length < total" @click="more">{{ t('activity.more') }}</AppButton>
  </template>
</template>
