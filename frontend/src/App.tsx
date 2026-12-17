import { useCallback, useEffect, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import {
  Activity as ActivityIcon,
  BuildingOffice,
  CalendarDays,
  Check,
  Eye,
  EyeOff,
  File,
  Folder,
  House,
  Menu,
  Plus,
  Search,
  Target,
} from '@coolicons/react'
import type { IconComponent } from '@coolicons/react'
import { Drawer } from '@base-ui/react/drawer'
import { motion, useReducedMotion } from 'motion/react'
import type {
  AgendaItem,
  Activity,
  Company,
  Dashboard,
  FunnelEntry,
  Page,
  Profile,
  Project,
  ResourceName,
  ResourceRecord,
  Task,
} from './api'
import {
  ApiError,
  createActivity,
  createTask,
  getAgenda,
  getDashboard,
  getFunnel,
  getProfile,
  listCompanies,
  listProjects,
  listResource,
  listTasks,
  login,
  logout,
  register,
  scheduleTaskReminder,
  setTaskDone,
} from './api'
import { Notification03Icon } from './components/ui/notification-03'

type AppPage = 'dashboard' | 'agenda' | 'drafts' | 'insights' | ResourceName
type DashboardTab = 'overview' | 'analytics' | 'activity'

const resourceTitles: Record<ResourceName, string> = {
  applications: 'Applications',
  companies: 'Companies',
  projects: 'Projects',
  tasks: 'Tasks',
  activities: 'Activities',
  reminders: 'Reminders',
}

function isResourceName(page: AppPage): page is ResourceName {
  return Object.hasOwn(resourceTitles, page)
}

const statusLabels: Record<string, string> = {
  saved: 'Saved',
  preparing: 'Preparing',
  applied: 'Applied',
  assessment: 'Assessment',
  interview: 'Interview',
  offer: 'Offer',
  rejected: 'Rejected',
  withdrawn: 'Withdrawn',
  todo: 'To do',
  in_progress: 'In progress',
  done: 'Done',
  cancelled: 'Cancelled',
  active: 'Active',
  completed: 'Completed',
  paused: 'Paused',
  pending: 'Pending',
  sent: 'Sent',
  processing: 'Processing',
}

function statusLabel(status: string): string {
  return statusLabels[status] ?? status.replaceAll('_', ' ')
}

function badgeClass(status: string): string {
  if (['applied', 'offer', 'active', 'sent'].includes(status)) {
    return 'badge badge-applied'
  }
  if (['preparing', 'assessment', 'interview', 'in_progress', 'pending'].includes(status)) {
    return 'badge badge-progress'
  }
  if (['rejected', 'cancelled', 'withdrawn'].includes(status)) {
    return 'badge badge-rejected'
  }
  return 'badge badge-done'
}

function formatDate(value?: string | null, withTime = false): string {
  if (!value) return 'No date'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return 'No date'
  return new Intl.DateTimeFormat(undefined, {
    month: 'short',
    day: 'numeric',
    ...(withTime ? { hour: 'numeric', minute: '2-digit' } : {}),
  }).format(date)
}

function useCurrentTime(): Date {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 60_000)
    return () => window.clearInterval(timer)
  }, [])
  return now
}

function initials(name: string): string {
  return name
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('')
}

const icons: Record<string, IconComponent> = {
  dashboard: House,
  agenda: CalendarDays,
  drafts: File,
  insights: ActivityIcon,
  applications: Target,
  companies: BuildingOffice,
  projects: Folder,
  tasks: Check,
  activities: ActivityIcon,
  reminders: CalendarDays,
  menu: Menu,
  search: Search,
  plus: Plus,
}

function Icon({ name, size = 18 }: { name: string; size?: number }) {
  const IconComponent = icons[name]
  return IconComponent ? <IconComponent aria-hidden="true" size={size} /> : null
}

