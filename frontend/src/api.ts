export type ApiMeta = {
  request_id: string
  page?: number
  page_size?: number
  total?: number
}

export type ApiErrorBody = {
  error?: {
    code?: string
    message?: string
    fields?: Record<string, string>
    request_id?: string
  }
}

export class ApiError extends Error {
  readonly status: number
  readonly fields?: Record<string, string>

  constructor(status: number, message: string, fields?: Record<string, string>) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.fields = fields
  }
}

export type Profile = {
  id?: string
  email: string
  display_name: string
  timezone: string
}

export type DashboardSummary = {
  total_applications: number
  applications_saved: number
  applications_preparing: number
  applications_applied: number
  applications_assessment: number
  applications_interview: number
  applications_offer: number
  applications_rejected: number
  applications_withdrawn: number
  open_tasks: number
  overdue_tasks: number
  tasks_due_today: number
  tasks_completed_this_week: number
  active_projects: number
  activities_this_week: number
  activity_minutes_this_week: number
  upcoming_reminders: number
}

export type Activity = {
  id: string
  title: string
  description?: string | null
  activity_type: string
  occurred_at: string
  duration_minutes?: number | null
  tags: string[]
}

export type Reminder = {
  id: string
  title: string
  remind_at: string
  channel: string
  status: string
  application_id?: string | null
  task_id?: string | null
}

export type Dashboard = {
  summary: DashboardSummary
  upcoming_reminders: Reminder[]
  recent_activities: Activity[]
}

export type AgendaItem = {
  item_type: string
  id: string
  title: string
  description: string
  scheduled_at: string
  status: string
  application_id?: string
  task_id?: string
  project_id?: string
  event_type?: string | null
  reminder_channel?: string | null
}

export type Task = {
  id: string
  title: string
  description: string
  status: 'todo' | 'in_progress' | 'done' | 'cancelled'
  priority: string
  due_at?: string | null
  project_id?: string | null
  application_id?: string | null
  version: number
}

export type Application = {
  id: string
  role_title: string
  company_id?: string | null
  status: string
  priority: string
  deadline_at?: string | null
  version: number
}

export type Company = {
  id: string
  name: string
  industry?: string | null
  watch_status: string
  tags: string[]
}

export type Project = {
  id: string
  name: string
  status: string
  target_date?: string | null
  tags: string[]
}

export type FunnelEntry = {
  status: string
  count: number
}

export type ResourceName =
  | 'applications'
  | 'companies'
  | 'projects'
  | 'tasks'
  | 'activities'
  | 'reminders'

export type ResourceRecord =
  | Application
  | Company
  | Project
  | Task
  | Activity
  | Reminder

export type Page<T> = {
  data: T[]
  meta: ApiMeta
}

const apiBase = import.meta.env.VITE_API_BASE_URL ?? ''

function csrfToken(): string | undefined {
  const entry = document.cookie
    .split('; ')
    .find((cookie) => cookie.startsWith('csrf_token='))

  return entry ? decodeURIComponent(entry.slice('csrf_token='.length)) : undefined
}

async function requestEnvelope<T>(
  path: string,
  init: RequestInit = {},
): Promise<{ data: T; meta?: ApiMeta }> {
  const method = (init.method ?? 'GET').toUpperCase()
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')

  if (init.body !== undefined) {
    headers.set('Content-Type', 'application/json')
  }

  if (['POST', 'PATCH', 'PUT', 'DELETE'].includes(method)) {
    if (!path.startsWith('/api/v1/auth/login') && !path.startsWith('/api/v1/auth/register')) {
      const token = csrfToken()
      if (!token) {
        throw new Error('Your session is missing its CSRF token. Sign in again.')
      }
      headers.set('X-CSRF-Token', token)
    }

    headers.set('Idempotency-Key', crypto.randomUUID())
  }

  const response = await fetch(`${apiBase}${path}`, {
    ...init,
    method,
    headers,
    credentials: 'include',
  })

  if (response.status === 204) {
    return { data: undefined as T }
  }

  const text = await response.text()
  let payload: unknown
  try {
    payload = text ? JSON.parse(text) : undefined
  } catch {
    payload = undefined
  }

  if (!response.ok) {
    const body = payload as ApiErrorBody | undefined
    throw new ApiError(
      response.status,
      body?.error?.message ?? `Request failed with status ${response.status}`,
      body?.error?.fields,
    )
  }

  if (!payload || typeof payload !== 'object' || !('data' in payload)) {
    throw new Error('The API returned an invalid response.')
  }

  return payload as { data: T; meta?: ApiMeta }
}

