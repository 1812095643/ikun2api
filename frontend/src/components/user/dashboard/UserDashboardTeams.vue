<script setup lang="ts">
import { onMounted, onScopeDispose, shallowRef } from 'vue'
import { RouterLink } from 'vue-router'
import { RightOutlined, TeamOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import { teamsAPI } from '@/api/teams'
import type { TeamSummary } from '@/types/teams'
import { formatNumberLocaleString } from '@/utils/format'
import { formatTeamUsd } from '@/utils/teamFormat'

const MAX_TEAM_PREVIEWS = 4
const { t } = useI18n()
const teams = shallowRef<TeamSummary[]>([])
const loading = shallowRef(true)
const state = shallowRef<'ready' | 'unavailable' | 'disabled'>('ready')
let inFlight: AbortController | null = null

async function refresh() {
  if (inFlight) return
  const request = new AbortController()
  inFlight = request
  loading.value = true
  try {
    const items = await teamsAPI.listMyTeams(request.signal)
    if (request.signal.aborted) return
    teams.value = items.slice(0, MAX_TEAM_PREVIEWS)
    state.value = 'ready'
  } catch (error) {
    if (request.signal.aborted) return
    teams.value = []
    state.value = (error as { reason?: string } | null)?.reason === 'TEAMS_DISABLED' ? 'disabled' : 'unavailable'
  } finally {
    inFlight = null
    if (!request.signal.aborted) loading.value = false
  }
}

function teamInitial(name: string) {
  return Array.from(name.trim())[0]?.toLocaleUpperCase() || '—'
}

onMounted(refresh)
onScopeDispose(() => inFlight?.abort())
defineExpose({ refresh })
</script>

<template>
  <section v-if="state !== 'disabled'" class="dash-panel dash-teams" aria-labelledby="dashboard-teams-heading" :aria-busy="loading">
    <header class="dash-panel-head dash-team-head">
      <h3 id="dashboard-teams-heading" class="dash-community-title">
        <TeamOutlined aria-hidden="true" />{{ t('teams.title') }}
      </h3>
      <RouterLink :to="{ name: 'Teams' }" class="dash-inline-action">
        {{ t('dashboard.viewAllTeams') }}<RightOutlined aria-hidden="true" />
      </RouterLink>
    </header>

    <template v-if="teams.length">
      <div class="dash-team-columns" aria-hidden="true">
        <span>{{ t('teams.fields.name') }}</span>
        <span>{{ t('teams.cards.members') }}</span>
        <span>{{ t('teams.cards.balance') }}</span>
      </div>
      <ul class="dash-team-list">
        <li v-for="team in teams" :key="team.id">
          <RouterLink :to="{ name: 'TeamWorkspace', params: { id: team.id } }" class="dash-team-entry">
            <span class="dash-team-identity">
              <span class="dash-team-mark" aria-hidden="true">{{ teamInitial(team.name) }}</span>
              <span class="dash-team-name" :title="team.name">{{ team.name }}</span>
            </span>
            <span class="dash-team-count">
              <span class="sr-only">{{ t('teams.cards.members') }} </span>{{ formatNumberLocaleString(team.member_count) }}
            </span>
            <span class="dash-team-wallet">
              <span class="sr-only">{{ t('teams.cards.balance') }} </span>{{ team.balance == null ? '—' : formatTeamUsd(team.balance) }}
            </span>
            <RightOutlined class="dash-team-arrow" aria-hidden="true" />
          </RouterLink>
        </li>
      </ul>
    </template>

    <div v-else class="dash-empty dash-team-empty" role="status">
      {{ t(loading ? 'common.loading' : state === 'unavailable' ? 'dashboard.dataUnavailable' : 'teams.empty.title') }}
    </div>
  </section>
</template>

<style scoped>
.dash-teams { display: flex; flex-direction: column; }
.dash-team-head { padding: 8px 14px; }
.dash-team-columns, .dash-team-entry {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(2.75rem, .34fr) minmax(4.25rem, .56fr) 10px;
  align-items: center;
  gap: 8px;
  padding-inline: 14px;
}
.dash-team-columns {
  padding-block: 9px;
  background: var(--dash-fill);
  color: var(--dash-muted);
  font-size: 12px;
}
.dash-team-columns span:not(:first-child), .dash-team-count, .dash-team-wallet { text-align: end; }
.dash-team-list { margin: 0; padding: 0; list-style: none; }
.dash-team-entry {
  min-height: 44px;
  padding-block: 7px;
  border-block-start: 1px solid var(--dash-border);
  color: var(--dash-text);
  font-size: 13px;
  text-decoration: none;
  transition: background-color var(--ikun-color-duration, 150ms) ease;
}
.dash-team-entry:hover { background: var(--dash-accent-fill); }
.dash-team-entry:focus-visible { outline: 2px solid var(--dash-accent); outline-offset: -2px; }
.dash-team-list > li:last-child .dash-team-entry { border-radius: 0 0 7px 7px; }
.dash-team-identity { display: flex; min-width: 0; align-items: center; gap: 8px; }
.dash-team-mark {
  display: grid;
  flex: 0 0 26px;
  height: 26px;
  place-items: center;
  border-radius: 6px;
  background: var(--dash-accent-fill);
  color: var(--dash-accent);
  font-weight: 550;
}
.dash-team-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
.dash-team-count, .dash-team-wallet { min-width: 0; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.dash-team-wallet { font-weight: 500; }
.dash-team-arrow { color: var(--dash-muted); font-size: 10px; }
.dash-team-entry:hover :is(.dash-team-name, .dash-team-arrow) { color: var(--dash-accent); }
.dash-team-empty { flex: 1; min-height: 100px; }
</style>