function LoginScreen({
  onAuthenticated,
  serverError,
  onRetry,
}: {
  onAuthenticated: (profile: Profile) => void
  serverError: string
  onRetry: () => void
}) {
  const [creatingAccount, setCreatingAccount] = useState(false)
  const [displayName, setDisplayName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [passwordVisible, setPasswordVisible] = useState(false)
  const [confirmationVisible, setConfirmationVisible] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError('')
    if (creatingAccount && [...password].length < 12) {
      setError('Password must contain at least 12 characters.')
      document.getElementById('password')?.focus()
      return
    }
    if (creatingAccount && password !== confirmPassword) {
      setError('Passwords do not match.')
      document.getElementById('confirm-password')?.focus()
      return
    }

    setBusy(true)
    try {
      if (creatingAccount) {
        await register(email, password, displayName)
      }
      onAuthenticated(await login(email, password))
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Unable to sign in.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="auth-screen">
      <section className="panel auth-panel">
        <a className="brand auth-brand" href="#dashboard">
          <svg className="brand-mark" viewBox="0 0 24 28" fill="none" aria-hidden="true">
            <path d="M18.5 6.2A9.5 9.5 0 1 0 18.5 21.8" stroke="#6366f1" strokeWidth="5.2" strokeLinecap="round" />
          </svg>
          <span className="brand-name">Activity Tracker</span>
        </a>
        <h1 className="auth-title">{creatingAccount ? 'Create account' : 'Welcome back'}</h1>
        <p className="auth-copy">
          {creatingAccount
            ? 'Create an account to start tracking your work.'
            : 'Sign in to see your activity and application pipeline.'}
        </p>
        {serverError && (
          <div className="feedback" role="alert">
            <span>{serverError}</span>
            <button type="button" className="text-button" onClick={onRetry}>Retry</button>
          </div>
        )}
        {error && <p className="feedback" role="alert">{error}</p>}
        <form onSubmit={submit}>
          {creatingAccount && (
            <div className="field">
              <label htmlFor="display-name">Name</label>
              <input
                autoComplete="name"
                id="display-name"
                onChange={(event) => setDisplayName(event.target.value)}
                required
                value={displayName}
              />
            </div>
          )}
          <div className="field">
            <label htmlFor="email">Email</label>
            <input
              autoComplete="email"
              id="email"
              onChange={(event) => setEmail(event.target.value)}
              required
              type="email"
              value={email}
            />
          </div>
          <div className="field">
            <label htmlFor="password">Password</label>
            <div className="password-input-wrap">
              <input
                autoComplete={creatingAccount ? 'new-password' : 'current-password'}
                className="password-input"
                id="password"
                onChange={(event) => {
                  setPassword(event.target.value)
                  setError('')
                }}
                required
                type={passwordVisible ? 'text' : 'password'}
                value={password}
                aria-describedby={creatingAccount ? 'password-hint' : undefined}
              />
              <button
                aria-controls="password"
                aria-label={passwordVisible ? 'Hide password' : 'Show password'}
                aria-pressed={passwordVisible}
                className="password-toggle"
                onClick={() => setPasswordVisible(!passwordVisible)}
                type="button"
              >
                {passwordVisible
                  ? <EyeOff aria-hidden="true" size={18} />
                  : <Eye aria-hidden="true" size={18} />}
              </button>
            </div>
            {creatingAccount && (
              <span className="field-hint" id="password-hint">
                Use at least 12 characters.
              </span>
            )}
          </div>
          {creatingAccount && (
            <div className="field">
              <label htmlFor="confirm-password">Confirm password</label>
              <div className="password-input-wrap">
                <input
                  autoComplete="new-password"
                  className="password-input"
                  id="confirm-password"
                  onChange={(event) => {
                    setConfirmPassword(event.target.value)
                    setError('')
                  }}
                  required
                  type={confirmationVisible ? 'text' : 'password'}
                  value={confirmPassword}
                />
                <button
                  aria-controls="confirm-password"
                  aria-label={confirmationVisible ? 'Hide password confirmation' : 'Show password confirmation'}
                  aria-pressed={confirmationVisible}
                  className="password-toggle"
                  onClick={() => setConfirmationVisible(!confirmationVisible)}
                  type="button"
                >
                  {confirmationVisible
                    ? <EyeOff aria-hidden="true" size={18} />
                    : <Eye aria-hidden="true" size={18} />}
                </button>
              </div>
            </div>
          )}
          <div className="modal-actions auth-actions">
            <button className="btn-primary" disabled={busy} type="submit">
              {busy ? 'Please wait…' : creatingAccount ? 'Create account' : 'Sign in'}
            </button>
          </div>
        </form>
        <button
          className="text-button auth-switch"
          onClick={() => {
            setCreatingAccount(!creatingAccount)
            setConfirmPassword('')
            setPasswordVisible(false)
            setConfirmationVisible(false)
            setError('')
          }}
          type="button"
        >
          {creatingAccount ? 'Already have an account? Sign in' : 'Create an account'}
        </button>
      </section>
    </main>
  )
}

function LoadingScreen({ message }: { message: string }) {
  return (
    <main className="auth-screen">
      <section className="panel loading-panel" role="status">{message}</section>
    </main>
  )
}

function App() {
  const [profile, setProfile] = useState<Profile | null>(null)
  const [checkingSession, setCheckingSession] = useState(true)
  const [serverError, setServerError] = useState('')
  const [page, setPage] = useState<AppPage>('dashboard')
  const [tab, setTab] = useState<DashboardTab>('overview')
  const [navigationOpen, setNavigationOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [dashboard, setDashboard] = useState<Dashboard | null>(null)
  const [dashboardTasks, setDashboardTasks] = useState<Task[]>([])
  const [dashboardCompanies, setDashboardCompanies] = useState<Company[]>([])
  const [dashboardProjects, setDashboardProjects] = useState<Project[]>([])
  const [funnel, setFunnel] = useState<FunnelEntry[]>([])
  const [resourcePage, setResourcePage] = useState<Page<ResourceRecord> | null>(null)
  const [resourceOffset, setResourceOffset] = useState(0)
  const [resourceLoading, setResourceLoading] = useState(false)
  const [agendaPage, setAgendaPage] = useState<Page<AgendaItem> | null>(null)
  const [agendaLoading, setAgendaLoading] = useState(false)
  const [error, setError] = useState('')
  const [refreshKey, setRefreshKey] = useState(0)
  const [modalOpen, setModalOpen] = useState(false)
  const [notificationsOpen, setNotificationsOpen] = useState(false)
  const [entryType, setEntryType] = useState<'task' | 'activity' | 'reminder'>('task')
  const [entryTitle, setEntryTitle] = useState('')
  const [entryDate, setEntryDate] = useState('')
  const [entryActivityType, setEntryActivityType] = useState('other')
  const [entryTaskID, setEntryTaskID] = useState('')
  const [savingEntry, setSavingEntry] = useState(false)
  const shouldReduceMotion = useReducedMotion()
  const now = useCurrentTime()

  const retrySession = useCallback(() => {
    setCheckingSession(true)
    setServerError('')
    void getProfile()
      .then(setProfile)
      .catch((reason: unknown) => {
        if (reason instanceof ApiError && reason.status === 401) {
          setProfile(null)
          return
        }
        setServerError(reason instanceof Error ? reason.message : 'Could not reach the API.')
      })
      .finally(() => setCheckingSession(false))
  }, [])

  useEffect(() => {
    let active = true
    getProfile()
      .then((result) => {
        if (active) setProfile(result)
      })
      .catch((reason: unknown) => {
        if (!active) return
        if (reason instanceof ApiError && reason.status === 401) {
          setProfile(null)
        } else {
          setServerError(reason instanceof Error ? reason.message : 'Could not reach the API.')
        }
      })
      .finally(() => {
        if (active) setCheckingSession(false)
      })
    return () => {
      active = false
    }
  }, [])

  useEffect(() => {
    if (!profile) return
    let active = true
    Promise.all([getDashboard(), listTasks(), listCompanies(), listProjects()])
      .then(([nextDashboard, tasks, companies, projects]) => {
        if (!active) return
        setDashboard(nextDashboard)
        setDashboardTasks(tasks.data)
        setDashboardCompanies(companies.data)
        setDashboardProjects(projects.data)
      })
      .catch((reason: unknown) => {
        if (active) setError(reason instanceof Error ? reason.message : 'Could not load the dashboard.')
      })
    return () => {
      active = false
    }
  }, [profile, refreshKey])

  useEffect(() => {
    if (!profile || page === 'dashboard' || page === 'agenda' || page === 'insights') return
    let active = true
    const resource = page === 'drafts' ? 'applications' : page
    listResource(resource, resourceOffset, search, page === 'drafts' ? 'saved' : undefined)
      .then((result) => {
        if (active) setResourcePage(result)
      })
      .catch((reason: unknown) => {
        if (active) setError(reason instanceof Error ? reason.message : 'Could not load records.')
      })
      .finally(() => {
        if (active) setResourceLoading(false)
      })
    return () => {
      active = false
    }
  }, [page, profile, resourceOffset, search, refreshKey])

  useEffect(() => {
    if (!profile || page !== 'agenda') return
    let active = true
    getAgenda(resourceOffset)
      .then((result) => {
        if (active) setAgendaPage(result)
      })
      .catch((reason: unknown) => {
        if (active) setError(reason instanceof Error ? reason.message : 'Could not load the agenda.')
      })
      .finally(() => {
        if (active) setAgendaLoading(false)
      })
    return () => {
      active = false
    }
  }, [page, profile, resourceOffset, refreshKey])

  useEffect(() => {
    if (profile && (page === 'insights' || (page === 'dashboard' && tab === 'analytics'))) {
      getFunnel()
        .then((result) => setFunnel(result.entries))
        .catch((reason: unknown) => {
          setError(reason instanceof Error ? reason.message : 'Could not load insights.')
        })
    }
  }, [page, profile, tab])

  useEffect(() => {
    if (!modalOpen && !notificationsOpen) return
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        setModalOpen(false)
        setNotificationsOpen(false)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [modalOpen, notificationsOpen])

  const filteredTasks = useMemo(() => {
    const query = search.trim().toLowerCase()
    return dashboardTasks
      .filter((task) => task.status !== 'done' && task.status !== 'cancelled')
      .filter((task) => !query || task.title.toLowerCase().includes(query))
      .slice(0, 3)
  }, [dashboardTasks, search])

  const filteredCompanies = useMemo(() => {
    const query = search.trim().toLowerCase()
    return dashboardCompanies
      .filter((company) => !query || company.name.toLowerCase().includes(query))
      .slice(0, 6)
  }, [dashboardCompanies, search])

  async function handleTaskDone(task: Task, done: boolean) {
    if (!done) return
    setError('')
    try {
      await setTaskDone(task.id)
      setRefreshKey((value) => value + 1)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not update the task.')
    }
  }

  async function saveEntry(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSavingEntry(true)
    setError('')
    try {
      const title = entryTitle.trim()
      if (entryType === 'task') {
        await createTask(title, entryDate || undefined)
      } else if (entryType === 'activity') {
        await createActivity(title, entryActivityType)
      } else {
        if (!entryTaskID || !entryDate) {
          throw new Error('Choose a task and a reminder time.')
        }
        await scheduleTaskReminder(entryTaskID, entryDate)
      }
      setModalOpen(false)
      setEntryTitle('')
      setEntryDate('')
      setEntryTaskID('')
      if (page === 'agenda') setAgendaLoading(true)
      setRefreshKey((value) => value + 1)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not save this entry.')
    } finally {
      setSavingEntry(false)
    }
  }

  async function handleLogout() {
    setError('')
    try {
      await logout()
      setProfile(null)
      setDashboard(null)
      setPage('dashboard')
      setTab('overview')
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not sign out.')
    }
  }

  function navigate(nextPage: AppPage) {
    setPage(nextPage)
    setNavigationOpen(false)
    setNotificationsOpen(false)
    setSearch('')
    setResourceOffset(0)
    setResourcePage(null)
    setResourceLoading(nextPage === 'drafts' || isResourceName(nextPage))
    setAgendaLoading(nextPage === 'agenda')
    setError('')
    if (nextPage === 'dashboard') setTab('overview')
  }

  if (checkingSession) return <LoadingScreen message="Connecting to your tracker…" />
  if (!profile) {
    return (
      <LoginScreen
        onAuthenticated={(authenticatedProfile) => {
          setProfile(authenticatedProfile)
          setServerError('')
        }}
        onRetry={retrySession}
        serverError={serverError}
      />
    )
  }

  const counts: Partial<Record<ResourceName | 'drafts', number>> = {
    drafts: dashboard?.summary.applications_saved,
    applications: dashboard?.summary.total_applications,
    companies: dashboardCompanies.length,
    projects: dashboard?.summary.active_projects,
    tasks: dashboard?.summary.open_tasks,
    activities: dashboard?.summary.activities_this_week,
    reminders: dashboard?.summary.upcoming_reminders,
  }
  const pageTitle =
    page === 'dashboard'
      ? `Good morning, ${profile.display_name.trim().split(/\s+/)[0] || 'there'}`
      : page === 'agenda'
        ? 'Agenda'
        : page === 'drafts'
          ? 'Drafts'
          : page === 'insights'
            ? 'Insights'
            : resourceTitles[page]

  return (
    <Drawer.Root
      onOpenChange={setNavigationOpen}
      open={navigationOpen}
      swipeDirection="left"
    >
      <div className="app-shell">
      <div className="main">
        <header className="topbar">
          <div className="topbar-leading">
            <Drawer.Trigger aria-label="Open navigation" className="menu-toggle" title="Open navigation">
              <Icon name="menu" />
            </Drawer.Trigger>
            <div className="search-wrap">
              <Icon name="search" />
              <input
                aria-label={`Search ${page === 'dashboard' ? 'dashboard' : page === 'agenda' ? 'agenda' : page === 'drafts' ? 'drafts' : page === 'insights' ? 'insights' : resourceTitles[page]}`}
                className="search-input"
                onChange={(event) => {
                  setSearch(event.target.value)
                  if (page !== 'dashboard' && page !== 'agenda' && page !== 'insights') {
                    setResourceLoading(true)
                    setError('')
                  }
                }}
                placeholder="Search this view…"
                type="search"
                value={search}
              />
            </div>
          </div>
          <div className="topbar-actions">
            <div className="notification-wrap">
              <button
                aria-expanded={notificationsOpen}
                aria-label="Notifications"
                className="icon-button notification-button"
                onClick={() => setNotificationsOpen((open) => !open)}
                type="button"
              >
                <Notification03Icon size={20} />
                {dashboard?.upcoming_reminders.length ? <span className="notification-dot" /> : null}
              </button>
              {notificationsOpen && (
                <div aria-label="Notifications" className="notification-popover" role="dialog">
                  <div className="notification-heading">
                    <strong>Upcoming reminders</strong>
                    <span>{dashboard?.upcoming_reminders.length ?? 0}</span>
                  </div>
                  {dashboard?.upcoming_reminders.length ? (
                    dashboard.upcoming_reminders.slice(0, 3).map((reminder) => (
                      <div className="notification-item" key={reminder.id}>
                        <span className="notification-mark"><Icon name="reminders" size={16} /></span>
                        <span className="notification-copy">
                          <strong>{reminder.title}</strong>
                          <small>{formatDate(reminder.remind_at, true)}</small>
                        </span>
                      </div>
                    ))
                  ) : (
                    <p className="empty-copy">You’re all caught up.</p>
                  )}
                </div>
              )}
            </div>
            <div className="topbar-avatar" aria-hidden="true">{initials(profile.display_name)}</div>
            <button className="btn-primary" onClick={() => setModalOpen(true)} type="button">
              <Icon name="plus" />
              <span>New entry</span>
            </button>
          </div>
        </header>

        <main className="content">
          <motion.div
            animate={{ opacity: 1, y: 0 }}
            className="view-transition"
            initial={{ opacity: 0, y: shouldReduceMotion ? 0 : 6 }}
            key={page}
            transition={{ duration: 0.18, ease: [0.23, 1, 0.32, 1] }}
          >
            <div className="page-header">
              <div className="page-heading-copy">
                {page === 'dashboard' && <span className="page-eyebrow">YOUR CAREER, IN MOTION</span>}
                <h1 className="page-title">{pageTitle}</h1>
                {page === 'dashboard' && (
                  <p className="page-subtitle">A little progress today adds up to something big.</p>
                )}
              </div>
              <time className="date-stamp" dateTime={now.toISOString()}>
                <Icon name="reminders" size={16} />
                {new Intl.DateTimeFormat(undefined, { weekday: 'long', month: 'short', day: 'numeric' }).format(now)}
              </time>
            </div>

            {error && (
              <div className="feedback page-feedback" role="alert">
                <span>{error}</span>
                <button className="text-button" onClick={() => setError('')} type="button">Dismiss</button>
              </div>
            )}

            {page === 'dashboard' || page === 'insights' ? (
              <>
                {page === 'dashboard' && (
                  <div className="tabs" role="tablist" aria-label="Dashboard sections">
                    {(['overview', 'analytics', 'activity'] as DashboardTab[]).map((item) => (
                      <button
                        aria-selected={tab === item}
                        className={`tab-btn${tab === item ? ' active' : ''}`}
                        key={item}
                        onClick={() => setTab(item)}
                        role="tab"
                        type="button"
                      >
                        {item[0].toUpperCase() + item.slice(1)}
                      </button>
                    ))}
                  </div>
                )}
                {!dashboard ? (
                  <section className="panel loading-panel" role="status">Loading dashboard…</section>
                ) : (
                  <motion.div
                    animate={{ opacity: 1, y: 0 }}
                    initial={{ opacity: 0, y: shouldReduceMotion ? 0 : 4 }}
                    key={page === 'insights' ? 'analytics' : tab}
                    transition={{ duration: 0.16, ease: [0.23, 1, 0.32, 1] }}
                  >
                    <DashboardView
                      companies={filteredCompanies}
                      dashboard={dashboard}
                      funnel={funnel}
                      onNavigate={navigate}
                      onTaskDone={handleTaskDone}
                      projects={dashboardProjects}
                      tab={page === 'insights' ? 'analytics' : tab}
                      tasks={filteredTasks}
                      now={now}
                    />
                  </motion.div>
                )}
              </>
            ) : page === 'agenda' ? (
              <AgendaView
                loading={agendaLoading}
                offset={resourceOffset}
                onPageChange={(nextOffset) => {
                  setAgendaLoading(true)
                  setResourceOffset(nextOffset)
                }}
                page={agendaPage}
                query={search}
              />
            ) : (
              <ResourceView
                companies={dashboardCompanies}
                loading={resourceLoading}
                offset={resourceOffset}
                onPageChange={(nextOffset) => {
                  setResourceLoading(true)
                  setError('')
                  setResourceOffset(nextOffset)
                }}
                page={resourcePage}
                query={search}
                resource={page === 'drafts' ? 'applications' : page}
                title={page === 'drafts' ? 'Draft applications' : undefined}
                emptyMessage={page === 'drafts' ? 'No saved drafts yet.' : undefined}
              />
            )}
          </motion.div>
        </main>
      </div>

      {modalOpen && (
        <div
          className="modal-backdrop open"
          onClick={(event) => {
            if (event.target === event.currentTarget) setModalOpen(false)
          }}
          role="presentation"
        >
          <section aria-labelledby="modal-title" aria-modal="true" className="modal" role="dialog">
            <h2 className="modal-title" id="modal-title">New Entry</h2>
            <form onSubmit={saveEntry}>
              <div className="field">
                <label htmlFor="entry-type">Record Type</label>
                <select
                  id="entry-type"
                  onChange={(event) => setEntryType(event.target.value as typeof entryType)}
                  value={entryType}
                >
                  <option value="task">Task</option>
                  <option value="reminder">Reminder</option>
                  <option value="activity">Activity</option>
                </select>
              </div>
              <div className="field">
                {entryType !== 'reminder' && (
                  <>
                    <label htmlFor="entry-title">Title</label>
                    <input
                      autoFocus
                      id="entry-title"
                      onChange={(event) => setEntryTitle(event.target.value)}
                      placeholder="Give this entry a title"
                      required
                      value={entryTitle}
                    />
                  </>
                )}
              </div>
              {entryType === 'activity' && (
                <div className="field">
                  <label htmlFor="entry-activity-type">Activity type</label>
                  <select
                    id="entry-activity-type"
                    onChange={(event) => setEntryActivityType(event.target.value)}
                    value={entryActivityType}
                  >
                    {['outreach', 'interview', 'assessment', 'learning', 'project_work', 'meeting', 'admin', 'other'].map((type) => (
                      <option key={type} value={type}>{statusLabel(type)}</option>
                    ))}
                  </select>
                </div>
              )}
              {entryType === 'task' && (
                <div className="field">
                  <label htmlFor="entry-date">Due date <span className="optional">(optional)</span></label>
                  <input
                    id="entry-date"
                    onChange={(event) => setEntryDate(event.target.value)}
                    type="datetime-local"
                    value={entryDate}
                  />
                </div>
              )}
              {entryType === 'reminder' && (
                <>
                  <div className="field">
                    <label htmlFor="entry-task">Task</label>
                    <select
                      id="entry-task"
                      onChange={(event) => setEntryTaskID(event.target.value)}
                      required
                      value={entryTaskID}
                    >
                      <option value="">Choose a task</option>
                      {dashboardTasks.map((task) => (
                        <option key={task.id} value={task.id}>{task.title}</option>
                      ))}
                    </select>
                    {dashboardTasks.length === 0 && (
                      <span className="task-meta">Create a task before scheduling a reminder.</span>
                    )}
                  </div>
                  <div className="field">
                    <label htmlFor="entry-date">Reminder time</label>
                    <input
                      id="entry-date"
                      onChange={(event) => setEntryDate(event.target.value)}
                      required
                      type="datetime-local"
                      value={entryDate}
                    />
                  </div>
                </>
              )}
              <div className="modal-actions">
                <button className="btn-ghost" onClick={() => setModalOpen(false)} type="button">Cancel</button>
                <button className="btn-primary" disabled={savingEntry} type="submit">
                  {savingEntry ? 'Saving…' : 'Save'}
                </button>
              </div>
            </form>
          </section>
        </div>
      )}
      </div>
      <Drawer.Portal>
        <Drawer.Backdrop className="nav-backdrop" />
        <Drawer.Viewport className="nav-drawer-viewport">
          <Drawer.Popup className="sidebar">
            <Drawer.Content className="sidebar-content">
              <Drawer.Title className="visually-hidden">Primary navigation</Drawer.Title>
              <div className="drawer-heading">
                <a
                  className="brand"
                  href="#dashboard"
                  onClick={(event) => {
                    event.preventDefault()
                    navigate('dashboard')
                  }}
                >
                  <span className="brand-mark" aria-hidden="true">a</span>
                  <span className="brand-copy">
                    <span className="brand-name">Activity Tracker</span>
                    <span className="brand-tagline">YOUR NEXT CHAPTER</span>
                  </span>
                </a>
                <Drawer.Close aria-label="Close navigation" className="drawer-close">Close</Drawer.Close>
              </div>

              <nav aria-label="Primary navigation" className="nav-group">
                <div className="nav-section-label">Workspace</div>
                <NavigationItem currentPage={page} icon="dashboard" label="Overview" onNavigate={navigate} page="dashboard" />
                <NavigationItem currentPage={page} icon="agenda" label="Agenda" onNavigate={navigate} page="agenda" count={agendaPage?.meta.total} />
                <NavigationItem currentPage={page} icon="drafts" label="Drafts" onNavigate={navigate} page="drafts" count={counts.drafts} />
                <NavigationItem currentPage={page} icon="insights" label="Insights" onNavigate={navigate} page="insights" />
                <div className="nav-section-label">Records</div>
                {(Object.keys(resourceTitles) as ResourceName[]).map((resource) => (
                  <NavigationItem
                    currentPage={page}
                    icon={resource}
                    key={resource}
                    label={resourceTitles[resource]}
                    onNavigate={navigate}
                    page={resource}
                    count={counts[resource]}
                  />
                ))}
              </nav>

              <div className="sidebar-footer">
                <div className="user-chip">
                  <div className="avatar-dot" aria-hidden="true">{initials(profile.display_name)}</div>
                  <span className="user-name">{profile.display_name}</span>
                </div>
                <button className="text-button sign-out" onClick={handleLogout} type="button">Sign out</button>
              </div>
            </Drawer.Content>
          </Drawer.Popup>
        </Drawer.Viewport>
      </Drawer.Portal>
    </Drawer.Root>
  )
}

function NavigationItem({
  currentPage,
  icon,
  label,
  onNavigate,
  page,
  count,
}: {
  currentPage: AppPage
  icon: string
  label: string
  onNavigate: (page: AppPage) => void
  page: AppPage
  count?: number
}) {
  const active = currentPage === page
  return (
    <button
      aria-current={active ? 'page' : undefined}
      className={`nav-item${active ? ' active' : ''}`}
      onClick={() => onNavigate(page)}
      type="button"
    >
      <Icon name={icon} />
      <span className="nav-label">{label}</span>
      {count !== undefined && <span className="nav-count">{count}</span>}
    </button>
  )
}

function AgendaView({
  page,
  loading,
  offset,
  query,
  onPageChange,
}: {
  page: Page<AgendaItem> | null
  loading: boolean
  offset: number
  query: string
  onPageChange: (offset: number) => void
}) {
  const searchTerm = query.trim().toLowerCase()
  const items = page?.data.filter((item) =>
    !searchTerm ||
    item.title.toLowerCase().includes(searchTerm) ||
    item.description.toLowerCase().includes(searchTerm),
  ) ?? []
  const total = page?.meta.total ?? 0
  const pageSize = page?.meta.page_size ?? 20

  return (
    <section className="panel agenda-panel">
      <div className="panel-head">
        <h2 className="panel-title"><span className="panel-dot" />Upcoming</h2>
        <span className="panel-link">{total} items</span>
      </div>
      {loading ? (
        <p className="empty-copy">Loading your agenda…</p>
      ) : items.length === 0 ? (
        <p className="empty-copy">{searchTerm ? 'No matching agenda items.' : 'Your agenda is clear.'}</p>
      ) : (
        <div className="agenda-list">
          {items.map((item) => {
            const icon = item.item_type === 'task' ? 'tasks' : item.item_type === 'reminder' ? 'reminders' : 'applications'
            return (
              <article className="agenda-item" key={`${item.item_type}-${item.id}`}>
                <time className="agenda-time" dateTime={item.scheduled_at}>
                  {formatDate(item.scheduled_at, true)}
                </time>
                <span className="agenda-mark"><Icon name={icon} size={16} /></span>
                <span className="agenda-copy">
                  <strong>{item.title}</strong>
                  {item.description && <small>{item.description}</small>}
                </span>
                <span className={badgeClass(item.status)}>{statusLabel(item.status)}</span>
              </article>
            )
          })}
        </div>
      )}
      <div className="pagination">
        <span className="task-meta">
          {total === 0 ? '0 items' : `${offset + 1}–${Math.min(offset + pageSize, total)} of ${total}`}
        </span>
        <div className="pagination-actions">
          <button
            className="btn-ghost"
            disabled={offset === 0 || loading}
            onClick={() => onPageChange(Math.max(0, offset - pageSize))}
            type="button"
          >
            Previous
          </button>
          <button
            className="btn-ghost"
            disabled={offset + pageSize >= total || loading}
            onClick={() => onPageChange(offset + pageSize)}
            type="button"
          >
            Next
          </button>
        </div>
      </div>
    </section>
  )
}

function DashboardView({
  dashboard,
  tasks,
  companies,
  projects,
  funnel,
  tab,
  onTaskDone,
  onNavigate,
  now,
}: {
  dashboard: Dashboard | null
  tasks: Task[]
  companies: Company[]
  projects: Project[]
  funnel: FunnelEntry[]
  tab: DashboardTab
  onTaskDone: (task: Task, done: boolean) => void
  onNavigate: (page: AppPage) => void
  now: Date
}) {
  if (!dashboard) {
    return <section className="panel loading-panel">Dashboard data is not available yet.</section>
  }

  const summary = dashboard.summary
  const inProgress =
    summary.applications_preparing +
    summary.applications_assessment +
    summary.applications_interview

  if (tab === 'analytics') {
    const maxCount = Math.max(1, ...funnel.map((entry) => entry.count))
    return (
      <section className="dashboard-grid">
        <div className="panel">
          <div className="panel-head">
            <h2 className="panel-title"><span className="panel-dot" />Application funnel</h2>
          </div>
          {funnel.length === 0 ? (
            <p className="empty-copy">No application data yet.</p>
          ) : (
            <div className="status-list">
              {funnel.map((entry) => (
                <div className="status-row" key={entry.status}>
                  <span className="status-label">{statusLabel(entry.status)}</span>
                  <div className="status-bars">
                    <div className="s-bar s-bar-primary" style={{ width: `${(entry.count / maxCount) * 100}%` }} />
                    <span className="status-count">{entry.count}</span>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
        <div className="panel">
          <div className="panel-head">
            <h2 className="panel-title"><span className="panel-dot" />This week</h2>
          </div>
          <div className="pipeline-row weekly-stats">
            <StatCell value={summary.activities_this_week} label="Activities" kind="applied" />
            <StatCell value={summary.tasks_completed_this_week} label="Tasks completed" kind="progress" />
          </div>
        </div>
      </section>
    )
  }

  if (tab === 'activity') {
    return (
      <section className="panel">
        <div className="panel-head">
          <h2 className="panel-title"><span className="panel-dot" />Recent Activities</h2>
          <button className="panel-link" onClick={() => onNavigate('activities')} type="button">All activities →</button>
        </div>
        <ActivityList activities={dashboard.recent_activities} />
      </section>
    )
  }

  return (
    <>
    <SummaryCards summary={summary} />
    <div className="dashboard-grid">
      <div className="col-stack">
        <section className="panel">
          <div className="panel-head">
            <h2 className="panel-title"><span className="panel-dot" />Application pipeline</h2>
            <button className="panel-link" onClick={() => onNavigate('applications')} type="button">Applications →</button>
          </div>
          <div className="pipeline-row">
            <StatCell value={summary.applications_applied} label="Applied" kind="applied" />
            <StatCell value={inProgress} label="In Progress" kind="progress" />
            <StatCell value={summary.applications_offer} label="Offers" kind="done" />
            <StatCell value={summary.applications_rejected} label="Rejected" kind="rejected" />
          </div>
        </section>

        <div className="sub-grid">
          <section className="panel">
            <div className="panel-head">
              <h2 className="panel-title"><span className="panel-dot" />Tasks</h2>
              <button className="panel-link" onClick={() => onNavigate('tasks')} type="button">View all →</button>
            </div>
            <div className="task-list">
              {tasks.length === 0 ? (
                <p className="empty-copy">No open tasks.</p>
              ) : tasks.map((task) => (
                <label className="task-item" key={task.id}>
                  <input
                    aria-label={`Mark ${task.title} as done`}
                    checked={false}
                    className="task-check"
                    onChange={(event) => onTaskDone(task, event.target.checked)}
                    type="checkbox"
                  />
                  <span className="task-body">
                    <span className="task-text">{task.title}</span>
                    <span className="task-meta">{task.due_at ? `Due ${formatDate(task.due_at)}` : statusLabel(task.status)}</span>
                  </span>
                </label>
              ))}
            </div>
          </section>

          <section className="panel">
            <div className="panel-head">
              <h2 className="panel-title"><span className="panel-dot" />Reminders</h2>
              <button className="panel-link" onClick={() => onNavigate('reminders')} type="button">View all →</button>
            </div>
            <div className="clock-panel-body">
              <div>
                <div className="clock-meta-label">Due today</div>
                <div className="clock-time">{summary.tasks_due_today} tasks</div>
              </div>
              <ClockRing now={now} />
            </div>
            <div className="reminder-list">
              {dashboard.upcoming_reminders.length === 0 ? (
                <p className="empty-copy">No upcoming reminders.</p>
              ) : dashboard.upcoming_reminders.slice(0, 3).map((reminder) => (
                <div className="reminder-item" key={reminder.id}>
                  <span className="reminder-name">{reminder.title}</span>
                  <span className="reminder-when">{formatDate(reminder.remind_at, true)}</span>
                </div>
              ))}
            </div>
          </section>
        </div>

        <section className="panel">
          <div className="panel-head">
            <h2 className="panel-title"><span className="panel-dot" />Recent activity</h2>
            <button className="panel-link" onClick={() => onNavigate('activities')} type="button">Full log →</button>
          </div>
          <ActivityList activities={dashboard.recent_activities.slice(0, 3)} compact />
        </section>

        <section className="panel">
          <div className="panel-head">
            <h2 className="panel-title"><span className="panel-dot" />Active Projects</h2>
            <button className="panel-link" onClick={() => onNavigate('projects')} type="button">View all →</button>
          </div>
          <div className="chip-row">
            {projects.filter((project) => project.status !== 'completed').length === 0 ? (
              <p className="empty-copy">No projects yet.</p>
            ) : projects
              .filter((project) => project.status !== 'completed')
              .slice(0, 4)
              .map((project) => (
                <div className="project-pill" key={project.id}>
                  {project.name}<span>{statusLabel(project.status)}</span>
                </div>
              ))}
          </div>
        </section>
      </div>

      <div className="col-stack">
        <section className="panel">
          <div className="panel-head">
            <h2 className="panel-title"><span className="panel-dot" />Companies</h2>
            <button className="panel-link" onClick={() => onNavigate('companies')} type="button">
              View all →
            </button>
          </div>
          {companies.length === 0 ? (
            <p className="empty-copy">No companies yet.</p>
          ) : (
            <div className="company-list">
              {companies.map((company) => (
                <div className="company-row" key={company.id}>
                  <div className="company-info">
                    <div className="company-name">{company.name}</div>
                    <div className="company-meta">
                      {[company.industry, statusLabel(company.watch_status)].filter(Boolean).join(' · ')}
                    </div>
                  </div>
                  <span className="company-status">{statusLabel(company.watch_status)}</span>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="panel">
          <div className="panel-head">
            <h2 className="panel-title"><span className="panel-dot" />Application status mix</h2>
          </div>
          <ApplicationMix summary={summary} />
        </section>
      </div>
    </div>
    </>
  )
}

function SummaryCards({ summary }: { summary: Dashboard['summary'] }) {
  const inProgress =
    summary.applications_preparing +
    summary.applications_assessment +
    summary.applications_interview
  const cards = [
    {
      label: 'Applications',
      value: summary.total_applications,
      detail: `${summary.applications_applied} submitted`,
      icon: 'applications',
      tone: 'violet',
    },
    {
      label: 'In progress',
      value: inProgress,
      detail: `${summary.applications_interview} interviews`,
      icon: 'activities',
      tone: 'blue',
    },
    {
      label: 'Open tasks',
      value: summary.open_tasks,
      detail: `${summary.tasks_due_today} due today`,
      icon: 'tasks',
      tone: 'orange',
    },
    {
      label: 'Active projects',
      value: summary.active_projects,
      detail: `${summary.activities_this_week} activities this week`,
      icon: 'projects',
      tone: 'teal',
    },
  ]

  return (
    <div className="summary-row" aria-label="Career search summary">
      {cards.map((card) => (
        <section className="summary-card" key={card.label}>
          <div className={`summary-icon summary-${card.tone}`}><Icon name={card.icon} size={19} /></div>
          <span className="summary-label">{card.label}</span>
          <strong className="summary-value">{card.value}</strong>
          <span className={`summary-detail detail-${card.tone}`}>{card.detail}</span>
        </section>
      ))}
    </div>
  )
}

function ApplicationMix({ summary }: { summary: Dashboard['summary'] }) {
  const inProgress =
    summary.applications_preparing +
    summary.applications_assessment +
    summary.applications_interview
  const segments = [
    { label: 'Saved', value: summary.applications_saved, color: 'var(--badge-done-fg)' },
    { label: 'Applied', value: summary.applications_applied, color: 'var(--pie-1)' },
    { label: 'In Progress', value: inProgress, color: 'var(--pie-2)' },
    { label: 'Offers', value: summary.applications_offer, color: 'var(--pie-3)' },
    { label: 'Rejected', value: summary.applications_rejected, color: 'var(--pie-4)' },
    { label: 'Withdrawn', value: summary.applications_withdrawn, color: 'var(--badge-rejected-fg)' },
  ]
  const total = segments.reduce((sum, segment) => sum + segment.value, 0)
  const circumference = 276.46
  let offset = 0

  if (total === 0) return <p className="empty-copy">No application data yet.</p>

  return (
    <div className="pie-layout">
      <svg className="pie-svg" viewBox="0 0 120 120" role="img" aria-label="Application status mix">
        {segments.filter((segment) => segment.value > 0).map((segment) => {
          const length = (segment.value / total) * circumference
          const currentOffset = offset
          offset += length
          return (
            <circle
              cx="60"
              cy="60"
              fill="none"
              key={segment.label}
              r="44"
              stroke={segment.color}
              strokeDasharray={`${length} ${circumference}`}
              strokeDashoffset={-currentOffset}
              strokeWidth="20"
              transform="rotate(-90 60 60)"
            />
          )
        })}
      </svg>
      <div className="pie-legend">
        {segments.map((segment) => (
          <div className="legend-item" key={segment.label}>
            <span className="legend-left">
              <span className="legend-swatch" style={{ background: segment.color }} />
              {segment.label}
            </span>
            <span className="legend-pct">{Math.round((segment.value / total) * 100)}%</span>
          </div>
        ))}
      </div>
    </div>
  )
}

function StatCell({
  value,
  label,
  kind,
}: {
  value: number
  label: string
  kind: 'applied' | 'progress' | 'done' | 'rejected'
}) {
  return (
    <div className="stat-cell">
      <span className="stat-value">{value}</span>
      <span className={`badge badge-${kind}`}>{label}</span>
    </div>
  )
}

function ClockRing({ now }: { now: Date }) {
  const hourAngle = ((now.getHours() % 12) + now.getMinutes() / 60) * 30
  const minuteAngle = now.getMinutes() * 6
  return (
    <svg className="clock-ring" viewBox="0 0 48 48" aria-hidden="true">
      <g stroke="#cbd5e1" strokeWidth="1.5" strokeLinecap="round">
        <line x1="24" y1="4" x2="24" y2="8" />
        <line x1="24" y1="40" x2="24" y2="44" />
        <line x1="4" y1="24" x2="8" y2="24" />
        <line x1="40" y1="24" x2="44" y2="24" />
        <line x1="9.9" y1="9.9" x2="12.7" y2="12.7" />
        <line x1="35.3" y1="35.3" x2="38.1" y2="38.1" />
        <line x1="38.1" y1="9.9" x2="35.3" y2="12.7" />
        <line x1="12.7" y1="35.3" x2="9.9" y2="38.1" />
      </g>
      <g transform={`rotate(${hourAngle} 24 24)`}>
        <line x1="24" y1="24" x2="18" y2="16" stroke="#1e293b" strokeWidth="1.75" strokeLinecap="round" />
      </g>
      <g transform={`rotate(${minuteAngle} 24 24)`}>
        <line x1="24" y1="24" x2="31" y2="13" stroke="#f97316" strokeWidth="1.5" strokeLinecap="round" />
      </g>
      <circle cx="24" cy="24" r="2" fill="#6366f1" />
    </svg>
  )
}

function ActivityList({
  activities,
  compact = false,
}: {
  activities: Activity[]
  compact?: boolean
}) {
  if (activities.length === 0) return <p className="empty-copy">No recent activity.</p>
  return (
    <div className="activity-list">
      {activities.map((activity) => (
        <div className={`activity-row${compact ? ' compact' : ''}`} key={activity.id}>
          <div className="activity-left">
            <span className="activity-tag">{statusLabel(activity.activity_type)}</span>
            <span className="activity-desc">{activity.title}</span>
          </div>
          <span className="activity-time">{formatDate(activity.occurred_at, true)}</span>
        </div>
      ))}
    </div>
  )
}

function ResourceView({
  resource,
  title,
  emptyMessage,
  page,
  companies,
  loading,
  offset,
  query,
  onPageChange,
}: {
  resource: ResourceName
  title?: string
  emptyMessage?: string
  page: Page<ResourceRecord> | null
  companies: Company[]
  loading: boolean
  offset: number
  query: string
  onPageChange: (offset: number) => void
}) {
  const rows = page?.data.filter((record) => {
    if (!query.trim() || resource === 'applications') return true
    const searchable = recordText(record).toLowerCase()
    return searchable.includes(query.trim().toLowerCase())
  }) ?? []
  const total = page?.meta.total ?? 0
  const pageSize = page?.meta.page_size ?? 20
  const companyNames = new Map(companies.map((company) => [company.id, company.name]))

  return (
    <section className="panel resource-panel">
      <div className="panel-head">
        <h2 className="panel-title"><span className="panel-dot" />{title ?? resourceTitles[resource]}</h2>
        <span className="panel-link">{total} records</span>
      </div>
      {loading ? (
        <p className="empty-copy">Loading records…</p>
      ) : rows.length === 0 ? (
        <p className="empty-copy">{query ? 'No matching records.' : emptyMessage ?? 'No records yet.'}</p>
      ) : (
        <div className="activity-list">
          {rows.map((record) => (
            <RecordRow companies={companyNames} key={record.id} record={record} />
          ))}
        </div>
      )}
      <div className="pagination">
        <span className="task-meta">
          {total === 0 ? '0 records' : `${offset + 1}–${Math.min(offset + pageSize, total)} of ${total}`}
        </span>
        <div className="pagination-actions">
          <button
            className="btn-ghost"
            disabled={offset === 0 || loading}
            onClick={() => onPageChange(Math.max(0, offset - pageSize))}
            type="button"
          >
            Previous
          </button>
          <button
            className="btn-ghost"
            disabled={offset + pageSize >= total || loading}
            onClick={() => onPageChange(offset + pageSize)}
            type="button"
          >
            Next
          </button>
        </div>
      </div>
    </section>
  )
}

function recordText(record: ResourceRecord): string {
  if ('role_title' in record) return record.role_title
  if ('name' in record) return record.name
  return record.title
}

function RecordRow({
  record,
  companies,
}: {
  record: ResourceRecord
  companies: Map<string, string>
}) {
  let title = ''
  let detail = ''
  let status: string | undefined
  let date: string | null | undefined

  if ('role_title' in record) {
    title = record.role_title
    detail = record.company_id ? companies.get(record.company_id) ?? 'Company' : 'No company linked'
    status = record.status
    date = record.deadline_at
  } else if ('watch_status' in record) {
    title = record.name
    detail = record.industry ?? record.tags.join(', ')
    status = record.watch_status
  } else if ('name' in record) {
    title = record.name
    detail = record.tags.join(', ')
    status = record.status
    date = record.target_date
  } else if ('priority' in record) {
    title = record.title
    detail = record.priority
    status = record.status
    date = record.due_at
  } else if ('activity_type' in record) {
    title = record.title
    detail = statusLabel(record.activity_type)
    date = record.occurred_at
  } else {
    title = record.title
    detail = record.channel
    status = record.status
    date = record.remind_at
  }

  return (
    <div className="activity-row record-row">
      <div className="activity-left">
        <div className="record-copy">
          <span className="activity-desc">{title}</span>
          {detail && <span className="task-meta">{detail}</span>}
        </div>
      </div>
      <div className="record-trailing">
        {status && <span className={badgeClass(status)}>{statusLabel(status)}</span>}
        {date && <span className="activity-time">{formatDate(date)}</span>}
      </div>
    </div>
  )
}

export default App