export async function request<T>(
  path: string,
  init: RequestInit = {},
): Promise<T> {
  return (await requestEnvelope<T>(path, init)).data
}

export async function requestPage<T>(path: string): Promise<Page<T>> {
  const response = await requestEnvelope<T[]>(path)
  return {
    data: response.data,
    meta: response.meta ?? { request_id: '', page: 1, page_size: 20, total: response.data.length },
  }
}

export function getProfile(): Promise<Profile> {
  return request('/api/v1/me')
}

export function login(email: string, password: string): Promise<Profile> {
  return request('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  })
}

export function register(
  email: string,
  password: string,
  displayName: string,
): Promise<Profile> {
  return request('/api/v1/auth/register', {
    method: 'POST',
    body: JSON.stringify({
      email,
      password,
      display_name: displayName,
    }),
  })
}

export function logout(): Promise<void> {
  return request('/api/v1/auth/logout', { method: 'POST' })
}

export function getDashboard(): Promise<Dashboard> {
  return request('/api/v1/dashboard')
}

export function getFunnel(): Promise<{ entries: FunnelEntry[]; total: number }> {
  return request('/api/v1/insights/funnel')
}

export function getAgenda(offset = 0): Promise<Page<AgendaItem>> {
  const from = new Date()
  from.setHours(0, 0, 0, 0)
  const to = new Date(from)
  to.setDate(to.getDate() + 30)
  const query = new URLSearchParams({
    limit: '20',
    offset: String(offset),
    from: from.toISOString(),
    to: to.toISOString(),
  })
  return requestPage(`/api/v1/agenda?${query}`)
}

const resourcePaths: Record<ResourceName, string> = {
  applications: '/api/v1/applications',
  companies: '/api/v1/companies',
  projects: '/api/v1/projects',
  tasks: '/api/v1/tasks',
  activities: '/api/v1/activities',
  reminders: '/api/v1/reminders',
}

export function listResource(
  resource: ResourceName,
  offset = 0,
  search = '',
  status?: string,
): Promise<Page<ResourceRecord>> {
  const query = new URLSearchParams({ limit: '20', offset: String(offset) })
  if (resource === 'applications') {
    if (search.trim()) query.set('search', search.trim())
    if (status) query.set('status', status)
  }
  return requestPage(`${resourcePaths[resource]}?${query}`)
}

export function listTasks(): Promise<Page<Task>> {
  return requestPage('/api/v1/tasks?limit=100&offset=0')
}

export function listCompanies(): Promise<Page<Company>> {
  return requestPage('/api/v1/companies?limit=100&offset=0')
}

export function listApplications(): Promise<Page<Application>> {
  return requestPage('/api/v1/applications?limit=100&offset=0')
}

export function listProjects(): Promise<Page<Project>> {
  return requestPage('/api/v1/projects?limit=100&offset=0')
}

export function createTask(title: string, dueAt?: string): Promise<Task> {
  return request('/api/v1/tasks', {
    method: 'POST',
    body: JSON.stringify({
      title,
      status: 'todo',
      ...(dueAt ? { due_at: new Date(dueAt).toISOString() } : {}),
    }),
  })
}

export function createActivity(
  title: string,
  activityType: string,
): Promise<Activity> {
  return request('/api/v1/activities', {
    method: 'POST',
    body: JSON.stringify({
      title,
      activity_type: activityType,
      occurred_at: new Date().toISOString(),
    }),
  })
}

export function scheduleTaskReminder(
  taskID: string,
  remindAt: string,
): Promise<Reminder> {
  return request(`/api/v1/tasks/${encodeURIComponent(taskID)}/reminders`, {
    method: 'POST',
    body: JSON.stringify({
      remind_at: new Date(remindAt).toISOString(),
      channel: 'in_app',
    }),
  })
}

export async function setTaskDone(taskID: string): Promise<Task> {
  const current = await request<Task>(
    `/api/v1/tasks/${encodeURIComponent(taskID)}`,
  )
  return request(`/api/v1/tasks/${encodeURIComponent(taskID)}`, {
    method: 'PATCH',
    headers: { 'If-Match': `"${current.version}"` },
    body: JSON.stringify({ status: 'done' }),
  })
}
